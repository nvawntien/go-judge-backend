'use client';

import Link from 'next/link';
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import { roleAtLeast } from '@/components/admin/roles';
import { Connections } from '@/components/profile/Connections';
import {
  Avatar,
  EmptyState,
  Icon,
  SearchInput,
  SegmentedControl,
  Select,
  SkeletonBar,
  type SelectOption,
} from '@/components/ui';
import { CommunityPreferences } from '@/features/notifications/CommunityPreferences';
import {
  claimQuizReview,
  decideQuizReview,
  isReviewId,
  moderationReasons,
} from '@/features/quizzes/moderation/commands';
import { ApiError, CredentialScopeInvalidation, apiRequest } from '@/lib/api';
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

const COMMUNITY_CATEGORIES: readonly { tag: string; label: string }[] = [
  { tag: '', label: 'All topics' },
  { tag: 'algorithms', label: 'Algorithms' },
  { tag: 'system-design', label: 'System Design' },
  { tag: 'dynamic-programming', label: 'Dynamic Programming' },
  { tag: 'graphs', label: 'Graphs' },
  { tag: 'interview', label: 'Interview' },
];

const DISCOVERY_TAGS = [
  'algorithms',
  'system-design',
  'dynamic-programming',
  'graphs',
  'trees',
  'binary-search',
  'concurrency',
  'interview',
] as const;

const MODERATION_REASON_OPTIONS: readonly SelectOption<keyof typeof moderationReasons>[] =
  Object.entries(moderationReasons).map(([key, label]) => ({
    value: key as keyof typeof moderationReasons,
    label,
  }));

