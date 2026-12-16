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
  markAllRead?: () => Promise<void>;
}

const MARK_ALL_CONCURRENCY = 4;
const MARK_ALL_MAX_PAGES = 20;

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
    markAllPending: false,
    markAllNotice: null,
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

function isAfterSnapshotBoundary(
  item: Pick<Notification, 'created_at' | 'id'>,
  boundary: { createdAt: string; id: string },
): boolean {
  const dateOrder = compareUtcTimestamps(item.created_at, boundary.createdAt);
  if (dateOrder !== 0) return dateOrder > 0;
  return item.id.localeCompare(boundary.id) > 0;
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
  const markAllResumeRef = useRef<{ scopeKey: object; nextPage: number } | null>(null);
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

  const markAllRead = useCallback(async () => {
    if (
      !scopeKey ||
      !credentialSource.isCurrent(scopeKey) ||
      stateRef.current.scopeKey !== scopeKey ||
      stateRef.current.markAllPending
    )
      return;

    const controller = new AbortController();
    const invalidation = new CredentialScopeInvalidation();
    activeInvalidations.current.add(invalidation);
    mountedControllers.current.add(controller);
    const capturedKey = scopeKey;
    const isScopeValid = () =>
      !invalidation.signal.aborted &&
      !controller.signal.aborted &&
      mounted.current &&
      currentScopeKey.current === capturedKey &&
      credentialSource.isCurrent(capturedKey);

    commit((current) =>
      current.scopeKey === capturedKey
        ? { ...current, markAllPending: true, markAllNotice: null, error: null }
        : current,
    );

    try {
      const batchLimit = Math.max(stateRef.current.limit || 20, 20);
      const firstPage = await apiRef.current.listMyNotifications(
        { page: 1, limit: batchLimit },
        controller.signal,
        invalidation,
      );
      if (!isScopeValid()) return;

      const targetUnread = firstPage.unread_count;
      if (targetUnread <= 0) {
        markAllResumeRef.current = null;
        await loadPageRef.current(1, false, false, firstPage.version);
        return;
      }

      // Establish a deterministic (created_at, id) snapshot boundary matching
      // ORDER BY created_at DESC, id DESC so newly arriving SSE items during
      // pagination are never consumed in an unbounded loop.
      const sortedFirst = sortPageItems(firstPage.items);
      const boundary = sortedFirst[0]
        ? { createdAt: sortedFirst[0].created_at, id: sortedFirst[0].id }
        : null;
      const unreadIds: string[] = [];
      const seen = new Set<string>();

      const collectFrom = (items: readonly Notification[]) => {
        for (const item of items) {
          if (seen.has(item.id)) continue;
          seen.add(item.id);
          if (item.read_at !== null) continue;
          if (boundary && isAfterSnapshotBoundary(item, boundary)) {
            continue;
          }
          unreadIds.push(item.id);
        }
      };

      collectFrom(firstPage.items);
      const resumeState =
        markAllResumeRef.current?.scopeKey === capturedKey ? markAllResumeRef.current : null;
      const startPage =
        resumeState && resumeState.nextPage >= 2 && resumeState.nextPage <= firstPage.total_pages
          ? resumeState.nextPage
          : 2;
      // Total page reads per invocation is capped at MARK_ALL_MAX_PAGES (1 for page 1 + up to 19 continuation pages).
      const endPage = Math.min(
        firstPage.total_pages,
        startPage + MARK_ALL_MAX_PAGES - 2,
      );
      let lastScannedPage = 1;
      for (let p = startPage; p <= endPage && unreadIds.length < targetUnread; p += 1) {
        if (!isScopeValid()) return;
        const nextPage = await apiRef.current.listMyNotifications(
          { page: p, limit: batchLimit },
          controller.signal,
          invalidation,
        );
        if (!isScopeValid()) return;
        lastScannedPage = p;
        collectFrom(nextPage.items);
      }

      const scanReachedCapWithMorePages =
        unreadIds.length < targetUnread && endPage < firstPage.total_pages;
      if (scanReachedCapWithMorePages) {
        markAllResumeRef.current = { scopeKey: capturedKey, nextPage: endPage + 1 };
      } else {
        markAllResumeRef.current = null;
      }

      if (unreadIds.length === 0) {
        await loadPageRef.current(1, false, false, firstPage.version);
        if (!isScopeValid()) return;
        if (scanReachedCapWithMorePages) {
          commit((current) =>
            current.scopeKey === capturedKey
              ? {
                  ...current,
                  markAllNotice: `Scanned through page ${lastScannedPage} of ${firstPage.total_pages}; older unread notifications remain. Select Mark all as read again to continue.`,
                }
              : current,
          );
        }
        return;
      }

      let cursor = 0;
      let failedCount = 0;
      let fatalAuthError: NotificationError | null = null;

      const worker = async () => {
        while (cursor < unreadIds.length && isScopeValid() && !fatalAuthError) {
          const id = unreadIds[cursor];
          cursor += 1;
          if (!id) break;
          commit((current) =>
            current.scopeKey === capturedKey
              ? { ...current, pendingReadIds: { ...current.pendingReadIds, [id]: true } }
              : current,
          );
          try {
            const result = await apiRef.current.markMyNotificationRead(
              id,
              controller.signal,
              invalidation,
            );
            if (!isScopeValid()) return;
            commit((current) => {
              if (current.scopeKey !== capturedKey) return current;
              const next = applyReadState(current, result);
              return { ...next, pendingReadIds: omitPending(next.pendingReadIds, id) };
            });
          } catch (err) {
            if (!isScopeValid()) return;
            commit((current) =>
              current.scopeKey === capturedKey
                ? { ...current, pendingReadIds: omitPending(current.pendingReadIds, id) }
                : current,
            );
            if (!isAbortError(err) && !(err instanceof StaleNotificationScopeError)) {
              const classified = toInboxError(err);
              if (classified.kind === 'unauthorized' || classified.kind === 'forbidden') {
                fatalAuthError = classified;
                return;
              }
              failedCount += 1;
            }
          }
        }
      };

      const workerCount = Math.min(MARK_ALL_CONCURRENCY, unreadIds.length);
      await Promise.all(Array.from({ length: workerCount }, () => worker()));

      if (!isScopeValid()) return;
      if (fatalAuthError) {
        const authErr = fatalAuthError;
        commit((current) =>
          current.scopeKey === capturedKey
            ? { ...current, markAllPending: false, error: authErr }
            : current,
        );
        return;
      }

      await loadPageRef.current(1, false, false, stateRef.current.watermarkVersion);
      if (!isScopeValid()) return;

      if (failedCount > 0) {
        if (startPage >= 2 && startPage <= firstPage.total_pages) {
          markAllResumeRef.current = { scopeKey: capturedKey, nextPage: startPage };
        }
        commit((current) =>
          current.scopeKey === capturedKey
            ? {
                ...current,
                markAllNotice: `${failedCount} notification${failedCount === 1 ? '' : 's'} could not be marked as read. Try again.`,
              }
            : current,
        );
      } else if (scanReachedCapWithMorePages && (stateRef.current.unreadCount ?? 0) > 0) {
        commit((current) =>
          current.scopeKey === capturedKey
            ? {
                ...current,
                markAllNotice: `Marked ${unreadIds.length} notification${unreadIds.length === 1 ? '' : 's'} read through page ${lastScannedPage} of ${firstPage.total_pages}. Select Mark all as read again to continue.`,
              }
            : current,
        );
      }
    } catch (error) {
      if (
        !isAbortError(error) &&
        !(error instanceof StaleNotificationScopeError) &&
        isScopeValid()
      ) {
        const detail = toInboxError(error);
        commit((current) =>
          current.scopeKey === capturedKey
            ? { ...current, markAllPending: false, error: detail }
            : current,
        );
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
        commit((current) =>
          current.scopeKey === capturedKey ? { ...current, markAllPending: false } : current,
        );
      }
    }
  }, [applyReadState, commit, credentialSource, scopeKey]);

  useEffect(() => {
    mounted.current = true;
    currentScopeKey.current = scopeKey;
    markAllResumeRef.current = null;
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
    markAllRead,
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
