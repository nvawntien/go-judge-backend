'use client';

import {
  useLayoutEffect,
  useId,
  useRef,
  useState,
  useSyncExternalStore,
  type FormEvent,
} from 'react';
import { useAuth } from '@/components/AuthProvider';
import { roleAtLeast } from '@/components/admin/roles';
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
  const category = useId();
  const active = useRef<CredentialScopeInvalidation | null>(null);
  const frozen = useRef<QuizModerationCommand | null>(null);
  const [pending, setPending] = useState(false);
  const [recovering, setRecovering] = useState(false);
  const [committed, setCommitted] = useState<QuizModerationCommand['action'] | null>(null);
  const [denied, setDenied] = useState(false);
  const [message, setMessage] = useState('');
  const [decision, setDecision] = useState<ModerationDecision['decision'] | ''>('');
  useLayoutEffect(() => () => active.current?.invalidate(), [review.credential, visible]);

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
                  fields.get('category') ?? '',
                ) as keyof typeof moderationReasons,
              };
      void send(decideQuizReview(review.reviewId, choice));
    } catch (error) {
      setMessage(error instanceof Error ? error.message : 'Check the feedback and try again.');
    }
  }

  if (!visible) return null;
  if (denied) return <p role="alert">This review is no longer available to your session.</p>;

  if (!inspectionCurrent) {
    return recovering ? (
      <div>
        <p role="status">
          The current detail is unavailable. The original command can still be retried.
        </p>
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
    ) : null;
  }

  return (
    <section
      className="ac-panel ac-panel-section"
      aria-labelledby={heading}
      style={{ overflowWrap: 'anywhere' }}
    >
      <h2 id={heading} ref={headingRef} tabIndex={-1}>
        {'statement' in review ? review.title : 'Submitted Quiz'}
      </h2>
      {'statement' in review ? (
        <>
          <p>
            {review.track} · {review.difficulty} · {review.companies.join(', ')}
          </p>
          <p>
            Revision <code>{review.revisionId}</code> · Reference passed
          </p>
          <p>
            Time limit {review.time_limit} s · Memory limit {review.memory_limit} MB
          </p>
          <p style={{ whiteSpace: 'pre-wrap' }}>{review.statement}</p>
          <h3>Input</h3>
          <p style={{ whiteSpace: 'pre-wrap' }}>{review.input_format}</p>
          <h3>Output</h3>
          <p style={{ whiteSpace: 'pre-wrap' }}>{review.output_format}</p>
          {!review.canClaim && !review.canDecide && <p>Claimed by another reviewer.</p>}
        </>
      ) : (
        <>
          <p>
            {review.reviewState} · {review.claimState}
          </p>
          <p>
            Revision <code>{review.revisionId}</code>
          </p>
          <p style={{ whiteSpace: 'pre-wrap' }}>{review.question}</p>
          <ol>
            {review.options.map((option, i) => (
              <li key={i} style={{ whiteSpace: 'pre-wrap' }}>
                {option}
                {i + 1 === review.correctOption && <strong> — Correct answer</strong>}
              </li>
            ))}
          </ol>
          <h3>Explanation</h3>
          <p style={{ whiteSpace: 'pre-wrap' }}>{review.explanation}</p>
        </>
      )}
      {message && <p role="alert">{message}</p>}
      {pending && <p role="status">Submitting moderation command…</p>}
      {committed === 'claim' && <p role="status">Claim confirmed.</p>}
      {committed === 'decide' && <p role="status">Decision confirmed.</p>}
      {recovering && (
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
      )}
      {!recovering && !committed && review.canClaim && (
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
      )}
      {review.canDecide && committed !== 'decide' && (
        <form onSubmit={submit} aria-label="Review decision">
          <fieldset
            disabled={pending || recovering}
            style={{
              border: 0,
              padding: 0,
              margin: 0,
              minWidth: 0,
              display: 'grid',
              gap: 'var(--space-3)',
            }}
          >
            <legend>Review decision</legend>
            {(
              [
                ['approved', 'Approve and publish'],
                ['changes_requested', 'Request changes'],
                ['rejected', 'Reject'],
              ] as const
            ).map(([id, label]) => (
              <label
                key={id}
                style={{ display: 'flex', alignItems: 'center', gap: 8, minHeight: 44 }}
              >
                <input
                  type="radio"
                  name="decision"
                  value={id}
                  checked={decision === id}
                  onChange={() => setDecision(id)}
                  required
                />
                {label}
              </label>
            ))}
            {decision === 'rejected' && (
              <div>
                <label htmlFor={category}>Reason category</label>{' '}
                <select id={category} className="ac-input" name="category" defaultValue="" required>
                  <option value="" disabled>
                    Select a category
                  </option>
                  {Object.entries(moderationReasons).map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </div>
            )}
            {(decision === 'changes_requested' || decision === 'rejected') && (
              <label>
                {decision === 'rejected' ? 'Rejection reason' : 'Changes the author needs to make'}
                <textarea
                  className="ac-input"
                  name="feedback"
                  rows={4}
                  maxLength={16384}
                  required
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
