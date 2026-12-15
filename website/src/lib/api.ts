import type {
  AdminUser,
  AdminUserListParams,
  AdminUserListResponse,
  AdminListProblemsParams,
  AdminListProblemsResponse,
  AdminListTagsResponse,
  AdminProblemDetail,
  AdminSubmissionDetail,
  AssignUserRoleRequest,
  ApiEnvelope,
  ChangePasswordRequest,
  CreateAdminProblemRequest,
  CreateAdminTagRequest,
  CreateSubmissionRequest,
  CreateSubmissionResponse,
  ListAdminSubmissionsParams,
  ListAdminSubmissionsResponse,
  ListProblemsParams,
  ListProblemsResponse,
  ListSubmissionsParams,
  ListSubmissionsResponse,
  ListTagsResponse,
  LoginRequest,
  Me,
  MyProfileStats,
  Problem,
  PublicProfile,
  SearchUsersParams,
  SearchUsersResponse,
  RegisterRequest,
  RejudgeAdminSubmissionResponse,
  RunCodeRequest,
  RunResponse,
  SubmissionDetail,
  SubmissionStreamTicketResponse,
  UpdateAdminProblemRequest,
  UpdateAdminTagRequest,
  UpdateProfileRequest,
  VerifyEmailRequest,
} from './types';

/**
 * Production uses the browser's current origin and lets Envoy route both UI
 * and API traffic. Local development keeps using the explicit value from
 * `.env.local`.
 */
export const API_BASE_URL = (process.env.NEXT_PUBLIC_API_BASE_URL ?? '').replace(/\/$/, '');

export const RUN_ENDPOINT = process.env.NEXT_PUBLIC_RUN_ENDPOINT ?? '/api/v1/submissions/run';

/** Error carrying the backend business code (pkg/response codes.go). */
export class ApiError extends Error {
  readonly httpStatus: number;
  readonly code: number;

  constructor(message: string, httpStatus: number, code: number) {
    super(message);
    this.name = 'ApiError';
    this.httpStatus = httpStatus;
    this.code = code;
  }

  get isUnauthorized() {
    return this.httpStatus === 401;
  }
  get isNotFound() {
    return this.httpStatus === 404;
  }
  /** The endpoint does not exist on the gateway yet. */
  get isUnimplemented() {
    return this.httpStatus === 404 || this.httpStatus === 405 || this.httpStatus === 501;
  }
}

export class SessionCoordinationError extends Error {
  constructor() {
    super(
      'Session change blocked. Allow site storage and use a secure browser connection, then try again.',
    );
    this.name = 'SessionCoordinationError';
  }
}

export class NetworkError extends Error {
  constructor(message = 'Network unreachable') {
    super(message);
    this.name = 'NetworkError';
  }
}

type Query = Record<string, string | number | boolean | undefined | null>;

export function buildApiUrl(path: string, query?: Query): string {
  const sameOrigin = API_BASE_URL === '';
  const url = sameOrigin
    ? new URL(path, 'http://same-origin.invalid')
    : new URL(`${API_BASE_URL}${path}`);
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === '') continue;
      url.searchParams.set(key, String(value));
    }
  }
  return sameOrigin ? `${url.pathname}${url.search}${url.hash}` : url.toString();
}

/** Scope retirement cancels business work, not an already-admitted cookie refresh.
 * Keep caller/unmount cancellation in RequestOptions.signal; never pass this signal there.
 */
export class CredentialScopeInvalidation {
  private readonly controller = new AbortController();
  get signal(): AbortSignal {
    return this.controller.signal;
  }
  invalidate(): void {
    this.controller.abort(retiredCredential());
  }
}

interface RequestOptions {
  /** Opt-in wire codecs for owning contracts with exact numeric identities. */
  parseJson?: (text: string) => unknown;
  serializeBody?: (body: unknown) => string;
  method?: string;
  query?: Query;
  body?: unknown;
  /** Send as multipart instead of JSON. */
  formData?: FormData;
  /** Hard caller/lifetime cancellation, including admitted refresh. Scope retirement uses
   * credentialInvalidation so the refresh cannot cancel itself through its subscriber.
   */
  signal?: AbortSignal;
  /** Skip the refresh-token retry (used by auth endpoints themselves). */
  noRetry?: boolean;
  /** Recheck operation/credential ownership before refresh and replay. */
  canRetry?: () => boolean;
  /** Opt in to the cookie-lock boundary. Synchronously check the captured Auth scope.
   * Only for endpoints that do not change authentication cookies/authority.
   */
  credentialScope?: () => boolean;
  /** Core-owned scope-retirement intent, separate from hard caller/transport abort. */
  credentialInvalidation?: CredentialScopeInvalidation;
}

