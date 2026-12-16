'use client';

import { SkillTree } from './SkillTree';
import Link from 'next/link';
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { RichText } from '@/components/RichText';
import { EmptyState, ErrorState } from '@/components/ui';
import { CredentialScopeInvalidation, problemApi } from '@/lib/api';
import type { Me } from '@/lib/types';
import {
  learningApi,
  learningError,
  type CatalogPage,
  type LearningNode,
  type Roadmap,
} from './api';

const roadmapHref = (id: string) => `/library/${encodeURIComponent(id)}`;
const nodeHref = (id: string, node: string) =>
  `${roadmapHref(id)}/nodes/${encodeURIComponent(node)}`;
type View = { id?: string; nodeId?: string; continuing?: boolean };
type Result = {
  catalog?: CatalogPage;
  roadmap?: Roadmap;
  node?: LearningNode;
  continued?: Roadmap[];
};

export function LearningJourney({ id, nodeId }: View) {
  const { user, loading } = useAuth();
  return (
    <AppShell maxWidth={1000}>
      <PageHeading
        title="Learning Library"
        subtitle="Explore roadmaps, read lessons and continue your progress."
      />
      {!id && (
        <p>
          <Link href="/system-design">System Design Studio · Whiteboard and feedback</Link>
        </p>
      )}
      {loading ? (
        <p role="status">Loading session…</p>
      ) : (
        <LearningView
          key={JSON.stringify([user?.id, user?.role, id, nodeId])}
          user={user}
          id={id}
          nodeId={nodeId}
        />
      )}
    </AppShell>
  );
}

export function ContinueLearning() {
  const { user, loading } = useAuth();
  if (loading || !user) return null;
  return (
    <section className="ac-panel" style={{ padding: 20 }} aria-label="Continue Learning">
      <h2>Continue Learning</h2>
      <LearningView key={`${user.id}:${user.role}`} user={user} continuing />
    </section>
  );
}

function RoadmapCards({ items }: { items: Roadmap[] }) {
  return (
    <div style={{ display: 'grid', gap: 16 }}>
      {items.map((item) => (
        <article className="ac-panel" key={item.id} style={{ padding: 20, minWidth: 0 }}>
          <h2>
            <Link href={roadmapHref(item.id)}>{item.title}</Link>
          </h2>
          <p>
            {item.track === 'dsa'
              ? 'DSA'
              : item.track === 'system-design'
                ? 'System Design'
                : 'Beyond LeetCode'}{' '}
            · {item.completed} / {item.total} nodes complete
          </p>
          <p>
            {item.nodes
              .slice(0, 3)
              .map((n) => n.title)
              .join(' · ')}
            {item.nodes.length > 3 ? ' …' : ''}
          </p>
          <p>
            {item.nodes.reduce((sum, n) => sum + n.total_practice, 0)} practice activities ·{' '}
            {item.nodes.some((n) => n.prerequisites.length > 1)
              ? 'Multiple prerequisites'
              : 'Step by step'}
          </p>
          {item.access !== 'full' && (
            <p>
              Membership required for full access. <Link href="/membership">View membership</Link>
            </p>
          )}
          {item.next && (
            <Link className="ac-button ac-button-primary" href={nodeHref(item.id, item.next.id)}>
              Continue: {item.next.title}
            </Link>
          )}
          {!item.next && item.completed === item.total && <p>All nodes complete.</p>}
        </article>
      ))}
    </div>
  );
}

