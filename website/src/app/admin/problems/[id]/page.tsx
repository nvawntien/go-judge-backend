'use client';

import Link from 'next/link';
import { useParams } from 'next/navigation';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminPageHeader,
  AdminApiError,
  AdminLoadingState,
  adminCard,
} from '@/components/admin/AdminStates';
import { DateText, DifficultyPill } from '@/components/admin/AdminData';
import { AdminProblemForm } from '@/components/admin/AdminProblemForm';
import { TestcaseManager } from '@/components/admin/TestcaseManager';
import { useAuth } from '@/components/AuthProvider';
import { InterviewReview } from '@/components/contributions/InterviewReview';
import { CopyableId, StatusBadge } from '@/components/primitives';
import { useToast } from '@/components/ToastProvider';
import { buttonStyles } from '@/components/ui';
import { ApiError, NetworkError, adminProblemApi } from '@/lib/api';
import type {
  AdminProblemDetail,
  CreateAdminProblemRequest,
  UpdateAdminProblemRequest,
} from '@/lib/types';

function errorMessage(err: unknown) {
  if (err instanceof NetworkError) return 'Cannot reach the API gateway.';
  if (err instanceof ApiError) return err.message || `Request failed with ${err.httpStatus}.`;
  return 'Request failed.';
}

export default function AdminProblemDetailPage() {
  const { user } = useAuth();
  const params = useParams<{ id: string }>();
  const problemId = useMemo(() => Number(params.id), [params.id]);
  const { showToast } = useToast();
  const [problem, setProblem] = useState<AdminProblemDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(
    (signal?: AbortSignal) => {
      setLoading(true);
      setError('');
      adminProblemApi
        .get(problemId, signal)
        .then(setProblem)
        .catch((err) => {
          if (!signal?.aborted) setError(errorMessage(err));
        })
        .finally(() => {
          if (!signal?.aborted) setLoading(false);
        });
    },
    [problemId],
  );

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal);
    return () => controller.abort();
  }, [load]);

  const updateProblem = async (body: CreateAdminProblemRequest | UpdateAdminProblemRequest) => {
    await adminProblemApi.update(problemId, body as UpdateAdminProblemRequest);
    showToast('Problem updated', 'success');
    const next = await adminProblemApi.get(problemId);
    setProblem(next);
  };

  if (loading) return <AdminLoadingState title="Loading problem detail" />;
  if (error)
    return <AdminApiError title="Could not load problem" error={error} onRetry={() => load()} />;
  if (!problem)
    return (
      <AdminApiError
        title="Problem not found"
        error="The admin detail API did not return a problem."
        onRetry={() => load()}
      />
    );

  if (problem.track !== 'dsa' && problem.track !== 'beyond-leetcode')
    return (
      <AdminApiError
        title="Problem unavailable"
        error="Unsupported problem classification."
        onRetry={() => load()}
      />
    );

  return (
    <>
      <AdminPageHeader
        eyebrow={`Problem #${problem.id}`}
        title={problem.title}
        icon={<AdminIcon.Problems size={19} />}
        description={
          <>
            <span style={{ fontFamily: 'var(--font-mono)', fontSize: 12.5 }}>{problem.slug}</span> · Updated{' '}
            <DateText value={problem.updated_at || problem.created_at} />
          </>
        }
        actions={
          <Link href="/admin/problems" className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
            ← All problems
          </Link>
        }
      />

      <section
        style={{
          ...adminCard,
          padding: '13px 16px',
          marginBottom: 16,
          display: 'flex',
          flexWrap: 'wrap',
          gap: 12,
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center' }}>
          <StatusBadge tone={!problem.is_hidden ? 'success' : 'neutral'} dot>
            {!problem.is_hidden ? 'Published' : 'Hidden'}
          </StatusBadge>
          <StatusBadge tone={problem.track === 'beyond-leetcode' ? 'info' : 'neutral'}>
            {problem.track === 'beyond-leetcode' ? 'Beyond LeetCode' : 'DSA'}
          </StatusBadge>
          <DifficultyPill value={problem.difficulty} />
          {problem.track === 'beyond-leetcode' && <StatusBadge tone="premium">Premium</StatusBadge>}
          <StatusBadge tone={problem.testcase.has_testcase ? 'success' : 'warning'}>
            {problem.testcase.has_testcase
              ? `${problem.testcase.test_count ?? 0} private testcases`
              : 'No testcase ZIP'}
          </StatusBadge>
        </div>
        {problem.author_id && (
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 12.5, color: 'var(--text2)' }}>
            <span>Author:</span>
            <CopyableId value={problem.author_id} chars={8} />
          </div>
        )}
      </section>

      <div style={{ marginBottom: 16 }}>
        <TestcaseManager
          problemId={problemId}
          testcase={problem.testcase}
          onUpload={async (file) => {
            await adminProblemApi.uploadTestCase(problemId, file);
            setProblem(await adminProblemApi.get(problemId));
          }}
          onDelete={async () => {
            await adminProblemApi.deleteTestCase(problemId);
            setProblem(await adminProblemApi.get(problemId));
          }}
        />
      </div>

      {process.env.NEXT_PUBLIC_CODING_REFERENCE === 'true' &&
        problem.is_hidden &&
        user?.id &&
        user.id === problem.author_id &&
        !problem.judge_mode &&
        problem.testcase.has_testcase &&
        problem.tags.some((tag) => tag.slug.startsWith('company-')) && (
          <div style={{ marginBottom: 16 }}>
            <InterviewReview key={problemId} problemId={problemId} />
          </div>
        )}

      <AdminProblemForm allowPremium mode="edit" problem={problem} onSubmit={updateProblem} />
    </>
  );
}