let sessionVersion = 0;
let sessionChange: Promise<void> | null = null;
// Only ordinary Auth/API callers share this wave. Scoped refreshes own their
// cancellation/admission and must never supply an ordinary caller's result.
let refreshInFlight: { version: number; response: Promise<boolean> } | null = null;

// One API-owned credential lifecycle; no token, user ID or timestamp is exposed.
// Shared storage is a non-secret invalidation hint, never authentication evidence.
const CREDENTIAL_KEY = 'astracode.auth.credential-epoch.v1';
const COOKIE_LOCK = 'astracode.auth.cookie-writes.v1';
// Entire opt-in request, including lock waits, refresh and response body.
const SCOPED_REQUEST_TIMEOUT_MS = 10_000;
type CredentialMarker = { nonce: string; phase: 'changing' | 'settled' };
export interface AuthCredentialState {
  readonly generation: object;
  readonly pending: boolean;
  readonly coordinated: boolean;
}
let credentialState: AuthCredentialState = {
  generation: Object.freeze({}),
  pending: false,
  coordinated: false,
};
let observedMarker: string | null = null;
let coordinationFault = false;
const credentialListeners = new Set<() => void>();
const credentialWrites = new Set<object>();
const responseCredentials = new WeakMap<object, AuthCredentialState>();

function coordinationAvailable() {
  return (
    typeof window !== 'undefined' &&
    typeof navigator.locks?.request === 'function' &&
    typeof crypto.randomUUID === 'function'
  );
}
function marker(raw: string | null): CredentialMarker | null {
  if (!raw) return null;
  try {
    const value = JSON.parse(raw) as CredentialMarker;
    return typeof value?.nonce === 'string' &&
      Object.keys(value).length === 2 &&
      /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(value.nonce) &&
      (value.phase === 'changing' || value.phase === 'settled')
      ? value
      : null;
  } catch {
    return null;
  }
}
function signalCredentialChange() {
  // An observer cannot prevent Auth cleanup or cookie serialization.
  for (const listener of credentialListeners) {
    try {
      listener();
    } catch {}
  }
}
function readCredentialState(): AuthCredentialState {
  let raw: string | null = null;
  let value: CredentialMarker | null = null;
  if (coordinationAvailable()) {
    try {
      raw = window.localStorage.getItem(CREDENTIAL_KEY);
      value = marker(raw);
    } catch {
      coordinationFault = true;
    }
  }
  const coordinated = value !== null && !coordinationFault;
  const pending = credentialWrites.size > 0 || value?.phase === 'changing';
  if (
    raw !== observedMarker ||
    coordinated !== credentialState.coordinated ||
    pending !== credentialState.pending
  ) {
    observedMarker = raw;
    credentialState = { generation: Object.freeze({}), pending, coordinated };
    // Access guards fail immediately; notify React observers outside render.
    queueMicrotask(signalCredentialChange);
  }
  return credentialState;
}
function writeCredentialMarker(value: CredentialMarker) {
  try {
    const raw = JSON.stringify(value);
    window.localStorage.setItem(CREDENTIAL_KEY, raw);
    if (window.localStorage.getItem(CREDENTIAL_KEY) !== raw)
      throw new Error('credential hint unavailable');
    coordinationFault = false;
  } catch {
    coordinationFault = true;
  }
  const state = readCredentialState();
  signalCredentialChange();
  return state.coordinated && observedMarker === JSON.stringify(value);
}
function storageCredentialChange(event: StorageEvent) {
  if (event.key !== CREDENTIAL_KEY && event.key !== null) return;
  readCredentialState();
  signalCredentialChange();
}
export const authCredentialLifecycle = {
  snapshot: readCredentialState,
  response(value: object) {
    return responseCredentials.get(value);
  },
  subscribe(listener: () => void) {
    if (!credentialListeners.size && typeof window !== 'undefined') {
      window.addEventListener('storage', storageCredentialChange);
    }
    credentialListeners.add(listener);
    return () => {
      credentialListeners.delete(listener);
      if (!credentialListeners.size && typeof window !== 'undefined') {
        window.removeEventListener('storage', storageCredentialChange);
      }
    };
  },
  beforeReconcile(signal?: AbortSignal) {
    const state = readCredentialState();
    if (
      !coordinationAvailable() ||
      (state.coordinated && !state.pending && !coordinationFault) ||
      credentialWrites.size
    )
      return;
    // A crashed tab may leave a changing hint. Acquiring the same lock proves no
    // cooperating writer is active; read /me afresh, never replay the lost action.
    return navigator.locks
      .request(COOKIE_LOCK, { signal }, () => {
        if (signal?.aborted) return;
        const current = readCredentialState();
        if (
          (!current.coordinated || current.pending || coordinationFault) &&
          !credentialWrites.size
        ) {
          writeCredentialMarker({ nonce: crypto.randomUUID(), phase: 'settled' });
        }
      })
      .catch(() => {
        if (signal?.aborted) return;
        coordinationFault = true;
        readCredentialState();
        signalCredentialChange();
      });
  },
};

