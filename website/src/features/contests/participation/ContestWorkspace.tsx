'use client';
import Link from 'next/link';
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import { CodeEditor } from '@/components/CodeEditor';
import { RichText } from '@/components/RichText';
import { ErrorState } from '@/components/ui';
import { ApiError, CredentialScopeInvalidation } from '@/lib/api';
import {
  formatMemoryLimit,
  formatTimeLimit,
  verdictMeta,
  isTerminalSubmissionStatus,
} from '@/lib/format';
import { useEditorPreferences } from '@/features/problem-workspace/hooks/useEditorPreferences';
import { useEditorDraft } from '@/features/problem-workspace/hooks/useEditorDraft';
import { EditorToolbar } from '@/features/problem-workspace/components/EditorToolbar';
import { Countdown } from '../Countdown';
import { SwitchWarnings, useSwitchQueue } from '../Focus';
import { contestApi, isContestId, parseContestInteger } from '../api';
import { contestError, contestStateLabel } from '../presentation';
import type { Contest } from '../types';
import {
  participationApi,
  type OfficialIntent,
  type OfficialVerdict,
  type Receipt,
  type Statement,
} from './api';
import styles from './ContestWorkspace.module.css';

export function ContestWorkspace({
  contestId,
  problemId,
}: {
  contestId: string;
  problemId: string;
}) {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  let valid = isContestId(contestId);
  try {
    parseContestInteger(problemId);
  } catch {
    valid = false;
  }
  if (!valid)
    return (
      <ErrorState
        title="Invalid Contest problem"
        detail="Choose a problem from its Contest page."
      />
    );
  if (loading) return <p role="status">Checking current account…</p>;
  if (!user)
    return (
      <p>
        <Link
          href={`/login?next=${encodeURIComponent(`/contests/${contestId}/problems/${problemId}`)}`}
        >
          Sign in to open this Contest problem
        </Link>
      </p>
    );
  return (
    <WorkspaceSession
      key={JSON.stringify([user.id, user.role, contestId, problemId])}
      actor={user.id}
      contestId={contestId}
      problemId={problemId}
      credentials={credentials}
      token={token}
    />
  );
}
function WorkspaceSession({
  actor,
  contestId,
  problemId,
  credentials,
  token,
}: {
  actor: string;
  contestId: string;
  problemId: string;
  credentials: NotificationCredentialSource;
  token: object | null;
}) {
  const [reload, setReload] = useState(0);
  const scope = useMemo(() => ({ token, reload }), [token, reload]);
  const current = useRef(scope);
  current.current = scope;
  const live = useRef<object | null>(null);
  const requests = useRef(new Set<CredentialScopeInvalidation>());
  const [context, setContext] = useState<{
    scope: object;
    contest?: Contest;
    statement?: Statement;
    error?: string;
  } | null>(null);
  const switches = useSwitchQueue(
    contestId,
    actor,
    Boolean(
      context?.statement && context.contest?.tab_switch_rule && context.contest.state === 'running',
    ),
  );
  const [denied, setDenied] = useState<object | null>(null);
  const [operation, setOperation] = useState<{ intent: OfficialIntent; receipt?: Receipt } | null>(
    null,
  );
  const [pending, setPending] = useState(false);
  const busy = useRef<object | null>(null);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [verdict, setVerdict] = useState<{
    scope: object;
    receipt: Receipt;
    data?: OfficialVerdict;
    error?: string;
  } | null>(null);
  const [verdictRetry, setVerdictRetry] = useState(0);
  const preferences = useEditorPreferences();
  // Reuse the existing account-owned draft lifecycle, with an exact route namespace.
  // Existing numeric practice keys are unchanged and cannot collide with this string.
  const draft = useEditorDraft({
    accountId: actor,
    authLoading: false,
    problemId: `contest:${contestId}:${problemId}`,
    language: preferences.language,
    setLanguage: preferences.setLanguage,
  });
  const [settingsOpen, setSettingsOpen] = useState(false);
  const settingsRef = useRef<HTMLDivElement>(null);
  const [fullscreen, setFullscreen] = useState(false);
  const authorized = useCallback(
    () =>
      live.current === scope &&
      current.current === scope &&
      !!token &&
      credentials.isCurrent(token),
    [scope, token, credentials],
  );
  const request = useCallback(() => {
    const invalidation = new CredentialScopeInvalidation();
    requests.current.add(invalidation);
    const isCurrent = () => authorized() && !invalidation.signal.aborted;
    return {
      invalidation,
      isCurrent,
      options: { credentialScope: isCurrent, credentialInvalidation: invalidation },
      release: () => {
        requests.current.delete(invalidation);
        invalidation.invalidate();
      },
    };
  }, [authorized]);
  const retireOnDenial = useCallback(
    (error: unknown) => {
      if (error instanceof ApiError && [401, 403].includes(error.httpStatus)) {
        setDenied(scope);
        setContext(null);
        setOperation(null);
        setVerdict(null);
        requests.current.forEach((r) => r.invalidate());
        requests.current.clear();
      }
    },
    [scope],
  );
  useEffect(() => {
    live.current = scope;
    const activeRequests = requests.current;
    setPending(false);
    busy.current = null;
    setSubmitError(null);
    setSettingsOpen(false);
    if (!token)
      return () => {
        if (live.current === scope) live.current = null;
      };
    const r = request();
    void (async () => {
      // Public metadata first, then private registration, then the owning statement.
      const contest = await contestApi.detail(contestId, r.invalidation.signal);
      if (!r.isCurrent()) return;
      const registration = await participationApi.registration(contestId, r.options);
      if (!r.isCurrent()) return;
      if (!registration.registered)
        throw new Error('Register for this Contest before opening its problems.');
      if (contest.state === 'upcoming' || !contest.problem_ids.includes(problemId))
        throw new Error('This problem is not available for this Contest yet.');
      const statement = await participationApi.statement(contestId, problemId, r.options);
      if (r.isCurrent()) setContext({ scope, contest, statement });
    })()
      .catch((error) => {
        if (!r.isCurrent()) return;
        setContext({
          scope,
          error:
            error instanceof ApiError
              ? contestError(error)
              : error instanceof Error
                ? error.message
                : 'Contest workspace unavailable.',
        });
        retireOnDenial(error);
      })
      .finally(r.release);
    return () => {
      if (live.current === scope) live.current = null;
      activeRequests.forEach((r) => r.invalidate());
      activeRequests.clear();
    };
    // Scope owns all async reads/writes. Account and route changes remount this session.
  }, [scope, token, credentials, contestId, problemId, request, retireOnDenial]);
  const visible = context?.scope === scope && authorized() && denied !== scope ? context : null;
  const receipt = operation?.receipt;
  useEffect(() => {
    if (!receipt || !visible?.statement || !operation) return;
    const r = request();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const read = async () => {
      try {
        const data = await participationApi.verdict(receipt, operation.intent, actor, r.options);
        if (!r.isCurrent()) return;
        setVerdict({ scope, receipt, data });
        if (!isTerminalSubmissionStatus(data.status))
          timer = setTimeout(() => {
            if (document.visibilityState === 'visible') void read();
          }, 4000);
      } catch (error) {
        if (!r.isCurrent()) return;
        setVerdict({ scope, receipt, error: contestError(error) });
        retireOnDenial(error);
      }
    };
    void read();
    return () => {
      clearTimeout(timer);
      r.release();
    };
    // A fresh authorized statement and a receipt from our paired POST are required.
  }, [scope, receipt, visible?.statement, verdictRetry, actor, operation, request, retireOnDenial]);
  useEffect(() => {
    const close = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setSettingsOpen(false);
        setFullscreen(false);
      }
    };
    const outside = (e: PointerEvent) => {
      if (!settingsRef.current?.contains(e.target as Node)) setSettingsOpen(false);
    };
    window.addEventListener('keydown', close);
    window.addEventListener('pointerdown', outside);
    return () => {
      window.removeEventListener('keydown', close);
      window.removeEventListener('pointerdown', outside);
    };
  }, []);
  const unresolved = !!operation && !operation.receipt;
  useEffect(() => {
    if (!unresolved) return;
    const reload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = '';
    };
    const navigate = (event: MouseEvent) => {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const link = event.target instanceof Element ? event.target.closest('a[href]') : null;
      if (
        !(link instanceof HTMLAnchorElement) ||
        link.hasAttribute('download') ||
        (link.target && !['_self', '_top', '_parent'].includes(link.target))
      )
        return;
      const destination = new URL(link.href, window.location.href);
      if (
        destination.origin === window.location.origin &&
        destination.pathname === window.location.pathname &&
        destination.search === window.location.search
      )
        return;
      if (
        !window.confirm(
          'This Contest submission is unresolved. Leaving loses the original retry identity held only in this workspace. Leave anyway?',
        )
      ) {
        event.preventDefault();
        event.stopPropagation();
      }
    };
    window.addEventListener('beforeunload', reload);
    document.addEventListener('click', navigate, true);
    return () => {
      window.removeEventListener('beforeunload', reload);
      document.removeEventListener('click', navigate, true);
    };
  }, [unresolved]);
  const submit = async () => {
    if (!authorized() || !visible?.statement || busy.current || operation?.receipt) return;
    const contest = visible.contest!;
    if (
      !operation &&
      (contest.state !== 'running' ||
        !contest.capabilities.submission ||
        !draft.ready ||
        !draft.code.trim())
    )
      return;
    const intent =
      operation?.intent ??
      Object.freeze({
        contest_id: contestId,
        problem_id: problemId,
        operation_id: crypto.randomUUID(),
        language: preferences.language,
        source_code: draft.code,
      });
    // Persist uncertain logical operation before dispatch. Retirement never loses retry binding.
    setOperation({ intent });
    setPending(true);
    setSubmitError(null);
    const r = request();
    busy.current = r;
    try {
      const receipt = await participationApi.submit(intent, r.options);
      if (r.isCurrent()) setOperation({ intent, receipt });
    } catch (error) {
      if (r.isCurrent()) {
        if (error instanceof ApiError && [400, 413].includes(error.httpStatus)) {
          setOperation(null);
          setSubmitError('Submission rejected. Check source and language before trying again.');
        } else
          setSubmitError(
            error instanceof ApiError && error.httpStatus === 409
              ? 'The original operation conflicts with its server binding. Retry cannot change its source or identity.'
              : 'Submission outcome is unconfirmed. Retry only the original operation below.',
          );
        retireOnDenial(error);
      }
    } finally {
      r.release();
      if (busy.current === r) {
        busy.current = null;
        if (current.current === scope) setPending(false);
      }
    }
  };
  if (denied === scope)
    return (
      <ErrorState
        title="Contest access denied"
        detail="Current authorization is required. Previously loaded content has been removed."
        onRetry={() => setReload((v) => v + 1)}
      />
    );
  if (visible?.error)
    return (
      <ErrorState
        title="Contest workspace unavailable"
        detail={visible.error}
        onRetry={() => setReload((v) => v + 1)}
      />
    );
  if (!visible?.statement) return <p role="status">Checking registration and statement access…</p>;
  const { statement, contest } = visible;
  const result = verdict?.scope === scope && verdict.receipt === receipt ? verdict : null;
  const newAllowed = contest!.state === 'running' && contest!.capabilities.submission;
  const locked = !!operation;
  return (
    <section className={styles.workspace}>
      <header className={styles.header}>
        <div>
          <Link href={`/contests/${contestId}`}>{contest!.title}</Link>
          <h1>{statement.title}</h1>
          <Countdown contest={contest!} />
          {contest!.tab_switch_rule && contest!.state === 'running' && (
            <SwitchWarnings {...switches} />
          )}
          <p>
            {contestStateLabel(contest!.state)} · Problem <code>{problemId}</code>
          </p>
        </div>
        <nav aria-label="Contest workspace">
          {contest!.problem_ids.map((id, index) => (
            <Link
              key={id}
              aria-current={id === problemId ? 'page' : undefined}
              href={`/contests/${contestId}/problems/${id}`}
            >
              Problem {index + 1}
            </Link>
          ))}
          <Link href={`/contests/${contestId}/standings`}>Standings</Link>
          <button
            type="button"
            className="ac-button ac-button-secondary"
            disabled={pending}
            onClick={() => setReload((v) => v + 1)}
          >
            Refresh access
          </button>
        </nav>
      </header>
      <div className={`${styles.columns} ${fullscreen ? styles.expanded : ''}`}>
        {!fullscreen && (
          <article
            className={`ac-panel ${styles.statement}`}
            aria-label="Contest problem statement"
          >
            <p>
              {formatTimeLimit(statement.time_limit)} · {formatMemoryLimit(statement.memory_limit)}
            </p>
            <RichText text={statement.description} />
            <h2>Input</h2>
            <RichText text={statement.input_format} />
            <h2>Output</h2>
            <RichText text={statement.output_format} />
            {statement.examples.map((e, i) => (
              <section key={i}>
                <h2>Example {i + 1}</h2>
                <h3>Input</h3>
                <pre>{e.input}</pre>
                <h3>Output</h3>
                <pre>{e.expected_output}</pre>
              </section>
            ))}
            {!!statement.constraints.length && (
              <>
                <h2>Constraints</h2>
                <ul>
                  {statement.constraints.map((c, i) => (
                    <li key={i}>{c}</li>
                  ))}
                </ul>
              </>
            )}
            {!!statement.hints.length && (
              <details>
                <summary>Hints</summary>
                {statement.hints.map((h, i) => (
                  <RichText key={i} text={h} />
                ))}
              </details>
            )}
          </article>
        )}
        <section className={`ac-panel ${styles.editor}`} aria-label="Contest code editor">
          <div className={styles.toolbar} aria-disabled={locked} inert={locked || undefined}>
            <EditorToolbar
              language={preferences.language}
              draftSavedAt={draft.draftSavedAt}
              fontSize={preferences.fontSize}
              tabSize={preferences.tabSize}
              settingsOpen={settingsOpen}
              settingsRef={settingsRef}
              stacked={false}
              fullscreen={fullscreen}
              onLanguageChange={preferences.changeLanguage}
              onFontSizeChange={preferences.changeFontSize}
              onTabSizeChange={preferences.changeTabSize}
              onToggleSettings={() => setSettingsOpen((v) => !v)}
              onReset={draft.resetCode}
              onToggleFullscreen={() => setFullscreen((v) => !v)}
            />
          </div>
          <div className={styles.code}>
            <CodeEditor
              key={draft.editorKey}
              value={operation?.intent.source_code ?? draft.code}
              language={operation?.intent.language ?? preferences.language}
              onChange={draft.setCode}
              fontSize={preferences.fontSize}
              tabSize={preferences.tabSize}
              readOnly={locked || !draft.ready}
            />
          </div>
          <div className={styles.actions}>
            {!operation ? (
              <>
                <button
                  type="button"
                  className="ac-button ac-button-primary"
                  disabled={!newAllowed || !draft.ready || !draft.code.trim()}
                  onClick={() => void submit()}
                >
                  Submit to Contest
                </button>
                {!newAllowed && <p>New Contest submissions are currently closed or unavailable.</p>}
              </>
            ) : !receipt ? (
              <>
                <p role="status">
                  {pending
                    ? 'Submitting original Contest operation…'
                    : 'Original operation is unconfirmed. Source and language are frozen.'}
                </p>
                <p>
                  Leaving or reloading loses this workspace’s original retry identity. Recovery is
                  not stored across reloads.
                </p>
                <button
                  type="button"
                  className="ac-button ac-button-primary"
                  disabled={pending}
                  onClick={() => void submit()}
                >
                  Retry original submission
                </button>
              </>
            ) : (
              <p role="status">
                Official submission received: <code>{receipt.id}</code>
              </p>
            )}
            {submitError && <p role="alert">{submitError}</p>}
            {receipt && (
              <section aria-label="Official submission verdict" className={styles.verdict}>
                {result?.error ? (
                  <p role="alert">{result.error}</p>
                ) : !result?.data ? (
                  <p role="status">Loading authoritative verdict…</p>
                ) : (
                  <>
                    <h2 role="status">{verdictMeta(result.data.status).label}</h2>
                    <p>
                      Attempt <code>{result.data.attempt_id}</code>
                    </p>
                    <p>
                      Runtime:{' '}
                      {result.data.execution_time_ms === null
                        ? '—'
                        : `${result.data.execution_time_ms} ms`}{' '}
                      · Memory:{' '}
                      {result.data.memory_used_kb === null
                        ? '—'
                        : `${result.data.memory_used_kb} KB`}
                    </p>
                    {result.data.passed_testcases !== null &&
                      result.data.total_testcases !== null && (
                        <p>
                          Passed {result.data.passed_testcases} / {result.data.total_testcases}{' '}
                          testcases
                        </p>
                      )}
                    {result.data.compile_output && <pre>{result.data.compile_output}</pre>}
                    {result.data.error_message && <pre>{result.data.error_message}</pre>}
                  </>
                )}
                <button
                  type="button"
                  className="ac-button ac-button-secondary"
                  onClick={() => setVerdictRetry((v) => v + 1)}
                >
                  Refresh verdict
                </button>
                {result?.data && isTerminalSubmissionStatus(result.data.status) && newAllowed && (
                  <button
                    type="button"
                    className="ac-button ac-button-secondary"
                    onClick={() => {
                      setOperation(null);
                      setVerdict(null);
                      setSubmitError(null);
                    }}
                  >
                    Edit a new attempt
                  </button>
                )}
              </section>
            )}
          </div>
        </section>
      </div>
    </section>
  );
}
