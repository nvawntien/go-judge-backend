'use client';

import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { roleAtLeast } from '@/components/admin/roles';
import { MetricCard } from '@/components/primitives';
import { EmptyState, ErrorState } from '@/components/ui';
import { ApiError, apiRequest, CredentialScopeInvalidation } from '@/lib/api';
import { QuizReviewPanel } from '@/features/quizzes/moderation/QuizReviewPanel';
import { decodeInterviewPage } from '@/features/quizzes/moderation/reads';

export default function InterviewReviewsPage() {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  if (loading) return <AdminLoadingState />;
  if (
    process.env.NEXT_PUBLIC_CODING_REFERENCE !== 'true' ||
    !user ||
    !roleAtLeast(user.role, 'moderator') ||
    !token
  )
    return <AdminForbiddenState />;
  return (
    <Queue key={JSON.stringify([user.id, user.role])} token={token} credentials={credentials} />
  );
}

function Queue({
  token,
  credentials,
}: {
  token: object;
  credentials: ReturnType<typeof useAuth>['notificationCredentials'];
}) {
  const [request, setRequest] = useState({ after: '' });
  const [result, setResult] = useState<{
    request: typeof request;
    token: object;
    page: ReturnType<typeof decodeInterviewPage> | null;
  } | null>(null);
  const [denied, setDenied] = useState<object | null>(null);
  const forbidden = denied === token;

  useEffect(() => {
    if (forbidden) return;
    const invalidation = new CredentialScopeInvalidation();
    const current = () => !invalidation.signal.aborted && credentials.isCurrent(token);
    const suffix = request.after ? '?after=' + encodeURIComponent(request.after) : '';
    void apiRequest<unknown>('/api/v1/moderation/interview-reviews' + suffix, {
      credentialScope: current,
      credentialInvalidation: invalidation,
    })
      .then((raw) => {
        if (current()) setResult({ token, request, page: decodeInterviewPage(raw, token) });
      })
      .catch((error) => {
        if (!current()) return;
        if (error instanceof ApiError && [401, 403].includes(error.httpStatus)) setDenied(token);
        else setResult({ request, token, page: null });
      });
    return () => invalidation.invalidate();
  }, [credentials, token, request, forbidden]);

  if (forbidden) return <AdminForbiddenState />;
  if (result?.token !== token || result.request !== request) return <AdminLoadingState />;
  const { page } = result;
  const unclaimed = page?.items.filter((i) => i.canClaim).length ?? 0;
  const mine = page?.items.filter((i) => i.canDecide).length ?? 0;

  return (
    <div style={{ display: 'grid', gap: 16 }}>
      <AdminPageHeader
        eyebrow="Moderation Workbench"
        title="Interview reviews"
        description="Moderate reference-verified interview and Beyond LeetCode proposals prior to catalog publication."
        icon={<AdminIcon.Interview size={19} />}
        actions={
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            style={{ gap: 6, minHeight: 36 }}
            onClick={() => setRequest({ after: '' })}
          >
            <AdminIcon.Refresh size={14} /> Refresh queue
          </button>
        }
      />

      {page && (
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 180px), 1fr))',
            gap: 12,
          }}
        >
          <MetricCard
            label="Loaded proposals"
            value={page.items.length}
            sub={page.next ? 'More pages available' : 'Current cursor view'}
            accent="neutral"
            icon={<AdminIcon.Interview size={16} />}
          />
          <MetricCard
            label="Unclaimed"
            value={unclaimed}
            sub="Verified reference ready"
            accent="info"
          />
          <MetricCard
            label="Claimed by you"
            value={mine}
            sub="Awaiting final decision"
            accent="brand"
          />
        </div>
      )}

      {!page ? (
        <ErrorState
          title="Review queue unavailable"
          detail="Could not retrieve verified interview proposals."
          onRetry={() => setRequest({ ...request })}
        />
      ) : !page.items.length ? (
        <EmptyState
          title="No verified exercises awaiting review"
          description="Reference-verified contributor submissions will appear here automatically."
        />
      ) : (
        <div style={{ display: 'grid', gap: 14 }}>
          {page.items.map((review) => (
            <QuizReviewPanel
              key={review.reviewId}
              review={review}
              onDenied={() => setDenied(token)}
              onCommitted={() => setRequest({ ...request })}
            />
          ))}
        </div>
      )}

      {page?.next && (
        <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
          <button
            className="ac-button ac-button-secondary ac-button-sm"
            type="button"
            onClick={() => setRequest({ after: page.next })}
          >
            Next page →
          </button>
        </div>
      )}
    </div>
  );
}