function announceCredentialWrite() {
  try {
    if (coordinationAvailable()) {
      const nonce = crypto.randomUUID();
      if (writeCredentialMarker({ nonce, phase: 'changing' })) return nonce;
    }
  } catch {
    // Browser capability or nonce generation failed before admission.
  }
  coordinationFault = true;
  readCredentialState();
  signalCredentialChange();
  return null;
}

function prepareCredentialWrite(alreadyLocked = false) {
  const intent = {};
  credentialWrites.add(intent);
  // Retire scopes as soon as this intent queues. Another writer or locked
  // reconciliation may replace this hint before our own admission.
  const announced = announceCredentialWrite();
  return async (request: () => Promise<void>) => {
    const execute = async () => {
      // No await between this verified, lock-held publication and dispatch.
      const nonce = announceCredentialWrite();
      if (!nonce) throw new SessionCoordinationError();
      try {
        await request();
      } finally {
        credentialWrites.delete(intent);
        try {
          if (marker(window.localStorage.getItem(CREDENTIAL_KEY))?.nonce === nonce) {
            writeCredentialMarker({ nonce, phase: 'settled' });
          }
        } catch {
          // Leave the changing marker for locked recovery. Never replay the write.
          coordinationFault = true;
        }
      }
    };
    try {
      if (!announced) throw new SessionCoordinationError();
      if (alreadyLocked) {
        // Only scoped refresh admission calls this, while holding COOKIE_LOCK.
        await execute();
      } else {
        let started = false;
        try {
          await navigator.locks.request(COOKIE_LOCK, () => {
            started = true;
            return execute();
          });
        } catch (error) {
          if (started) throw error;
          coordinationFault = true;
          throw new SessionCoordinationError();
        }
      }
    } finally {
      credentialWrites.delete(intent);
      readCredentialState();
      signalCredentialChange();
    }
  };
}

function changeSession(request: () => Promise<void>): Promise<void> {
  sessionVersion++;
  const credentialWrite = prepareCredentialWrite();
  // Finish older cookie writes before dispatching login or logout. Ignoring a
  // response in React cannot undo Set-Cookie already applied by the browser.
  const previous = sessionChange ?? refreshInFlight?.response;
  const result = previous
    ? previous.then(() => credentialWrite(request))
    : credentialWrite(request);
  const settled = result.then(
    () => undefined,
    () => undefined,
  );
  sessionChange = settled;
  return result.finally(() => {
    if (sessionChange === settled) sessionChange = null;
  });
}

/**
 * The gateway validates a JWT taken from the `access_token` cookie
 * (envoy/generate.py → jwt_authn.from_cookies). Cookies are HttpOnly,
 * so every request just needs `credentials: 'include'`; on a 401 we try the
 * refresh endpoint once and replay the original request.
 */
