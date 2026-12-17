'use client';

import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
  adminCard,
} from '@/components/admin/AdminStates';
import { roleAtLeast } from '@/components/admin/roles';
import {
  FilterToolbar,
  MetricCard,
  SearchInput,
  SegmentedControl,
} from '@/components/primitives';
import { buttonStyles } from '@/components/ui';
import { ApiError, CredentialScopeInvalidation } from '@/lib/api';
import { useViewportWidth } from '@/lib/hooks';
import { QuizReviewPanel, type InspectedQuiz } from '@/features/quizzes/moderation/QuizReviewPanel';
import { QuizReviewQueue } from '@/features/quizzes/moderation/QuizReviewQueue';
import {
  quizModerationReads,
  queueRow,
  type ReviewSummary,
} from '@/features/quizzes/moderation/reads';

const PREFETCH_CONCURRENCY = 4;

type ClaimFilter = 'all' | 'unclaimed' | 'mine';

const CLAIM_TABS: readonly { value: ClaimFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'unclaimed', label: 'Unclaimed' },
  { value: 'mine', label: 'Claimed by me' },
];

export default function QuizReviewsPage() {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  if (loading) return <AdminLoadingState />;
  if (!user || !roleAtLeast(user.role, 'moderator')) return <AdminForbiddenState />;
  return <Workspace key={`${user.id}:${user.role}`} credentials={credentials} token={token} />;
}

type ReadPage = Awaited<ReturnType<typeof quizModerationReads.queue>>;

