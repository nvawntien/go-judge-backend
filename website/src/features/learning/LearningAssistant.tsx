'use client';

import Link from 'next/link';
import { useEffect, useId, useRef, useState, useSyncExternalStore, type FormEvent } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { Spinner } from '@/components/ui';
import { CredentialScopeInvalidation } from '@/lib/api';
import {
  ASSISTANT_QUESTION_MAX,
  ASSISTANT_QUESTION_MIN,
  assistantApi,
  assistantError,
  normalizeQuestion,
  questionValid,
  type AssistantAnswer,
  type AssistantLink,
  type AssistantStatus,
} from './assistant';

type Outcome =
  | { kind: 'pending'; question: string }
  | { kind: 'answer'; question: string; answer: AssistantAnswer }
  | { kind: 'error'; question: string; message: string };

const HEADINGS: Record<AssistantStatus, string> = {
  answered: 'Answer',
  fallback: 'Search results',
  no_match: 'No match found',
  refused: 'Cannot answer this question',
};

export function LearningAssistant() {
  if (process.env.NEXT_PUBLIC_AI_ENABLED !== 'true') return null;
  return <LearningAssistantSession />;
}

function LearningAssistantSession() {
  const { user, notificationCredentials: credentials } = useAuth();
  const credential = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const token = user ? credential : null;
  const [question, setQuestion] = useState('');
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const inflight = useRef<CredentialScopeInvalidation | null>(null);
  const inputId = useId();
  const labelId = useId();
  const hintId = useId();

  useEffect(
    () => () => {
      inflight.current?.invalidate();
      inflight.current = null;
      setQuestion('');
      setOutcome(null);
    },
    [token],
  );

  if (!user || !token) return null;

  const normalized = normalizeQuestion(question);
  const valid = questionValid(normalized);
  const pending = outcome?.kind === 'pending';
  const ask = async (text: string) => {
    if (inflight.current) return;
    const invalidation = new CredentialScopeInvalidation();
    inflight.current = invalidation;
    const isCurrent = () => !invalidation.signal.aborted && credentials.isCurrent(token);
    setOutcome({ kind: 'pending', question: text });
    try {
      const answer = await assistantApi.ask(text, {
        credentialScope: isCurrent,
        credentialInvalidation: invalidation,
      });
      if (isCurrent()) setOutcome({ kind: 'answer', question: text, answer });
    } catch (error) {
      if (isCurrent()) setOutcome({ kind: 'error', question: text, message: assistantError(error) });
    } finally {
      if (inflight.current === invalidation) inflight.current = null;
    }
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (valid) void ask(normalized);
  };

  return (
    <section className="ac-panel" style={{ padding: 20, minWidth: 0 }} aria-labelledby={labelId}>
      <form onSubmit={submit} aria-busy={pending} style={{ display: 'grid', gap: 8 }}>
        <label id={labelId} htmlFor={inputId} style={{ fontWeight: 650 }}>
          Ask the learning assistant
        </label>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
          <input
            id={inputId}
            className="ac-input"
            type="text"
            value={question}
            readOnly={pending}
            aria-invalid={!!normalized && !valid}
            aria-describedby={hintId}
            autoComplete="off"
            placeholder="e.g. When should I use a hash map?"
            onChange={(e) => setQuestion(e.target.value)}
            style={{ flex: '1 1 240px', minWidth: 0, padding: '0 12px' }}
          />
          <button
            type="submit"
            className="ac-button ac-button-primary"
            disabled={pending || !valid}
          >
            {pending ? (
              <>
                <Spinner size={13} color="currentColor" /> Asking…
              </>
            ) : (
              'Ask'
            )}
          </button>
        </div>
        <small
          id={hintId}
          style={{ color: normalized && !valid ? 'var(--error)' : 'var(--text3)' }}
        >
          Ask in {ASSISTANT_QUESTION_MIN} to {ASSISTANT_QUESTION_MAX} characters. Answers link to
          lessons and problems in this library.
        </small>
      </form>
      <div aria-live="polite" style={{ marginTop: outcome ? 16 : 0 }}>
        {outcome?.kind === 'pending' && <p role="status">Looking through the library…</p>}
        {outcome?.kind === 'error' && (
          <div role="alert" style={{ display: 'grid', gap: 8, justifyItems: 'start' }}>
            <p style={{ margin: 0, color: 'var(--error)' }}>{outcome.message}</p>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              onClick={() => void ask(outcome.question)}
            >
              Try again
            </button>
          </div>
        )}
        {outcome?.kind === 'answer' && <AnswerView answer={outcome.answer} />}
      </div>
    </section>
  );
}

function AnswerView({ answer }: { answer: AssistantAnswer }) {
  return (
    <div style={{ display: 'grid', gap: 12, overflowWrap: 'anywhere' }}>
      <h2 style={{ margin: 0, fontSize: 16 }}>{HEADINGS[answer.status]}</h2>
      {answer.answer.trim() && <p style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{answer.answer}</p>}
      <LinkList title="Lessons" items={answer.lessons} />
      <LinkList title="Problems" items={answer.problems} />
    </div>
  );
}

function LinkList({ title, items }: { title: string; items: AssistantLink[] }) {
  if (!items.length) return null;
  return (
    <div>
      <h3 style={{ margin: '0 0 4px', fontSize: 14 }}>{title}</h3>
      <ul style={{ margin: 0, paddingLeft: 20 }}>
        {items.map((item) => (
          <li key={item.url}>
            <Link href={item.url}>{item.title}</Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
