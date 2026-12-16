'use client';

import Link from 'next/link';
import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { Icon } from '@/components/ui';
import { apiRequest, ApiError, CredentialScopeInvalidation } from '@/lib/api';
import { Board, blank, isDiagramConnected, type Drawing } from './Board';
import styles from './SystemDesign.module.css';

export type DesignBrief = {
  own?: boolean;
  id: string;
  title: string;
  prompt: string;
  reference?: string;
  rubric: string[];
  status: string;
  reason?: string;
};

export type DesignAnswer = {
  id: string;
  challenge_id: string;
  drawing: Drawing;
  grade?: { scores: number[]; feedback: string };
};

export type DesignStudioPage = {
  staff: boolean;
  can_propose: boolean;
  challenges: DesignBrief[];
  answers: DesignAnswer[];
  next?: string;
};

export type DesignCommand = Record<string, unknown>;

const STUDIO_URL = '/api/v1/me/learning/designs';
export const DEFAULT_DESIGN_CRITERIA = [
  'Capacity assumptions',
  'Data model',
  'Request flow',
  'Resilience',
  'Trade-offs',
];

export function SystemDesignAccessGate({
  mode,
  detail,
  onRetry,
}: {
  mode: 'guest' | 'forbidden' | 'error';
  detail?: string;
  onRetry?: () => void;
}) {
  return (
    <section className={styles.gateCard} role={mode === 'guest' ? 'region' : 'status'}>
      <div className={styles.gateCopy}>
        <span className={styles.rolePill}>
          <Icon.Gem size={12} /> Beyond LeetCode · Premium Studio
        </span>
        <h2 className={styles.gateTitle}>
          {mode === 'guest'
            ? 'Sign in with Premium to open the System Design Studio'
            : mode === 'forbidden'
              ? 'Premium membership is required.'
              : detail || 'Could not load the studio.'}
        </h2>
        <p className={styles.gateText}>
          {mode === 'guest'
            ? 'Sign in with Premium to open the whiteboard, author architecture diagrams, submit written trade-off explanations, and receive human rubric reviews worth up to 100 XP.'
            : mode === 'forbidden'
              ? 'System Design challenges, private architecture submissions, and independent moderator grading are available to active Premium members and staff.'
              : 'The studio service did not respond in time. Check your connection or membership status and retry.'}
        </p>
      </div>
      <div className={styles.gateActions}>
        {mode === 'guest' ? (
          <>
            <Link href="/login?next=%2Fsystem-design" className="ac-button ac-button-primary">
              Sign in
            </Link>
            <Link href="/membership" className="ac-button ac-button-secondary">
              View membership
            </Link>
          </>
        ) : (
          <>
            <Link href="/membership" className="ac-button ac-button-primary">
              Membership
            </Link>
            {onRetry && (
              <button
                type="button"
                className="ac-button ac-button-secondary"
                onClick={onRetry}
              >
                Retry
              </button>
            )}
          </>
        )}
      </div>
    </section>
  );
}

function RubricInputs({ items }: { items: string[] }) {
  return (
    <div className={styles.formGrid}>
      {items.map((v, i) => (
        <label key={i} className={styles.formField}>
          <span>Criterion {i + 1} · 20 points</span>
          <input
            className="ac-input"
            name="criterion"
            required
            minLength={3}
            maxLength={180}
            defaultValue={v}
          />
        </label>
      ))}
    </div>
  );
}

