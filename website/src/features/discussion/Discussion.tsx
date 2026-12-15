'use client';
import Link from 'next/link';
import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { CommunityPreferences } from '@/features/notifications/CommunityPreferences';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import { roleAtLeast } from '@/components/admin/roles';
import { Connections } from '@/components/profile/Connections';
import { apiRequest, ApiError, CredentialScopeInvalidation } from '@/lib/api';
import {
  isReviewId,
  claimQuizReview,
  decideQuizReview,
  moderationReasons,
} from '@/features/quizzes/moderation/commands';
import { PostMarkdown } from './Markdown';
import styles from './Discussion.module.css';

type Article = {
  id: string;
  title: string;
  teaser: string;
  body?: string;
  tags?: string[];
  status?: string;
  author?: string;
  locked: boolean;
  premium: boolean;
  feedback?: string;
  likes?: number;
  liked?: boolean;
  can_claim?: boolean;
  can_decide?: boolean;
  can_revise?: boolean;
};
type Comment = {
  id: string;
  post_id: string;
  parent_id?: string;
  body?: string;
  author?: string;
  removed: boolean;
};
type Data = { items: Article[]; comments?: Comment[]; more: boolean };
type View = 'posts' | 'queue' | 'reports' | 'published' | 'history' | 'write';
type Mutation = { path: string; body: Record<string, unknown>; after: () => void };
type Send = (path: string, body: Record<string, unknown>, after?: () => void) => void;
const secondary = 'ac-button ac-button-secondary ac-button-sm';
const primary = 'ac-button ac-button-primary ac-button-sm';

export function Discussion({ id, staff = false }: { id?: string; staff?: boolean }) {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  if (loading || (user && (!token || !credentials.isCurrent(token))))
    return <p className={styles.statusText}>Loading session…</p>;
  if (id !== undefined && !isReviewId(id))
    return <p className={styles.statusText}>Post unavailable.</p>;
  if (staff && (!user || !roleAtLeast(user.role, 'moderator')))
    return <p className={styles.statusText}>Staff access required.</p>;
  return (
    <Workspace
      key={JSON.stringify([user?.id, user?.role, staff, id])}
      id={id}
      staff={staff}
      token={user ? token : null}
      credentials={credentials}
    />
  );
}