// Learning keeps stable owner IDs. Resolve slugs only from visible entries in the roadmap track.
function PracticeLinks({
  items,
  track,
}: {
  track: Roadmap['track'];
  items: NonNullable<LearningNode['content']>['practice'];
}) {
  const [links, setLinks] = useState<Map<string, { slug: string; title: string }> | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    const wanted = new Set(
      items
        .filter(
          (item) =>
            item.kind === 'problem' && Number.isSafeInteger(Number(item.id)) && Number(item.id) > 0,
        )
        .map((item) => item.id),
    );
    const found = new Map<string, { slug: string; title: string }>();
    async function resolve() {
      for (let page = 1; wanted.size > 0 && !controller.signal.aborted; page++) {
        if (track === 'system-design') break;
        const result = await problemApi.list({ page, limit: 50, track }, controller.signal);
        for (const problem of result.items) {
          if (problem.track === track && wanted.delete(String(problem.id)))
            found.set(String(problem.id), problem);
        }
        if (
          !result.items.length ||
          result.page !== page ||
          result.limit < 1 ||
          page * result.limit >= result.total
        )
          break;
      }
    }
    void resolve()
      .catch(() => {})
      .finally(() => {
        if (!controller.signal.aborted) setLinks(found);
      });
    return () => controller.abort();
  }, [items, track]);
  return (
    <ul>
      {items.map((item) => {
        if (item.kind === 'design')
          return (
            <li key={'design:' + item.id}>
              <Link href={'/system-design?challenge=' + encodeURIComponent(item.id)}>
                Open whiteboard
              </Link>
            </li>
          );
        const problem = links?.get(item.id);
        const quiz = item.kind === 'quiz';
        const href = quiz
          ? '/quizzes/' + encodeURIComponent(item.id)
          : problem
            ? '/problems/' + encodeURIComponent(problem.slug)
            : null;
        return (
          <li key={item.kind + ':' + item.id}>
            {href ? (
              <Link href={href} target="_blank" rel="noopener noreferrer">
                {quiz ? 'Take quiz' : 'Solve ' + problem?.title}
              </Link>
            ) : links ? (
              'Problem: ' + item.id + ' (unavailable)'
            ) : (
              'Finding problem…'
            )}
          </li>
        );
      })}
    </ul>
  );
}

