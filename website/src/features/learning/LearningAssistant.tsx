'use client';

import Link from 'next/link';
import {
  useEffect,
  useId,
  useRef,
  useState,
  useSyncExternalStore,
  type FormEvent,
  type KeyboardEvent,
} from 'react';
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
  type AssistantLockedLesson,
  type AssistantStatus,
} from './assistant';
import styles from './LearningAssistant.module.css';

// Each exchange is a separate single-turn request. The transcript lives only in
// this component's memory and is never sent back to the server.
type Exchange =
  | { id: number; kind: 'pending'; question: string }
  | { id: number; kind: 'answer'; question: string; answer: AssistantAnswer }
  | { id: number; kind: 'error'; question: string; message: string };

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
  const [open, setOpen] = useState(false);
  const [question, setQuestion] = useState('');
  const [exchanges, setExchanges] = useState<Exchange[]>([]);
  const inflight = useRef<CredentialScopeInvalidation | null>(null);
  const nextId = useRef(0);
  const launcherRef = useRef<HTMLButtonElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const logRef = useRef<HTMLDivElement>(null);
  const windowId = useId();
  const inputId = useId();
  const titleId = useId();
  const hintId = useId();

  useEffect(
    () => () => {
      inflight.current?.invalidate();
      inflight.current = null;
      setQuestion('');
      setExchanges([]);
      setOpen(false);
    },
    [token],
  );

  useEffect(() => {
    if (open) inputRef.current?.focus();
  }, [open]);

  useEffect(() => {
    const log = logRef.current;
    if (log) log.scrollTop = log.scrollHeight;
  }, [exchanges, open]);

  if (!user || !token) return null;

  const normalized = normalizeQuestion(question);
  const valid = questionValid(normalized);
  const pending = exchanges.some((e) => e.kind === 'pending');

  const settle = (id: number, next: Exchange) =>
    setExchanges((list) => list.map((e) => (e.id === id ? next : e)));

  const ask = async (text: string, retryId?: number) => {
    if (inflight.current) return;
    const invalidation = new CredentialScopeInvalidation();
    inflight.current = invalidation;
    const isCurrent = () => !invalidation.signal.aborted && credentials.isCurrent(token);
    const id = retryId ?? nextId.current++;
    const waiting: Exchange = { id, kind: 'pending', question: text };
    setExchanges((list) =>
      retryId === undefined ? [...list, waiting] : list.map((e) => (e.id === id ? waiting : e)),
    );
    try {
      const answer = await assistantApi.ask(text, {
        credentialScope: isCurrent,
        credentialInvalidation: invalidation,
      });
      if (isCurrent()) settle(id, { id, kind: 'answer', question: text, answer });
    } catch (error) {
      if (isCurrent())
        settle(id, { id, kind: 'error', question: text, message: assistantError(error) });
    } finally {
      if (inflight.current === invalidation) inflight.current = null;
    }
  };

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!valid || pending) return;
    setQuestion('');
    void ask(normalized);
  };

  const close = () => {
    setOpen(false);
    launcherRef.current?.focus();
  };

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === 'Escape') {
      event.stopPropagation();
      close();
    }
  };

  return (
    <>
      {open && (
        <section
          id={windowId}
          role="dialog"
          aria-modal="false"
          aria-labelledby={titleId}
          className={styles.window}
          onKeyDown={onKeyDown}
        >
          <header className={styles.header}>
            <div>
              <h2 id={titleId} className={styles.title}>
                Ask the learning assistant
              </h2>
              <p className={styles.subtitle}>Each question is answered on its own.</p>
            </div>
            <button
              type="button"
              className={styles.close}
              aria-label="Close learning assistant"
              onClick={close}
            >
              <CloseIcon size={16} />
            </button>
          </header>

          <div ref={logRef} className={styles.log} aria-live="polite">
            {exchanges.length === 0 && (
              <div className={`${styles.bubble} ${styles.bot}`}>
                <p>
                  Hi! Ask me about a concept and I&apos;ll point you to lessons and problems in this
                  library.
                </p>
              </div>
            )}
            {exchanges.map((exchange) => (
              <ExchangeView
                key={exchange.id}
                exchange={exchange}
                retry={() => void ask(exchange.question, exchange.id)}
                retryDisabled={pending}
              />
            ))}
          </div>

          <form className={styles.form} onSubmit={submit} aria-busy={pending}>
            <label htmlFor={inputId} className="ac-visually-hidden">
              Your question
            </label>
            <div className={styles.row}>
              <input
                ref={inputRef}
                id={inputId}
                className={`ac-input ${styles.input}`}
                type="text"
                value={question}
                aria-invalid={!!normalized && !valid}
                aria-describedby={hintId}
                autoComplete="off"
                placeholder="e.g. When should I use a hash map?"
                onChange={(e) => setQuestion(e.target.value)}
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
              className={`${styles.hint} ${normalized && !valid ? styles.hintInvalid : ''}`}
            >
              Ask in {ASSISTANT_QUESTION_MIN} to {ASSISTANT_QUESTION_MAX} characters. Answers link
              to lessons and problems in this library.
            </small>
          </form>
        </section>
      )}

      <button
        ref={launcherRef}
        type="button"
        className={styles.launcher}
        aria-label={open ? 'Close learning assistant' : 'Open learning assistant'}
        aria-expanded={open}
        aria-controls={open ? windowId : undefined}
        onClick={() => (open ? close() : setOpen(true))}
      >
        {open ? <CloseIcon size={22} /> : <ChatIcon size={24} />}
      </button>
    </>
  );
}