function refreshSession(
  version: number,
  scoped?: {
    options: RequestOptions;
    expected: AuthCredentialState;
    admit: () => boolean;
    refreshSignal?: AbortSignal;
  },
): Promise<boolean> {
  if (!scoped && refreshInFlight?.version === version) return refreshInFlight.response;
  // Unscoped Auth retains synchronous retirement. Scoped refresh must instead
  // validate its originating scope *inside* the lock before intentional retirement.
  const credentialWrite = scoped ? null : prepareCredentialWrite();
  let accepted = false;
  const response = (async () => {
    try {
      const send = async () => {
        if (sessionVersion !== version) return;
        if (scoped?.refreshSignal?.aborted) throw scoped.refreshSignal.reason;
        const res = await fetch(buildApiUrl('/api/v1/auth/refresh-token'), {
          method: 'POST',
          credentials: 'include',
          headers: { Accept: 'application/json' },
          ...(scoped ? { signal: scoped.refreshSignal } : {}),
        });
        accepted = res.ok;
      };
      if (scoped) {
        await withinCredentialScope(scoped.options, scoped.expected, async () => {
          if (!scoped.admit()) return;
          await prepareCredentialWrite(true)(send);
        });
      } else await credentialWrite!(send);
      return accepted;
    } catch {
      return false;
    } finally {
      // Deduplicate the same 401 wave without clearing a newer session's refresh.
      if (!scoped)
        setTimeout(() => {
          if (refreshInFlight?.response === response) refreshInFlight = null;
        }, 0);
    }
  })();
  if (!scoped) refreshInFlight = { version, response };
  return response;
}

function retiredCredential() {
  return new DOMException('Credential scope unavailable or superseded', 'AbortError');
}

async function withinCredentialScope<T>(
  options: RequestOptions,
  expected: AuthCredentialState,
  run: () => Promise<T>,
): Promise<T> {
  const validate = () => {
    if (options.signal?.aborted) throw options.signal.reason;
    const current = readCredentialState();
    if (
      !coordinationAvailable() ||
      !expected.coordinated ||
      expected.pending ||
      !current.coordinated ||
      current.pending ||
      current.generation !== expected.generation ||
      !options.credentialScope?.()
    )
      throw retiredCredential();
  };
  validate();
  return navigator.locks.request(COOKIE_LOCK, { signal: options.signal }, async () => {
    validate(); // No await between ownership validation and fetch dispatch.
    return run(); // fetch resolves at response headers; do not hold across refresh.
  });
}

async function rawRequest(path: string, options: RequestOptions): Promise<Response> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  let body: BodyInit | undefined;

  if (options.formData) {
    body = options.formData;
  } else if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    body = (options.serializeBody ?? JSON.stringify)(options.body);
  }

  try {
    return await fetch(buildApiUrl(path, options.query), {
      method: options.method ?? 'GET',
      credentials: 'include',
      headers,
      body,
      signal: options.signal,
      cache: 'no-store',
    });
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err;
    throw new NetworkError();
  }
}