function LearningView({ user, id, nodeId, continuing }: View & { user: Me | null }) {
  const { notificationCredentials: credentials } = useAuth();
  const credential = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const token = user ? credential : null;
  const [track, setTrack] = useState('');
  const [cursors, setCursors] = useState(['']);
  const after = cursors[cursors.length - 1];
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<{ scope: object; data: Result } | null>(null);
  const [error, setError] = useState<{ scope: object; message: string } | null>(null);
  const [pending, setPending] = useState(false);
  useEffect(() => {
    if (!user || !id) return;
    const refresh = () => {
      if (!pending) setRetry((n) => n + 1);
    };
    window.addEventListener('focus', refresh);
    return () => window.removeEventListener('focus', refresh);
  }, [user, id, pending]);
  const scope = useMemo(
    () => ({ user, token, id, nodeId, continuing, track, after, retry }),
    [user, token, id, nodeId, continuing, track, after, retry],
  );
  const current = useRef(scope);
  current.current = scope;
  const mutation = useRef<CredentialScopeInvalidation | null>(null);
  useEffect(() => {
    if (user && !token) return;
    let active = true;
    const controller = new AbortController();
    const invalidation = new CredentialScopeInvalidation();
    const isCurrent = () =>
      active && current.current === scope && (!user || (!!token && credentials.isCurrent(token)));
    const options = user
      ? { credentialScope: isCurrent, credentialInvalidation: invalidation }
      : { signal: controller.signal };
    setResult(null);
    setError(null);
    setPending(false);
    const load = async (): Promise<Result> => {
      if (continuing) return { continued: await learningApi.continue(options) };
      if (!id) return { catalog: await learningApi.catalog(!!user, track, after, options) };
      const roadmap = await learningApi.roadmap(!!user, id, options);
      if (!isCurrent()) return {};
      if (!nodeId) return { roadmap };
      return { roadmap, node: await learningApi.node(!!user, id, nodeId, options) };
    };
    void load().then(
      (data) => {
        if (isCurrent()) setResult({ scope, data });
      },
      (error) => {
        if (isCurrent()) setError({ scope, message: learningError(error) });
      },
    );
    return () => {
      active = false;
      invalidation.invalidate();
      controller.abort();
      mutation.current?.invalidate();
      mutation.current = null;
    };
  }, [scope, user, token, credentials, id, nodeId, continuing, track, after]);

  const data = result?.scope === scope ? result.data : null;
  const message = error?.scope === scope ? error.message : null;
  const reload = () => {
    setResult(null);
    setRetry((n) => n + 1);
  };
  const mutate = async (action: 'follow' | 'reading') => {
    if (!user || !id || !data?.roadmap || mutation.current || pending) return;
    const invalidation = new CredentialScopeInvalidation();
    mutation.current = invalidation;
    const isCurrent = () =>
      current.current === scope &&
      !invalidation.signal.aborted &&
      !!token &&
      credentials.isCurrent(token);
    const options = { credentialScope: isCurrent, credentialInvalidation: invalidation };
    setPending(true);
    setError(null);
    try {
      if (action === 'follow') await learningApi.follow(id, !data.roadmap.followed, options);
      else if (nodeId && data.node?.content && data.node.eligible && !data.node.locked)
        await learningApi.reading(id, nodeId, options);
      else return;
      if (isCurrent()) reload();
    } catch (error) {
      if (isCurrent()) {
        setResult(null);
        setError({ scope, message: learningError(error) });
      }
    } finally {
      if (mutation.current === invalidation) {
        mutation.current = null;
        setPending(false);
      }
    }
  };
  const roadmap = data?.roadmap,
    node = data?.node;
  if (user && !token) return <p role="status">Checking current session…</p>;
  return (
    <div style={{ display: 'grid', gap: 20, overflowWrap: 'anywhere' }}>
      {!continuing && (
        <nav aria-label="Learning navigation">
          <Link href="/library">Library</Link>
          {id && (
            <>
              {' '}
              / <Link href={roadmapHref(id)}>Roadmap</Link>
            </>
          )}
        </nav>
      )}
      {!id && !continuing && (
        <label>
          Track{' '}
          <select
            value={track}
            onChange={(e) => {
              setTrack(e.target.value);
              setCursors(['']);
            }}
          >
            <option value="">All tracks</option>
            <option value="dsa">DSA</option>
            <option value="beyond-leetcode">Beyond LeetCode</option>
            <option value="system-design">System Design</option>
          </select>
        </label>
      )}
      {message && <ErrorState title="Learning unavailable" detail={message} onRetry={reload} />}
      {!data && !message && <p role="status">Loading learning…</p>}
      {data?.catalog && (
        <>
          {data.catalog.items.length ? (
            <RoadmapCards items={data.catalog.items} />
          ) : (
            <EmptyState title="No roadmaps" description="Published roadmaps will appear here." />
          )}
          <nav aria-label="Catalog pages" style={{ display: 'flex', gap: 12 }}>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              disabled={cursors.length === 1}
              onClick={() => setCursors((v) => v.slice(0, -1))}
            >
              Previous
            </button>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              disabled={!data.catalog.next_cursor || cursors.includes(data.catalog.next_cursor)}
              onClick={() => setCursors((v) => [...v, data.catalog!.next_cursor])}
            >
              Next
            </button>
          </nav>
        </>
      )}
      {data?.continued && (
        <>
          {data.continued.length ? (
            <RoadmapCards items={data.continued} />
          ) : (
            <EmptyState
              title="No followed roadmaps"
              description="Follow a roadmap in the Library to continue here."
            />
          )}
          <Link href="/library">Browse Library</Link>
        </>
      )}
      {roadmap && (
        <>
          <h2>{roadmap.title}</h2>
          <p>
            {roadmap.completed} / {roadmap.total} nodes complete
          </p>
          {roadmap.access !== 'full' && (
            <p>
              Full reading access requires membership.{' '}
              <Link href="/membership">View membership</Link>
            </p>
          )}
          {!user ? (
            <Link
              href={`/login?next=${encodeURIComponent(nodeId ? nodeHref(id!, nodeId) : roadmapHref(id!))}`}
            >
              Sign in to save progress
            </Link>
          ) : (
            <button
              type="button"
              className="ac-button ac-button-secondary"
              disabled={pending || (!roadmap.followed && roadmap.access !== 'full')}
              onClick={() => void mutate('follow')}
            >
              {pending ? 'Saving…' : roadmap.followed ? 'Unfollow roadmap' : 'Follow roadmap'}
            </button>
          )}
          {!nodeId && (
            <>
              {roadmap.next && (
                <Link className="ac-button ac-button-primary" href={nodeHref(id!, roadmap.next.id)}>
                  Continue: {roadmap.next.title}
                </Link>
              )}
              <progress
                aria-label="Roadmap progress"
                value={roadmap.completed}
                max={roadmap.total || 1}
                style={{ width: '100%' }}
              />
              <SkillTree roadmap={roadmap} />
            </>
          )}
        </>
      )}
      {node && (
        <article className="ac-panel" style={{ padding: 20, minWidth: 0 }}>
          <h2>{node.title}</h2>
          {node.complete && roadmap?.next && (
            <Link className="ac-button ac-button-primary" href={nodeHref(id!, roadmap.next.id)}>
              Continue: {roadmap.next.title}
            </Link>
          )}
          <p>
            Reading {node.reading_done ? 'done' : 'not done'} · Practice {node.solved_practice} /{' '}
            {node.total_practice} solved · {node.complete ? 'Node complete' : 'Node incomplete'}
          </p>
          {node.prerequisites.length > 0 && (
            <p>
              Prerequisites:{' '}
              {node.prerequisites.map((p, i) => (
                <span key={p}>
                  {i ? ', ' : ''}
                  <Link href={nodeHref(id!, p)}>
                    {roadmap?.nodes.find((n) => n.id === p)?.title ?? p}
                  </Link>
                </span>
              ))}
            </p>
          )}
          {node.locked || !node.eligible || !node.content || roadmap?.access !== 'full' ? (
            <EmptyState
              title="Reading locked"
              description={
                !node.eligible
                  ? 'Complete the prerequisites to unlock this reading.'
                  : 'This reading is unavailable with your current access.'
              }
            />
          ) : (
            <>
              <RichText text={node.content.reading} />
              {node.content.practice.length > 0 && (
                <>
                  <h3>Practice references</h3>
                  <PracticeLinks
                    key={roadmap.track}
                    track={roadmap.track}
                    items={node.content.practice}
                  />
                  {user && (
                    <button type="button" onClick={reload} disabled={pending}>
                      Refresh progress
                    </button>
                  )}
                  <p>
                    Solve the linked problems and answer each quiz correctly to earn practice
                    credit.
                  </p>
                </>
              )}
              {node.content.resources.length > 0 && (
                <>
                  <h3>Resources</h3>
                  <ul>
                    {node.content.resources.map((r) => (
                      <li key={r.url}>
                        <a href={r.url} target="_blank" rel="noopener noreferrer">
                          {r.title}
                        </a>
                      </li>
                    ))}
                  </ul>
                </>
              )}
              {user && (
                <button
                  type="button"
                  className="ac-button ac-button-primary"
                  disabled={pending || node.reading_done}
                  onClick={() => void mutate('reading')}
                >
                  {node.reading_done
                    ? 'Reading marked done'
                    : pending
                      ? 'Saving…'
                      : 'Mark reading done'}
                </button>
              )}
            </>
          )}
          <button
            type="button"
            className="ac-button ac-button-secondary"
            onClick={reload}
            disabled={pending}
          >
            Reload progress and access
          </button>
        </article>
      )}
    </div>
  );
}
