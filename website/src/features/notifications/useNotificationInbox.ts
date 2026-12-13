'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { CredentialScopeInvalidation } from '@/lib/api';
import {
  StaleNotificationScopeError,
  classifyNotificationError,
  isAbortError,
  type ScopedNotificationApi,
  type NotificationCredentialSource,
} from './api';
import { createHistoricalNotificationDetailAdapter } from './details';
import { compareNotificationVersions } from './version';
import type {
  InboxPage,
  Notification,
  NotificationDetailAdapter,
  NotificationError,
  NotificationInboxState,
  NotificationInvalidationAdapter,
  ReadState,
  NotificationVersion,
} from './types';

const INVALIDATION_RETRY_DELAYS_MS = [100, 250, 500, 1000] as const;

export interface UseNotificationInboxOptions {
  credentialSource: NotificationCredentialSource;
  api: ScopedNotificationApi;
  invalidationAdapter?: NotificationInvalidationAdapter;
  reviewDetailsEnabled?: boolean;
}

export interface NotificationInboxController {
  state: NotificationInboxState;
  resolveDetail?: NotificationDetailAdapter['resolveDetail'];
  loadPage: (page: number, append?: boolean) => Promise<void>;
  refresh: () => Promise<void>;
  markRead: (notificationId: string) => Promise<void>;
}

function initialState(scopeKey: object | null): NotificationInboxState {
  return {
    scopeKey,
    status: 'idle',
    items: [],
    page: 1,
    limit: 20,
    total: 0,
    totalPages: 0,
    unreadCount: null,
    watermarkVersion: null,
    snapshotVersion: null,
    pendingReadIds: {},
    error: null,
    conflictError: null,
  };
}

// Both a reconnect snapshot and an in-flight mutation can arrive below a
// version already announced by notification.changed while REST catches up.
function isStaleCount(
  version: NotificationVersion,
  applied: NotificationVersion | null,
  announced: NotificationVersion | null,
) {
  return (
    (applied !== null && compareNotificationVersions(version, applied) < 0) ||
    (announced !== null && compareNotificationVersions(version, announced) < 0)
  );
}

function sortPageItems(items: readonly Notification[]): Notification[] {
  return [...items].sort((a, b) => {
    const dateOrder = compareUtcTimestamps(b.created_at, a.created_at);
    return dateOrder || b.id.localeCompare(a.id);
  });
}

function compareUtcTimestamps(a: string, b: string): number {
  const [aWhole, aFraction = ''] = a.replace(/Z$/, '').split('.');
  const [bWhole, bFraction = ''] = b.replace(/Z$/, '').split('.');
  const wholeOrder = aWhole.localeCompare(bWhole);
  if (wholeOrder !== 0) return wholeOrder;
  const fractionLength = Math.max(aFraction.length, bFraction.length);
  return aFraction.padEnd(fractionLength, '0').localeCompare(bFraction.padEnd(fractionLength, '0'));
}

function deduplicateItems(items: readonly Notification[]): Notification[] {
  const byId = new Map<string, Notification>();
  for (const item of items) byId.set(item.id, item);
  return sortPageItems([...byId.values()]);
}

function samePageSnapshot(a: InboxPage, b: InboxPage): boolean {
  if (
    a.page !== b.page ||
    a.limit !== b.limit ||
    a.total !== b.total ||
    a.total_pages !== b.total_pages ||
    a.unread_count !== b.unread_count ||
    a.items.length !== b.items.length
  )
    return false;
  return a.items.every((item, index) => JSON.stringify(item) === JSON.stringify(b.items[index]));
}

function toInboxError(error: unknown): NotificationError {
  return classifyNotificationError(error);
}

function statusForError(error: NotificationError): 'unavailable' | 'error' {
  return error.kind === 'unavailable' || error.kind === 'network' ? 'unavailable' : 'error';
}

