'use client';

import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { roleAtLeast } from '@/components/admin/roles';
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
  return (
    <div style={{ display: 'grid', gap: 14 }}>
      <AdminPageHeader
        title="Interview reviews"
        description="Moderate verified coding reference submissions before catalog publication."
        actions={
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            onClick={() => setRequest({ after: '' })}
          >
            Refresh queue
          </button>
        }
      />
      {!page ? (
        <p role="alert" style={{ color: 'var(--error)', fontSize: 13.5, fontWeight: 600 }}>
          Review queue unavailable.
        </p>
      ) : !page.items.length ? (
        <p style={{ color: 'var(--text2)', fontSize: 13.5 }}>
          No verified exercises awaiting review.
        </p>
      ) : (
        page.items.map((review) => (
          <QuizReviewPanel
            key={review.reviewId}
            review={review}
            onDenied={() => setDenied(token)}
            onCommitted={() => setRequest({ ...request })}
          />
        ))
      )}
      {page?.next && (
        <div>
          <button
            className="ac-button ac-button-secondary ac-button-sm"
            type="button"
            onClick={() => setRequest({ after: page.next })}
          >
            Next page
          </button>
        </div>
      )}
    </div>
  );
}