function ExchangeView({
  exchange,
  retry,
  retryDisabled,
}: {
  exchange: Exchange;
  retry: () => void;
  retryDisabled: boolean;
}) {
  return (
    <>
      <div className={`${styles.bubble} ${styles.user}`}>{exchange.question}</div>
      {exchange.kind === 'pending' && (
        <div className={`${styles.bubble} ${styles.bot}`} role="status">
          <span className={styles.pending}>
            <Spinner size={13} /> Looking through the library…
          </span>
        </div>
      )}
      {exchange.kind === 'error' && (
        <div className={`${styles.bubble} ${styles.bot}`} role="alert">
          <p className={styles.error}>{exchange.message}</p>
          <div>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              disabled={retryDisabled}
              onClick={retry}
            >
              Try again
            </button>
          </div>
        </div>
      )}
      {exchange.kind === 'answer' && <AnswerView answer={exchange.answer} />}
    </>
  );
}

function AnswerView({ answer }: { answer: AssistantAnswer }) {
  return (
    <div className={`${styles.bubble} ${styles.bot}`}>
      <h3 className={styles.status}>{HEADINGS[answer.status]}</h3>
      {answer.answer.trim() && <p>{answer.answer}</p>}
      <LinkList title="Lessons" items={answer.lessons} />
      <LinkList title="Problems" items={answer.problems} />
      <LockedList items={answer.lockedLessons} />
    </div>
  );
}

function LockedList({ items }: { items: AssistantLockedLesson[] }) {
  if (!items.length) return null;
  return (
    <div>
      <h4 className={styles.links}>Locked lessons that match</h4>
      <ul>
        {items.map((item) => (
          <li key={item.url} className={styles.locked}>
            <Link href={item.url}>{item.title}</Link> <span aria-label="locked">(locked)</span>
            {item.prerequisites.length > 0 && (
              <span className={styles.unlock}>
                {' '}
                Finish first:{' '}
                {item.prerequisites.map((p, i) => (
                  <span key={p.url}>
                    {i > 0 && ', '}
                    <Link href={p.url}>{p.title}</Link>
                  </span>
                ))}
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

function LinkList({ title, items }: { title: string; items: AssistantLink[] }) {
  if (!items.length) return null;
  return (
    <div>
      <h4 className={styles.links}>{title}</h4>
      <ul>
        {items.map((item) => (
          <li key={item.url}>
            <Link href={item.url}>{item.title}</Link>
          </li>
        ))}
      </ul>
    </div>
  );
}

function ChatIcon({ size }: { size: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.4A8 8 0 1 1 21 12Z" />
      <path d="M8.5 12h.01M12 12h.01M15.5 12h.01" />
    </svg>
  );
}

function CloseIcon({ size }: { size: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      aria-hidden="true"
    >
      <path d="M18 6 6 18M6 6l12 12" />
    </svg>
  );
}