export function useNotificationInbox({
  credentialSource,
  api,
  invalidationAdapter,
  reviewDetailsEnabled = false,
}: UseNotificationInboxOptions): NotificationInboxController {
  const [scopeKey, setScopeKey] = useState<object | null>(null);
  const [storedState, setStoredState] = useState(() => initialState(scopeKey));
  const apiRef = useRef(api);
  const currentScopeKey = useRef(scopeKey);
  const stateRef = useRef(storedState);
  const pageInvalidation = useRef<CredentialScopeInvalidation | null>(null);
  const activeInvalidations = useRef(new Set<CredentialScopeInvalidation>());
  const mountedControllers = useRef(new Set<AbortController>());
  const pageGeneration = useRef(0);
  const mounted = useRef(false);
  const invalidationVersion = useRef<NotificationVersion | null>(null);
  const invalidationRetryCount = useRef(0);
  const invalidationRetryTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const loadPageRef = useRef<
    (
      page: number,
      append?: boolean,
      retryConflict?: boolean,
      minimumVersion?: NotificationVersion | null,
    ) => Promise<void>
  >(async () => {});

  currentScopeKey.current = scopeKey;
  apiRef.current = api;
  stateRef.current = storedState;

  const commit = useCallback(
    (
      next: NotificationInboxState | ((current: NotificationInboxState) => NotificationInboxState),
    ) => {
      if (!mounted.current) return;
      let value = typeof next === 'function' ? next(stateRef.current) : next;
      // Reject stale work after a REST denial or a revoked session. A ticket-only
      // 403 leaves the separately authorized REST inbox available.
      if (
        value.streamStatus === 'unauthorized' ||
        value.error?.kind === 'unauthorized' ||
        value.error?.kind === 'forbidden'
      ) {
        if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
        invalidationRetryTimer.current = null;
        pageGeneration.current++;
        for (const invalidation of activeInvalidations.current) invalidation.invalidate();
        activeInvalidations.current.clear();
        value = {
          ...initialState(value.scopeKey),
          status: 'error',
          watermarkVersion: value.watermarkVersion,
          streamStatus: value.streamStatus,
          error: value.error,
        };
      }
      stateRef.current = value;
      setStoredState(value);
    },
    [],
  );

  const loadPage = useCallback(
    async (
      page: number,
      append = false,
      retryConflict = false,
      minimumVersion: NotificationVersion | null = invalidationVersion.current,
    ) => {
      if (!scopeKey || !credentialSource.isCurrent(scopeKey)) return;
      pageInvalidation.current?.invalidate();
      if (pageInvalidation.current) activeInvalidations.current.delete(pageInvalidation.current);
      const invalidation = new CredentialScopeInvalidation();
      pageInvalidation.current = invalidation;
      activeInvalidations.current.add(invalidation);
      const controller = new AbortController();
      mountedControllers.current.add(controller);
      const generation = ++pageGeneration.current;
      const capturedKey = scopeKey;
      const previous =
        stateRef.current.scopeKey === capturedKey ? stateRef.current : initialState(capturedKey);

      if (
        !previous.watermarkVersion ||
        previous.status === 'error' ||
        (previous.status === 'empty' && minimumVersion !== null)
      ) {
        commit({ ...previous, status: 'loading', error: null });
      } else {
        commit({ ...previous, error: null });
      }

      try {
        const response = await apiRef.current.listMyNotifications(
          { page, limit: previous.limit },
          controller.signal,
          invalidation,
        );
        if (
          controller.signal.aborted ||
          !mounted.current ||
          currentScopeKey.current !== capturedKey ||
          !credentialSource.isCurrent(capturedKey) ||
          pageGeneration.current !== generation
        )
          return;

        const current =
          stateRef.current.scopeKey === capturedKey ? stateRef.current : initialState(capturedKey);
        const watermark = current.watermarkVersion;
        const responseMinimum =
          minimumVersion && watermark && compareNotificationVersions(minimumVersion, watermark) < 0
            ? watermark
            : minimumVersion;
        if (responseMinimum && compareNotificationVersions(response.version, responseMinimum) < 0) {
          if (invalidationRetryTimer.current === null) {
            const retryIndex = invalidationRetryCount.current;
            if (retryIndex >= INVALIDATION_RETRY_DELAYS_MS.length) {
              const detail: NotificationError = {
                kind: 'unavailable',
                message: 'The inbox has not reached the required notification version yet',
                retryable: true,
              };
              commit({
                ...current,
                status: current.watermarkVersion ? current.status : 'unavailable',
                error: detail,
              });
            } else {
              const delay = INVALIDATION_RETRY_DELAYS_MS[retryIndex];
              invalidationRetryCount.current += 1;
              invalidationRetryTimer.current = setTimeout(() => {
                invalidationRetryTimer.current = null;
                if (mounted.current && currentScopeKey.current === capturedKey) {
                  void loadPageRef.current(1, false, false, responseMinimum);
                }
              }, delay);
            }
          }
          return;
        }

        if (watermark && compareNotificationVersions(response.version, watermark) < 0) {
          commit({ ...current, error: null });
          if (!retryConflict) void loadPageRef.current(1, false, true, minimumVersion);
          return;
        }

        if (
          append &&
          current.snapshotVersion !== null &&
          response.version !== current.snapshotVersion
        ) {
          if (!retryConflict) void loadPageRef.current(1, false, true, minimumVersion);
          return;
        }

        const equalVersion =
          watermark !== null && compareNotificationVersions(response.version, watermark) === 0;
        const pageSnapshot: InboxPage = {
          items: [...current.items],
          page: current.page,
          limit: current.limit,
          total: current.total,
          total_pages: current.totalPages,
          version: current.snapshotVersion ?? response.version,
          unread_count: current.unreadCount ?? response.unread_count,
        };
        const sameQuery = !append && current.page === response.page;
        const hasSnapshot = current.snapshotVersion !== null;
        const comparableSnapshot = current.snapshotVersion === response.version;
        // Count belongs to the watermark even when a read or SSE snapshot advanced it
        // beyond the last full page. Never overwrite it with a contradictory equal version.
        const countConflict =
          equalVersion &&
          current.unreadCount !== null &&
          current.unreadCount !== response.unread_count;
        const metadataConflict =
          equalVersion &&
          hasSnapshot &&
          comparableSnapshot &&
          current.watermarkVersion !== null &&
          (current.total !== response.total ||
            current.totalPages !== response.total_pages ||
            current.unreadCount !== response.unread_count);
        const itemConflict =
          equalVersion &&
          hasSnapshot &&
          comparableSnapshot &&
          sameQuery &&
          current.watermarkVersion !== null &&
          !samePageSnapshot(pageSnapshot, response);
        const oldItemsById = new Map(current.items.map((item) => [item.id, item]));
        const readTimeConflict = response.items.some((item) => {
          const oldItem = oldItemsById.get(item.id);
          return oldItem?.read_at != null && oldItem.read_at !== item.read_at;
        });
        const overlappingItemConflict =
          equalVersion &&
          hasSnapshot &&
          comparableSnapshot &&
          response.items.some((item) => {
            const oldItem = oldItemsById.get(item.id);
            return oldItem !== undefined && JSON.stringify(oldItem) !== JSON.stringify(item);
          });
        if (
          countConflict ||
          metadataConflict ||
          itemConflict ||
          overlappingItemConflict ||
          readTimeConflict
        ) {
          const conflictError: NotificationError = {
            kind: 'version_conflict',
            message: 'Notification snapshots disagree at the same version',
            retryable: true,
          };
          commit({
            ...current,
            status: current.items.length ? 'populated' : current.status,
            conflictError,
            error: conflictError,
          });
          if (!retryConflict) void loadPageRef.current(1, false, true, minimumVersion);
          return;
        }

        if (minimumVersion && compareNotificationVersions(response.version, minimumVersion) >= 0) {
          invalidationVersion.current = null;
          invalidationRetryCount.current = 0;
          if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
          invalidationRetryTimer.current = null;
        }

        const merged = append
          ? deduplicateItems([...current.items, ...response.items])
          : sortPageItems(response.items);
        const next: NotificationInboxState = {
          ...current,
          scopeKey: capturedKey,
          status: response.total === 0 ? 'empty' : 'populated',
          items: merged,
          page: response.page,
          limit: response.limit,
          total: response.total,
          totalPages: response.total_pages,
          unreadCount: response.unread_count,
          watermarkVersion: response.version,
          snapshotVersion: response.version,
          error: null,
          conflictError: null,
        };
        commit(next);
      } catch (error) {
        if (
          isAbortError(error) ||
          error instanceof StaleNotificationScopeError ||
          controller.signal.aborted ||
          !mounted.current ||
          currentScopeKey.current !== capturedKey ||
          !credentialSource.isCurrent(capturedKey) ||
          pageGeneration.current !== generation
        )
          return;
        const current =
          stateRef.current.scopeKey === capturedKey ? stateRef.current : initialState(capturedKey);
        const detail = toInboxError(error);
        commit({
          ...current,
          status: current.watermarkVersion ? current.status : statusForError(detail),
          error: detail,
        });
      } finally {
        activeInvalidations.current.delete(invalidation);
        mountedControllers.current.delete(controller);
      }
    },
    [commit, credentialSource, scopeKey],
  );

  loadPageRef.current = loadPage;

  useEffect(() => {
    const scopedInvalidations = activeInvalidations.current;
    const retireCurrentScope = () => {
      for (const invalidation of scopedInvalidations) invalidation.invalidate();
      scopedInvalidations.clear();
      pageInvalidation.current = null;
      pageGeneration.current += 1;
      currentScopeKey.current = null;
      invalidationVersion.current = null;
      invalidationRetryCount.current = 0;
      if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
      invalidationRetryTimer.current = null;
      commit(initialState(null));
      const nextScope = credentialSource.capture();
      setScopeKey(nextScope && credentialSource.isCurrent(nextScope) ? nextScope : null);
    };

    const unsubscribe = credentialSource.subscribe(retireCurrentScope);
    const captured = credentialSource.capture();
    setScopeKey(captured && credentialSource.isCurrent(captured) ? captured : null);
    return () => {
      unsubscribe();
      for (const invalidation of scopedInvalidations) invalidation.invalidate();
      scopedInvalidations.clear();
    };
  }, [commit, credentialSource]);

  useEffect(
    () => () => {
      for (const controller of mountedControllers.current) controller.abort();
      mountedControllers.current.clear();
    },
    [],
  );

  const refresh = useCallback(() => {
    invalidationRetryCount.current = 0;
    if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
    invalidationRetryTimer.current = null;
    return loadPage(1);
  }, [loadPage]);

  const applyReadState = useCallback(
    (current: NotificationInboxState, read: ReadState): NotificationInboxState => {
      if (isStaleCount(read.version, current.watermarkVersion, invalidationVersion.current)) {
        return current;
      }
      if (
        current.watermarkVersion &&
        compareNotificationVersions(read.version, current.watermarkVersion) === 0 &&
        current.unreadCount !== null &&
        current.unreadCount !== read.unread_count
      ) {
        const conflictError: NotificationError = {
          kind: 'version_conflict',
          message: 'Read response conflicts with the current notification snapshot',
          retryable: true,
        };
        return { ...current, error: conflictError, conflictError };
      }
      return {
        ...current,
        items: current.items.map((item) =>
          item.id === read.id ? { ...item, read_at: item.read_at ?? read.read_at } : item,
        ),
        unreadCount: read.unread_count,
        watermarkVersion: read.version,
        status: current.total === 0 ? 'empty' : 'populated',
        error: null,
      };
    },
    [],
  );

  const markRead = useCallback(
    async (notificationId: string) => {
      if (
        !scopeKey ||
        !credentialSource.isCurrent(scopeKey) ||
        stateRef.current.scopeKey !== scopeKey ||
        stateRef.current.pendingReadIds[notificationId]
      )
        return;
      const controller = new AbortController();
      const invalidation = new CredentialScopeInvalidation();
      activeInvalidations.current.add(invalidation);
      mountedControllers.current.add(controller);
      const capturedKey = scopeKey;
      commit((current) => ({
        ...current,
        pendingReadIds: { ...current.pendingReadIds, [notificationId]: true },
      }));
      try {
        const result = await apiRef.current.markMyNotificationRead(
          notificationId,
          controller.signal,
          invalidation,
        );
        if (
          invalidation.signal.aborted ||
          controller.signal.aborted ||
          !mounted.current ||
          currentScopeKey.current !== capturedKey ||
          !credentialSource.isCurrent(capturedKey)
        )
          return;
        commit((current) => {
          if (current.scopeKey !== capturedKey) return current;
          const next = applyReadState(current, result);
          return { ...next, pendingReadIds: omitPending(next.pendingReadIds, notificationId) };
        });
        if (stateRef.current.conflictError) void loadPageRef.current(1, false, true);
      } catch (error) {
        if (
          !isAbortError(error) &&
          !(error instanceof StaleNotificationScopeError) &&
          !invalidation.signal.aborted &&
          !controller.signal.aborted &&
          mounted.current &&
          currentScopeKey.current === capturedKey &&
          credentialSource.isCurrent(capturedKey)
        ) {
          const detail = toInboxError(error);
          commit((current) => ({
            ...current,
            pendingReadIds: omitPending(current.pendingReadIds, notificationId),
            error: detail,
          }));
        }
      } finally {
        activeInvalidations.current.delete(invalidation);
        mountedControllers.current.delete(controller);
        if (
          mounted.current &&
          !invalidation.signal.aborted &&
          !controller.signal.aborted &&
          currentScopeKey.current === capturedKey
        ) {
          commit((current) => ({
            ...current,
            pendingReadIds: omitPending(current.pendingReadIds, notificationId),
          }));
        }
      }
    },
    [applyReadState, commit, credentialSource, scopeKey],
  );

  useEffect(() => {
    mounted.current = true;
    currentScopeKey.current = scopeKey;
    pageGeneration.current++;
    invalidationVersion.current = null;
    invalidationRetryCount.current = 0;
    if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
    invalidationRetryTimer.current = null;
    commit(initialState(scopeKey));

    if (!scopeKey)
      return () => {
        mounted.current = false;
      };
    void loadPage(1);
    let streamTerminated = false;
    const streamIsCurrent = () =>
      !streamTerminated &&
      currentScopeKey.current === scopeKey &&
      credentialSource.isCurrent(scopeKey);
    const subscription = invalidationAdapter?.subscribe({
      scope: scopeKey,
      onEvent(event) {
        if (!streamIsCurrent()) return;
        if (stateRef.current.streamStatus) {
          commit((current) => ({ ...current, streamStatus: undefined }));
        }
        if (event.type === 'notification.changed') {
          const current = stateRef.current;
          if (
            current.snapshotVersion !== null &&
            compareNotificationVersions(event.data.version, current.snapshotVersion) <= 0
          )
            return;
          const previousMinimum = invalidationVersion.current;
          if (
            previousMinimum !== null &&
            compareNotificationVersions(event.data.version, previousMinimum) <= 0
          )
            return;
          invalidationVersion.current = event.data.version;
          invalidationRetryCount.current = 0;
          if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
          invalidationRetryTimer.current = null;
          void loadPageRef.current(1, false, false, invalidationVersion.current);
          return;
        }
        const current = stateRef.current;
        if (isStaleCount(event.data.version, current.watermarkVersion, invalidationVersion.current))
          return;
        if (
          current.watermarkVersion &&
          compareNotificationVersions(event.data.version, current.watermarkVersion) === 0 &&
          current.unreadCount !== null &&
          current.unreadCount !== event.data.unread_count
        ) {
          const conflictError: NotificationError = {
            kind: 'version_conflict',
            message: 'Invalidation snapshot conflicts at the same version',
            retryable: true,
          };
          commit({ ...current, conflictError, error: conflictError });
          const previousMinimum = invalidationVersion.current;
          if (
            previousMinimum === null ||
            compareNotificationVersions(event.data.version, previousMinimum) > 0
          ) {
            invalidationVersion.current = event.data.version;
            invalidationRetryCount.current = 0;
          }
          if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
          invalidationRetryTimer.current = null;
          void loadPageRef.current(1, false, true, invalidationVersion.current);
          return;
        }
        const newerThanWatermark =
          !current.watermarkVersion ||
          compareNotificationVersions(event.data.version, current.watermarkVersion) > 0;
        const newerThanSnapshot =
          !current.snapshotVersion ||
          compareNotificationVersions(event.data.version, current.snapshotVersion) > 0;
        if (newerThanWatermark) {
          commit({
            ...current,
            unreadCount: event.data.unread_count,
            watermarkVersion: event.data.version,
          });
        }
        const newerThanMinimum =
          invalidationVersion.current === null ||
          compareNotificationVersions(event.data.version, invalidationVersion.current) > 0;
        if (newerThanSnapshot && newerThanMinimum) {
          invalidationVersion.current = event.data.version;
          invalidationRetryCount.current = 0;
          if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
          invalidationRetryTimer.current = null;
          void loadPageRef.current(1, false, false, event.data.version);
        }
      },
      onError(error, retrying = error.retryable) {
        if (!streamIsCurrent()) return;
        const { kind } = error;
        const denied = kind === 'unauthorized' || kind === 'forbidden';
        streamTerminated = denied || !retrying;
        const streamStatus = denied ? kind : retrying ? 'reconnecting' : 'unavailable';
        commit((current) => ({ ...current, streamStatus }));
      },
      onReconnect() {
        if (!streamIsCurrent()) return;
        invalidationRetryCount.current = 0;
        if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
        invalidationRetryTimer.current = null;
        void loadPageRef.current(1, false, false, invalidationVersion.current);
      },
    });

    return () => {
      streamTerminated = true;
      mounted.current = false;
      currentScopeKey.current = null;
      invalidationVersion.current = null;
      invalidationRetryCount.current = 0;
      if (invalidationRetryTimer.current !== null) clearTimeout(invalidationRetryTimer.current);
      invalidationRetryTimer.current = null;
      subscription?.close();
    };
  }, [commit, credentialSource, invalidationAdapter, loadPage, scopeKey]);

  const visibleState = useMemo((): NotificationInboxState => {
    const current = scopeKey !== null && credentialSource.isCurrent(scopeKey) ? scopeKey : null;
    if (storedState.scopeKey !== current) return initialState(current);
    // A rejected session cannot display a cached REST snapshot. A ticket-specific
    // 403 leaves the separately authorized REST inbox available.
    if (storedState.streamStatus === 'unauthorized') {
      return { ...initialState(current), streamStatus: 'unauthorized' };
    }
    return storedState;
  }, [credentialSource, scopeKey, storedState]);
  const resolveDetail = useMemo<NotificationDetailAdapter['resolveDetail'] | undefined>(() => {
    if (!scopeKey || !reviewDetailsEnabled) return;
    const adapter = createHistoricalNotificationDetailAdapter(credentialSource, { enabled: true });
    return async (notice, signal) => {
      if (!credentialSource.isCurrent(scopeKey))
        throw new StaleNotificationScopeError(scopeKey, credentialSource.capture());
      return adapter.resolveDetail(notice, signal);
    };
  }, [credentialSource, scopeKey, reviewDetailsEnabled]);

  return {
    state: visibleState,
    resolveDetail,
    loadPage: (page, append = false) => loadPage(page, append),
    refresh,
    markRead,
  };
}

function omitPending(
  pending: Readonly<Record<string, true>>,
  id: string,
): Readonly<Record<string, true>> {
  const next = { ...pending };
  delete next[id];
  return next;
}