// These existing Auth endpoints clear cookies or revoke session authority. Keeping
// their retry outside the cookie-write lock avoids nested refresh-lock deadlocks.
async function requestWithCredentialBoundary(
  path: string,
  options: RequestOptions,
  version: number,
  expected: AuthCredentialState,
) {
  const method = options.method ?? 'GET';
  const endpoint = new URL(path, 'http://same-origin.invalid').pathname;
  const changesAuthority =
    (endpoint === '/api/v1/auth/logout-all' && method === 'POST') ||
    (endpoint === '/api/v1/auth/password/change' && method === 'PUT') ||
    (endpoint === '/api/v1/auth/password/reset' && method === 'POST');
  if (options.credentialScope) {
    // Avoid nested writer locks and accidental scoped Auth operations. Existing
    // Auth callers do not opt in and preserve their original behavior.
    if (endpoint.startsWith('/api/v1/auth/'))
      throw new TypeError('Credential-scoped requests cannot invoke Auth operations');
    return withinCredentialScope(options, expected, () => rawRequest(path, options));
  }
  if (!changesAuthority) return rawRequest(path, options);
  let response!: Response;
  await prepareCredentialWrite()(async () => {
    if (sessionVersion !== version)
      throw new DOMException('Authentication operation superseded', 'AbortError');
    response = await rawRequest(path, options);
    if (response.ok) sessionVersion++;
  });
  return response;
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  // Snapshot the method once. Fetch normalizes these ASCII methods even
  // when the caller supplies mixed case. Extension methods retain their case.
  const method = options.method ?? 'GET';
  options = {
    ...options,
    method: /^(delete|get|head|options|post|put)$/i.test(method) ? method.toUpperCase() : method,
  };
  if (!options.credentialScope && options.credentialInvalidation)
    throw new TypeError('Credential invalidation requires credentialScope');
  // Route cookie writers here so a direct API call cannot skip the same
  // serialization and admission used by the Auth helpers.
  if (options.method === 'POST') {
    const endpoint = new URL(path, 'http://same-origin.invalid').pathname;
    if (
      endpoint === '/api/v1/auth/login' ||
      endpoint === '/api/v1/auth/logout' ||
      endpoint === '/api/v1/auth/refresh-token' ||
      endpoint === '/api/v1/me/membership/checkout'
    ) {
      if (options.credentialScope) throw new TypeError('Credential-scoped cookie write');
      let result!: T;
      await changeSession(async () => {
        result = await performApiRequest<T>(path, { ...options, noRetry: true });
      });
      return result;
    }
  }
  if (!options.credentialScope) return performApiRequest<T>(path, options);
  // One hard caller/deadline bound governs the complete operation, including
  // joined refresh cleanup. The business signal additionally observes retirement.
  const controller = new AbortController();
  const business = new AbortController();
  const invalidation = options.credentialInvalidation?.signal;
  const abort = () => controller.abort(options.signal?.reason ?? retiredCredential());
  const abortBusiness = () => business.abort(controller.signal.reason);
  const retireBusiness = () => business.abort(invalidation?.reason ?? retiredCredential());
  controller.signal.addEventListener('abort', abortBusiness, { once: true });
  options.signal?.addEventListener('abort', abort, { once: true });
  invalidation?.addEventListener('abort', retireBusiness, { once: true });
  if (options.signal?.aborted) abort();
  if (invalidation?.aborted) retireBusiness();
  const timer = setTimeout(() => controller.abort(retiredCredential()), SCOPED_REQUEST_TIMEOUT_MS);
  try {
    const value = await performApiRequest<T>(
      path,
      { ...options, signal: business.signal },
      controller.signal,
    );
    if (business.signal.aborted) throw business.signal.reason;
    return value;
  } catch (error) {
    // A hard caller abort always wins, even after retirement. Do not abandon an
    // active refresh promise/release COOKIE_LOCK before fetch settles at headers
    // or rejects cancellation. Retirement never grants business replay.
    if (controller.signal.aborted) throw controller.signal.reason;
    if (business.signal.aborted) throw business.signal.reason;
    throw error;
  } finally {
    clearTimeout(timer);
    options.signal?.removeEventListener('abort', abort);
    invalidation?.removeEventListener('abort', retireBusiness);
    controller.signal.removeEventListener('abort', abortBusiness);
  }
}

async function performApiRequest<T>(
  path: string,
  options: RequestOptions,
  refreshSignal?: AbortSignal,
): Promise<T> {
  const version = sessionVersion;
  const startedDuringSessionChange = sessionChange !== null;
  let responseCredential = readCredentialState();
  let res = await requestWithCredentialBoundary(path, options, version, responseCredential);

  const canRetry = () =>
    !startedDuringSessionChange &&
    !sessionChange &&
    sessionVersion === version &&
    !options.signal?.aborted &&
    options.credentialScope?.() !== false &&
    options.canRetry?.() !== false;
  if (res.status === 401 && !options.noRetry && canRetry()) {
    const refreshed = await refreshSession(
      version,
      options.credentialScope
        ? { options, expected: responseCredential, admit: canRetry, refreshSignal }
        : undefined,
    );
    if (refreshed && canRetry()) {
      responseCredential = readCredentialState();
      res = await requestWithCredentialBoundary(path, options, version, responseCredential);
    }
  }

  const text = await res.text();
  let payload: ApiEnvelope<T> | null = null;
  if (text) {
    try {
      payload = (options.parseJson ?? JSON.parse)(text) as ApiEnvelope<T>;
    } catch {
      payload = null;
    }
  }

  if (!res.ok) {
    throw new ApiError(
      payload?.msg || res.statusText || 'Request failed',
      res.status,
      payload?.code ?? res.status * 100,
    );
  }

  const data = (payload?.data ?? (payload as unknown)) as T;
  if (data !== null && typeof data === 'object') responseCredentials.set(data, responseCredential);
  return data;
}

