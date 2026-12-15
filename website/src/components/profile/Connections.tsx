'use client';

import Link from 'next/link';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { apiRequest, CredentialScopeInvalidation } from '@/lib/api';

type Direction = 'following' | 'followers';
type Page = { usernames: string[]; next?: string };
type Edge = { following: boolean };

export function Connections({ username }: { username: string }) {
  if (process.env.NEXT_PUBLIC_FOLLOW_ENABLED !== 'true') return null;
  return <ConnectionsSession username={username} />;
}

function ConnectionsSession({ username }: { username: string }) {
  const { user, loading, notificationCredentials: identity } = useAuth();
  const token = useSyncExternalStore(identity.subscribe, identity.capture, () => null);
  const [revision, refresh] = useState(0);
  if (loading || (user && (!token || !identity.isCurrent(token)))) return null;
  const other = user && token && user.username !== username;
  return (
    <section className="ac-profile-panel" aria-label="Connections">
      {other && (
        <FollowButton
          key={JSON.stringify([username, user.id])}
          username={username}
          token={token}
          onChange={() => refresh((n) => n + 1)}
        />
      )}
      <ConnectionLists key={username} username={username} revision={revision} />
    </section>
  );
}

function FollowButton({
  username,
  token,
  onChange,
}: {
  username: string;
  token: object;
  onChange: () => void;
}) {
  const { notificationCredentials: identity } = useAuth();
  const [state, setState] = useState<Edge>();
  const [failed, setFailed] = useState(false);
  const [pending, setPending] = useState(false);
  const [attempt, retry] = useState(0);
  const path = '/api/v1/me/following/' + encodeURIComponent(username);
  useEffect(() => {
    const lifetime = new CredentialScopeInvalidation();
    const current = () => identity.isCurrent(token);
    let active = true;
    setFailed(false);
    setPending(false);
    setState(undefined);
    apiRequest<Edge>(path, { credentialScope: current, credentialInvalidation: lifetime }).then(
      (value) => {
        if (active && current()) setState(value);
      },
      () => {
        if (active && current()) setFailed(true);
      },
    );
    return () => {
      active = false;
      lifetime.invalidate();
    };
  }, [identity, path, token, attempt]);

  async function change() {
    if (!state || pending || !identity.isCurrent(token)) return;
    setPending(true);
    const current = () => identity.isCurrent(token);
    try {
      const result = await apiRequest<Edge>(path, {
        method: state.following ? 'DELETE' : 'PUT',
        credentialScope: current,
      });
      if (current()) {
        setState(result);
        onChange();
      }
    } catch {
      if (current()) setFailed(true);
    } finally {
      if (current()) setPending(false);
    }
  }

  if (failed)
    return (
      <button type="button" onClick={() => retry((n) => n + 1)}>
        Check follow status again
      </button>
    );
  return (
    <button
      type="button"
      className="ac-profile-action-link"
      disabled={pending || !state}
      onClick={change}
    >
      {pending ? 'Updating…' : !state ? 'Checking…' : state.following ? 'Unfollow' : 'Follow'}
    </button>
  );
}

function ConnectionLists({ username, revision }: { username: string; revision: number }) {
  const [direction, setDirection] = useState<Direction>();
  return (
    <>
      {(['followers', 'following'] as const).map((key) => (
        <button
          type="button"
          key={key}
          className="ac-profile-action-link"
          aria-expanded={direction === key}
          onClick={() => setDirection(direction === key ? undefined : key)}
        >
          {key === 'followers' ? 'Followers' : 'Following'}
        </button>
      ))}
      {direction && (
        <Handles key={direction + revision} username={username} direction={direction} />
      )}
    </>
  );
}

function Handles({ username, direction }: { username: string; direction: Direction }) {
  const [after, setAfter] = useState<string>();
  const [names, setNames] = useState<string[]>([]);
  const [next, setNext] = useState<string>();
  const [failed, setFailed] = useState(false);
  const [loading, setLoading] = useState(true);
  const [attempt, retry] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setFailed(false);
    setLoading(true);
    apiRequest<Page>('/api/v1/users/' + encodeURIComponent(username) + '/connections', {
      query: { direction, after },
      signal: controller.signal,
      noRetry: true,
    })
      .then(
        (page) => {
          if (controller.signal.aborted) return;
          setNames((previous) => [...new Set([...previous, ...page.usernames])]);
          setNext(page.next);
        },
        () => {
          if (!controller.signal.aborted) setFailed(true);
        },
      )
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [username, direction, after, attempt]);

  return (
    <div aria-live="polite">
      <ul>
        {names.map((name) => (
          <li key={name}>
            <Link href={'/u/' + encodeURIComponent(name)}>{name}</Link>
          </li>
        ))}
      </ul>
      {loading ? (
        <p>Loading connections…</p>
      ) : failed ? (
        <button type="button" onClick={() => retry((n) => n + 1)}>
          Retry connections
        </button>
      ) : next ? (
        <button type="button" onClick={() => setAfter(next)}>
          Show more
        </button>
      ) : (
        !names.length && <p>No visible connections yet.</p>
      )}
    </div>
  );
}
