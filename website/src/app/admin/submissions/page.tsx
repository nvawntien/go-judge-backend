'use client';

import Link from 'next/link';
import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminApiError,
  AdminLoadingState,
  AdminPageHeader,
  adminCard,
  adminField,
} from '@/components/admin/AdminStates';
import {
  AdminPagination,
  AdminTableShell,
  DateText,
  LanguageText,
  StatusPill,
  adminTd,
  adminTh,
} from '@/components/admin/AdminData';
import {
  CopyableId,
  FilterToolbar,
  Select,
  type SelectOption,
} from '@/components/primitives';
import { buttonStyles } from '@/components/ui';
import { ApiError, NetworkError, adminSubmissionApi } from '@/lib/api';
import { languageLabel, verdictMeta } from '@/lib/format';
import type { LanguageCode, SubmissionStatus } from '@/lib/types';

const PAGE_SIZE = 20;
const TERMINAL_STATUSES: SubmissionStatus[] = [
  'PENDING',
  'JUDGING',
  'ACCEPTED',
  'WRONG_ANSWER',
  'TIME_LIMIT_EXCEEDED',
  'MEMORY_LIMIT_EXCEEDED',
  'OUTPUT_LIMIT_EXCEEDED',
  'RUNTIME_ERROR',
  'COMPILATION_ERROR',
  'SYSTEM_ERROR',
];
const LANGUAGES: LanguageCode[] = ['GO', 'CPP', 'PYTHON', 'JAVA'];

const STATUS_OPTIONS: readonly SelectOption<SubmissionStatus | ''>[] = [
  { value: '', label: 'All verdicts' },
  ...TERMINAL_STATUSES.map((s) => ({ value: s, label: verdictMeta(s).label })),
];

const LANGUAGE_OPTIONS: readonly SelectOption<LanguageCode | ''>[] = [
  { value: '', label: 'All languages' },
  ...LANGUAGES.map((l) => ({ value: l, label: languageLabel(l) })),
];

function errorMessage(err: unknown) {
  if (err instanceof NetworkError) return 'Cannot reach the API gateway.';
  if (err instanceof ApiError) return err.message || `Request failed with ${err.httpStatus}.`;
  return 'Request failed.';
}