/* ------------------------------------------------------------------ auth */

export const authApi = {
  mockCheckout: async <T>(
    requestId: string,
    signal?: AbortSignal,
    expectedActorId?: string,
  ): Promise<T> => {
    if (signal?.aborted)
      throw new DOMException('Checkout cancelled before admission', 'AbortError');
    // Once admitted, finish the cookie write even if its UI scope retires.
    return apiRequest<T>('/api/v1/me/membership/checkout', {
      method: 'POST',
      body: { request_id: requestId, confirm: true, expected_actor_id: expectedActorId },
      noRetry: true,
    });
  },
  login: (body: LoginRequest) =>
    apiRequest<void>('/api/v1/auth/login', { method: 'POST', body, noRetry: true }),

  register: (body: RegisterRequest) =>
    apiRequest<void>('/api/v1/auth/register', { method: 'POST', body, noRetry: true }),

  logout: () => apiRequest<void>('/api/v1/auth/logout', { method: 'POST', noRetry: true }),

  logoutAll: () => apiRequest<void>('/api/v1/auth/logout-all', { method: 'POST' }),

  forgotPassword: (email: string) =>
    apiRequest<void>('/api/v1/auth/password/forgot', {
      method: 'POST',
      body: { email },
      noRetry: true,
    }),

  resetPassword: (body: { token: string; new_password: string; confirm_password: string }) =>
    apiRequest<void>('/api/v1/auth/password/reset', { method: 'POST', body, noRetry: true }),

  changePassword: (body: ChangePasswordRequest) =>
    apiRequest<void>('/api/v1/auth/password/change', { method: 'PUT', body }),

  verifyEmail: (body: VerifyEmailRequest, signal?: AbortSignal) =>
    apiRequest<void>('/api/v1/auth/email/verify', { method: 'POST', body, signal, noRetry: true }),

  resendVerification: (email: string, signal?: AbortSignal) =>
    apiRequest<void>('/api/v1/auth/email/resend-verification', {
      method: 'POST',
      body: { email },
      signal,
      noRetry: true,
    }),
};

/* ------------------------------------------------------------------ user */

export const userApi = {
  me: (signal?: AbortSignal) => apiRequest<Me>('/api/v1/me', { signal, noRetry: false }),

  updateProfile: (body: UpdateProfileRequest) =>
    apiRequest<Me>('/api/v1/me/profile', { method: 'PATCH', body }),

  uploadAvatar: (file: File) => {
    const formData = new FormData();
    formData.append('avatar', file);
    return apiRequest<{ avatarUrl: string }>('/api/v1/me/avatar', { method: 'POST', formData });
  },

  profile: (
    username: string,
    signal?: AbortSignal,
    scope: Pick<RequestOptions, 'credentialScope' | 'credentialInvalidation'> = {},
  ) =>
    apiRequest<PublicProfile>(`/api/v1/users/${encodeURIComponent(username)}/profile`, {
      ...scope,
      signal,
    }),

  searchUsers: (params: SearchUsersParams, signal?: AbortSignal) =>
    apiRequest<SearchUsersResponse>('/api/v1/users/search', {
      query: { q: params.q, page: params.page, limit: params.limit },
      signal,
    }),
};

/* --------------------------------------------------------------- problem */

