'use client';

import {
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type FormEvent,
} from 'react';
import { useAuth } from '@/components/AuthProvider';
import { DifficultyPill } from '@/components/admin/AdminData';
import { adminCard } from '@/components/admin/AdminStates';
import { roleAtLeast } from '@/components/admin/roles';
import { CopyableId, Select, StatusBadge } from '@/components/primitives';
import { ApiError, CredentialScopeInvalidation } from '@/lib/api';
import {
  claimQuizReview,
  decideQuizReview,
  isReviewId,
  moderationReasons,
  sendQuizModerationCommand,
  type ModerationDecision,
  type QuizModerationCommand,
} from './commands';

// View data from the staff detail read. This is deliberately independent of its wire shape.
export type InspectedQuiz = {
  reviewId: string;
  revisionId: string;
  credential: object;
  reviewState: string;
  claimState: string;
  canClaim: boolean;
  canDecide: boolean;
  question: string;
  options: readonly [string, string, string, string];
  correctOption: 1 | 2 | 3 | 4;
  explanation: string;
};

export type InspectedInterview = Pick<
  InspectedQuiz,
  'reviewId' | 'revisionId' | 'credential' | 'canClaim' | 'canDecide'
> & {
  title: string;
  statement: string;
  input_format: string;
  output_format: string;
  difficulty: string;
  track: string;
  companies: string[];
  time_limit: number;
  memory_limit: number;
};

const CHOICE_LETTERS = ['A', 'B', 'C', 'D'] as const;

export function QuizReviewPanel({
  review,
  onCommitted,
  onDenied,
  onConflict,
  inspectionCurrent = true,
}: {
  review: InspectedQuiz | InspectedInterview;
  onCommitted: (action: QuizModerationCommand['action']) => void;
  onDenied: () => void;
  onConflict?: () => void;
  inspectionCurrent?: boolean;
}) {
  const { user, notificationCredentials } = useAuth();
  const token = useSyncExternalStore(
    notificationCredentials.subscribe,
    notificationCredentials.capture,
    () => null,
  );
  if (
    !user ||
    !roleAtLeast(user.role, 'moderator') ||
    !isReviewId(review.reviewId) ||
    !isReviewId(review.revisionId)
  )
    return null;
  return (
    <Review
      key={JSON.stringify([user.id, user.role, review.reviewId, review.revisionId])}
      review={review}
      visible={token !== null && token === review.credential}
      onCommitted={onCommitted}
      onDenied={onDenied}
      onConflict={onConflict}
      inspectionCurrent={inspectionCurrent}
      credentials={notificationCredentials}
    />
  );
}