function Workspace({
  id,
  staff,
  token,
  credentials,
}: {
  id?: string;
  staff: boolean;
  token: object | null;
  credentials: NotificationCredentialSource;
}) {
  const [view, change] = useState<View>(staff ? 'queue' : 'posts');
  const [draft, edit] = useState<Article>();
  const [filter, search] = useState({ q: '', tag: '', sort: 'latest' });
  const [page, turn] = useState(1);
  const [version, reload] = useState(0);
  const [notice, notify] = useState('');
  const [busy, wait] = useState(false);
  const [pending, hold] = useState<Mutation>();
  const active = useRef<CredentialScopeInvalidation | null>(null);
  const [response, accept] = useState<{ key: string; token: object | null; data?: Data }>();
  const base = '/api/v1/' + (staff ? 'moderation/' : token ? 'me/' : '') + 'discussion/';
  const path = base + view + (id ? '/' + id : '');
  const query = view === 'posts' && !id ? { ...filter, page } : { page };
  const key = JSON.stringify([path, query, version]);
  useEffect(() => {
    const guard = new CredentialScopeInvalidation();
    if (view === 'write') return;
    const current = () => !guard.signal.aborted && (!token || credentials.isCurrent(token));
    const opts = token
      ? { credentialScope: current, credentialInvalidation: guard }
      : { signal: guard.signal, noRetry: true };
    void apiRequest<Data>(path, { query: JSON.parse(key)[1], ...opts }).then(
      (data) => {
        if (current()) accept({ key, token, data });
      },
      () => {
        if (current()) accept({ key, token });
      },
    );
    return () => guard.invalidate();
  }, [key, path, credentials, token, view]);
  useEffect(
    () => () => {
      active.current?.invalidate();
      active.current = null;
    },
    [token],
  );
  const refresh = () => reload((n) => n + 1);
  function show(next: View) {
    turn(1);
    change(next);
    notify('');
  }
  async function commit(command: Mutation) {
    if (!token || !credentials.isCurrent(token) || active.current) return;
    const guard = new CredentialScopeInvalidation();
    active.current = guard;
    const current = () => !guard.signal.aborted && credentials.isCurrent(token);
    wait(true);
    notify('');
    try {
      const receipt = await apiRequest<{ id: string; post_id: string; decision_id?: string }>(
        command.path,
        {
          method: 'POST',
          body: command.body,
          noRetry: true,
          credentialScope: current,
          credentialInvalidation: guard,
        },
      );
      if (!current()) return;
      if (
        !isReviewId(receipt?.id) ||
        !isReviewId(receipt?.post_id) ||
        command.body.decision_id !== receipt.decision_id
      )
        throw new Error('Missing receipt');
      hold(undefined);
      command.after();
      refresh();
      notify('Saved.');
    } catch (e) {
      if (!current()) return;
      if (e instanceof ApiError && [400, 401, 403, 404, 409].includes(e.httpStatus)) {
        hold(undefined);
        notify(
          e.httpStatus === 403
            ? 'Permission denied. Check your membership or staff access.'
            : 'Request rejected. Check your input and refresh the page.',
        );
        if (e.httpStatus === 401 || e.httpStatus === 403 || e.httpStatus === 404) refresh();
      } else {
        hold(command);
        notify('The outcome is unknown. Retry the original request.');
      }
    } finally {
      if (active.current === guard) {
        active.current = null;
        wait(false);
      }
    }
  }
  const send: Send = (route, body, after = () => {}) => {
    if (!pending && !busy)
      void commit({
        path: base + 'posts' + route,
        body: { command_id: crypto.randomUUID(), ...body },
        after,
      });
  };
  const current = response?.token === token && response.key === key ? response : undefined;
  const data = current?.data;
  const tabClass = (target: View) => (view === target ? primary : secondary);

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div className={styles.titleGroup}>
          <h1>{staff ? 'Discussion review' : 'Discussions'}</h1>
          <p className={styles.subtitle}>
            {staff
              ? 'Moderate community submissions, published posts, and reported comments.'
              : 'Algorithmic writeups, engineering notes, and moderated technical threads.'}
          </p>
        </div>
      </header>
      {!staff && token && !id && process.env.NEXT_PUBLIC_NOTIFICATIONS_ENABLED === 'true' && (
        <CommunityPreferences token={token} credentials={credentials} />
      )}
      {notice && (
        <p role="status" className={styles.noticeBanner}>
          {notice}
        </p>
      )}
      {pending && (
        <button type="button" className={primary} disabled={busy} onClick={() => void commit(pending)}>
          Retry same request
        </button>
      )}
      <fieldset disabled={busy || !!pending} className={styles.fieldset}>
        <nav className={styles.navBar} aria-label="Discussion views">
          <div className={styles.navTabs}>
            {id ? (
              <Link href="/discuss" className={secondary}>
                ← All discussions
              </Link>
            ) : staff ? (
              <>
                <button type="button" className={tabClass('queue')} onClick={() => show('queue')}>
                  Submissions
                </button>
                <button
                  type="button"
                  className={tabClass('published')}
                  onClick={() => show('published')}
                >
                  Published
                </button>
                <button
                  type="button"
                  className={tabClass('reports')}
                  onClick={() => show('reports')}
                >
                  Reports
                </button>
              </>
            ) : (
              <>
                <button type="button" className={tabClass('posts')} onClick={() => show('posts')}>
                  Browse
                </button>
                {token && (
                  <button
                    type="button"
                    className={tabClass('history')}
                    onClick={() => show('history')}
                  >
                    My posts
                  </button>
                )}
              </>
            )}
          </div>
          <div className={styles.navActions}>
            {!id &&
              !staff &&
              (token ? (
                <button
                  type="button"
                  className={primary}
                  onClick={() => {
                    edit(undefined);
                    show('write');
                  }}
                >
                  Write post
                </button>
              ) : (
                <Link href="/login" className={primary}>
                  Sign in to participate
                </Link>
              ))}
            {view !== 'write' && (
              <button type="button" className={secondary} onClick={refresh}>
                Refresh
              </button>
            )}
          </div>
        </nav>
        {view === 'posts' && !id && (
          <form
            className={styles.filterForm}
            onSubmit={(e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget);
              turn(1);
              search({
                q: String(f.get('q')).trim(),
                tag: String(f.get('tag')).trim(),
                sort: String(f.get('sort')),
              });
            }}
          >
            <label className={styles.fieldLabel}>
              Search
              <input className="ac-input" name="q" defaultValue={filter.q} maxLength={128} />
            </label>
            <label className={styles.fieldLabel}>
              Tag
              <input
                className="ac-input"
                name="tag"
                defaultValue={filter.tag}
                placeholder="algorithms"
              />
            </label>
            <label className={styles.fieldLabel}>
              Sort
              <select name="sort" className="ac-input" defaultValue={filter.sort}>
                <option value="latest">Latest</option>
                <option value="popular">Popular</option>
              </select>
            </label>
            <button type="submit" className="ac-button ac-button-secondary">
              Apply filters
            </button>
          </form>
        )}
        {view === 'write' ? (
          <Editor
            key={draft?.id ?? 'new'}
            draft={draft}
            send={send}
            done={() => {
              edit(undefined);
              show('history');
            }}
          />
        ) : !current ? (
          <p className={styles.statusText}>Loading…</p>
        ) : !data ? (
          <p role="alert" className={styles.alertText}>
            Discussion unavailable.
          </p>
        ) : (
          <>
            {!data.items.length && !data.comments?.length && (
              <p className={styles.statusText}>No results.</p>
            )}
            {data.items.map((item) => (
              <article key={item.id} className={styles.postCard}>
                <div className={styles.postTop}>
                  <h2 className={styles.postTitle}>
                    {view === 'posts' && !id ? (
                      <Link href={'/discuss/' + item.id}>{item.title}</Link>
                    ) : (
                      item.title
                    )}
                  </h2>
                  {item.status && <p className={styles.statusBadge}>Status · {item.status}</p>}
                </div>
                <p className={styles.teaser}>{item.teaser}</p>
                {item.locked ? (
                  <Link href="/membership" className={styles.lockedBanner}>
                    Premium membership required
                  </Link>
                ) : (
                  <>
                    <div className={styles.metaBar}>
                      {item.premium && <span className={styles.premiumPill}>Premium</span>}
                      {item.tags?.map((t) => (
                        <span key={t} className={styles.tagChip}>
                          #{t}
                        </span>
                      ))}
                      {item.author && (
                        <span>
                          by <Author name={item.author} />
                        </span>
                      )}
                    </div>
                    {item.body && <PostMarkdown body={item.body} />}
                    {item.feedback && (
                      <p className={styles.feedbackCallout}>Feedback · {item.feedback}</p>
                    )}
                    {view === 'history' && item.can_revise && (
                      <div>
                        <button
                          type="button"
                          className={primary}
                          onClick={() => {
                            edit(item);
                            show('write');
                          }}
                        >
                          Revise
                        </button>
                      </div>
                    )}
                    {view === 'published' && (
                      <div>
                        <button
                          type="button"
                          className={secondary}
                          onClick={() => {
                            if (window.confirm('Hide this published post?'))
                              send('/' + item.id + '/hide', {});
                          }}
                        >
                          Hide post
                        </button>
                      </div>
                    )}
                    {view === 'queue' && <Review item={item} send={send} />}
                    {view === 'posts' && <p className={styles.likesCount}>{item.likes ?? 0} likes</p>}
                    {id && token && (
                      <>
                        <div className={styles.interactionRow}>
                          <button
                            type="button"
                            className={secondary}
                            onClick={() => send('/' + id + (item.liked ? '/unlike' : '/like'), {})}
                          >
                            {item.liked ? 'Unlike' : 'Like'}
                          </button>
                          {item.author && <Connections username={item.author} />}
                        </div>
                        <CommentForm send={send} id={id} />
                      </>
                    )}
                  </>
                )}
              </article>
            ))}
            {data.comments?.map((c) => (
              <CommentRow key={c.id} comment={c} send={send} signed={!!token} staff={staff} />
            ))}
            {(data.more || page > 1) && (
              <nav className={styles.pagination} aria-label="Discussion pages">
                <button
                  type="button"
                  className={secondary}
                  disabled={page === 1}
                  onClick={() => turn(page - 1)}
                >
                  Previous
                </button>{' '}
                <span>Page {page}</span>{' '}
                <button
                  type="button"
                  className={secondary}
                  disabled={!data.more}
                  onClick={() => turn(page + 1)}
                >
                  Next
                </button>
              </nav>
            )}
          </>
        )}
      </fieldset>
    </div>
  );
}
function Author({ name }: { name?: string }) {
  return name ? (
    <Link href={'/u/' + encodeURIComponent(name)} className={styles.authorLink}>
      {name}
    </Link>
  ) : (
    <>Private profile</>
  );
}