export const problemApi = {
  list: (params: ListProblemsParams = {}, signal?: AbortSignal, personal = false) =>
    apiRequest<ListProblemsResponse>(personal ? '/api/v1/me/problems' : '/api/v1/problems', {
      query: {
        page: params.page,
        limit: params.limit,
        difficulty: params.difficulty,
        search: params.search,
        tag_slug: params.tag_slug,
        track: params.track,
      },
      signal,
    }),

  personalBySlug: (slug: string, signal?: AbortSignal) =>
    apiRequest<Problem>(`/api/v1/me/problems/${encodeURIComponent(slug)}`, { signal }),

  bySlug: (slug: string, signal?: AbortSignal) =>
    apiRequest<Problem>(`/api/v1/problems/${encodeURIComponent(slug)}`, { signal }),

  tags: (signal?: AbortSignal) => apiRequest<ListTagsResponse>('/api/v1/tags', { signal }),
};

/* ------------------------------------------------------------ testcases */

const testcaseApi = {
  get: (problemId: number, signal?: AbortSignal) =>
    apiRequest<AdminProblemDetail['testcase']>(`/api/v1/admin/problems/${problemId}/testcases`, {
      signal,
    }),

  upload: (problemId: number, file: File) => {
    const formData = new FormData();
    formData.append('file', file);
    return apiRequest<AdminProblemDetail['testcase']>(
      `/api/v1/admin/problems/${problemId}/testcases`,
      {
        method: 'POST',
        formData,
      },
    );
  },

  delete: (problemId: number) =>
    apiRequest<void>(`/api/v1/admin/problems/${problemId}/testcases`, { method: 'DELETE' }),
};

/* --------------------------------------------------------------- admin */

export const adminProblemApi = {
  list: (params: AdminListProblemsParams = {}, signal?: AbortSignal) =>
    apiRequest<AdminListProblemsResponse>('/api/v1/admin/problems', {
      query: {
        page: params.page,
        limit: params.limit,
        difficulty: params.difficulty,
        search: params.search,
        tag_slug: params.tag_slug,
        track: params.track,
      },
      signal,
    }),

  get: (id: number, signal?: AbortSignal) =>
    apiRequest<AdminProblemDetail>(`/api/v1/admin/problems/${id}`, { signal }),

  create: (body: CreateAdminProblemRequest) =>
    apiRequest<Problem>('/api/v1/admin/problems', { method: 'POST', body }),

  update: (id: number, body: UpdateAdminProblemRequest) =>
    apiRequest<Problem>(`/api/v1/admin/problems/${id}`, { method: 'PUT', body }),

  publish: (id: number) =>
    apiRequest<Problem>(`/api/v1/admin/problems/${id}/publish`, { method: 'PATCH' }),

  setHidden: (id: number) =>
    apiRequest<Problem>(`/api/v1/admin/problems/${id}/hidden`, { method: 'PATCH' }),

  delete: (id: number) => apiRequest<void>(`/api/v1/admin/problems/${id}`, { method: 'DELETE' }),

  getTestCase: testcaseApi.get,
  uploadTestCase: testcaseApi.upload,
  deleteTestCase: testcaseApi.delete,
};

/** Problem authoring API for the Contributions workspace.
 *
 * The write/detail endpoints are shared with the existing Problem Service
 * authoring handlers. Server-side role and ownership checks remain the
 * authority; this wrapper keeps Contributions pages from depending on the
 * moderation-oriented admin client surface.
 */
export const contributionProblemApi = {
  listOwn: (params: AdminListProblemsParams = {}, signal?: AbortSignal) =>
    apiRequest<AdminListProblemsResponse>('/api/v1/my/problems', {
      query: {
        page: params.page,
        limit: params.limit,
        difficulty: params.difficulty,
        search: params.search,
        tag_slug: params.tag_slug,
        track: params.track,
      },
      signal,
    }),

  getOwn: (id: number, signal?: AbortSignal) =>
    apiRequest<AdminProblemDetail>(`/api/v1/admin/problems/${id}`, { signal }),

  create: (body: CreateAdminProblemRequest) =>
    apiRequest<Problem>('/api/v1/admin/problems', { method: 'POST', body }),

  updateOwn: (id: number, body: UpdateAdminProblemRequest) =>
    apiRequest<Problem>(`/api/v1/admin/problems/${id}`, { method: 'PUT', body }),

  deleteOwn: adminProblemApi.delete,

  getTestCase: testcaseApi.get,
  uploadTestCase: testcaseApi.upload,
  deleteTestCase: testcaseApi.delete,
};