export function Discussion({ id, staff = false }: { id?: string; staff?: boolean }) {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  if (loading || (user && (!token || !credentials.isCurrent(token)))) {
    return (
      <div className={styles.page}>
        <SkeletonBar width="240px" height={28} />
        <SkeletonBar width="100%" height={240} radius={12} />
      </div>
    );
  }
  if (id !== undefined && !isReviewId(id)) {
    return <p className={styles.statusText}>Post unavailable.</p>;
  }
  if (staff && (!user || !roleAtLeast(user.role, 'moderator'))) {
    return <p className={styles.statusText}>Staff access required.</p>;
  }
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
  const [filter, search] = useState({ q: '', tag: '', sort: 'latest' as 'latest' | 'popular' });
  const [searchDraft, setSearchDraft] = useState('');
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

  function selectTag(nextTag: string) {
    turn(1);
    if (view !== 'posts') change('posts');
    search((prev) => ({ ...prev, tag: prev.tag === nextTag ? '' : nextTag }));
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
      ) {
        throw new Error('Missing receipt');
      }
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
    if (!pending && !busy) {
      void commit({
        path: base + 'posts' + route,
        body: { command_id: crypto.randomUUID(), ...body },
        after,
      });
    }
  };

  const current = response?.token === token && response.key === key ? response : undefined;
  const data = current?.data;

  const groupedComments = useMemo(() => {
    if (!data?.comments) return { roots: [] as Comment[], repliesByParent: new Map<string, Comment[]>() };
    const roots: Comment[] = [];
    const repliesByParent = new Map<string, Comment[]>();
    const knownIds = new Set(data.comments.map((c) => c.id));
    for (const c of data.comments) {
      if (c.parent_id && knownIds.has(c.parent_id)) {
        const bucket = repliesByParent.get(c.parent_id) ?? [];
        bucket.push(c);
        repliesByParent.set(c.parent_id, bucket);
      } else {
        roots.push(c);
      }
    }
    return { roots, repliesByParent };
  }, [data?.comments]);

  const isCommunityFeed = !staff && !id && view !== 'write';

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div className={styles.titleGroup}>
          <h1>{staff ? 'Discussion Moderation' : id ? 'Discussion Thread' : 'Community Discussions'}</h1>
          <p className={styles.subtitle}>
            {staff
              ? 'Review pending articles, audit published writeups, and resolve reported comments.'
              : 'Algorithmic writeups, system design trade-offs, and moderated engineering threads.'}
          </p>
        </div>

        <div className={styles.headerActions}>
          {!staff && token && !id && process.env.NEXT_PUBLIC_NOTIFICATIONS_ENABLED === 'true' && (
            <CommunityPreferences token={token} credentials={credentials} compact />
          )}
          {!id &&
            !staff &&
            view !== 'write' &&
            (token ? (
              <button
                type="button"
                className="ac-button ac-button-primary"
                onClick={() => {
                  edit(undefined);
                  show('write');
                }}
              >
                <Icon.PenSquare size={15} />
                Write post
              </button>
            ) : (
              <Link href="/login?next=/discuss" className="ac-button ac-button-primary">
                Sign in to write
              </Link>
            ))}
          {id && (
            <Link href="/discuss" className="ac-button ac-button-secondary ac-button-sm">
              ← All discussions
            </Link>
          )}
          {view === 'write' && (
            <button
              type="button"
              className="ac-button ac-button-secondary ac-button-sm"
              onClick={() => show('posts')}
            >
              ← Back to feed
            </button>
          )}
        </div>
      </header>

      {notice && (
        <p role="status" className={styles.noticeBanner}>
          {notice}
        </p>
      )}

      {pending && (
        <div>
          <button
            type="button"
            className={primary}
            disabled={busy}
            onClick={() => void commit(pending)}
          >
            Retry same request
          </button>
        </div>
      )}

      <fieldset disabled={busy || !!pending} className={styles.fieldset}>
        {/* Staff Moderation Navigation */}
        {staff && !id && (
          <div className={`${styles.feedToolbar} ${styles.feedToolbarStandalone}`}>
            <SegmentedControl<'queue' | 'published' | 'reports'>
              ariaLabel="Moderation queues"
              value={view === 'published' || view === 'reports' ? view : 'queue'}
              options={[
                { value: 'queue', label: 'Submissions queue' },
                { value: 'published', label: 'Published posts' },
                { value: 'reports', label: 'Reported comments' },
              ]}
              onChange={(next) => show(next)}
            />
            <button type="button" className={secondary} onClick={refresh}>
              Refresh queue
            </button>
          </div>
        )}

        {/* Composer View */}
        {view === 'write' ? (
          <Editor
            key={draft?.id ?? 'new'}
            draft={draft}
            send={send}
            onCancel={() => show('posts')}
            done={() => {
              edit(undefined);
              show('history');
            }}
          />
        ) : isCommunityFeed ? (
          /* Two-Column LeetCode-Inspired Community Feed */
          <div className={styles.communityGrid}>
            <div className={styles.feedColumn}>
              {/* Category Pills */}
              <div className={styles.categoryRail} role="group" aria-label="Topic categories">
                {COMMUNITY_CATEGORIES.map((cat) => {
                  const active = filter.tag === cat.tag && view === 'posts';
                  return (
                    <button
                      key={cat.label}
                      type="button"
                      aria-pressed={active}
                      onClick={() => {
                        turn(1);
                        if (view !== 'posts') change('posts');
                        search((prev) => ({ ...prev, tag: cat.tag }));
                      }}
                      className={`${styles.categoryPill}${active ? ` ${styles.categoryPillActive}` : ''}`}
                    >
                      {cat.tag ? `#${cat.label}` : cat.label}
                    </button>
                  );
                })}
                {filter.tag && !COMMUNITY_CATEGORIES.some((c) => c.tag === filter.tag) && (
                  <button
                    type="button"
                    aria-pressed
                    onClick={() => search((prev) => ({ ...prev, tag: '' }))}
                    className={`${styles.categoryPill} ${styles.categoryPillActive}`}
                  >
                    #{filter.tag} ×
                  </button>
                )}
              </div>

              <div>
                <div className={styles.feedToolbar}>
                  <div className={styles.toolbarLeft}>
                    {token ? (
                      <SegmentedControl<'posts' | 'history'>
                        ariaLabel="Discussion scope"
                        value={view === 'history' ? 'history' : 'posts'}
                        options={[
                          { value: 'posts', label: 'Browse' },
                          { value: 'history', label: 'My posts' },
                        ]}
                        onChange={(next) => show(next)}
                      />
                    ) : null}

                    {view === 'posts' && (
                      <SegmentedControl<'latest' | 'popular'>
                        ariaLabel="Sort discussions"
                        value={filter.sort}
                        options={[
                          { value: 'latest', label: 'Latest' },
                          { value: 'popular', label: 'Popular' },
                        ]}
                        onChange={(nextSort) => {
                          turn(1);
                          search((prev) => ({ ...prev, sort: nextSort }));
                        }}
                      />
                    )}
                  </div>

                  <div className={styles.toolbarRight}>
                    {view === 'posts' && (
                      <form
                        className={styles.inlineSearchForm}
                        onSubmit={(event) => {
                          event.preventDefault();
                          turn(1);
                          search((prev) => ({ ...prev, q: searchDraft.trim() }));
                        }}
                      >
                        <SearchInput
                          value={searchDraft}
                          onChange={(val) => {
                            setSearchDraft(val);
                            if (!val && filter.q) {
                              turn(1);
                              search((prev) => ({ ...prev, q: '' }));
                            }
                          }}
                          placeholder="Search threads…"
                          ariaLabel="Search discussions"
                          style={{ minWidth: 190, maxWidth: 230 }}
                        />
                      </form>
                    )}
                    <button
                      type="button"
                      className={secondary}
                      onClick={refresh}
                      aria-label="Refresh discussions"
                    >
                      Refresh
                    </button>
                  </div>
                </div>

                <div className={styles.feedSurface}>
                  {!current ? (
                    <div style={{ padding: 20, display: 'grid', gap: 14 }}>
                      {[0, 1, 2, 3].map((idx) => (
                        <div key={idx} style={{ display: 'grid', gap: 8 }}>
                          <SkeletonBar width="28%" height={14} />
                          <SkeletonBar width="74%" height={18} />
                          <SkeletonBar width="92%" height={14} />
                        </div>
                      ))}
                    </div>
                  ) : !data ? (
                    <p role="alert" className={styles.alertText} style={{ margin: 16 }}>
                      Discussion unavailable.
                    </p>
                  ) : data.items.length === 0 ? (
                    <EmptyState
                      title={
                        view === 'history'
                          ? 'You have not authored any posts yet'
                          : filter.q || filter.tag
                            ? 'No discussions match these filters'
                            : 'No published discussions yet'
                      }
                      description={
                        view === 'history'
                          ? 'Share an algorithmic writeup or engineering trade-off analysis with the community.'
                          : filter.q || filter.tag
                            ? 'Clear the topic tag or search query to browse all threads.'
                            : 'Be the first to share a technical writeup.'
                      }
                      action={
                        filter.q || filter.tag ? (
                          <button
                            type="button"
                            className="ac-button ac-button-secondary ac-button-sm"
                            onClick={() => {
                              setSearchDraft('');
                              turn(1);
                              search({ q: '', tag: '', sort: filter.sort });
                            }}
                          >
                            Reset filters
                          </button>
                        ) : token ? (
                          <button
                            type="button"
                            className="ac-button ac-button-primary ac-button-sm"
                            onClick={() => {
                              edit(undefined);
                              show('write');
                            }}
                          >
                            Write post
                          </button>
                        ) : undefined
                      }
                    />
                  ) : (
                    <>
                      {data.items.map((item) => (
                        <article key={item.id} className={styles.feedRow}>
                          <div className={styles.authorRow}>
                            <span className={styles.authorIdentity}>
                              <Avatar username={item.author ?? 'AstraCode'} size={24} ring="subtle" />
                              <Author name={item.author} />
                              {item.premium && (
                                <span className={styles.premiumPill}>
                                  <Icon.Gem size={11} />
                                  Premium
                                </span>
                              )}
                            </span>
                            {item.status && <span className={styles.statusBadge}>{item.status}</span>}
                          </div>

                          <h2 className={styles.postTitle}>
                            {view === 'posts' ? (
                              <Link href={'/discuss/' + item.id}>{item.title}</Link>
                            ) : (
                              item.title
                            )}
                          </h2>

                          <p className={styles.teaser}>{item.teaser}</p>

                          {item.feedback && (
                            <p className={styles.feedbackCallout}>Reviewer feedback · {item.feedback}</p>
                          )}

                          <div className={styles.feedFooter}>
                            <div className={styles.tagList}>
                              {item.tags?.map((t) => (
                                <button
                                  key={t}
                                  type="button"
                                  onClick={() => selectTag(t)}
                                  className={styles.tagChip}
                                >
                                  #{t}
                                </button>
                              ))}
                              {item.locked && (
                                <Link href="/membership" className={styles.tagChip} style={{ color: 'var(--milestone)' }}>
                                  <Icon.Lock size={11} /> Unlock full article
                                </Link>
                              )}
                            </div>

                            <div style={{ display: 'inline-flex', alignItems: 'center', gap: 10 }}>
                              {view === 'posts' && (
                                <span className={styles.likesMeta} aria-label={`${item.likes ?? 0} likes`}>
                                  <HeartGlyph filled={Boolean(item.liked)} />
                                  {item.likes ?? 0}
                                </span>
                              )}
                              {view === 'history' && item.can_revise && (
                                <button
                                  type="button"
                                  className={primary}
                                  onClick={() => {
                                    edit(item);
                                    show('write');
                                  }}
                                >
                                  Revise draft
                                </button>
                              )}
                            </div>
                          </div>
                        </article>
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
                          </button>
                          <span>Page {page}</span>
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
                </div>
              </div>
            </div>

            {/* Supporting Right Rail (~30%) */}
            <aside className={styles.sideRail} aria-label="Community highlights">
              <TrendingDiscussionsRail
                base={base}
                token={token}
                credentials={credentials}
                version={version}
              />

              <section className={styles.railCard} aria-labelledby="discuss-topics-heading">
                <div className={styles.railHeading}>
                  <h2 id="discuss-topics-heading">Explore topics</h2>
                </div>
                <div className={styles.tagList}>
                  {DISCOVERY_TAGS.map((t) => (
                    <button
                      key={t}
                      type="button"
                      onClick={() => selectTag(t)}
                      className={styles.tagChip}
                      style={
                        filter.tag === t
                          ? {
                              borderColor: 'var(--accent)',
                              background: 'var(--accent-soft)',
                              color: 'var(--accent-fg)',
                            }
                          : undefined
                      }
                    >
                      #{t}
                    </button>
                  ))}
                </div>
              </section>

              <section className={styles.railCard} aria-labelledby="discuss-guidelines-heading">
                <div className={styles.railHeading}>
                  <h2 id="discuss-guidelines-heading">Editorial standards</h2>
                </div>
                <ul className={styles.guidelineList}>
                  <li>State time and space complexity clearly when comparing solutions.</li>
                  <li>Never share active contest solutions before a round concludes.</li>
                  <li>All posts pass staff review to keep technical signal high.</li>
                </ul>
              </section>
            </aside>
          </div>
        ) : /* Article Detail (/discuss/[id]) or Staff Moderation Queue */ !current ? (
          <div className={styles.articleDetail}>
            <SkeletonBar width="60%" height={26} />
            <SkeletonBar width="100%" height={120} />
          </div>
        ) : !data ? (
          <p role="alert" className={styles.alertText}>
            Discussion unavailable.
          </p>
        ) : (
          <>
            {!data.items.length && !data.comments?.length && (
              <EmptyState
                title={staff ? 'Queue is clear' : 'Thread unavailable'}
                description={
                  staff
                    ? 'There are no items awaiting moderation in this tab.'
                    : 'This discussion post could not be found.'
                }
              />
            )}

            {data.items.map((item) => (
              <article
                key={item.id}
                className={id ? styles.articleDetail : styles.postCard}
              >
                <div className={styles.authorRow}>
                  <span className={styles.authorIdentity}>
                    <Avatar username={item.author ?? 'AstraCode'} size={id ? 34 : 26} ring="subtle" />
                    <Author name={item.author} />
                    {item.premium && (
                      <span className={styles.premiumPill}>
                        <Icon.Gem size={11} />
                        Premium
                      </span>
                    )}
                  </span>
                  <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                    {id && token && item.author && <Connections username={item.author} />}
                    {item.status && <span className={styles.statusBadge}>{item.status}</span>}
                  </div>
                </div>

                <h2 className={id ? styles.articleTitle : styles.postTitle}>{item.title}</h2>
                <p className={id ? styles.articleTeaserLead : styles.teaser}>{item.teaser}</p>

                {item.tags && item.tags.length > 0 && (
                  <div className={styles.tagList}>
                    {item.tags.map((t) => (
                      <span key={t} className={styles.tagChip} style={{ cursor: 'default' }}>
                        #{t}
                      </span>
                    ))}
                  </div>
                )}

                {item.locked ? (
                  <Link href="/membership" className={styles.lockedBanner}>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                      <Icon.Lock size={15} />
                      Premium membership required to read the full technical writeup.
                    </span>
                    <span>Upgrade →</span>
                  </Link>
                ) : (
                  <>
                    {item.body && <PostMarkdown body={item.body} />}
                    {item.feedback && (
                      <p className={styles.feedbackCallout}>Feedback · {item.feedback}</p>
                    )}

                    {view === 'published' && (
                      <div>
                        <button
                          type="button"
                          className="ac-button ac-button-danger ac-button-sm"
                          onClick={() => {
                            if (window.confirm('Hide this published post?')) {
                              send('/' + item.id + '/hide', {});
                            }
                          }}
                        >
                          Hide post
                        </button>
                      </div>
                    )}

                    {view === 'queue' && <Review item={item} send={send} />}

                    {id && (
                      <div className={styles.interactionRow}>
                        {token ? (
                          <button
                            type="button"
                            className={`${styles.likeButton}${item.liked ? ` ${styles.likeButtonActive}` : ''}`}
                            onClick={() => send('/' + id + (item.liked ? '/unlike' : '/like'), {})}
                          >
                            <HeartGlyph filled={Boolean(item.liked)} />
                            <span>{item.liked ? 'Liked' : 'Like'}</span>
                            <span>· {item.likes ?? 0}</span>
                          </button>
                        ) : (
                          <span className={styles.likesMeta}>
                            <HeartGlyph filled={false} />
                            {item.likes ?? 0} likes
                          </span>
                        )}
                      </div>
                    )}

                    {id && token && <CommentForm send={send} id={id} />}
                  </>
                )}
              </article>
            ))}

            {data.comments && data.comments.length > 0 && (
              <div className={styles.commentsSection} aria-label="Comments">
                {groupedComments.roots.map((root) => (
                  <div key={root.id} style={{ display: 'grid', gap: 8 }}>
                    <CommentRow comment={root} send={send} signed={!!token} staff={staff} />
                    {(groupedComments.repliesByParent.get(root.id) ?? []).map((child) => (
                      <CommentRow
                        key={child.id}
                        comment={child}
                        send={send}
                        signed={!!token}
                        staff={staff}
                      />
                    ))}
                  </div>
                ))}
              </div>
            )}

            {(data.more || page > 1) && (
              <nav className={styles.pagination} aria-label="Discussion pages">
                <button
                  type="button"
                  className={secondary}
                  disabled={page === 1}
                  onClick={() => turn(page - 1)}
                >
                  Previous
                </button>
                <span>Page {page}</span>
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

function TrendingDiscussionsRail({
  base,
  token,
  credentials,
  version,
}: {
  base: string;
  token: object | null;
  credentials: NotificationCredentialSource;
  version: number;
}) {
  const [items, setItems] = useState<Article[] | null>(null);

  useEffect(() => {
    const guard = new CredentialScopeInvalidation();
    const current = () => !guard.signal.aborted && (!token || credentials.isCurrent(token));
    const opts = token
      ? { credentialScope: current, credentialInvalidation: guard }
      : { signal: guard.signal, noRetry: true };
    void apiRequest<Data>(base + 'posts', {
      query: { q: '', tag: '', sort: 'popular', page: 1 },
      ...opts,
    }).then(
      (res) => {
        if (current()) setItems((res.items ?? []).slice(0, 5));
      },
      () => {
        if (current()) setItems([]);
      },
    );
    return () => guard.invalidate();
  }, [base, credentials, token, version]);

  return (
    <section className={styles.railCard} aria-labelledby="trending-discuss-heading">
      <div className={styles.railHeading}>
        <h2 id="trending-discuss-heading">
          <Icon.Flame size={15} />
          Trending discussions
        </h2>
      </div>
      {!items ? (
        <div style={{ display: 'grid', gap: 8 }}>
          <SkeletonBar width="90%" height={14} />
          <SkeletonBar width="76%" height={14} />
          <SkeletonBar width="84%" height={14} />
        </div>
      ) : items.length === 0 ? (
        <p style={{ margin: 0, fontSize: 12.5, color: 'var(--text3)' }}>
          Popular discussions will appear here as threads receive community likes.
        </p>
      ) : (
        <ol className={styles.trendingList}>
          {items.map((item, idx) => (
            <li key={item.id} className={styles.trendingItem}>
              <span
                className={`${styles.trendingRank}${idx < 3 ? ` ${styles.trendingRankTop}` : ''}`}
              >
                {String(idx + 1).padStart(2, '0')}
              </span>
              <div className={styles.trendingBody}>
                <Link href={`/discuss/${item.id}`} className={styles.trendingLink}>
                  {item.title}
                </Link>
                <span className={styles.trendingMeta}>
                  {item.author ? `@${item.author} · ` : ''}
                  {item.likes ?? 0} {item.likes === 1 ? 'like' : 'likes'}
                </span>
              </div>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function HeartGlyph({ filled }: { filled: boolean }) {
  return (
    <svg
      width="14"
      height="14"
      viewBox="0 0 24 24"
      fill={filled ? 'currentColor' : 'none'}
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z" />
    </svg>
  );
}

function Author({ name }: { name?: string }) {
  return name ? (
    <Link href={'/u/' + encodeURIComponent(name)} className={styles.authorLink}>
      @{name}
    </Link>
  ) : (
    <span>Private profile</span>
  );
}

function Editor({
  draft,
  send,
  done,
  onCancel,
}: {
  draft?: Article;
  send: Send;
  done: () => void;
  onCancel: () => void;
}) {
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
              .map((s) => s.trim())
              .filter(Boolean),
            body,
            prior_id: draft?.id,
          },
          done,
        );
      }}
    >
      <div style={{ display: 'grid', gap: 3 }}>
        <h2 style={{ margin: 0, fontSize: 17, fontWeight: 600 }}>
          {draft ? 'Revise discussion post' : 'Write a technical post'}
        </h2>
        <p className={styles.editorHint}>
          Use up to five comma-separated lowercase tags (e.g. <code>algorithms, graphs</code>). Interview experiences use <code>interview</code> or company tags and require Premium.
        </p>
      </div>

      <label className={styles.fieldLabel}>
        Title
        <input
          required
          className="ac-input"
          name="title"
          placeholder="Concise engineering title…"
          defaultValue={draft?.title}
          maxLength={160}
          style={{ padding: '0 12px' }}
        />
      </label>

      <label className={styles.fieldLabel}>
        Public teaser
        <input
          required
          className="ac-input"
          name="teaser"
          placeholder="One-sentence summary shown in the community feed…"
          defaultValue={draft?.teaser}
          maxLength={320}
          style={{ padding: '0 12px' }}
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
          style={{ padding: '0 12px' }}
        />
      </label>

      <label className={styles.fieldLabel}>
        Article body (Markdown)
        <textarea
          className="ac-input"
          style={{ minHeight: 220, width: '100%', padding: 12, fontFamily: 'var(--font-mono)', lineHeight: 1.6 }}
          required
          placeholder="Explain your intuition, invariants, and complexity analysis…"
          value={body}
          onChange={(e) => set(e.target.value)}
        />
      </label>

      {body.trim() && (
        <div className={styles.previewBox}>
          <h3>Live preview</h3>
          <PostMarkdown body={body} />
        </div>
      )}

      <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
        <button type="button" onClick={onCancel} className="ac-button ac-button-secondary">
          Cancel
        </button>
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
        {parent ? 'Write a reply' : 'Add a technical comment'}
        <textarea
          className="ac-input"
          style={{ minHeight: 82, width: '100%', padding: 10, lineHeight: 1.5 }}
          value={body}
          required
          placeholder={parent ? 'Reply constructively…' : 'Share complexity insights or edge cases…'}
          onChange={(e) => set(e.target.value)}
          maxLength={4096}
        />
      </label>
      <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
        <button type="submit" className={primary}>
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
    <section className={`${styles.commentCard} ${c.parent_id ? styles.commentReply : ''}`}>
      {c.removed ? (
        <span style={{ color: 'var(--text3)', fontStyle: 'italic', fontSize: 13 }}>
          Comment removed by moderation
        </span>
      ) : (
        <>
          <div className={styles.commentHeader}>
            <Avatar username={c.author ?? 'AstraCode'} size={22} ring="subtle" />
            <Author name={c.author} />
          </div>
          <p className={styles.commentBody}>{c.body}</p>
          {staff ? (
            <div className={styles.commentActions}>
              <button
                type="button"
                className="ac-button ac-button-danger ac-button-sm"
                onClick={() => send('/' + c.post_id + '/remove', { comment_id: c.id })}
              >
                Remove reported comment
              </button>
            </div>
          ) : (
            signed && (
              <>
                <div className={styles.commentActions}>
                  {!c.parent_id && (
                    <button type="button" className={secondary} onClick={() => open(!reply)}>
                      {reply ? 'Cancel reply' : 'Reply'}
                    </button>
                  )}
                  <button
                    type="button"
                    className="ac-button ac-button-ghost ac-button-sm"
                    onClick={() => send('/' + c.post_id + '/reports', { comment_id: c.id })}
                  >
                    Report
                  </button>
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
  if (item.can_claim) {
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
  }
  if (!item.can_decide) {
    return <p className={styles.editorHint}>Claimed by another reviewer.</p>;
  }
  const valid = reason.trim() !== '' && new TextEncoder().encode(reason).length <= 4096;
  return (
    <div className={styles.reviewBlock}>
      <label className={styles.fieldLabel}>
        Moderation feedback
        <textarea
          className="ac-input"
          rows={3}
          style={{ padding: 10 }}
          placeholder="Required when requesting changes or rejecting…"
          value={reason}
          onChange={(e) => set(e.target.value)}
        />
      </label>
      <div className={styles.fieldLabel}>
        <span>Rejection category</span>
        <Select<keyof typeof moderationReasons>
          ariaLabel="Rejection category"
          value={category}
          options={MODERATION_REASON_OPTIONS}
          onChange={choose}
        />
      </div>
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
          className="ac-button ac-button-danger ac-button-sm"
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