function ModeratorGradingForm({
  answer,
  brief,
  busy,
  onGrade,
}: {
  answer: DesignAnswer;
  brief: DesignBrief;
  busy: boolean;
  onGrade: (command: DesignCommand) => void;
}) {
  const [scores, setScores] = useState<string[]>(() => brief.rubric.map(() => ''));
  const liveTotal = scores.reduce((sum, raw) => {
    const num = Number(raw);
    return Number.isFinite(num) && raw !== '' ? sum + num : sum;
  }, 0);

  return (
    <form
      className={styles.staffForm}
      onSubmit={(e) => {
        e.preventDefault();
        const values = new FormData(e.currentTarget);
        onGrade({
          action: 'grade',
          id: answer.id,
          grade: {
            scores: values.getAll('points').map(Number),
            feedback: values.get('feedback'),
          },
        });
      }}
    >
      <div className={styles.gradeHeader}>
        <h3 className={styles.paneHeading}>Independent Moderator Grading</h3>
        <span className={styles.totalScoreBadge}>{liveTotal} / 100 XP</span>
      </div>
      <p className={styles.promptText}>{brief.prompt}</p>
      {brief.reference && (
        <p className={styles.referenceCallout}>Reference · {brief.reference}</p>
      )}
      <div className={styles.formGrid}>
        {brief.rubric.map((criterion, idx) => (
          <label key={criterion} className={styles.pointsRow}>
            <span>{criterion}</span>
            <span className={styles.pointsInputWrap}>
              <input
                required
                type="number"
                min={0}
                max={20}
                name="points"
                value={scores[idx] ?? ''}
                onChange={(e) =>
                  setScores((prev) => prev.map((v, i) => (i === idx ? e.target.value : v)))
                }
                className={`ac-input ${styles.pointsInput}`}
              />
              <span>/ 20</span>
            </span>
          </label>
        ))}
      </div>
      <label className={styles.formField}>
        <span>Feedback (10–2,000 characters)</span>
        <textarea
          required
          minLength={10}
          maxLength={2000}
          name="feedback"
          rows={4}
          className="ac-input"
          placeholder="Highlight architectural strengths, missing failure modes, capacity bottlenecks, and concrete improvements…"
        />
      </label>
      <div className={styles.formActions}>
        <button disabled={busy} className="ac-button ac-button-primary">
          Publish final grade
        </button>
      </div>
    </form>
  );
}