function Editor({ draft, send, done }: { draft?: Article; send: Send; done: () => void }) {
  const [body, set] = useState(draft?.body ?? '');
  return (
    <form
      className={styles.editorForm}
      onSubmit={(event) => {
        event.preventDefault();
        const f = new FormData(event.currentTarget);
        send(
          '',
          {
            title: f.get('title'),
            teaser: f.get('teaser'),
            tags: String(f.get('tags'))
              .split(',')
              .map((s) => s.trim()),
            body,
            prior_id: draft?.id,
          },
          done,
        );
      }}
    >
      <label className={styles.fieldLabel}>
        Title
        <input
          required
          className="ac-input"
          name="title"
          defaultValue={draft?.title}
          maxLength={160}
        />
      </label>
      <label className={styles.fieldLabel}>
        Public teaser
        <input
          required
          className="ac-input"
          name="teaser"
          defaultValue={draft?.teaser}
          maxLength={320}
        />
      </label>
      <label className={styles.fieldLabel}>
        Tags
        <input
          required
          className="ac-input"
          name="tags"
          placeholder="algorithms, graphs"
          defaultValue={draft?.tags?.join(', ')}
        />
      </label>
      <p className={styles.editorHint}>
        Use up to five comma-separated lowercase tags. Interview experiences use interview or
        company-name tags and require Premium. Everyone can see your title and teaser.
      </p>
      <label className={styles.fieldLabel}>
        Markdown
        <textarea
          className="ac-input"
          style={{ minHeight: 220, width: '100%', fontFamily: 'var(--font-mono)' }}
          required
          value={body}
          onChange={(e) => set(e.target.value)}
        />
      </label>
      <div className={styles.previewBox}>
        <h3>Preview</h3>
        <PostMarkdown body={body} />
      </div>
      <div>
        <button type="submit" className="ac-button ac-button-primary">
          Submit for review
        </button>
      </div>
    </form>
  );
}
function CommentForm({ send, id, parent }: { send: Send; id: string; parent?: string }) {
  const [body, set] = useState('');
  return (
    <form
      className={styles.commentForm}
      onSubmit={(e) => {
        e.preventDefault();
        send('/' + id + '/comments', { body, parent_id: parent }, () => set(''));
      }}
    >
      <label className={styles.fieldLabel}>
        {parent ? 'Reply' : 'Comment'}
        <textarea
          className="ac-input"
          style={{ minHeight: 88, width: '100%' }}
          value={body}
          required
          onChange={(e) => set(e.target.value)}
          maxLength={4096}
        />
      </label>
      <div>
        <button type="submit" className={secondary}>
          {parent ? 'Post reply' : 'Post comment'}
        </button>
      </div>
    </form>
  );
}
function CommentRow({
  comment: c,
  send,
  signed,
  staff,
}: {
  comment: Comment;
  send: Send;
  signed: boolean;
  staff: boolean;
}) {
  const [reply, open] = useState(false);
  return (
    <section
      className={`${styles.commentCard} ${c.parent_id ? styles.commentReply : ''}`}
    >
      {c.removed ? (
        <span style={{ color: 'var(--text3)', fontStyle: 'italic' }}>Comment removed</span>
      ) : (
        <>
          <Author name={c.author} />
          <p className={styles.commentBody}>{c.body}</p>
          {staff ? (
            <div className={styles.commentActions}>
              <button
                type="button"
                className={secondary}
                onClick={() => send('/' + c.post_id + '/remove', { comment_id: c.id })}
              >
                Remove reported comment
              </button>
            </div>
          ) : (
            signed && (
              <>
                <div className={styles.commentActions}>
                  <button
                    type="button"
                    className={secondary}
                    onClick={() => send('/' + c.post_id + '/reports', { comment_id: c.id })}
                  >
                    Report
                  </button>
                  {!c.parent_id && (
                    <button type="button" className={secondary} onClick={() => open(!reply)}>
                      Reply
                    </button>
                  )}
                </div>
                {reply && <CommentForm send={send} id={c.post_id} parent={c.id} />}
              </>
            )
          )}
        </>
      )}
    </section>
  );
}
function Review({ item, send }: { item: Article; send: Send }) {
  const [reason, set] = useState('');
  const [category, choose] = useState<keyof typeof moderationReasons>('quality');
  if (item.can_claim)
    return (
      <div>
        <button
          type="button"
          className={primary}
          onClick={() => send('/' + item.id + '/claim', claimQuizReview(item.id).body)}
        >
          Claim review
        </button>
      </div>
    );
  if (!item.can_decide)
    return <p className={styles.editorHint}>Claimed by another reviewer.</p>;
  const valid = reason.trim() !== '' && new TextEncoder().encode(reason).length <= 4096;
  return (
    <div className={styles.reviewBlock}>
      <label className={styles.fieldLabel}>
        Feedback
        <textarea className="ac-input" value={reason} onChange={(e) => set(e.target.value)} />
      </label>
      <label className={styles.fieldLabel}>
        Rejection category
        <select
          className="ac-input"
          value={category}
          onChange={(e) => choose(e.target.value as keyof typeof moderationReasons)}
        >
          {Object.entries(moderationReasons).map(([key, label]) => (
            <option key={key} value={key}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <div className={styles.reviewActions}>
        <button
          type="button"
          className={primary}
          onClick={() =>
            send(
              '/' + item.id + '/decisions',
              decideQuizReview(item.id, { decision: 'approved' }).body,
            )
          }
        >
          Approve
        </button>
        <button
          type="button"
          className={secondary}
          disabled={!valid}
          onClick={() =>
            send(
              '/' + item.id + '/decisions',
              decideQuizReview(item.id, { decision: 'changes_requested', comment: reason }).body,
            )
          }
        >
          Request changes
        </button>
        <button
          type="button"
          className={secondary}
          disabled={!valid}
          onClick={() =>
            send(
              '/' + item.id + '/decisions',
              decideQuizReview(item.id, {
                decision: 'rejected',
                reason,
                reason_category: category,
              }).body,
            )
          }
        >
          Reject
        </button>
      </div>
    </div>
  );
}
