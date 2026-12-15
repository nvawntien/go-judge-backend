'use client';

import Link from 'next/link';
import { useEffect, useState, type CSSProperties, type ReactNode } from 'react';
import { RichText } from '@/components/RichText';
import { EmptyState, Icon } from '@/components/ui';
import { problemApi } from '@/lib/api';
import type { Me } from '@/lib/types';
import type { LearningNode, NodeSummary, Roadmap } from './api';
import { SkillTree, levels } from './SkillTree';
import styles from './JourneyViews.module.css';

/* Presentation for Astra Journey. Every state shown here is read from the roadmap payload;
   nothing is computed, unlocked or awarded on the client. */

export const roadmapHref = (id: string) => `/library/${encodeURIComponent(id)}`;
export const nodeHref = (id: string, node: string) =>
  `${roadmapHref(id)}/nodes/${encodeURIComponent(node)}`;

const TRACKS: { track: Roadmap['track']; label: string }[] = [
  { track: 'dsa', label: 'Data Structures & Algorithms' },
  { track: 'beyond-leetcode', label: 'Beyond LeetCode' },
];
const trackLabel = (track: Roadmap['track']) =>
  TRACKS.find((item) => item.track === track)?.label ?? track;

type Status = 'Completed' | 'Locked' | 'In progress' | 'Available';

function skillStatus(node: NodeSummary, access: Roadmap['access']): Status {
  if (node.complete) return 'Completed';
  if (node.locked || !node.eligible || access !== 'full') return 'Locked';
  return node.reading_done || node.solved_practice ? 'In progress' : 'Available';
}

/** Nodes in the same level order the path uses (falls back to authored order if levels are invalid). */
function orderedNodes(roadmap: Roadmap): LearningNode[] {
  const rows = levels(roadmap.nodes);
  if (!rows) return roadmap.nodes;
  return rows.flat().map((skill) => roadmap.nodes.find((n) => n.id === skill.id)!);
}

function practiceCount(roadmap: Roadmap) {
  return roadmap.nodes.reduce((sum, n) => sum + n.total_practice, 0);
}

/* ------------------------------------------------------------------ pieces */

function Ring({ value, total, size = 56 }: { value: number; total: number; size?: number }) {
  const pct = total > 0 ? Math.round((value / total) * 100) : 0;
  return (
    <span
      aria-hidden="true"
      className={styles.ring}
      data-complete={(total > 0 && value >= total) || undefined}
      style={{ width: size, height: size, '--p': `${pct}%` } as CSSProperties}
    >
      <span className={styles.ringFace}>
        <Icon.Route size={Math.round(size * 0.4)} />
      </span>
    </span>
  );
}

function Mini({ roadmap }: { roadmap: Roadmap }) {
  const rows = levels(roadmap.nodes);
  if (!rows || rows.length === 0) return null;
  const tallest = Math.max(...rows.map((row) => row.length));
  const gx = 22;
  const gy = 16;
  const width = (rows.length - 1) * gx + 12;
  const height = (tallest - 1) * gy + 12;
  const point = new Map<string, { x: number; y: number }>();
  rows.forEach((row, col) =>
    row.forEach((node, i) =>
      point.set(node.id, { x: 6 + col * gx, y: height / 2 + (i - (row.length - 1) / 2) * gy }),
    ),
  );
  return (
    <svg
      aria-hidden="true"
      className={styles.mini}
      width={width}
      height={height}
      viewBox={`0 0 ${width} ${height}`}
    >
      {roadmap.nodes.flatMap((node) =>
        node.prerequisites.map((id) => {
          const a = point.get(id);
          const b = point.get(node.id);
          return a && b ? (
            <line key={`${id}>${node.id}`} x1={a.x} y1={a.y} x2={b.x} y2={b.y} />
          ) : null;
        }),
      )}
      {roadmap.nodes.map((node) => {
        const p = point.get(node.id)!;
        const status = skillStatus(node, roadmap.access);
        return (
          <circle
            key={node.id}
            cx={p.x}
            cy={p.y}
            r={4.5}
            data-state={roadmap.next?.id === node.id ? 'Current' : status}
          />
        );
      })}
    </svg>
  );
}

export function LoadingPane({ label }: { label: string }) {
  return (
    <div className={styles.loading}>
      <p role="status">{label}</p>
      <span aria-hidden="true" className={`ac-skeleton ${styles.loadingBar}`} />
      <span aria-hidden="true" className={`ac-skeleton ${styles.loadingBar}`} data-short />
    </div>
  );
}

/* --------------------------------------------------------------- Skill Map */

