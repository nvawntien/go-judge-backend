'use client';

import Link from 'next/link';
import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from 'react';
import { PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { firstQuizDraft, newQuizReview, quizAuthoringApi } from '@/features/quizzes/authoring';
import { ApiError, CredentialScopeInvalidation } from '@/lib/api';

export default function NewQuizPage() {
  const { user, notificationCredentials } = useAuth();
  return user ? <QuizForm key={user.id} credentials={notificationCredentials} /> : null;
}

function QuizForm({
  credentials,
}: {
  credentials: ReturnType<typeof useAuth>['notificationCredentials'];
}) {
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const draft = useRef<ReturnType<typeof firstQuizDraft> | null>(null);
  const review = useRef<ReturnType<typeof newQuizReview> | null>(null);
  const active = useRef<CredentialScopeInvalidation | null>(null);
  const [pending, setPending] = useState(false);
  const [frozen, setFrozen] = useState(false);
  const [draftSaved, setDraftSaved] = useState(false);
  const [reviewId, setReviewId] = useState('');
  const [error, setError] = useState('');
  const [denied, setDenied] = useState(false);
  const trackField = useRef<HTMLSelectElement>(null);
  useEffect(() => {
    if (
      trackField.current &&
      new URLSearchParams(location.search).get('track') === 'beyond-leetcode'
    ) {
      trackField.current.value = 'beyond-leetcode';
    }
  }, []);

  useEffect(() => () => active.current?.invalidate(), []);
  useEffect(() => {
    if (!token) active.current?.invalidate();
  }, [token]);

  async function run(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (active.current || reviewId || !token || !credentials.isCurrent(token)) return;
    if (!draft.current) {
      const fields = new FormData(e.currentTarget);
      const track = fields.get('track');
      if (track !== 'dsa' && track !== 'beyond-leetcode') {
        setError('Choose a supported track.');
        return;
      }
      const question = String(fields.get('question') ?? '').trim();
      const explanation = String(fields.get('explanation') ?? '').trim();
      const options = fields.getAll('option').map((value) => String(value).trim());
      if (
        !question ||
        !explanation ||
        options.some((value) => !value) ||
        new Set(options).size !== 4
      ) {
        setError('Enter a question, four distinct answers and an explanation.');
        return;
      }
      draft.current = firstQuizDraft({
        track,
        question,
        explanation,
        options,
        correct_option: Number(fields.get('correct')),
      });
      setFrozen(true);
    }
    const attempt = new CredentialScopeInvalidation();
    active.current = attempt;
    const isCurrent = () =>
      active.current === attempt && credentials.isCurrent(token) && !attempt.signal.aborted;
    const scope = { credentialScope: isCurrent, credentialInvalidation: attempt };
    setError('');
    setPending(true);
    try {
      if (draftSaved) {
        review.current ??= newQuizReview(draft.current.body.revision_id);
        const id = await quizAuthoringApi.submit(draft.current.quizId, review.current, scope);
        if (isCurrent()) setReviewId(id);
      } else {
        await quizAuthoringApi.save(draft.current, scope);
        if (isCurrent()) setDraftSaved(true);
      }
    } catch (cause) {
      if (!isCurrent()) return;
      if (cause instanceof ApiError && [401, 403].includes(cause.httpStatus)) {
        draft.current = null;
        review.current = null;
        setDenied(true);
      } else if (cause instanceof ApiError && cause.httpStatus === 400 && !draftSaved) {
        draft.current = null;
        setFrozen(false);
        setError('The service rejected this draft. Check the question, answers and explanation.');
      } else if (cause instanceof ApiError && cause.httpStatus === 409) {
        setError(
          'The service reported a conflict. The review may already exist or admission may be limited. Keep this page open to retry the same request.',
        );
      } else {
        setError(
          'The service could not confirm the operation. Retry from this page to keep the same request.',
        );
      }
    } finally {
      if (active.current === attempt) {
        active.current = null;
        setPending(false);
      }
    }
  }

  return (
    <>
      <PageHeading
        title="New Quiz"
        subtitle="Write four answers, identify the correct one, then save and submit for review."
      />
      {denied ? (
        <p role="alert">
          Your session cannot author this Quiz. Sign in with an authorized account.
        </p>
      ) : (
        <form
          onSubmit={run}
          className="ac-panel"
          hidden={!token}
          style={{ padding: 'var(--space-5)', maxWidth: 740 }}
        >
          <fieldset
            disabled={frozen || pending}
            style={{
              display: 'grid',
              gap: 'var(--space-3)',
              border: 0,
              padding: 0,
              margin: 0,
              minWidth: 0,
            }}
          >
            <legend>Quiz content</legend>
            <label style={{ display: 'grid', gap: 6, fontSize: 13, fontWeight: 600, color: 'var(--text2)' }}>
              Track
              <select ref={trackField} className="ac-select" name="track" defaultValue="dsa" style={{ width: '100%' }}>
                <option value="dsa">Algorithms & DSA</option>
                <option value="beyond-leetcode">Beyond LeetCode (Premium)</option>
              </select>
            </label>
            <label>
              Question{' '}
              <textarea
                className="ac-input"
                name="question"
                required
                maxLength={16384}
                rows={4}
                style={{ width: '100%' }}
              />
            </label>
            {[1, 2, 3, 4].map((n) => (
              <label key={n}>
                Answer {n}{' '}
                <input
                  className="ac-input"
                  name="option"
                  required
                  maxLength={4096}
                  style={{ width: '100%' }}
                />
              </label>
            ))}
            <div style={{ display: 'grid', gap: 6 }}>
              <label htmlFor="quiz-correct-answer" style={{ fontSize: 13, fontWeight: 600, color: 'var(--text2)' }}>
                Correct answer
              </label>
              <select
                id="quiz-correct-answer"
                className="ac-select"
                name="correct"
                required
                defaultValue=""
                style={{ width: '100%' }}
              >
                <option value="" disabled>
                  Choose an answer
                </option>
                {[1, 2, 3, 4].map((n) => (
                  <option key={n} value={n}>
                    Answer {n}
                  </option>
                ))}
              </select>
            </div>
            <label>
              Explanation{' '}
              <textarea
                className="ac-input"
                name="explanation"
                required
                maxLength={65536}
                rows={4}
                style={{ width: '100%' }}
              />
            </label>
          </fieldset>
          {error && <p role="alert">{error}</p>}
          {draftSaved && !reviewId && (
            <p role="status">Draft saved. Submit it to run the required checks.</p>
          )}
          {reviewId && (
            <p role="status">
              Review submitted. Reference{' '}
              <code style={{ overflowWrap: 'anywhere' }}>{reviewId}</code>.
            </p>
          )}
          {!reviewId && (
            <p>
              <button className="ac-button ac-button-primary" type="submit" disabled={pending}>
                {pending
                  ? draftSaved
                    ? 'Submitting…'
                    : 'Saving…'
                  : error && frozen
                    ? 'Retry same request'
                    : draftSaved
                      ? 'Submit for review'
                      : 'Save draft'}
              </button>
            </p>
          )}
          <Link href="/contributions">Back to contributions</Link>
        </form>
      )}
      {!token && !denied && <p role="status">Verifying your session…</p>}
    </>
  );
}
