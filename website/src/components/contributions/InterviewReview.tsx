'use client';

import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { adminCard } from '@/components/admin/AdminStates';
import { Select } from '@/components/primitives';
import { buttonStyles } from '@/components/ui';
import { apiRequest, ApiError, CredentialScopeInvalidation } from '@/lib/api';

export function InterviewReview({ problemId }: { problemId: number }) {
  const { user, notificationCredentials } = useAuth();
  if (!user) return null;
  return (
    <ReferenceForm key={user.id} problemId={problemId} credentials={notificationCredentials} />
  );
}

function ReferenceForm({
  problemId,
  credentials,
}: {
  problemId: number;
  credentials: ReturnType<typeof useAuth>['notificationCredentials'];
}) {
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const active = useRef<CredentialScopeInvalidation | null>(null);
  const [lang, setLang] = useState<'GO' | 'CPP' | 'PYTHON' | 'JAVA'>('GO');
  const command = useRef<{ command_id: string; language: string; source: string } | null>(null);
  const [pending, setPending] = useState(false);
  const [retry, setRetry] = useState(false);
  const [review, setReview] = useState('');
  const [error, setError] = useState('');
  useEffect(() => () => active.current?.invalidate(), []);
  useEffect(() => {
    if (!token) active.current?.invalidate();
  }, [token]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (active.current || !token || !credentials.isCurrent(token) || review) return;
    const form = event.currentTarget;
    if (!command.current) {
      const values = new FormData(form);
      const source = String(values.get('source') ?? '');
      if (!source.trim() || new TextEncoder().encode(source).length > 262144) {
        setError('Enter a reference program up to 256 KiB.');
        return;
      }
      command.current = {
        source,
        language: String(values.get('language')),
        command_id: crypto.randomUUID(),
      };
    }
    const attempt = new CredentialScopeInvalidation();
    active.current = attempt;
    const current = () =>
      active.current === attempt && credentials.isCurrent(token) && !attempt.signal.aborted;
    setPending(true);
    setError('');
    try {
      const data = await apiRequest<{ review_id: string }>(
        `/api/v1/admin/problems/${problemId}/reviews`,
        {
          method: 'POST',
          body: command.current,
          noRetry: true,
          credentialScope: current,
          credentialInvalidation: attempt,
        },
      );
      if (!current()) return;
      if (!data?.review_id) throw new Error();
      setReview(data.review_id);
      command.current = null;
      form.reset();
    } catch (e) {
      if (!current()) return;
      if (e instanceof ApiError && [400, 401, 403, 409].includes(e.httpStatus)) {
        command.current = null;
        setRetry(false);
        setError(
          e.httpStatus === 403
            ? 'You need an eligible account with five distinct accepted problems.'
            : e.httpStatus === 409
              ? 'Check the saved draft, company tag, package and existing reviews.'
              : 'Check your session and reference program.',
        );
      } else {
        setRetry(true);
        setError('Submission could not be confirmed. Retry this exact request.');
      }
    } finally {
      if (active.current === attempt) {
        active.current = null;
        setPending(false);
      }
    }
  }
  if (review) return <p role="status">Review {review} submitted. Judge verification is pending.</p>;
  return (
    <form style={{ ...adminCard, padding: 18, display: 'grid', gap: 12 }} onSubmit={submit}>
      <h2 style={{ margin: 0, fontSize: 15.5, fontWeight: 700 }}>Submit interview exercise</h2>
      <p style={{ margin: 0, fontSize: 13, color: 'var(--text2)', lineHeight: 1.55 }}>
        Save your changes first. Judge will check your private solution against the uploaded tests
        before staff review.
      </p>
      <div style={{ display: 'grid', gap: 6, maxWidth: 220 }}>
        <span style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>Language</span>
        <Select
          name="language"
          ariaLabel="Language"
          disabled={pending || retry}
          value={lang}
          options={[
            { value: 'GO', label: 'Go' },
            { value: 'CPP', label: 'C++' },
            { value: 'PYTHON', label: 'Python' },
            { value: 'JAVA', label: 'Java' },
          ]}
          onChange={setLang}
        />
      </div>
      <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>
        Reference solution
        <textarea
          required
          spellCheck={false}
          name="source"
          className="ac-input"
          readOnly={pending || retry}
          rows={9}
          style={{ display: 'block', width: '100%', fontFamily: 'var(--font-mono)', fontSize: 12.5 }}
        />
      </label>
      {error && <p role="alert" style={{ margin: 0, fontSize: 12.5, color: 'var(--error)', fontWeight: 600 }}>{error}</p>}
      <div>
        <button type="submit" disabled={pending || !token} style={buttonStyles.primary(36)}>
          {pending ? 'Submitting…' : retry ? 'Retry submission' : 'Submit for review'}
        </button>
      </div>
    </form>
  );
}
