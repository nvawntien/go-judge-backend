'use client';

import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { roleAtLeast } from '@/components/admin/roles';
import { ApiError, CredentialScopeInvalidation } from '@/lib/api';
import { QuizReviewPanel, type InspectedQuiz } from '@/features/quizzes/moderation/QuizReviewPanel';
import { QuizReviewQueue } from '@/features/quizzes/moderation/QuizReviewQueue';
import {
  quizModerationReads,
  queueRow,
  type ReviewSummary,
} from '@/features/quizzes/moderation/reads';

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
  const [cursors, setCursors] = useState<(string | null)[]>([null]);
  const cursor = cursors[cursors.length - 1];
  const [queueVersion, setQueueVersion] = useState(0);
  const [detailVersion, setDetailVersion] = useState(0);
  const [deniedToken, setDeniedToken] = useState<object | null>(null);
  const [selected, setSelected] = useState<ReviewSummary | null>(null);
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
  const authorized = token !== null && token !== deniedToken;

  useEffect(() => {
    if (!authorized || !token) return;
    const invalidation = new CredentialScopeInvalidation();
    const current = () => !invalidation.signal.aborted && credentials.isCurrent(token);
    void quizModerationReads
      .queue(cursor, { credentialScope: current, credentialInvalidation: invalidation })
      .then(
        (data) => {
          if (current()) setPage({ token, cursor, version: queueVersion, data });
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
          if (data.state === 'review') setLastInspection(data.inspected);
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

  if (!authorized) return token ? <AdminForbiddenState /> : <AdminLoadingState />;
  const currentPage =
    page?.token === token && page.cursor === cursor && page.version === queueVersion ? page : null;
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
  return (
    <>
      <AdminPageHeader
        title="Quiz reviews"
        description="Inspect the exact submitted revision before claiming or deciding."
      />
      <p>
        <button
          className="ac-button ac-button-secondary"
          type="button"
          onClick={() => {
            setCursors([null]);
            setQueueVersion((n) => n + 1);
            if (selected) refreshDetail();
          }}
        >
          Refresh reviews
        </button>
      </p>
      <QuizReviewQueue
        state={!currentPage ? 'loading' : currentPage.data ? 'ready' : 'unavailable'}
        rows={currentPage?.data?.items.map(queueRow) ?? []}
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
      {selected && !currentDetail && <p role="status">Loading the submitted revision…</p>}
      {currentDetail?.data?.state === 'decided' && (
        <p role="status">
          Decision recorded. Reference <code>{currentDetail.data.decisionId}</code>.
        </p>
      )}
      {currentDetail && !currentDetail.data && (
        <p role="alert">
          The submitted revision is unavailable.{' '}
          <button className="ac-button ac-button-secondary" type="button" onClick={refreshDetail}>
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
    </>
  );
}