function Workspace({
  credentials,
  token,
}: {
  credentials: ReturnType<typeof useAuth>['notificationCredentials'];
  token: object | null;
}) {
  const width = useViewportWidth();
  const isSplit = width >= 980;
  const [cursors, setCursors] = useState<(string | null)[]>([null]);
  const cursor = cursors[cursors.length - 1];
  const [queueVersion, setQueueVersion] = useState(0);
  const [detailVersion, setDetailVersion] = useState(0);
  const [deniedToken, setDeniedToken] = useState<object | null>(null);
  const [selected, setSelected] = useState<ReviewSummary | null>(null);
  const [claimFilter, setClaimFilter] = useState<ClaimFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');

  const [page, setPage] = useState<{
    token: object;
    cursor: string | null;
    version: number;
    data: ReadPage | null;
  } | null>(null);
  const [detail, setDetail] = useState<{
    token: object;
    selected: ReviewSummary;
    version: number;
    data: Awaited<ReturnType<typeof quizModerationReads.detail>> | null;
  } | null>(null);
  const [lastInspection, setLastInspection] = useState<InspectedQuiz | null>(null);

  // Bounded page-scoped preview cache: stores question previews strictly for the current (token, cursor, version) 20-item page.
  const [previews, setPreviews] = useState<{
    token: object;
    cursor: string | null;
    version: number;
    entries: Record<string, string>;
    pendingKeys: Record<string, boolean>;
  } | null>(null);

  const authorized = token !== null && token !== deniedToken;

  useEffect(() => {
    if (!authorized || !token) return;
    const invalidation = new CredentialScopeInvalidation();
    const current = () => !invalidation.signal.aborted && credentials.isCurrent(token);
    void quizModerationReads
      .queue(cursor, { credentialScope: current, credentialInvalidation: invalidation })
      .then(
        (data) => {
          if (current()) {
            setPage({ token, cursor, version: queueVersion, data });
            setSelected((prev) => {
              if (!prev) return data.items[0] ?? null;
              const match = data.items.find((item) => item.id === prev.id);
              return match ?? prev;
            });
          }
        },
        (error) => {
          if (!current()) return;
          if (error instanceof ApiError && [401, 403].includes(error.httpStatus))
            setDeniedToken(token);
          else setPage({ token, cursor, version: queueVersion, data: null });
        },
      );
    return () => invalidation.invalidate();
  }, [authorized, credentials, cursor, queueVersion, token]);

  const currentPage =
    page?.token === token && page.cursor === cursor && page.version === queueVersion ? page : null;

  // Bounded detail prefetcher (max 4 concurrent requests) strictly scoped to the current 20-item cursor page.
  useEffect(() => {
    const items = currentPage?.data?.items;
    if (!authorized || !token || !currentPage || !items || items.length === 0) return;

    const sameScope = (p: typeof previews) =>
      p !== null && p.token === token && p.cursor === cursor && p.version === queueVersion;
    const existing = sameScope(previews) ? previews!.entries : {};
    const todo = items.filter((item) => !existing[`${item.id}:${item.revisionId}`]);
    if (todo.length === 0) return;

    const invalidation = new CredentialScopeInvalidation();
    const current = () => !invalidation.signal.aborted && credentials.isCurrent(token);

    setPreviews((prev) => {
      const base = sameScope(prev)
        ? prev!
        : { token, cursor, version: queueVersion, entries: {}, pendingKeys: {} };
      const nextPending = { ...base.pendingKeys };
      for (const item of todo) nextPending[`${item.id}:${item.revisionId}`] = true;
      return {
        token,
        cursor,
        version: queueVersion,
        entries: base.entries,
        pendingKeys: nextPending,
      };
    });

    let index = 0;
    async function worker() {
      while (index < todo.length && current()) {
        const item = todo[index];
        index += 1;
        const key = `${item.id}:${item.revisionId}`;
        try {
          const res = await quizModerationReads.detail(item, token!, {
            credentialScope: current,
            credentialInvalidation: invalidation,
          });
          if (!current()) return;
          setPreviews((prev) => {
            const base = sameScope(prev)
              ? prev!
              : { token: token!, cursor, version: queueVersion, entries: {}, pendingKeys: {} };
            const nextPending = { ...base.pendingKeys };
            delete nextPending[key];
            return {
              token: token!,
              cursor,
              version: queueVersion,
              entries:
                res.state === 'review'
                  ? { ...base.entries, [key]: res.inspected.question }
                  : base.entries,
              pendingKeys: nextPending,
            };
          });
        } catch (error) {
          if (!current()) return;
          if (error instanceof ApiError && [401, 403].includes(error.httpStatus)) {
            setDeniedToken(token!);
            invalidation.invalidate();
            return;
          }
          setPreviews((prev) => {
            if (!sameScope(prev)) return prev;
            const nextPending = { ...prev!.pendingKeys };
            delete nextPending[key];
            return { ...prev!, pendingKeys: nextPending };
          });
        }
      }
    }

    const workers = Array.from(
      { length: Math.min(PREFETCH_CONCURRENCY, todo.length) },
      () => worker(),
    );
    void Promise.all(workers);
    return () => invalidation.invalidate();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authorized, credentials, currentPage, cursor, queueVersion, token]);

  useEffect(() => {
    if (!authorized || !token || !selected) return;
    const invalidation = new CredentialScopeInvalidation();
    const current = () => !invalidation.signal.aborted && credentials.isCurrent(token);
    void quizModerationReads
      .detail(selected, token, { credentialScope: current, credentialInvalidation: invalidation })
      .then(
        (data) => {
          if (!current()) return;
          setDetail({ token, selected, version: detailVersion, data });
          if (data.state === 'review') {
            setLastInspection(data.inspected);
            const key = `${selected.id}:${selected.revisionId}`;
            setPreviews((prev) => {
              if (!prev || prev.token !== token) return prev;
              const nextPending = { ...prev.pendingKeys };
              delete nextPending[key];
              return {
                ...prev,
                entries: { ...prev.entries, [key]: data.inspected.question },
                pendingKeys: nextPending,
              };
            });
          }
        },
        (error) => {
          if (!current()) return;
          if (error instanceof ApiError && [401, 403].includes(error.httpStatus))
            setDeniedToken(token);
          else setDetail({ token, selected, version: detailVersion, data: null });
        },
      );
    return () => invalidation.invalidate();
  }, [authorized, credentials, detailVersion, selected, token]);

  const activePreviews =
    previews &&
    previews.token === token &&
    previews.cursor === cursor &&
    previews.version === queueVersion
      ? previews
      : null;
  const rawItems = useMemo(() => currentPage?.data?.items ?? [], [currentPage?.data?.items]);

  const filteredSummaries = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return rawItems.filter((item) => {
      if (claimFilter === 'unclaimed' && item.claimStatus !== 'unclaimed') return false;
      if (claimFilter === 'mine' && item.claimStatus !== 'mine') return false;
      if (!q) return true;
      const question = activePreviews?.entries[`${item.id}:${item.revisionId}`]?.toLowerCase() ?? '';
      return (
        question.includes(q) ||
        item.id.toLowerCase().includes(q) ||
        item.revisionId.toLowerCase().includes(q)
      );
    });
  }, [activePreviews?.entries, claimFilter, rawItems, searchQuery]);

  const stepSelection = useCallback(
    (delta: 1 | -1) => {
      if (filteredSummaries.length === 0) return;
      const idx = selected ? filteredSummaries.findIndex((item) => item.id === selected.id) : -1;
      const nextIdx =
        idx < 0 ? 0 : (idx + delta + filteredSummaries.length) % filteredSummaries.length;
      const nextRow = filteredSummaries[nextIdx];
      if (nextRow && (selected?.id !== nextRow.id || selected.revisionId !== nextRow.revisionId)) {
        setLastInspection(null);
        setSelected(nextRow);
      }
    },
    [filteredSummaries, selected],
  );

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)
      ) {
        return;
      }
      if (event.key === 'j' || (event.altKey && event.key === 'ArrowDown')) {
        event.preventDefault();
        stepSelection(1);
      } else if (event.key === 'k' || (event.altKey && event.key === 'ArrowUp')) {
        event.preventDefault();
        stepSelection(-1);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [stepSelection]);

  if (!authorized) return token ? <AdminForbiddenState /> : <AdminLoadingState />;

  const currentDetail =
    detail?.token === token && detail.selected === selected && detail.version === detailVersion
      ? detail
      : null;
  const inspection = currentDetail?.data?.state === 'review' ? currentDetail.data.inspected : null;
  const retained =
    lastInspection &&
    selected?.id === lastInspection.reviewId &&
    selected.revisionId === lastInspection.revisionId
      ? lastInspection
      : null;
  const panel = inspection ?? (currentDetail?.data?.state === 'decided' ? null : retained);
  const refreshDetail = () => setDetailVersion((n) => n + 1);
  const nextCursor = currentPage?.data?.nextCursor;

  const unclaimedCount = rawItems.filter((item) => item.claimStatus === 'unclaimed').length;
  const mineCount = rawItems.filter((item) => item.claimStatus === 'mine').length;
  const otherCount = rawItems.filter((item) => item.claimStatus === 'other').length;

  const enrichedRows = filteredSummaries.map((item) => {
    const base = queueRow(item);
    const key = `${item.id}:${item.revisionId}`;
    return {
      ...base,
      questionPreview: activePreviews?.entries[key],
      previewLoading: Boolean(activePreviews?.pendingKeys[key]),
    };
  });

  return (
    <>
      <AdminPageHeader
        eyebrow="Moderation Workbench"
        title="Quiz reviews"
        description="Inspect submitted multiple-choice revisions, claim independent ownership, and verify explanations before publishing. Shortcut: J / K to step through queue."
        icon={<AdminIcon.Quizzes size={19} />}
        actions={
          <>
            <button
              type="button"
              className="ac-hover-surface2"
              style={buttonStyles.secondary(36)}
              disabled={filteredSummaries.length <= 1}
              onClick={() => stepSelection(-1)}
            >
              ← Prev
            </button>
            <button
              type="button"
              className="ac-hover-surface2"
              style={buttonStyles.secondary(36)}
              disabled={filteredSummaries.length <= 1}
              onClick={() => stepSelection(1)}
            >
              Next review →
            </button>
            <button
              className="ac-button ac-button-secondary"
              type="button"
              style={{ minHeight: 36, gap: 6 }}
              onClick={() => {
                setCursors([null]);
                setQueueVersion((n) => n + 1);
                if (selected) refreshDetail();
              }}
            >
              <AdminIcon.Refresh size={14} /> Refresh reviews
            </button>
          </>
        }
      />

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 176px), 1fr))',
          gap: 12,
          marginBottom: 14,
        }}
      >
        <MetricCard
          label="Loaded in page"
          value={!currentPage ? '—' : rawItems.length}
          sub={nextCursor ? 'More pages available' : 'Current cursor view'}
          accent="neutral"
          icon={<AdminIcon.Quizzes size={16} />}
        />
        <MetricCard
          label="Unclaimed"
          value={!currentPage ? '—' : unclaimedCount}
          sub="Ready to claim"
          accent="info"
        />
        <MetricCard
          label="Claimed by you"
          value={!currentPage ? '—' : mineCount}
          sub="Awaiting your decision"
          accent="brand"
        />
        <MetricCard
          label="Claimed by others"
          value={!currentPage ? '—' : otherCount}
          sub="Locked by peer reviewers"
          accent="warning"
        />
      </div>

      <div style={{ marginBottom: 16 }}>
        <FilterToolbar>
          <SegmentedControl
            ariaLabel="Filter quiz reviews by claim state"
            value={claimFilter}
            options={CLAIM_TABS}
            onChange={setClaimFilter}
            size="sm"
          />
          <SearchInput
            ariaLabel="Search loaded quiz reviews"
            value={searchQuery}
            onChange={setSearchQuery}
            onClear={() => setSearchQuery('')}
            placeholder="Filter loaded reviews by question text or UUID…"
            style={{ minWidth: 240, flex: '1 1 260px' }}
          />
        </FilterToolbar>
      </div>

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: isSplit ? 'minmax(330px, 410px) minmax(0, 1fr)' : 'minmax(0, 1fr)',
          gap: 18,
          alignItems: 'start',
        }}
      >
        <QuizReviewQueue
          state={!currentPage ? 'loading' : currentPage.data ? 'ready' : 'unavailable'}
          rows={enrichedRows}
          selectedId={selected?.id}
          previous={
            cursors.length > 1 ? () => setCursors((values) => values.slice(0, -1)) : undefined
          }
          next={
            nextCursor && !cursors.includes(nextCursor)
              ? () => setCursors((values) => [...values, nextCursor])
              : undefined
          }
          onRetry={() => setQueueVersion((n) => n + 1)}
          onSelect={(id) => {
            const row = currentPage?.data?.items.find((entry) => entry.id === id);
            if (row && (selected?.id !== id || selected.revisionId !== row.revisionId)) {
              setLastInspection(null);
              setSelected(row);
            } else if (row) refreshDetail();
          }}
        />

        <div style={{ position: isSplit ? 'sticky' : 'static', top: 74, display: 'grid', gap: 14 }}>
          {!selected && currentPage?.data && (
            <div style={{ ...adminCard, padding: '44px 24px', textAlign: 'center' }}>
              <h2 style={{ margin: '0 0 6px', fontSize: 16, fontWeight: 680 }}>
                Select a quiz revision to inspect
              </h2>
              <p style={{ margin: 0, fontSize: 13.5, color: 'var(--text2)' }}>
                Choose an item from the review queue on the left to inspect its question, answer options, and explanation.
              </p>
            </div>
          )}

          {selected && !currentDetail && (
            <div
              role="status"
              style={{
                ...adminCard,
                padding: 24,
                fontSize: 13.5,
                color: 'var(--text2)',
              }}
            >
              Loading the submitted revision…
            </div>
          )}

          {currentDetail?.data?.state === 'decided' && (
            <div
              style={{
                ...adminCard,
                padding: 22,
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 12,
                background: 'var(--success-bg)',
                borderColor: 'rgba(34, 197, 94, 0.35)',
              }}
            >
              <p role="status" style={{ margin: 0, fontSize: 13.5, fontWeight: 600, color: 'var(--text)' }}>
                Decision recorded. Reference <code style={{ fontFamily: 'var(--font-mono)' }}>{currentDetail.data.decisionId}</code>.
              </p>
              {filteredSummaries.length > 1 && (
                <button
                  type="button"
                  className="ac-button ac-button-primary ac-button-sm"
                  onClick={() => stepSelection(1)}
                >
                  Next pending review →
                </button>
              )}
            </div>
          )}

          {currentDetail && !currentDetail.data && (
            <p
              role="alert"
              style={{
                ...adminCard,
                margin: 0,
                padding: 18,
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 12,
                fontSize: 13.5,
              }}
            >
              <span>The submitted revision is unavailable.</span>
              <button className="ac-button ac-button-secondary ac-button-sm" type="button" onClick={refreshDetail}>
                Reload review
              </button>
            </p>
          )}

          {panel && (
            <QuizReviewPanel
              review={panel}
              inspectionCurrent={inspection !== null}
              onDenied={() => setDeniedToken(token)}
              onConflict={refreshDetail}
              onCommitted={() => {
                refreshDetail();
                setQueueVersion((n) => n + 1);
              }}
            />
          )}
        </div>
      </div>
    </>
  );
}