export default function AdminSubmissionsPage() {
  const [items, setItems] = useState<Awaited<ReturnType<typeof adminSubmissionApi.list>>['items']>([]);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(0);
  const [status, setStatus] = useState<SubmissionStatus | ''>('');
  const [language, setLanguage] = useState<LanguageCode | ''>('');
  const [problemId, setProblemId] = useState('');
  const [userId, setUserId] = useState('');
  const [appliedProblemId, setAppliedProblemId] = useState('');
  const [appliedUserId, setAppliedUserId] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const parsedProblemId = useMemo(() => {
    const value = Number(appliedProblemId);
    return Number.isFinite(value) && value > 0 ? value : undefined;
  }, [appliedProblemId]);

  const hasFilters = Boolean(status || language || problemId || userId || appliedProblemId || appliedUserId);

  const load = useCallback(
    (signal?: AbortSignal) => {
      setLoading(true);
      setError('');
      adminSubmissionApi
        .list(
          {
            page,
            limit: PAGE_SIZE,
            status,
            language,
            problem_id: parsedProblemId,
            user_id: appliedUserId.trim() || undefined,
          },
          signal,
        )
        .then((res) => {
          setItems(res.items ?? []);
          setTotal(res.pagination?.total ?? 0);
          setTotalPages(res.pagination?.total_pages ?? 0);
        })
        .catch((err) => {
          if (!signal?.aborted) setError(errorMessage(err));
        })
        .finally(() => {
          if (!signal?.aborted) setLoading(false);
        });
    },
    [appliedUserId, language, page, parsedProblemId, status],
  );

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal);
    return () => controller.abort();
  }, [load]);

  const applyFilters = (event: FormEvent) => {
    event.preventDefault();
    setPage(1);
    setAppliedProblemId(problemId.trim());
    setAppliedUserId(userId.trim());
  };

  const resetFilters = () => {
    setStatus('');
    setLanguage('');
    setProblemId('');
    setUserId('');
    setAppliedProblemId('');
    setAppliedUserId('');
    setPage(1);
  };

  return (
    <>
      <AdminPageHeader
        eyebrow="Judge Telemetry"
        title="Submissions"
        description="Inspect platform-wide judge executions, attempt correlation, source code, and per-testcase runtime telemetry."
        icon={<AdminIcon.Submissions size={19} />}
        actions={
          <button type="button" onClick={() => load()} className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
            <AdminIcon.Refresh size={15} /> Refresh
          </button>
        }
      />

      <form onSubmit={applyFilters} style={{ marginBottom: 14 }}>
        <FilterToolbar
          trailing={
            <>
              <button type="submit" className="ac-hover-accent" style={buttonStyles.primary(36)}>
                Apply
              </button>
              {hasFilters && (
                <button type="button" onClick={resetFilters} className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
                  Reset
                </button>
              )}
            </>
          }
        >
          <Select
            ariaLabel="Status filter"
            prefix="Verdict"
            value={status}
            options={STATUS_OPTIONS}
            minMenuWidth={210}
            onChange={(next) => {
              setPage(1);
              setStatus(next);
            }}
          />
          <Select
            ariaLabel="Language filter"
            prefix="Language"
            value={language}
            options={LANGUAGE_OPTIONS}
            minMenuWidth={168}
            onChange={(next) => {
              setPage(1);
              setLanguage(next);
            }}
          />
          <input
            type="number"
            min={1}
            aria-label="Problem ID filter"
            value={problemId}
            onChange={(event) => setProblemId(event.target.value)}
            placeholder="Problem #ID"
            className="ac-input"
            style={{ ...adminField, height: 36, width: 138 }}
          />
          <input
            aria-label="User ID filter"
            value={userId}
            onChange={(event) => setUserId(event.target.value)}
            placeholder="Filter by User UUID…"
            className="ac-input"
            style={{ ...adminField, height: 36, minWidth: 200, flex: '1 1 210px', fontFamily: userId ? 'var(--font-mono)' : undefined, fontSize: 12.5 }}
          />
        </FilterToolbar>
      </form>

      {loading ? (
        <AdminLoadingState title="Loading submissions" />
      ) : error ? (
        <AdminApiError title="Could not load submissions" error={error} onRetry={() => load()} />
      ) : items.length === 0 ? (
        <div style={{ ...adminCard, padding: '38px 24px', textAlign: 'center' }}>
          <p style={{ margin: '0 0 6px', fontSize: 15, fontWeight: 680 }}>No submissions match these filters</p>
          <p style={{ margin: '0 0 16px', color: 'var(--text2)', fontSize: 13.5 }}>
            Adjust verdict, language, problem ID, or user UUID filters and try again.
          </p>
          {hasFilters && (
            <button type="button" onClick={resetFilters} className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
              Reset filters
            </button>
          )}
        </div>
      ) : (
        <>
          <AdminTableShell>
            <table style={{ width: '100%', minWidth: 920, borderCollapse: 'collapse' }}>
              <thead>
                <tr>
                  <th style={{ ...adminTh, width: 84 }}>ID</th>
                  <th style={adminTh}>Problem</th>
                  <th style={{ ...adminTh, width: 200 }}>Author</th>
                  <th style={{ ...adminTh, width: 148 }}>Verdict</th>
                  <th style={{ ...adminTh, width: 108 }}>Language</th>
                  <th style={{ ...adminTh, width: 164 }}>Submitted</th>
                  <th style={{ ...adminTh, width: 104, textAlign: 'right' }}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {items.map((submission) => (
                  <tr key={submission.id}>
                    <td style={{ ...adminTd, fontFamily: 'var(--font-mono)', fontSize: 12.5, color: 'var(--text3)' }}>
                      #{submission.id}
                    </td>
                    <td style={adminTd}>
                      <Link
                        href={`/admin/problems/${submission.problem_id}`}
                        style={{ fontWeight: 650, color: 'var(--text)', textDecoration: 'none' }}
                      >
                        {submission.problem_title || `Problem #${submission.problem_id}`}
                      </Link>
                      <div style={{ color: 'var(--text3)', fontFamily: 'var(--font-mono)', fontSize: 11.5, marginTop: 2 }}>
                        #{submission.problem_id}
                      </div>
                    </td>
                    <td style={adminTd}>
                      <div style={{ fontWeight: 640, color: 'var(--text)' }}>
                        {submission.username ? `@${submission.username}` : 'Account'}
                      </div>
                      <div style={{ marginTop: 3 }}>
                        <CopyableId value={submission.user_id} chars={8} />
                      </div>
                    </td>
                    <td style={adminTd}>
                      <StatusPill status={submission.status} />
                    </td>
                    <td style={adminTd}>
                      <LanguageText code={submission.language} />
                    </td>
                    <td style={adminTd}>
                      <DateText value={submission.created_at} />
                    </td>
                    <td style={{ ...adminTd, textAlign: 'right' }}>
                      <Link
                        href={`/admin/submissions/${submission.id}`}
                        className="ac-hover-surface2"
                        style={buttonStyles.secondary(32)}
                      >
                        Inspect
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </AdminTableShell>
          <AdminPagination page={page} totalPages={totalPages} total={total} onPage={setPage} />
        </>
      )}
    </>
  );
}