export const adminTagApi = {
  list: (signal?: AbortSignal) =>
    apiRequest<AdminListTagsResponse>('/api/v1/admin/tags', { signal }),

  create: (body: CreateAdminTagRequest) =>
    apiRequest<AdminListTagsResponse['items'][number]>('/api/v1/admin/tags', {
      method: 'POST',
      body,
    }),

  update: (id: number, body: UpdateAdminTagRequest) =>
    apiRequest<AdminListTagsResponse['items'][number]>(`/api/v1/admin/tags/${id}`, {
      method: 'PUT',
      body,
    }),

  delete: (id: number) => apiRequest<void>(`/api/v1/admin/tags/${id}`, { method: 'DELETE' }),
};

export const adminSubmissionApi = {
  list: (params: ListAdminSubmissionsParams = {}, signal?: AbortSignal) =>
    apiRequest<ListAdminSubmissionsResponse>('/api/v1/admin/submissions', {
      query: {
        page: params.page,
        limit: params.limit,
        status: params.status,
        language: params.language,
        problem_id: params.problem_id,
        user_id: params.user_id,
      },
      signal,
    }),

  get: (id: number, signal?: AbortSignal) =>
    apiRequest<AdminSubmissionDetail>(`/api/v1/admin/submissions/${id}`, { signal }),

  rejudge: (id: number) =>
    apiRequest<RejudgeAdminSubmissionResponse>(`/api/v1/admin/submissions/${id}/rejudge`, {
      method: 'POST',
    }),
};

export const adminUserApi = {
  list: (params: AdminUserListParams = {}, signal?: AbortSignal) =>
    apiRequest<AdminUserListResponse>('/api/v1/admin/users', {
      query: {
        page: params.page,
        limit: params.limit,
        search: params.search,
        role: params.role,
        status: params.status,
      },
      signal,
    }),

  get: (id: string, signal?: AbortSignal) =>
    apiRequest<AdminUser>(`/api/v1/admin/users/${encodeURIComponent(id)}`, { signal }),

  assignRole: (id: string, body: AssignUserRoleRequest) =>
    apiRequest<void>(`/api/v1/admin/users/${encodeURIComponent(id)}/role`, {
      method: 'PUT',
      body,
    }),

  setSuspension: (id: string, suspended: boolean) =>
    apiRequest<AdminUser>(`/api/v1/admin/users/${encodeURIComponent(id)}/suspension`, {
      method: 'PATCH',
      body: { suspended },
    }),
};

/* ------------------------------------------------------------ submission */

export const submissionApi = {
  create: (body: CreateSubmissionRequest, canRetry?: () => boolean) =>
    apiRequest<CreateSubmissionResponse>('/api/v1/submissions', { method: 'POST', body, canRetry }),

  get: (id: number, signal?: AbortSignal) =>
    apiRequest<SubmissionDetail>(`/api/v1/submissions/${id}`, { signal }),

  issueStreamTicket: (id: number, signal?: AbortSignal) =>
    apiRequest<SubmissionStreamTicketResponse>(`/api/v1/submissions/${id}/events/ticket`, {
      method: 'POST',
      signal,
    }),

  listMine: (params: ListSubmissionsParams = {}, signal?: AbortSignal) =>
    apiRequest<ListSubmissionsResponse>('/api/v1/me/submissions', {
      query: {
        page: params.page,
        limit: params.limit,
        status: params.status,
        language: params.language,
        problem_id: params.problem_id,
      },
      signal,
    }),

  getMyProfileStats: (signal?: AbortSignal) =>
    apiRequest<MyProfileStats>('/api/v1/me/profile-stats', { signal }),

  getPublicProfileStats: (
    username: string,
    signal?: AbortSignal,
    scope: Pick<RequestOptions, 'credentialScope' | 'credentialInvalidation'> = {},
  ) =>
    apiRequest<MyProfileStats>(`/api/v1/users/${encodeURIComponent(username)}/profile-stats`, {
      ...scope,
      signal,
    }),

  /** Custom-test execution through the submission-service synchronous run API. */
  run: (body: RunCodeRequest, signal?: AbortSignal) =>
    apiRequest<RunResponse>(RUN_ENDPOINT, { method: 'POST', body, signal }),
};
