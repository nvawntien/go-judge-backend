'use client';

import Link from 'next/link';
import { useLayoutEffect, useRef, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { Icon } from '@/components/ui';
import { ApiError } from '@/lib/api';
import { quizApi, type QuizAnswer, type QuizClient, type QuizDetail, type QuizResult } from './api';
import styles from './QuizPractice.module.css';

type Props = { quizId: string; client?: QuizClient };

// This component uses real API operations; it supplies no fallback quiz or grade.
export function QuizPractice({ quizId, client = quizApi }: Props) {
  const { user, loading } = useAuth();
  // AuthProvider retires the old identity while login/logout reconciles cookies.
  // Unmount that practice state immediately, including same-account sign-in.
  if (loading)
    return (
      <p role="status" className={styles.statusPane}>
        Checking account…
      </p>
    );
  const accountId = user?.id || 'guest';
  return (
    <PracticeSession
      key={`${accountId}:${quizId}`}
      quizId={quizId}
      client={client}
      signedIn={Boolean(user?.id)}
    />
  );
}

const LETTERS = ['A', 'B', 'C', 'D', 'E', 'F'];

function PracticeSession({ quizId, client, signedIn }: Required<Props> & { signedIn: boolean }) {
  const [detail, setDetail] = useState<QuizDetail | null>(null);
  const [selection, setSelection] = useState<number | null>(null);
  const [attempt, setAttempt] = useState<QuizAnswer | null>(null);
  const [result, setResult] = useState<QuizResult | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const flight = useRef(false);
  const pending = useRef<QuizAnswer | null>(null);
  const submission = useRef<AbortController | null>(null);

  useLayoutEffect(() => {
    const controller = new AbortController();
    client.read(quizId, controller.signal, signedIn).then(
      (value) => {
        if (!controller.signal.aborted) {
          setDetail(value);
          setLoading(false);
        }
      },
      (cause: unknown) => {
        if (!controller.signal.aborted) {
          setError(
            cause instanceof ApiError && cause.httpStatus === 404
              ? 'This quiz is not available.'
              : 'The quiz could not be loaded. Please try again later.',
          );
          setLoading(false);
        }
      },
    );
    return () => {
      controller.abort();
      submission.current?.abort();
    };
  }, [client, quizId, signedIn]);

  async function submit() {
    if (!signedIn || !detail || selection === null || flight.current || result) return;
    flight.current = true;
    setSubmitting(true);
    setError('');
    const answer =
      pending.current ??
      ({
        quiz_attempt_id: crypto.randomUUID(),
        revision_id: detail.revision_id,
        selected_option: selection,
      } satisfies QuizAnswer);
    pending.current = answer;
    setAttempt(answer);
    const controller = new AbortController();
    submission.current = controller;
    try {
      const value = await client.answer(quizId, answer, controller.signal);
      if (!controller.signal.aborted) setResult(value);
    } catch (cause: unknown) {
      if (!controller.signal.aborted) {
        setError(
          cause instanceof ApiError && cause.httpStatus === 401
            ? 'Sign in to submit your answer, then retry.'
            : cause instanceof ApiError && cause.httpStatus === 409
              ? 'This quiz or answer attempt changed. Reload the quiz before answering again.'
              : cause instanceof ApiError && cause.httpStatus === 404
                ? 'This quiz is no longer available.'
                : 'Your answer could not be confirmed. Retry to check the same answer attempt.',
        );
      }
    } finally {
      flight.current = false;
      if (!controller.signal.aborted) setSubmitting(false);
    }
  }

  if (loading)
    return (
      <p role="status" className={styles.statusPane}>
        Loading quiz…
      </p>
    );
  if (!detail)
    return (
      <p role="alert" className={styles.alert}>
        {error}
      </p>
    );

  return (
    <section aria-label="Quiz practice" className={styles.card}>
      <div className={styles.metaRow}>
        <span className={styles.trackChip}>
          <Icon.ListChecks size={14} />
          {detail.track === 'dsa' ? 'DSA Assessment' : 'Beyond LeetCode Assessment'}
        </span>
        <span className="ac-tabular" style={{ fontSize: 12, color: 'var(--text3)' }}>
          Single-choice check · {detail.options.length} options
        </span>
      </div>

      <h1 className={styles.question}>{detail.question}</h1>

      <fieldset
        className={styles.fieldset}
        disabled={!signedIn || submitting || attempt !== null || result !== null}
      >
        <legend className={styles.legend}>Choose one answer</legend>
        {detail.options.map((text, index) => {
          const optNum = index + 1;
          const isSelected = selection === optNum;
          const isCorrect = result ? result.correct_option === optNum : false;
          const isWrong = result ? isSelected && !result.correct : false;
          return (
            <label
              key={index}
              className={styles.option}
              data-selected={isSelected || undefined}
              data-correct={isCorrect || undefined}
              data-wrong={isWrong || undefined}
            >
              <input
                type="radio"
                className={styles.radio}
                name={`quiz-${quizId}`}
                value={optNum}
                checked={isSelected}
                onChange={() => setSelection(optNum)}
              />
              <span className={styles.keycap} aria-hidden="true">
                {LETTERS[index] ?? optNum}
              </span>
              <span>{text}</span>
            </label>
          );
        })}
      </fieldset>

      <div className={styles.actions}>
        {!result && (
          <button
            type="button"
            className="ac-button ac-button-primary"
            disabled={!signedIn || selection === null || submitting}
            onClick={submit}
          >
            {submitting ? 'Checking answer…' : attempt ? 'Retry answer' : 'Submit answer'}
          </button>
        )}
        {!signedIn && (
          <p className={styles.signInHint}>
            <Link href={`/login?next=${encodeURIComponent(`/quizzes/${quizId}`)}`}>Sign in</Link> to
            answer this quiz.
          </p>
        )}
      </div>

      {error && (
        <p role="alert" className={styles.alert}>
          {error}
        </p>
      )}

      {result && (
        <section
          aria-label="Answer result"
          role="status"
          className={styles.resultBox}
          data-correct={result.correct}
        >
          <h2 className={styles.resultHeading}>
            {result.correct ? <Icon.Check size={18} /> : <Icon.Alert size={18} />}
            {result.correct ? 'Correct' : 'Incorrect'}
          </h2>
          <p className={styles.resultAnswer}>
            Correct answer: {detail.options[result.correct_option - 1]}
          </p>
          <p className={styles.explanation}>{result.explanation}</p>
        </section>
      )}
    </section>
  );
}
