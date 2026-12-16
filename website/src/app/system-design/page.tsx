'use client';

import Link from 'next/link';
import { useEffect, useState, useRef, useSyncExternalStore } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { apiRequest, ApiError, CredentialScopeInvalidation } from '@/lib/api';
import { Board, blank, type Drawing } from '@/features/learning/Board';

type Brief = {
  own?: boolean;
  id: string;
  title: string;
  prompt: string;
  reference?: string;
  rubric: string[];
  status: string;
  reason?: string;
};
type Answer = {
  id: string;
  challenge_id: string;
  drawing: Drawing;
  grade?: { scores: number[]; feedback: string };
};
type Page = {
  staff: boolean;
  can_propose: boolean;
  challenges: Brief[];
  answers: Answer[];
  next?: string;
};
type Command = Record<string, unknown>;
const url = '/api/v1/me/learning/designs';
const criteria = ['Capacity assumptions', 'Data model', 'Request flow', 'Resilience', 'Trade-offs'];
const primary = 'ac-button ac-button-primary';

export default function DesignPage() {
  const { user, loading } = useAuth();
  return (
    <AppShell maxWidth={1080}>
      <PageHeading
        title="System Design Studio"
        subtitle="Draw a system, explain your decisions and receive a human review."
      />
      <Link href="/library/design-studio">System Design roadmap</Link>
      {loading ? (
        <p>Loading session…</p>
      ) : user ? (
        <Workspace key={user.id} />
      ) : (
        <p>
          Sign in with Premium to open the whiteboard. <Link href="/login">Sign in</Link>
        </p>
      )}
    </AppShell>
  );
}
function Workspace() {
  const { notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const [result, setResult] = useState<{ scope: object; data: Page } | null>(null);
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
      const all: Page = { staff: false, can_propose: false, answers: [], challenges: [] };
      for (const view of ['challenges', 'answers']) {
        let after = '';
        do {
          const p: Page = await apiRequest<Page>(url, {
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
        choose((id) => id || (all.challenges.some((c) => c.id === requested) ? requested! : ''));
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
  async function save(command: Command) {
    if (!token || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    notify('');
    try {
      await apiRequest(url, {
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
  if (!data)
    return (
      <p role="status">
        {failed || 'Checking access…'}{' '}
        {failed && (
          <>
            <Link href="/membership">Membership</Link>{' '}
            <button onClick={() => refresh((r) => r + 1)}>Retry</button>
          </>
        )}
      </p>
    );
  const brief = data.challenges.find((c) => c.id === current);
  const answer = data.answers.find((a) => a.challenge_id === current);
  function fields(form: FormData) {
    return form.getAll('criterion').map(String);
  }
  function rubric(items: string[]) {
    return items.map((v, i) => (
      <p key={i}>
        <label>
          Criterion {i + 1} · 20 points{' '}
          <input
            name="criterion"
            required
            minLength={3}
            maxLength={180}
            defaultValue={v}
            size={38}
          />
        </label>
      </p>
    ));
  }
  return (
    <>
      <p>
        <button type="button" onClick={() => refresh((r) => r + 1)}>
          Refresh
        </button>{' '}
        ·{' '}
        <Link href="/contributions/quiz/new?track=beyond-leetcode">Contribute a Premium quiz</Link>
      </p>
      <p role="status">{message}</p>
      <fieldset disabled={busy}>
        <legend>Challenges</legend>
        {data.challenges.map((c) => (
          <button
            key={c.id}
            type="button"
            className={c.id === current ? primary : 'ac-button'}
            onClick={() => {
              if (c.id === current) return;
              if (
                (drawing.nodes.length || drawing.explanation) &&
                !confirm('Discard the unsent diagram?')
              )
                return;
              draw(blank);
              choose(c.id);
              notify('');
            }}
          >
            {c.title} · {c.status}
          </button>
        ))}
        {brief && (
          <article key={brief.id}>
            <h2>{brief.title}</h2>
            <p>{brief.prompt}</p>
            {data.staff && <small>Practice ID · {brief.id}</small>}
            {brief.reference && <p>Reference answer · {brief.reference}</p>}
            {brief.reason && <p>Review feedback · {brief.reason}</p>}
            {brief.status === 'pending' && data.staff && !brief.own ? (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  void save({
                    action: 'approve',
                    id: brief.id,
                    rubric: fields(new FormData(e.currentTarget)),
                  });
                }}
              >
                <h3>Finalize rubric</h3>
                {rubric(brief.rubric)}
                <button className={primary}>Approve and publish</button>
                <button
                  type="button"
                  onClick={() => {
                    const reason = prompt('Reason for rejection (minimum five characters)');
                    if (reason) void save({ action: 'reject', id: brief.id, reason });
                  }}
                >
                  Reject
                </button>
              </form>
            ) : (
              <>
                <h3>Rubric · 20 points each</h3>
                <ol>
                  {brief.rubric.map((c) => (
                    <li key={c}>{c}</li>
                  ))}
                </ol>
              </>
            )}
            {!data.staff && !brief.own && brief.status === 'published' && !answer && (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  void save({
                    action: 'submit',
                    id: stableId(brief.id),
                    challenge_id: brief.id,
                    drawing,
                  });
                }}
              >
                <Board value={drawing} onChange={draw} />
                <p>
                  One final submission per challenge. Explain your decisions in at least 20
                  characters.
                </p>
                <button
                  className={primary}
                  disabled={drawing.nodes.length < 2 || drawing.edges.length === 0}
                >
                  Submit for grading
                </button>
              </form>
            )}
          </article>
        )}
      </fieldset>
      <h2>{data.staff ? 'Waiting for a grade' : 'My submissions and feedback'}</h2>
      {!data.answers.length && <p>No submissions yet.</p>}
      {data.answers.map((a) => {
        const p = data.challenges.find((c) => c.id === a.challenge_id);
        if (!p) return null;
        return (
          <details key={a.id} open={a.challenge_id === current}>
            <summary>
              {p.title} ·{' '}
              {a.grade
                ? 'Graded · ' + a.grade.scores.reduce((s, v) => s + v, 0) + ' / 100 XP'
                : 'Awaiting review'}
            </summary>
            <Board value={a.drawing} />
            {a.grade ? (
              <>
                <ol>
                  {p.rubric.map((c, i) => (
                    <li key={c}>
                      {c} · {a.grade!.scores[i]} / 20
                    </li>
                  ))}
                </ol>
                <p>{a.grade.feedback}</p>
              </>
            ) : (
              data.staff && (
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    const values = new FormData(e.currentTarget);
                    void save({
                      action: 'grade',
                      id: a.id,
                      grade: {
                        scores: values.getAll('points').map(Number),
                        feedback: values.get('feedback'),
                      },
                    });
                  }}
                >
                  <p>{p.prompt}</p>
                  <p>Reference · {p.reference}</p>
                  {p.rubric.map((c) => (
                    <p key={c}>
                      <label>
                        {c} <input required type="number" min={0} max={20} name="points" /> / 20
                      </label>
                    </p>
                  ))}
                  <label>
                    Feedback
                    <textarea required minLength={10} maxLength={2000} name="feedback" />
                  </label>
                  <button disabled={busy} className={primary}>
                    Publish final grade
                  </button>
                </form>
              )
            )}
          </details>
        );
      })}
      {data.can_propose ? (
        <details>
          <summary>Propose a challenge</summary>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget);
              const proposal = {
                title: f.get('title'),
                prompt: f.get('prompt'),
                reference: f.get('reference'),
                rubric: fields(f),
              };
              void save({
                action: 'propose',
                id: stableId(JSON.stringify(proposal)),
                brief: proposal,
              });
            }}
          >
            <p>
              <label>
                Title <input required minLength={4} maxLength={100} name="title" />
              </label>
            </p>
            <p>
              <label>
                Prompt <textarea required minLength={30} maxLength={4000} name="prompt" />
              </label>
            </p>
            <p>
              <label>
                Reference answer{' '}
                <textarea required minLength={30} maxLength={4000} name="reference" />
              </label>
            </p>
            {rubric(criteria)}
            <button disabled={busy} className={primary}>
              Send for review
            </button>
          </form>
        </details>
      ) : (
        <p>
          To propose challenges, solve five distinct coding problems and keep fewer than three
          designs under review.
        </p>
      )}
    </>
  );
}