export function SystemDesignStudioView({
  data,
  current,
  drawing,
  busy,
  message,
  onRefresh,
  onChooseChallenge,
  onDrawChange,
  onSaveCommand,
  stableId,
}: {
  data: DesignStudioPage;
  current: string;
  drawing: Drawing;
  busy: boolean;
  message: string;
  onRefresh: () => void;
  onChooseChallenge: (id: string) => void;
  onDrawChange: (next: Drawing) => void;
  onSaveCommand: (command: DesignCommand) => void;
  stableId: (key: string) => string;
}) {
  const [rejectReason, setRejectReason] = useState('');
  const brief = data.challenges.find((c) => c.id === current);
  const answer = data.answers.find((a) => a.challenge_id === current);

  function extractCriteria(form: FormData) {
    return form.getAll('criterion').map(String);
  }

  return (
    <div className={styles.studioRoot}>
      <div className={styles.topBar}>
        <div className={styles.topLinks}>
          <Link href="/library/design-studio" className="ac-button ac-button-secondary ac-button-sm">
            <Icon.Route size={14} /> System Design roadmap
          </Link>
          <Link
            href="/contributions/quiz/new?track=beyond-leetcode"
            className="ac-button ac-button-ghost ac-button-sm"
          >
            Contribute a Premium quiz
          </Link>
        </div>
        <div className={styles.topMeta}>
          {data.staff ? (
            <span className={styles.rolePill}>Staff Reviewer</span>
          ) : (
            <span className={styles.rolePill}>
              <Icon.Gem size={12} /> Premium Studio
            </span>
          )}
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            onClick={onRefresh}
          >
            Refresh
          </button>
        </div>
      </div>

      <p role="status" className={styles.noticeBanner}>
        {message}
      </p>

      <fieldset disabled={busy} className={styles.studioFieldset}>
        <div className={styles.deckCard}>
          <div className={styles.deckHeader}>
            <legend className={styles.deckLegend}>
              Challenges ({data.challenges.length})
            </legend>
            {!brief && data.challenges.length > 0 && (
              <span style={{ fontSize: 12.5, color: 'var(--text2)' }}>
                Select an exercise below to open its requirements, rubric and whiteboard.
              </span>
            )}
          </div>
          {data.challenges.length === 0 ? (
            <p style={{ margin: 0, fontSize: 13.5, color: 'var(--text2)' }}>
              No published System Design exercises are available yet.
            </p>
          ) : (
            <div className={styles.challengeTabs}>
              {data.challenges.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  className={styles.challengeButton}
                  data-active={String(c.id === current)}
                  onClick={() => {
                    if (c.id === current) return;
                    if (
                      (drawing.nodes.length || drawing.explanation) &&
                      !confirm('Discard the unsent diagram?')
                    )
                      return;
                    onChooseChallenge(c.id);
                    setRejectReason('');
                  }}
                >
                  {c.title} · {c.status}
                </button>
              ))}
            </div>
          )}
        </div>

        {brief && (
          <article key={brief.id} className={styles.briefArticle}>
            <div className={styles.briefGrid}>
              <div className={styles.promptPane}>
                <div className={styles.briefTitleRow}>
                  <h2 className={styles.briefTitle}>{brief.title}</h2>
                  <span className={styles.statusTag} data-status={brief.status}>
                    {brief.status}
                  </span>
                </div>
                {data.staff && (
                  <small className={styles.practiceId}>Practice ID · {brief.id}</small>
                )}
                <p className={styles.promptText}>{brief.prompt}</p>
                {brief.reference && (
                  <p className={styles.referenceCallout}>
                    <strong>Reference answer ·</strong> {brief.reference}
                  </p>
                )}
                {brief.reason && (
                  <p className={styles.feedbackCallout}>
                    <strong>Review feedback ·</strong> {brief.reason}
                  </p>
                )}
              </div>

              <div className={styles.rubricPane}>
                {brief.status === 'pending' && data.staff && !brief.own ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
                    <form
                      style={{ display: 'flex', flexDirection: 'column', gap: 12 }}
                      onSubmit={(e) => {
                        e.preventDefault();
                        onSaveCommand({
                          action: 'approve',
                          id: brief.id,
                          rubric: extractCriteria(new FormData(e.currentTarget)),
                        });
                      }}
                    >
                      <h3 className={styles.paneHeading}>Finalize rubric (5 × 20 pts)</h3>
                      <RubricInputs items={brief.rubric} />
                      <div className={styles.formActions}>
                        <button type="submit" className="ac-button ac-button-primary ac-button-sm">
                          Approve and publish
                        </button>
                      </div>
                    </form>
                    <form
                      style={{
                        display: 'flex',
                        flexDirection: 'column',
                        gap: 10,
                        paddingTop: 12,
                        borderTop: '1px solid var(--border)',
                      }}
                      onSubmit={(e) => {
                        e.preventDefault();
                        const trimmed = rejectReason.trim();
                        const reason =
                          trimmed.length >= 5
                            ? trimmed
                            : (
                                typeof prompt === 'function'
                                  ? prompt('Reason for rejection (minimum five characters)')
                                  : ''
                              )?.trim() ?? '';
                        if (reason.length >= 5) {
                          onSaveCommand({ action: 'reject', id: brief.id, reason });
                        }
                      }}
                    >
                      <label className={styles.formField}>
                        <span>Rejection reason (≥ 5 chars to reject)</span>
                        <input
                          type="text"
                          name="reject_reason"
                          className="ac-input"
                          maxLength={1000}
                          placeholder="Clarify scale constraints or rubric criteria…"
                          value={rejectReason}
                          onChange={(e) => setRejectReason(e.target.value)}
                        />
                      </label>
                      <div className={styles.formActions}>
                        <button type="submit" className="ac-button ac-button-danger ac-button-sm">
                          Reject
                        </button>
                      </div>
                    </form>
                  </div>
                ) : (
                  <>
                    <h3 className={styles.paneHeading}>Rubric · 20 points each (100 XP total)</h3>
                    <ol className={styles.rubricList}>
                      {brief.rubric.map((criterion, idx) => (
                        <li key={criterion} className={styles.rubricItem}>
                          <span>
                            <strong>{idx + 1}.</strong> {criterion}
                          </span>
                          <span className={styles.rubricPoints}>20 pts</span>
                        </li>
                      ))}
                    </ol>
                    <p className={styles.manualReviewNote}>
                      Submissions are graded once by an independent human moderator against these
                      five criteria. Earned score converts 1:1 into Learning XP.
                    </p>
                  </>
                )}
              </div>
            </div>

            {!data.staff && !brief.own && brief.status === 'published' && !answer && (
              <form
                style={{ display: 'flex', flexDirection: 'column', gap: 14 }}
                onSubmit={(e) => {
                  e.preventDefault();
                  onSaveCommand({
                    action: 'submit',
                    id: stableId(brief.id),
                    challenge_id: brief.id,
                    drawing,
                  });
                }}
              >
                <Board value={drawing} onChange={onDrawChange} />
                <div className={styles.readinessBar}>
                  <p className={styles.manualReviewNote}>
                    One final submission per challenge. Explain your decisions in at least 20
                    characters. Grading is performed manually by staff — not automated AI.
                  </p>
                  <button
                    className="ac-button ac-button-primary"
                    disabled={
                      !isDiagramConnected(drawing) || drawing.explanation.trim().length < 20
                    }
                  >
                    Submit for grading
                  </button>
                </div>
              </form>
            )}
          </article>
        )}
      </fieldset>

      <h2 className={styles.sectionHeading}>
        {data.staff ? 'Waiting for a grade' : 'My submissions and feedback'}
      </h2>
      {!data.answers.length && <p className={styles.emptyText}>No submissions yet.</p>}
      {data.answers.map((a) => {
        const p = data.challenges.find((c) => c.id === a.challenge_id);
        if (!p) return null;
        const totalScore = a.grade ? a.grade.scores.reduce((s, v) => s + v, 0) : 0;
        return (
          <details
            key={a.id}
            open={a.challenge_id === current}
            className={styles.submissionAccordion}
          >
            <summary className={styles.submissionSummary}>
              {p.title} · {a.grade ? `Graded · ${totalScore} / 100 XP` : 'Awaiting review'}
            </summary>
            <div className={styles.submissionBody}>
              <Board value={a.drawing} />
              {a.grade ? (
                <div className={styles.gradeCard}>
                  <div className={styles.gradeHeader}>
                    <h3 className={styles.paneHeading}>Human Review &amp; Rubric Breakdown</h3>
                    <span className={styles.totalScoreBadge}>{totalScore} / 100 XP</span>
                  </div>
                  <ol className={styles.scoreList}>
                    {p.rubric.map((c, i) => {
                      const score = a.grade!.scores[i] ?? 0;
                      return (
                        <li key={c} className={styles.scoreRow}>
                          <span>
                            {c} · {score} / 20
                          </span>
                          <div className={styles.scoreTrack} aria-hidden="true">
                            <div
                              className={styles.scoreFill}
                              style={{ width: `${Math.min(100, (score / 20) * 100)}%` }}
                            />
                          </div>
                        </li>
                      );
                    })}
                  </ol>
                  <p className={styles.reviewerFeedback}>{a.grade.feedback}</p>
                </div>
              ) : data.staff ? (
                <ModeratorGradingForm
                  answer={a}
                  brief={p}
                  busy={busy}
                  onGrade={onSaveCommand}
                />
              ) : (
                <div className={styles.pendingReviewCard} role="status">
                  <strong>Manual review pending ·</strong> Your private architecture diagram and
                  written explanation are queued for an independent moderator. Your score, rubric
                  feedback, XP, and inbox notification will update once graded.
                </div>
              )}
            </div>
          </details>
        );
      })}

      {data.can_propose ? (
        <details className={styles.submissionAccordion}>
          <summary className={styles.submissionSummary}>Propose a challenge</summary>
          <div className={styles.submissionBody}>
            <form
              className={styles.staffForm}
              onSubmit={(e) => {
                e.preventDefault();
                const f = new FormData(e.currentTarget);
                const proposal = {
                  title: f.get('title'),
                  prompt: f.get('prompt'),
                  reference: f.get('reference'),
                  rubric: extractCriteria(f),
                };
                onSaveCommand({
                  action: 'propose',
                  id: stableId(JSON.stringify(proposal)),
                  brief: proposal,
                });
              }}
            >
              <p className={styles.manualReviewNote}>
                Propose an original System Design challenge with a private reference architecture
                and 5-criterion rubric. An independent staff reviewer must finalize the rubric
                before publication.
              </p>
              <label className={styles.formField}>
                <span>Title</span>
                <input
                  className="ac-input"
                  required
                  minLength={4}
                  maxLength={100}
                  name="title"
                  placeholder="e.g. Distributed Rate Limiter for Multi-Region APIs"
                />
              </label>
              <label className={styles.formField}>
                <span>Prompt</span>
                <textarea
                  className="ac-input"
                  rows={4}
                  required
                  minLength={30}
                  maxLength={4000}
                  name="prompt"
                  placeholder="State functional requirements, traffic/storage scale, latency targets, and failure constraints…"
                />
              </label>
              <label className={styles.formField}>
                <span>Reference answer (visible only to you and reviewing staff)</span>
                <textarea
                  className="ac-input"
                  rows={4}
                  required
                  minLength={30}
                  maxLength={4000}
                  name="reference"
                  placeholder="Outline the expected architecture components, data model, consistency guarantees, and key trade-offs…"
                />
              </label>
              <RubricInputs items={DEFAULT_DESIGN_CRITERIA} />
              <div className={styles.formActions}>
                <button disabled={busy} className="ac-button ac-button-primary">
                  Send for review
                </button>
              </div>
            </form>
          </div>
        </details>
      ) : (
        <p className={styles.emptyText}>
          To propose challenges, solve five distinct coding problems and keep fewer than three
          designs under review.
        </p>
      )}
    </div>
  );
}

