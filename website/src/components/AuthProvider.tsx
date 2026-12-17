'use client';

import {
  createContext,
  useCallback,
  useContext,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { authApi, userApi, authCredentialLifecycle, SessionCoordinationError } from '@/lib/api';
import type { LoginRequest, Me, RegisterRequest } from '@/lib/types';

export interface NotificationCredentialSource {
  capture(): object | null;
  isCurrent(scope: object): boolean;
  subscribe(onChange: () => void): () => void;
}

interface AuthContextValue {
  user: Me | null;
  notificationCredentials: NotificationCredentialSource;
  /** True while bootstrapping or reconciling a login or logout. */
  loading: boolean;
  login: (body: LoginRequest) => Promise<Me>;
  register: (body: RegisterRequest) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<Me | null>;
  setUser: (user: Me | null) => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

interface AuthOperation {
  controller: AbortController;
  transitioning: boolean;
  reading: boolean;
}

interface AuthState {
  user: Me | null;
  loading: boolean;
  owner: AuthOperation | null;
}

function superseded() {
  return new DOMException('Authentication operation superseded', 'AbortError');
}

/**
 * Session lives in HttpOnly cookies issued by the auth service, so the only way
 * to know who is signed in is to ask the gateway. A 401 here is the normal
 * "signed out" case, not an error worth surfacing.
 */
export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [{ user, loading, owner }, setState] = useState<AuthState>({
    user: null,
    loading: true,
    owner: null,
  });
  const mounted = useRef(false);
  const active = useRef<AuthOperation | null>(null);
  const viewUserId = user?.id;
  const viewRole = user?.role;

  const identity = useRef<{ owner: AuthOperation; user: Me } | null>(null);
  const committed = useRef<{
    owner: AuthOperation | null;
    userId?: string;
    role?: string;
    loading: boolean;
  }>({ owner: null, loading: true });
  const scope = useRef<{
    token: object;
    generation: object;
    owner: AuthOperation;
    userId: string;
    role: string;
  } | null>(null);
  const scopeListeners = useRef(new Set<() => void>());
  const foreground = useRef(false);
  const reconcile = useRef<() => void>(() => {});
  const notifyScope = useCallback(() => {
    for (const listener of scopeListeners.current) {
      try {
        listener();
      } catch {}
    }
  }, []);
  const retireScope = useCallback(() => {
    scope.current = null;
    notifyScope();
  }, [notifyScope]);
  const notificationCredentials = useMemo<NotificationCredentialSource>(() => {
    const capture = () => {
      const binding = scope.current;
      const state = authCredentialLifecycle.snapshot();
      const latest = identity.current;
      return binding &&
        mounted.current &&
        foreground.current &&
        state.coordinated &&
        !state.pending &&
        state.generation === binding.generation &&
        active.current === binding.owner &&
        !binding.owner.transitioning &&
        latest?.owner === binding.owner &&
        latest.user.id === binding.userId &&
        latest.user.role === binding.role &&
        owner === binding.owner &&
        viewUserId === binding.userId &&
        viewRole === binding.role &&
        !loading &&
        committed.current.owner === binding.owner &&
        committed.current.userId === binding.userId &&
        committed.current.role === binding.role &&
        !committed.current.loading
        ? binding.token
        : null;
    };
    return {
      capture,
      isCurrent: (token) => token !== null && typeof token === 'object' && capture() === token,
      subscribe: (listener) => {
        const entry = () => listener();
        scopeListeners.current.add(entry);
        return () => {
          scopeListeners.current.delete(entry);
        };
      },
    };
  }, [owner, viewUserId, viewRole, loading]);

  const begin = useCallback(
    (transitioning: boolean) => {
      if (!mounted.current) return null;
      const previous = active.current;
      retireScope();
      const operation = { controller: new AbortController(), transitioning, reading: false };
      active.current = operation;
      previous?.controller.abort();
      // Retire the previous identity before the session's cookies can change.
      if (transitioning) setState({ user: null, loading: true, owner: null });
      return operation;
    },
    [retireScope],
  );

  const finish = useCallback(
    (operation: AuthOperation, me: Me | null) => {
      if (active.current !== operation) return false;
      operation.transitioning = false;
      operation.reading = false;
      identity.current = me ? { owner: operation, user: me } : null;
      const observed = me && authCredentialLifecycle.response(me);
      const state = authCredentialLifecycle.snapshot();
      if (
        me &&
        typeof me.id === 'string' &&
        me.id.length > 0 &&
        ['user', 'moderator', 'admin'].includes(me.role) &&
        mounted.current &&
        foreground.current &&
        state.coordinated &&
        !state.pending &&
        observed &&
        !observed.pending &&
        observed.coordinated &&
        observed.generation === state.generation
      ) {
        scope.current = {
          token: Object.freeze({}),
          generation: state.generation,
          owner: operation,
          userId: me.id,
          role: me.role,
        };
      } else {
        scope.current = null;
        if (
          me &&
          state.coordinated &&
          !state.pending &&
          observed?.generation !== state.generation
        ) {
          queueMicrotask(() => reconcile.current());
        }
      }
      notifyScope();
      // A later operation can take ownership before React processes this update.
      setState((current) =>
        active.current === operation ? { user: me, loading: false, owner: operation } : current,
      );
      return true;
    },
    [notifyScope],
  );

  const readSession = useCallback(
    async (operation: AuthOperation): Promise<Me | null> => {
      operation.reading = true;
      try {
        const barrier = authCredentialLifecycle.beforeReconcile(operation.controller.signal);
        if (barrier) await barrier;
        if (active.current !== operation) return null;
        const me = await userApi.me(operation.controller.signal);
        return finish(operation, me) ? me : null;
      } catch {
        finish(operation, null);
        return null;
      }
    },
    [finish],
  );

  const refresh = useCallback(async () => {
    // Outside a transition the most recently started read owns the result.
    // Login and logout reconcile their own cookies before any separate reads.
    if (active.current?.transitioning) return null;
    const operation = begin(false);
    return operation ? readSession(operation) : null;
  }, [begin, readSession]);

  useLayoutEffect(() => {
    mounted.current = true;
    const listeners = scopeListeners.current;
    foreground.current = document.visibilityState !== 'hidden' && document.hasFocus();
    reconcile.current = () => {
      if (
        mounted.current &&
        foreground.current &&
        !active.current?.transitioning &&
        !active.current?.reading
      )
        void refresh();
    };
    let generation = authCredentialLifecycle.snapshot().generation;
    const unsubscribe = authCredentialLifecycle.subscribe(() => {
      const state = authCredentialLifecycle.snapshot();
      if (state.generation === generation) return;
      generation = state.generation;
      retireScope();
      if (state.coordinated && !state.pending) queueMicrotask(() => reconcile.current());
    });
    const pause = () => {
      foreground.current = false;
      retireScope();
    };
    const resume = () => {
      foreground.current = document.visibilityState !== 'hidden' && document.hasFocus();
      retireScope();
      if (foreground.current && !active.current?.transitioning) void refresh();
    };
    const visibility = () => (document.visibilityState === 'hidden' ? pause() : resume());
    window.addEventListener('blur', pause);
    window.addEventListener('pagehide', pause);
    window.addEventListener('focus', resume);
    window.addEventListener('pageshow', resume);
    document.addEventListener('visibilitychange', visibility);
    void refresh();
    return () => {
      mounted.current = false;
      foreground.current = false;
      reconcile.current = () => {};
      retireScope();
      listeners.clear();
      unsubscribe();
      window.removeEventListener('blur', pause);
      window.removeEventListener('pagehide', pause);
      window.removeEventListener('focus', resume);
      window.removeEventListener('pageshow', resume);
      document.removeEventListener('visibilitychange', visibility);
      identity.current = null;
      committed.current = { owner: null, loading: true };
      const operation = active.current;
      active.current = null;
      operation?.controller.abort();
    };
  }, [refresh, retireScope]);

  useLayoutEffect(() => {
    committed.current = { owner, userId: user?.id, role: user?.role, loading };
    notifyScope();
  }, [owner, user?.id, user?.role, loading, notifyScope]);

  const login = useCallback(
    async (body: LoginRequest) => {
      const operation = begin(true);
      if (!operation) throw superseded();
      try {
        await authApi.login(body);
      } catch (error) {
        // A failed sign-in can leave the original session alive. Re-read it
        // under this operation instead of reusing a retired identity.
        if (active.current !== operation) throw superseded();
        await readSession(operation);
        if (active.current !== operation) throw superseded();
        throw error;
      }
      if (active.current !== operation) throw superseded();
      operation.reading = true;
      try {
        const barrier = authCredentialLifecycle.beforeReconcile(operation.controller.signal);
        if (barrier) await barrier;
        if (active.current !== operation) throw superseded();
        const me = await userApi.me(operation.controller.signal);
        if (!finish(operation, me)) throw superseded();
        return me;
      } catch (error) {
        if (!finish(operation, null)) throw superseded();
        throw error;
      }
    },
    [begin, finish, readSession],
  );

  const register = useCallback(async (body: RegisterRequest) => {
    await authApi.register(body);
  }, []);

  const logout = useCallback(async () => {
    const operation = begin(true);
    if (!operation) return;
    try {
      await authApi.logout();
    } catch (error) {
      if (error instanceof SessionCoordinationError && active.current === operation) {
        // No request was sent. Don't pretend the cookies were cleared.
        await readSession(operation);
      } else {
        finish(operation, null);
      }
      throw error;
    }
    finish(operation, null);
  }, [begin, finish, readSession]);

  // Settings can update the signed-in profile. A callback retained across
  // an auth operation cannot replace or clear the new session's identity.
  const setUser = useCallback(
    (me: Me | null) => {
      if (
        owner &&
        active.current === owner &&
        identity.current?.owner === owner &&
        (!me || me.id === identity.current.user.id)
      ) {
        const roleChanged = me?.role !== identity.current.user.role;
        identity.current = me ? { owner, user: me } : null;
        if (roleChanged) {
          retireScope();
          if (me) queueMicrotask(() => reconcile.current());
        }
      }
      setState((current) =>
        owner &&
        active.current === owner &&
        current.owner === owner &&
        (!me || me.id === current.user?.id)
          ? { ...current, user: me }
          : current,
      );
    },
    [owner, retireScope],
  );

  const value = useMemo<AuthContextValue>(
    () => ({ user, loading, login, register, logout, refresh, setUser, notificationCredentials }),
    [user, loading, login, register, logout, refresh, setUser, notificationCredentials],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>');
  return ctx;
}
