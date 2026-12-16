'use client';

import { LearningAssistant } from './LearningAssistant';
import Link from 'next/link';
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { EmptyState, ErrorState, Icon } from '@/components/ui';
import { CredentialScopeInvalidation } from '@/lib/api';
import type { Me } from '@/lib/types';
import {
  learningApi,
  learningError,
  type CatalogPage,
  type LearningNode,
  type Roadmap,
} from './api';
import {
  Breadcrumb,
  HeaderStats,
  LoadingPane,
  NextStep,
  ReadingView,
  RoadmapView,
  SkillMap,
  TrackFilter,
  nodeHref,
  roadmapHref,
} from './JourneyViews';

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
    <AppShell layout="workspace" maxWidth={1280}>
      {!id && (
        <PageHeading
          title="Astra Journey"
          subtitle="Follow a roadmap skill by skill — reading, coding practice, quizzes and system design in one path."
          actions={user && !loading ? <HeaderStats userId={user.id} /> : undefined}
        />
      )}
      {loading ? (
        <LoadingPane label="Loading session…" />
      ) : (
        <div style={{ display: 'grid', gap: 20 }}>
          {user && !id && <LearningAssistant key={`${user.id}:${user.role}`} />}
          <LearningView
            key={JSON.stringify([user?.id, user?.role, id, nodeId])}
            user={user}
            id={id}
            nodeId={nodeId}
          />
        </div>
      )}
    </AppShell>
  );
}

export function ContinueLearning() {
  const { user, loading } = useAuth();
  if (loading || !user) return null;
  return (
    <section aria-label="Continue Learning">
      <LearningView key={`${user.id}:${user.role}`} user={user} continuing />
    </section>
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
  const signInHref = `/login?next=${encodeURIComponent(id && nodeId ? nodeHref(id, nodeId) : id ? roadmapHref(id) : '/library')}`;
  return (
    <div style={{ display: 'grid', gap: continuing ? 0 : 12, overflowWrap: 'anywhere' }}>
      {!continuing && !!id && !nodeId && (
        <Breadcrumb>
          <Link href="/library">Library</Link>
          {id && (
            <>
              <Icon.ChevronRight size={14} />
              {nodeId ? (
                <Link href={roadmapHref(id)}>{roadmap?.title ?? 'Roadmap'}</Link>
              ) : (
                <span aria-current="page">{roadmap?.title ?? 'Roadmap'}</span>
              )}
            </>
          )}
          {id && nodeId && (
            <>
              <Icon.ChevronRight size={14} />
              <span aria-current="page">{node?.title ?? 'Reading'}</span>
            </>
          )}
        </Breadcrumb>
      )}
      {!id && !continuing && (
        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 12,
          }}
        >
          <TrackFilter
            value={track}
            onChange={(value) => {
              setTrack(value);
              setCursors(['']);
            }}
          />
          <Link href="/system-design" className="ac-button ac-button-secondary ac-button-sm">
            <Icon.Gem size={13} /> System Design Studio · Whiteboard and feedback
          </Link>
        </div>
      )}
      {message && <ErrorState title="Learning unavailable" detail={message} onRetry={reload} />}
      {!data && !message && <LoadingPane label="Loading learning…" />}
      {data?.catalog && (
        <>
          {data.catalog.items.length ? (
            <SkillMap items={data.catalog.items} />
          ) : (
            <EmptyState title="No roadmaps" description="Published roadmaps will appear here." />
          )}
          <nav aria-label="Catalog pages" style={{ display: 'flex', gap: 12, marginTop: 16 }}>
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
      {data?.continued && <NextStep items={data.continued} />}
      {roadmap && !nodeId && (
        <RoadmapView
          roadmap={roadmap}
          user={user}
          pending={pending}
          onFollow={() => void mutate('follow')}
          signInHref={signInHref}
        />
      )}
      {node && id && (
        <ReadingView
          id={id}
          node={node}
          roadmap={roadmap}
          user={user}
          pending={pending}
          onMark={() => void mutate('reading')}
          onReload={reload}
          onFollow={() => void mutate('follow')}
          signInHref={signInHref}
        />
      )}
    </div>
  );
}