export function SystemDesignWorkspace() {
  const { notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const [result, setResult] = useState<{ scope: object; data: DesignStudioPage } | null>(null);
  const [revision, refresh] = useState(0);
  const [message, notify] = useState('');
  const [busy, setBusy] = useState(false);
  const [current, choose] = useState('');
  const [drawing, draw] = useState<Drawing>(blank);
  const [failed, error] = useState('');
  const submitting = useRef(false);
  const ids = useRef(new Map<string, string>());

  const stableId = (key: string) => {
    let id = ids.current.get(key);
    if (!id) {
      id = crypto.randomUUID();
      ids.current.set(key, id);
    }
    return id;
  };

  const data = token && result?.scope === token ? result.data : null;

  useEffect(() => {
    if (!token) return;
    let live = true;
    const invalidation = new CredentialScopeInvalidation();
    const valid = () => live && credentials.isCurrent(token);
    async function load() {
      const all: DesignStudioPage = {
        staff: false,
        can_propose: false,
        answers: [],
        challenges: [],
      };
      for (const view of ['challenges', 'answers']) {
        let after = '';
        do {
          const p: DesignStudioPage = await apiRequest<DesignStudioPage>(STUDIO_URL, {
            query: { view, after },
            credentialScope: valid,
            credentialInvalidation: invalidation,
          });
          if (!valid()) return;
          all.challenges.push(...p.challenges);
          all.answers.push(...p.answers);
          all.staff = p.staff;
          all.can_propose = p.can_propose;
          after = p.next || '';
        } while (after);
      }
      if (token && valid()) {
        const requested = new URLSearchParams(location.search).get('challenge');
        choose(
          (id) =>
            id ||
            (all.challenges.some((c) => c.id === requested)
              ? requested!
              : all.challenges[0]?.id ?? ''),
        );
        setResult({ scope: token, data: all });
        error('');
      }
    }
    void load().catch((e) => {
      if (token && valid()) {
        setResult(null);
        error(
          e instanceof ApiError && e.httpStatus === 403
            ? 'Premium membership is required.'
            : 'Could not load the studio.',
        );
      }
    });
    const reload = () => refresh((r) => r + 1);
    window.addEventListener('focus', reload);
    return () => {
      live = false;
      invalidation.invalidate();
      window.removeEventListener('focus', reload);
    };
  }, [token, credentials, revision]);

  async function save(command: DesignCommand) {
    if (!token || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    notify('');
    try {
      await apiRequest(STUDIO_URL, {
        method: 'POST',
        body: command,
        noRetry: true,
        credentialScope: () => credentials.isCurrent(token),
        credentialInvalidation: new CredentialScopeInvalidation(),
      });
      if (!credentials.isCurrent(token)) return;
      if (command.action === 'submit') draw(blank);
      notify(
        command.action === 'submit'
          ? 'Submitted for grading.'
          : command.action === 'grade'
            ? 'Grade saved.'
            : 'Decision recorded.',
      );
      refresh((r) => r + 1);
    } catch (e) {
      if (!credentials.isCurrent(token)) return;
      const status = e instanceof ApiError ? e.httpStatus : 0;
      if (status === 403) {
        setResult(null);
        refresh((r) => r + 1);
      }
      notify(
        status === 409
          ? 'This record already changed. Refresh to inspect the saved version.'
          : status === 403
            ? 'You do not have permission for this action.'
            : status === 400
              ? 'Check all fields. Connect every component and include a clear explanation.'
              : 'Save could not be confirmed. Refresh before retrying.',
      );
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  if (!data) {
    if (failed) {
      return (
        <SystemDesignAccessGate
          mode={failed === 'Premium membership is required.' ? 'forbidden' : 'error'}
          detail={failed}
          onRetry={() => refresh((r) => r + 1)}
        />
      );
    }
    return (
      <p role="status" className={styles.emptyText}>
        Checking access…
      </p>
    );
  }

  return (
    <SystemDesignStudioView
      data={data}
      current={current}
      drawing={drawing}
      busy={busy}
      message={message}
      onRefresh={() => refresh((r) => r + 1)}
      onChooseChallenge={(nextId) => {
        draw(blank);
        choose(nextId);
        notify('');
      }}
      onDrawChange={draw}
      onSaveCommand={(cmd) => void save(cmd)}
      stableId={stableId}
    />
  );
}