export function SkillMap({ items }: { items: Roadmap[] }) {
  const groups = TRACKS.map((group) => ({
    ...group,
    items: items.filter((item) => item.track === group.track),
  })).filter((group) => group.items.length > 0);
  return (
    <div className={styles.skillMap}>
      {groups.map((group) => (
        <section key={group.track} aria-labelledby={`track-${group.track}`}>
          <h2 id={`track-${group.track}`} className={styles.groupTitle}>
            {group.label}
          </h2>
          <ul className={styles.rows}>
            {group.items.map((item) => (
              <li key={item.id}>
                <RoadmapRow item={item} />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

function RoadmapRow({ item }: { item: Roadmap }) {
  const finished = item.total > 0 && item.completed === item.total;
  return (
    <article className={styles.row}>
      <Ring value={item.completed} total={item.total} />
      <div className={styles.rowMain}>
        <h3 className={styles.rowTitle}>
          <Link href={roadmapHref(item.id)}>{item.title}</Link>
          {item.followed && <span className={styles.chip}>Following</span>}
        </h3>
        <p className={styles.rowMeta}>
          <span className="ac-tabular">
            {item.completed} / {item.total} skills
          </span>
          {' · '}
          <span className="ac-tabular">{practiceCount(item)} practice activities</span>
        </p>
        <Mini roadmap={item} />
        {item.access !== 'full' && (
          <p className={styles.notice}>
            <Icon.Lock size={14} /> Membership required for full access.{' '}
            <Link href="/membership">View membership</Link>
          </p>
        )}
      </div>
      <div className={styles.rowAction}>
        {item.next && (
          <Link className="ac-button ac-button-primary" href={nodeHref(item.id, item.next.id)}>
            Continue: {item.next.title}
          </Link>
        )}
        {!item.next && finished && (
          <span className={styles.done}>
            <Icon.Check size={16} /> All skills complete
          </span>
        )}
      </div>
    </article>
  );
}

/* ------------------------------------------------------------ Roadmap view */

function Legend() {
  const items: [string, string][] = [
    ['Completed', 'done'],
    ['Current skill', 'current'],
    ['Available', 'open'],
    ['Locked', 'locked'],
  ];
  return (
    <ul className={styles.legend} aria-label="Skill states">
      {items.map(([label, kind]) => (
        <li key={kind}>
          <span className={styles.swatch} data-kind={kind} aria-hidden="true">
            {kind === 'done' && <Icon.Check size={12} />}
            {kind === 'locked' && <Icon.Lock size={11} />}
          </span>
          {label}
        </li>
      ))}
    </ul>
  );
}

export function FollowControl({
  roadmap,
  user,
  pending,
  onFollow,
  signInHref,
  small = false,
}: {
  roadmap: Roadmap;
  user: Me | null;
  pending: boolean;
  onFollow: () => void;
  signInHref: string;
  small?: boolean;
}) {
  const size = small ? ' ac-button-sm' : '';
  if (!user)
    return (
      <Link className={`ac-button ac-button-secondary${size}`} href={signInHref}>
        Sign in to save progress
      </Link>
    );
  return (
    <button
      type="button"
      className={`ac-button ac-button-secondary${size}`}
      disabled={pending || (!roadmap.followed && roadmap.access !== 'full')}
      onClick={onFollow}
    >
      {pending ? 'Saving…' : roadmap.followed ? 'Unfollow roadmap' : 'Follow roadmap'}
    </button>
  );
}

export function RoadmapView({
  roadmap,
  user,
  pending,
  onFollow,
  signInHref,
}: {
  roadmap: Roadmap;
  user: Me | null;
  pending: boolean;
  onFollow: () => void;
  signInHref: string;
}) {
  const next = roadmap.next;
  const finished = roadmap.total > 0 && roadmap.completed === roadmap.total;
  return (
    <div className={styles.roadmap}>
      <header className={styles.banner}>
        <span className="ac-eyebrow">{trackLabel(roadmap.track)}</span>
        <h2 className={styles.bannerTitle}>{roadmap.title}</h2>
        <div className={styles.bannerProgress}>
          <progress
            aria-label="Roadmap progress"
            className={styles.bar}
            value={roadmap.completed}
            max={roadmap.total || 1}
          />
          <span className="ac-tabular">
            {roadmap.completed} of {roadmap.total} skills complete
          </span>
        </div>
      </header>

      <div className={styles.cols}>
        <div className={styles.path}>
          <SkillTree roadmap={roadmap} />
        </div>

        <aside className={styles.rail} aria-label="Journey summary">
          <section className={styles.card}>
            <div className={styles.cardHead}>
              <Ring value={roadmap.completed} total={roadmap.total} size={48} />
              <div>
                <h3 className={styles.cardTitle}>Your progress</h3>
                <p className={`${styles.cardText} ac-tabular`}>
                  {roadmap.completed} of {roadmap.total} skills
                </p>
              </div>
            </div>
            <FollowControl
              roadmap={roadmap}
              user={user}
              pending={pending}
              onFollow={onFollow}
              signInHref={signInHref}
            />
          </section>

          <section className={`${styles.card} ${styles.upNext}`}>
            <h3 className={styles.cardTitle}>Up next</h3>
            {next ? (
              <>
                <p className={styles.cardText}>
                  {next.total_practice > 0
                    ? `Reading + ${next.total_practice} practice ${next.total_practice === 1 ? 'activity' : 'activities'}`
                    : 'Reading'}
                </p>
                <Link className="ac-button ac-button-primary" href={nodeHref(roadmap.id, next.id)}>
                  Continue: {next.title}
                </Link>
              </>
            ) : finished ? (
              <p className={styles.cardText}>All skills complete.</p>
            ) : (
              <p className={styles.cardText}>No skill is available to start right now.</p>
            )}
          </section>

          {roadmap.access !== 'full' && (
            <section className={`${styles.card} ${styles.notice}`}>
              <p className={styles.cardText}>
                <Icon.Lock size={14} /> Full reading access requires membership.{' '}
                <Link href="/membership">View membership</Link>
              </p>
            </section>
          )}

          <section className={`${styles.card} ${styles.legendCard}`}>
            <h3 className={styles.cardTitle}>How to read the path</h3>
            <Legend />
          </section>
        </aside>
      </div>

      {next && (
        <div className={styles.dock}>
          <Link className="ac-button ac-button-primary" href={nodeHref(roadmap.id, next.id)}>
            Continue: {next.title}
          </Link>
        </div>
      )}
    </div>
  );
}

/* ------------------------------------------------------------ Reading view */

// Learning keeps stable owner IDs. Resolve slugs only from visible entries in the roadmap track.
export function PracticeLinks({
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
    <ul className={styles.practice}>
      {items.map((item) => {
        const problem = links?.get(item.id);
        const quiz = item.kind === 'quiz';
        const href = quiz
          ? '/quizzes/' + encodeURIComponent(item.id)
          : problem
            ? '/problems/' + encodeURIComponent(problem.slug)
            : null;
        return (
          <li key={item.kind + ':' + item.id}>
            <span className={styles.practiceIcon} aria-hidden="true">
              {quiz ? <Icon.ListChecks size={18} /> : <Icon.Code size={18} />}
            </span>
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

export function ReadingView({
  id,
  node,
  roadmap,
  user,
  pending,
  onMark,
  onReload,
  onFollow,
  signInHref,
}: {
  id: string;
  node: LearningNode;
  roadmap?: Roadmap;
  user: Me | null;
  pending: boolean;
  onMark: () => void;
  onReload: () => void;
  onFollow: () => void;
  signInHref: string;
}) {
  const unavailable = node.locked || !node.eligible || !node.content || roadmap?.access !== 'full';
  const order = roadmap ? orderedNodes(roadmap) : [];
  const open = (n: NodeSummary) => roadmap && skillStatus(n, roadmap.access) !== 'Locked';
  const at = order.findIndex((n) => n.id === node.id);
  const previous = [...order.slice(0, Math.max(at, 0))].reverse().find((n) => open(n));
  const following = at >= 0 ? order.slice(at + 1).find((n) => open(n)) : undefined;
  const cta = node.complete && roadmap?.next && roadmap.next.id !== node.id ? roadmap.next : null;

  return (
    <div className={styles.reading}>
      <div className={styles.readingMain}>
        <div className={styles.topbar}>
          <Link className={styles.back} href={roadmapHref(id)}>
            <Icon.ChevronLeft size={16} /> {roadmap?.title ?? 'Roadmap'}
          </Link>
          {roadmap && (
            <FollowControl
              small
              roadmap={roadmap}
              user={user}
              pending={pending}
              onFollow={onFollow}
              signInHref={signInHref}
            />
          )}
        </div>
        {roadmap && roadmap.access !== 'full' && (
          <p className={styles.notice}>
            <Icon.Lock size={14} /> Full reading access requires membership.{' '}
            <Link href="/membership">View membership</Link>
          </p>
        )}

        <article className={styles.article}>
          <span className="ac-eyebrow">
            {roadmap ? `${trackLabel(roadmap.track)} · ` : ''}Reading
          </span>
          <h1 className={styles.articleTitle}>{node.title}</h1>

          <div className={styles.facts}>
            <span className={styles.fact} data-ok={node.reading_done || undefined}>
              {node.reading_done ? <Icon.Check size={14} /> : <Icon.BookOpen size={14} />}
              {node.reading_done ? 'Reading done' : 'Reading not done'}
            </span>
            <span className={`${styles.fact} ac-tabular`}>
              <Icon.Code size={14} />
              {`Practice ${node.solved_practice} / ${node.total_practice} solved`}
            </span>
            <span className={styles.fact} data-ok={node.complete || undefined}>
              {node.complete ? 'Node complete' : 'Node incomplete'}
            </span>
          </div>

          {node.prerequisites.length > 0 && (
            <p className={styles.prereq}>
              Prerequisites:{' '}
              {node.prerequisites.map((p, i) => (
                <span key={p}>
                  {i ? ', ' : ''}
                  <Link href={nodeHref(id, p)}>
                    {roadmap?.nodes.find((n) => n.id === p)?.title ?? p}
                  </Link>
                </span>
              ))}
            </p>
          )}

          {unavailable ? (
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
              <div className="ac-prose">
                <RichText text={node.content!.reading} />
              </div>

              {node.content!.practice.length > 0 && roadmap && (
                <section className={styles.block}>
                  <h3 className={styles.blockTitle}>Practice references</h3>
                  <PracticeLinks
                    key={roadmap.track}
                    track={roadmap.track}
                    items={node.content!.practice}
                  />
                  {user && (
                    <button
                      type="button"
                      className="ac-button ac-button-secondary ac-button-sm"
                      onClick={onReload}
                      disabled={pending}
                    >
                      Refresh progress
                    </button>
                  )}
                  <p className={styles.hint}>
                    Solve the linked problems and answer each quiz correctly to earn practice
                    credit.
                  </p>
                </section>
              )}

              {node.content!.resources.length > 0 && (
                <section className={styles.block}>
                  <h3 className={styles.blockTitle}>Resources</h3>
                  <ul className={styles.resources}>
                    {node.content!.resources.map((r) => (
                      <li key={r.url}>
                        <a href={r.url} target="_blank" rel="noopener noreferrer">
                          {r.title}
                        </a>
                      </li>
                    ))}
                  </ul>
                </section>
              )}

              {user && (
                <div className={styles.markRow}>
                  <button
                    type="button"
                    className="ac-button ac-button-primary"
                    disabled={pending || node.reading_done}
                    onClick={onMark}
                  >
                    {node.reading_done
                      ? 'Reading marked done'
                      : pending
                        ? 'Saving…'
                        : 'Mark reading done'}
                  </button>
                </div>
              )}
            </>
          )}

          {cta && roadmap && (
            <section className={styles.celebrate} aria-label="Skill complete">
              <span className={styles.celebrateIcon} aria-hidden="true">
                <Icon.Check size={20} />
              </span>
              <div>
                <p className={styles.celebrateTitle}>Skill complete</p>
                <p className={styles.cardText}>The path continues with {cta.title}.</p>
              </div>
              <Link className="ac-button ac-button-primary" href={nodeHref(roadmap.id, cta.id)}>
                Continue: {cta.title}
              </Link>
            </section>
          )}

          <div className={styles.reload}>
            <button
              type="button"
              className="ac-button ac-button-secondary ac-button-sm"
              onClick={onReload}
              disabled={pending}
            >
              Reload progress and access
            </button>
          </div>
        </article>

        {(previous || following) && (
          <nav className={styles.pager} aria-label="Neighbouring skills">
            {previous ? (
              <Link href={nodeHref(id, previous.id)} rel="prev">
                <Icon.ChevronLeft size={16} />
                <span>
                  <small>Previous</small>
                  {previous.title}
                </span>
              </Link>
            ) : (
              <span />
            )}
            {following ? (
              <Link href={nodeHref(id, following.id)} rel="next" data-end>
                <span>
                  <small>Next</small>
                  {following.title}
                </span>
                <Icon.ChevronRight size={16} />
              </Link>
            ) : (
              <span />
            )}
          </nav>
        )}
      </div>

      {roadmap && order.length > 0 && (
        <aside className={styles.outline} aria-label="In this roadmap">
          <h2 className={styles.outlineTitle}>In this roadmap</h2>
          <ol>
            {order.map((n) => {
              const status = skillStatus(n, roadmap.access);
              const current = n.id === node.id;
              const inner = (
                <>
                  <span className={styles.outlineDot} data-state={status} aria-hidden="true">
                    {status === 'Completed' && <Icon.Check size={11} />}
                    {status === 'Locked' && <Icon.Lock size={10} />}
                  </span>
                  <span>{n.title}</span>
                </>
              );
              return (
                <li key={n.id} data-current={current || undefined}>
                  {status === 'Locked' ? (
                    <span className={styles.outlineLocked}>{inner}</span>
                  ) : (
                    <Link href={nodeHref(id, n.id)} aria-current={current ? 'page' : undefined}>
                      {inner}
                    </Link>
                  )}
                </li>
              );
            })}
          </ol>
        </aside>
      )}
    </div>
  );
}

/* ------------------------------------------------------------- Next step */

function Strip({ roadmap }: { roadmap: Roadmap }) {
  const order = orderedNodes(roadmap);
  if (order.length < 2) return null;
  const nodes = roadmap.nodes;
  const index = Math.max(
    0,
    order.findIndex((n) => n.id === roadmap.next?.id),
  );
  const start = Math.max(0, Math.min(index - 3, order.length - 7));
  const slice = order.slice(start, start + 7);
  return (
    <ol className={styles.strip} aria-hidden="true">
      {slice.map((n) => {
        const full = nodes.find((x) => x.id === n.id)!;
        const state = roadmap.next?.id === n.id ? 'Current' : skillStatus(full, roadmap.access);
        return (
          <li key={n.id} data-state={state}>
            {state === 'Completed' ? (
              <Icon.Check size={14} />
            ) : state === 'Locked' ? (
              <Icon.Lock size={12} />
            ) : null}
          </li>
        );
      })}
    </ol>
  );
}

export function NextStep({ items }: { items: Roadmap[] }) {
  if (items.length === 0) {
    return (
      <EmptyState
        title="No followed roadmaps"
        description="Follow a roadmap in the Library to continue here."
        action={
          <Link className="ac-button ac-button-secondary" href="/library">
            Browse Library
          </Link>
        }
      />
    );
  }
  const primary = items.find((item) => item.next) ?? items[0];
  const others = items.filter((item) => item !== primary);
  const finished = primary.total > 0 && primary.completed === primary.total;
  return (
    <div className={styles.nextStep}>
      <article className={styles.hero}>
        <span className="ac-eyebrow">Astra Journey · {primary.title}</span>
        {primary.next ? (
          <h3 className={styles.heroTitle}>
            <Link href={nodeHref(primary.id, primary.next.id)}>Continue: {primary.next.title}</Link>
          </h3>
        ) : (
          <h3 className={styles.heroTitle}>{finished ? 'All skills complete' : primary.title}</h3>
        )}
        <div className={styles.bannerProgress}>
          <progress
            aria-label="Roadmap progress"
            className={styles.bar}
            value={primary.completed}
            max={primary.total || 1}
          />
          <span className="ac-tabular">
            {primary.completed} of {primary.total} skills
          </span>
        </div>
        <Strip roadmap={primary} />
        {primary.access !== 'full' && (
          <p className={styles.notice}>
            <Icon.Lock size={14} /> Membership required for full access.{' '}
            <Link href="/membership">View membership</Link>
          </p>
        )}
        <div className={styles.heroActions}>
          {primary.next && (
            <Link
              className="ac-button ac-button-primary"
              href={nodeHref(primary.id, primary.next.id)}
            >
              Continue learning <Icon.ArrowRight size={16} />
            </Link>
          )}
          <Link className="ac-button ac-button-secondary" href={roadmapHref(primary.id)}>
            View journey
          </Link>
        </div>
      </article>
      {others.length > 0 && (
        <section className={styles.also} aria-label="Also following">
          <h3 className={styles.cardTitle}>Also following</h3>
          <ul>
            {others.map((item) => (
              <li key={item.id}>
                <Link href={roadmapHref(item.id)}>{item.title}</Link>
                <span className="ac-tabular">
                  {item.completed} / {item.total}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

export function Breadcrumb({ children }: { children: ReactNode }) {
  return (
    <nav aria-label="Learning navigation" className={styles.crumbs}>
      {children}
    </nav>
  );
}

export function TrackFilter({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <label className={styles.filter}>
      <span>Track</span>
      <select className="ac-select" value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">All tracks</option>
        <option value="dsa">DSA</option>
        <option value="beyond-leetcode">Beyond LeetCode</option>
      </select>
    </label>
  );
}