function Review({
  review,
  visible,
  onCommitted,
  onDenied,
  onConflict,
  inspectionCurrent,
  credentials,
}: {
  review: InspectedQuiz | InspectedInterview;
  onCommitted: (action: QuizModerationCommand['action']) => void;
  onDenied: () => void;
  onConflict?: () => void;
  inspectionCurrent: boolean;
  credentials: ReturnType<typeof useAuth>['notificationCredentials'];
  visible: boolean;
}) {
  const heading = useId();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const categoryId = useId();
  const active = useRef<CredentialScopeInvalidation | null>(null);
  const frozen = useRef<QuizModerationCommand | null>(null);
  const [pending, setPending] = useState(false);
  const [recovering, setRecovering] = useState(false);
  const [committed, setCommitted] = useState<QuizModerationCommand['action'] | null>(null);
  const [denied, setDenied] = useState(false);
  const [message, setMessage] = useState('');
  const [decision, setDecision] = useState<ModerationDecision['decision'] | ''>('');
  const [reasonCategory, setReasonCategory] = useState('');
  useLayoutEffect(() => () => active.current?.invalidate(), [review.credential, visible]);

  const reasonOptions = useMemo(
    () => [
      { value: '', label: 'Select a category', disabled: true },
      ...Object.entries(moderationReasons).map(([value, label]) => ({ value, label })),
    ],
    [],
  );

  async function send(command: QuizModerationCommand) {
    if (!visible || active.current || !credentials.isCurrent(review.credential)) return;
    const invalidation = new CredentialScopeInvalidation();
    headingRef.current?.focus();
    active.current = invalidation;
    frozen.current = command;
    const current = () =>
      active.current === invalidation &&
      !invalidation.signal.aborted &&
      credentials.isCurrent(review.credential);
    setMessage('');
    setPending(true);
    setRecovering(true);
    let confirmed = false;
    try {
      await sendQuizModerationCommand(command, {
        credentialScope: current,
        credentialInvalidation: invalidation,
      });
      if (!current()) return;
      frozen.current = null;
      setRecovering(false);
      setCommitted(command.action);
      confirmed = true;
    } catch (error) {
      if (!current()) return;
      if (error instanceof ApiError && [401, 403].includes(error.httpStatus)) {
        frozen.current = null;
        setDenied(true);
        onDenied();
      } else if (error instanceof ApiError && error.httpStatus === 400) {
        frozen.current = null;
        setRecovering(false);
        setMessage('The service rejected the request. Check the feedback and try again.');
      } else {
        setRecovering(true);
        if (error instanceof ApiError && [404, 409].includes(error.httpStatus)) onConflict?.();
        setMessage(
          'The service did not confirm the outcome. Retry the same command from this page.',
        );
      }
    } finally {
      if (active.current === invalidation) {
        active.current = null;
        setPending(false);
      }
    }
    if (confirmed) onCommitted(command.action);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!review.canDecide || frozen.current || pending || committed === 'decide' || !decision)
      return;
    const fields = new FormData(event.currentTarget);
    try {
      const choice: ModerationDecision =
        decision === 'approved'
          ? { decision }
          : decision === 'changes_requested'
            ? { decision, comment: String(fields.get('feedback') ?? '') }
            : {
                decision,
                reason: String(fields.get('feedback') ?? ''),
                reason_category: String(
                  fields.get('category') || reasonCategory,
                ) as keyof typeof moderationReasons,
              };
      void send(decideQuizReview(review.reviewId, choice));
    } catch (error) {
      setMessage(error instanceof Error ? error.message : 'Check the feedback and try again.');
    }
  }

  if (!visible) return null;
  if (denied)
    return (
      <p
        role="alert"
        style={{
          padding: '12px 16px',
          borderRadius: 10,
          background: 'var(--error-bg)',
          color: 'var(--error)',
          fontWeight: 600,
          fontSize: 13.5,
        }}
      >
        This review is no longer available to your session.
      </p>
    );

  if (!inspectionCurrent) {
    return recovering ? (
      <div style={{ ...adminCard, padding: 18, display: 'grid', gap: 12 }}>
        <p role="status" style={{ margin: 0, fontSize: 13.5, color: 'var(--text2)' }}>
          The current detail is unavailable. The original command can still be retried.
        </p>
        <div>
          <button
            type="button"
            className="ac-button ac-button-secondary"
            disabled={pending}
            onClick={() => {
              if (frozen.current) void send(frozen.current);
            }}
          >
            Retry same command
          </button>
        </div>
      </div>
    ) : null;
  }

  return (
    <section
      aria-labelledby={heading}
      style={{
        ...adminCard,
        padding: '20px 22px',
        overflowWrap: 'anywhere',
        display: 'grid',
        gap: 18,
      }}
    >
      <header
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'flex-start',
          justifyContent: 'space-between',
          gap: 12,
          paddingBottom: 14,
          borderBottom: '1px solid var(--border)',
        }}
      >
        <div style={{ minWidth: 0 }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}>
            <h2
              id={heading}
              ref={headingRef}
              tabIndex={-1}
              style={{ margin: 0, fontSize: 18, fontWeight: 720 }}
            >
              {'statement' in review ? review.title : 'Submitted Quiz'}
            </h2>
            {'statement' in review ? (
              <>
                <StatusBadge tone="info">
                  {review.track === 'beyond-leetcode' ? 'Beyond LeetCode' : 'DSA'}
                </StatusBadge>
                <DifficultyPill value={review.difficulty} />
                <StatusBadge tone="success">Reference passed</StatusBadge>
              </>
            ) : (
              <>
                <StatusBadge tone={review.reviewState === 'Pending' ? 'neutral' : 'info'} dot>
                  {review.reviewState}
                </StatusBadge>
                <StatusBadge tone={review.canDecide ? 'brand' : review.canClaim ? 'info' : 'warning'}>
                  {review.claimState}
                </StatusBadge>
              </>
            )}
          </div>
          <p style={{ margin: '6px 0 0', fontSize: 12, color: 'var(--text3)' }}>
            Revision <code style={{ fontFamily: 'var(--font-mono)' }}>{review.revisionId}</code>
          </p>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
          <CopyableId value={review.reviewId} prefix="Review" chars={8} />
        </div>
      </header>

      {'statement' in review ? (
        <div style={{ display: 'grid', gap: 14 }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, fontSize: 12.5, color: 'var(--text2)' }}>
            {review.companies.length > 0 && (
              <span>Companies: <strong>{review.companies.join(', ')}</strong></span>
            )}
            <span>· Time limit <strong>{review.time_limit} s</strong></span>
            <span>· Memory limit <strong>{review.memory_limit} MB</strong></span>
          </div>

          <div style={{ padding: '14px 16px', borderRadius: 10, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
            <div style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)', marginBottom: 6 }}>
              Problem Statement
            </div>
            <p style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 14, lineHeight: 1.62 }}>{review.statement}</p>
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 240px), 1fr))', gap: 12 }}>
            <div style={{ padding: '12px 14px', borderRadius: 9, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
              <h3 style={{ margin: '0 0 6px', fontSize: 12, fontWeight: 700, color: 'var(--text2)' }}>Input</h3>
              <p style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 13.5 }}>{review.input_format}</p>
            </div>
            <div style={{ padding: '12px 14px', borderRadius: 9, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
              <h3 style={{ margin: '0 0 6px', fontSize: 12, fontWeight: 700, color: 'var(--text2)' }}>Output</h3>
              <p style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 13.5 }}>{review.output_format}</p>
            </div>
          </div>

          {!review.canClaim && !review.canDecide && (
            <p style={{ margin: 0, fontSize: 13, color: 'var(--warn)', fontWeight: 600 }}>
              Claimed by another reviewer.
            </p>
          )}
        </div>
      ) : (
        <div style={{ display: 'grid', gap: 16 }}>
          <div
            style={{
              padding: '16px 18px',
              borderRadius: 10,
              background: 'var(--surface2)',
              border: '1px solid var(--border)',
            }}
          >
            <div style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em', color: 'var(--text3)', marginBottom: 6 }}>
              Question Prompt
            </div>
            <p style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 15.5, fontWeight: 650, lineHeight: 1.55, color: 'var(--text)' }}>
              {review.question}
            </p>
          </div>

          <div>
            <div style={{ fontSize: 11.5, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)', marginBottom: 8 }}>
              Answer Choices (Staff View)
            </div>
            <ol style={{ listStyle: 'none', margin: 0, padding: 0, display: 'grid', gap: 8 }}>
              {review.options.map((option, i) => {
                const isCorrect = i + 1 === review.correctOption;
                return (
                  <li
                    key={i}
                    style={{
                      display: 'flex',
                      alignItems: 'flex-start',
                      gap: 10,
                      padding: '11px 14px',
                      borderRadius: 9,
                      background: isCorrect ? 'var(--success-bg)' : 'var(--surface)',
                      border: `1px solid ${isCorrect ? 'rgba(34, 197, 94, 0.38)' : 'var(--border)'}`,
                      fontSize: 13.5,
                      lineHeight: 1.5,
                    }}
                  >
                    <span
                      aria-hidden="true"
                      style={{
                        width: 24,
                        height: 24,
                        borderRadius: 6,
                        background: isCorrect ? 'var(--success)' : 'var(--surface2)',
                        color: isCorrect ? '#fff' : 'var(--text2)',
                        fontSize: 12,
                        fontWeight: 700,
                        display: 'inline-flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        flexShrink: 0,
                        marginTop: 1,
                      }}
                    >
                      {CHOICE_LETTERS[i]}
                    </span>
                    <span style={{ whiteSpace: 'pre-wrap', flex: 1 }}>
                      {option}
                      {isCorrect && (
                        <strong style={{ color: 'var(--success)' }}> — Correct answer</strong>
                      )}
                    </span>
                  </li>
                );
              })}
            </ol>
          </div>

          <div
            style={{
              padding: '14px 16px',
              borderRadius: 10,
              background: 'var(--surface2)',
              border: '1px solid var(--border)',
            }}
          >
            <h3 style={{ margin: '0 0 6px', fontSize: 12, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text2)' }}>
              Explanation
            </h3>
            <p style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 13.5, lineHeight: 1.6, color: 'var(--text)' }}>
              {review.explanation}
            </p>
          </div>
        </div>
      )}

      {message && (
        <p
          role="alert"
          style={{
            margin: 0,
            padding: '10px 14px',
            borderRadius: 8,
            background: 'var(--error-bg)',
            border: '1px solid rgba(239, 68, 68, 0.32)',
            color: 'var(--error)',
            fontSize: 13,
            fontWeight: 600,
          }}
        >
          {message}
        </p>
      )}
      {pending && (
        <p role="status" style={{ margin: 0, fontSize: 13, color: 'var(--text2)' }}>
          Submitting moderation command…
        </p>
      )}
      {committed === 'claim' && (
        <p role="status" style={{ margin: 0, fontSize: 13, fontWeight: 600, color: 'var(--success)' }}>
          Claim confirmed.
        </p>
      )}
      {committed === 'decide' && (
        <p role="status" style={{ margin: 0, fontSize: 13, fontWeight: 600, color: 'var(--success)' }}>
          Decision confirmed.
        </p>
      )}

      {recovering && (
        <div>
          <button
            className="ac-button ac-button-primary"
            type="button"
            disabled={pending}
            onClick={() => {
              if (frozen.current) void send(frozen.current);
            }}
          >
            Retry same command
          </button>
        </div>
      )}

      {!recovering && !committed && review.canClaim && (
        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 12,
            padding: '12px 14px',
            borderRadius: 10,
            background: 'var(--accent-soft)',
            border: '1px solid var(--accent-soft2)',
          }}
        >
          <span style={{ fontSize: 13, color: 'var(--text)' }}>
            Claim this revision to lock independent ownership before recording a verdict.
          </span>
          <button
            className="ac-button ac-button-primary"
            type="button"
            disabled={pending}
            onClick={() => {
              if (!frozen.current) void send(claimQuizReview(review.reviewId));
            }}
          >
            Claim review
          </button>
        </div>
      )}

      {review.canDecide && committed !== 'decide' && (
        <form
          onSubmit={submit}
          aria-label="Review decision"
          style={{
            paddingTop: 14,
            borderTop: '1px solid var(--border)',
          }}
        >
          <fieldset
            disabled={pending || recovering}
            style={{
              border: 0,
              padding: 0,
              margin: 0,
              minWidth: 0,
              display: 'grid',
              gap: 14,
            }}
          >
            <legend style={{ fontSize: 13.5, fontWeight: 700, marginBottom: 4 }}>
              Review decision
            </legend>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 170px), 1fr))', gap: 8 }}>
              {(
                [
                  ['approved', 'Approve and publish', 'var(--success)'],
                  ['changes_requested', 'Request changes', 'var(--warn)'],
                  ['rejected', 'Reject', 'var(--error)'],
                ] as const
              ).map(([id, label, accent]) => {
                const activeChoice = decision === id;
                return (
                  <label
                    key={id}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 9,
                      minHeight: 44,
                      padding: '8px 12px',
                      borderRadius: 9,
                      border: `1px solid ${activeChoice ? accent : 'var(--border)'}`,
                      background: activeChoice ? 'var(--surface2)' : 'var(--surface)',
                      cursor: 'pointer',
                      fontSize: 13,
                      fontWeight: activeChoice ? 660 : 560,
                    }}
                  >
                    <input
                      type="radio"
                      name="decision"
                      value={id}
                      checked={activeChoice}
                      onChange={() => setDecision(id)}
                      required
                    />
                    {label}
                  </label>
                );
              })}
            </div>

            {decision === 'rejected' && (
              <div style={{ display: 'grid', gap: 6 }}>
                <label htmlFor={categoryId} style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>
                  Reason category
                </label>
                <Select
                  id={categoryId}
                  name="category"
                  ariaLabel="Reason category"
                  value={reasonCategory}
                  placeholder="Select a category"
                  options={reasonOptions}
                  onChange={setReasonCategory}
                />
              </div>
            )}

            {(decision === 'changes_requested' || decision === 'rejected') && (
              <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>
                {decision === 'rejected' ? 'Rejection reason' : 'Changes the author needs to make'}
                <textarea
                  className="ac-input"
                  name="feedback"
                  rows={4}
                  maxLength={16384}
                  required
                  placeholder={
                    decision === 'rejected'
                      ? 'Explain why this revision cannot be accepted…'
                      : 'Specify concrete edits the contributor should make…'
                  }
                  style={{ width: '100%' }}
                />
              </label>
            )}

            <div>
              <button className="ac-button ac-button-primary" type="submit" disabled={!decision}>
                Confirm decision
              </button>
            </div>
          </fieldset>
        </form>
      )}
    </section>
  );
}
