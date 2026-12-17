'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState, type CSSProperties, type ReactNode } from 'react';
import { RichText } from '@/components/RichText';
import { Select } from '@/components/primitives';
import { EmptyState, Icon } from '@/components/ui';
import { problemApi } from '@/lib/api';
import type { Me } from '@/lib/types';
import type { Achievements, LearningNode, NodeSummary, Roadmap } from './api';
import {
  classifyLearningResource,
  extractReadingSections,
  resolveKnowledgeUnits,
} from './curriculumUnits';
import { FullSkillMap } from './FullSkillMap';
import { SkillTree, levels, skillStatus } from './SkillTree';
import { useAchievements } from './useAchievements';
import styles from './JourneyViews.module.css';

/* Presentation for Astra Journey. Every state shown here is read from the roadmap payload;
   nothing is computed, unlocked or awarded on the client. */

export const roadmapHref = (id: string) => `/library/${encodeURIComponent(id)}`;
export const nodeHref = (id: string, node: string) =>
  `${roadmapHref(id)}/nodes/${encodeURIComponent(node)}`;

const TRACKS: { track: Roadmap['track']; label: string }[] = [
  { track: 'dsa', label: 'Data Structures & Algorithms' },
  { track: 'system-design', label: 'System Design' },
  { track: 'beyond-leetcode', label: 'Beyond LeetCode' },
];
const trackLabel = (track: Roadmap['track']) =>
  TRACKS.find((item) => item.track === track)?.label ?? track;

/** Nodes in the same level order the path uses (falls back to authored order if levels are invalid). */
function orderedNodes(roadmap: Roadmap): LearningNode[] {
  const rows = levels(roadmap.nodes);
  if (!rows) return roadmap.nodes;
  return rows.flat().map((skill) => roadmap.nodes.find((n) => n.id === skill.id)!);
}

function practiceCount(roadmap: Roadmap) {
  return roadmap.nodes.reduce((sum, n) => sum + n.total_practice, 0);
}

function edgeCount(roadmap: Roadmap) {
  return roadmap.nodes.reduce((sum, n) => sum + n.prerequisites.length, 0);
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
  const gx = Math.max(12, Math.min(28, 152 / Math.max(1, rows.length - 1)));
  const gy = Math.max(6, Math.min(20, 74 / Math.max(1, tallest - 1)));
  const width = (rows.length - 1) * gx + 16;
  const height = Math.max(24, (tallest - 1) * gy + 16);
  const point = new Map<string, { x: number; y: number }>();
  rows.forEach((row, col) =>
    row.forEach((node, i) =>
      point.set(node.id, { x: 8 + col * gx, y: height / 2 + (i - (row.length - 1) / 2) * gy }),
    ),
  );
  const radius = roadmap.nodes.length > 24 ? 3 : rows.length > 8 ? 4.2 : 5.5;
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
            r={radius}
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

export function SkillMap({
  items,
  onOpenRoadmap,
  onOpenNode,
}: {
  items: Roadmap[];
  onOpenRoadmap?: (roadmapId: string) => void;
  onOpenNode?: (roadmapId: string, nodeId: string) => void;
}) {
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
                <RoadmapRow
                  item={item}
                  onOpenRoadmap={onOpenRoadmap}
                  onOpenNode={onOpenNode}
                />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

function RoadmapRow({
  item,
  onOpenRoadmap,
  onOpenNode,
}: {
  item: Roadmap;
  onOpenRoadmap?: (roadmapId: string) => void;
  onOpenNode?: (roadmapId: string, nodeId: string) => void;
}) {
  const finished = item.total > 0 && item.completed === item.total;
  const pct = item.total > 0 ? Math.round((item.completed / item.total) * 100) : 0;
  const practices = practiceCount(item);
  const edges = edgeCount(item);
  return (
    <article className={styles.row} data-access={item.access}>
      <div className={styles.map} aria-hidden="true">
        <Mini roadmap={item} />
      </div>
      <div className={styles.rowMain}>
        <h3 className={styles.rowTitle}>
          {onOpenRoadmap ? (
            <button
              type="button"
              onClick={() => onOpenRoadmap(item.id)}
              style={{
                padding: 0,
                border: 0,
                background: 'none',
                color: 'var(--text)',
                font: 'inherit',
                textAlign: 'left',
              }}
            >
              {item.title}
            </button>
          ) : (
            <Link href={roadmapHref(item.id)}>{item.title}</Link>
          )}
          {item.followed && <span className={styles.chip}>Following</span>}
          {item.track === 'dsa' && item.access === 'full' ? (
            <span className={styles.chip}>Free</span>
          ) : (
            <span className={styles.chip} data-kind="premium">
              <Icon.Gem size={12} /> Premium
            </span>
          )}
        </h3>
        <p className={styles.rowMeta}>
          <span className="ac-tabular">
            {item.completed} / {item.total} skills
          </span>
          {' · '}
          <span className="ac-tabular">{edges} prerequisites</span>
          {practices > 0 && (
            <>
              {' · '}
              <span className="ac-tabular">{practices} practice activities</span>
            </>
          )}
        </p>
        {item.access !== 'full' && (
          <p className={styles.notice}>
            <Icon.Lock size={14} /> Membership required for full access.{' '}
            <Link href="/membership">View membership</Link>
          </p>
        )}
      </div>
      <div className={styles.rowAction}>
        {item.total > 0 && (
          <span className={styles.rowPct}>
            <Ring value={item.completed} total={item.total} size={40} />
            <span className="ac-tabular">{pct}%</span>
          </span>
        )}
        {item.next &&
          (onOpenNode ? (
            <button
              type="button"
              className="ac-button ac-button-primary"
              onClick={() => onOpenNode(item.id, item.next!.id)}
            >
              {item.completed > 0 ? 'Continue' : 'Start'}: {item.next.title}
            </button>
          ) : (
            <Link className="ac-button ac-button-primary" href={nodeHref(item.id, item.next.id)}>
              Continue: {item.next.title}
            </Link>
          ))}
        {!item.next && finished && (
          <span className={styles.done}>
            <Icon.Check size={16} /> All skills complete
          </span>
        )}
      </div>
    </article>
  );
}

/* -------------------------------------------------- learner achievements */

/** Authoritative XP, level and streak (learner achievements contract). Never derived here. */
export function HeaderStats({
  userId,
  data,
}: {
  userId: string;
  data?: Achievements | null;
}) {
  return (
    <div className={styles.headStats}>
      <LearnerStats key={userId} override={data} />
    </div>
  );
}

export function LearnerStats({
  variant = 'card',
  override,
}: {
  variant?: 'card' | 'inline';
  override?: Achievements | null;
}) {
  const state = useAchievements(override === undefined);
  if (override === undefined && state.status === 'idle') return null;
  if (override === undefined && state.status === 'error')
    return (
      <p className={styles.statsError} role="status">
        XP and streak are unavailable right now.
      </p>
    );
  const data =
    override !== undefined ? override : state.status === 'ready' ? state.data : null;
  const days = (n: number) => `${n} ${n === 1 ? 'day' : 'days'}`;
  return (
    <dl
      className={styles.stats}
      data-variant={variant}
      aria-label="Learning achievements"
      aria-busy={!data || undefined}
    >
      <div>
        <dt>Level</dt>
        <dd className="ac-tabular">{data ? data.level : '—'}</dd>
      </div>
      <div>
        <dt>
          <Icon.Zap size={14} /> XP
        </dt>
        <dd className="ac-tabular">{data ? data.xp.toLocaleString() : '—'}</dd>
      </div>
      <div data-streak={data && data.current_streak > 0 ? true : undefined}>
        <dt>
          <Icon.Flame size={14} /> Streak
        </dt>
        <dd className="ac-tabular">
          {data ? days(data.current_streak) : '—'}
          {data && data.longest_streak > 0 && (
            <small>Best {days(data.longest_streak)}</small>
          )}
        </dd>
      </div>
    </dl>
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

export type RoadmapDisplayMode = 'guided' | 'map' | 'units';

export function RoadmapView({
  roadmap,
  user,
  pending,
  onFollow,
  signInHref,
  achievements,
  initialMode = 'guided',
  onOpenNode,
}: {
  roadmap: Roadmap;
  user: Me | null;
  pending: boolean;
  onFollow: () => void;
  signInHref: string;
  achievements?: Achievements | null;
  initialMode?: RoadmapDisplayMode;
  onOpenNode?: (nodeId: string) => void;
}) {
  const [mode, setMode] = useState<RoadmapDisplayMode>(initialMode);
  const [focusNodeId, setFocusNodeId] = useState('');
  const [unitJump, setUnitJump] = useState('');
  const [skillQuery, setSkillQuery] = useState('');

  const rows = useMemo(() => levels(roadmap.nodes), [roadmap.nodes]);
  const units = useMemo(() => resolveKnowledgeUnits(roadmap.nodes, rows), [roadmap.nodes, rows]);
  const byId = useMemo(() => new Map(roadmap.nodes.map((n) => [n.id, n])), [roadmap.nodes]);

  const highlightIds = useMemo(() => {
    const q = skillQuery.trim().toLowerCase();
    if (!q && !unitJump) return null;
    const targetUnit = unitJump ? units.find((u) => u.id === unitJump) : null;
    const unitSet = targetUnit ? new Set(targetUnit.nodes.map((n) => n.id)) : null;
    const matches = new Set<string>();
    for (const n of roadmap.nodes) {
      const okQuery = !q || n.title.toLowerCase().includes(q) || n.id.toLowerCase().includes(q);
      const okUnit = !unitSet || unitSet.has(n.id);
      if (okQuery && okUnit) matches.add(n.id);
    }
    return matches;
  }, [roadmap.nodes, skillQuery, unitJump, units]);

  const next = roadmap.next;
  const finished = roadmap.total > 0 && roadmap.completed === roadmap.total;
  const pct = roadmap.total > 0 ? Math.round((roadmap.completed / roadmap.total) * 100) : 0;
  const showExplorer = roadmap.nodes.length >= 4;

  return (
    <div className={styles.roadmap}>
      <div className={styles.cols} style={mode === 'map' ? { gridTemplateColumns: 'minmax(0, 1fr)' } : undefined}>
        <div className={styles.path}>
          <header className={`${styles.unit} ac-inverse`}>
            <div className={styles.unitCopy}>
              <span className={styles.unitEyebrow}>{trackLabel(roadmap.track)}</span>
              <h2 className={styles.unitTitle}>{roadmap.title}</h2>
              <div className={styles.bannerProgress}>
                <progress
                  aria-label="Roadmap progress"
                  className={styles.bar}
                  value={roadmap.completed}
                  max={roadmap.total || 1}
                />
                <span className="ac-tabular">
                  {roadmap.completed} of {roadmap.total} skills complete
                  <span className={styles.pct}> · {pct}%</span>
                </span>
              </div>
            </div>
            {next ? (
              onOpenNode ? (
                <button
                  type="button"
                  className={`ac-button ac-button-primary ${styles.unitAction}`}
                  onClick={() => onOpenNode(next.id)}
                >
                  <span className={styles.actionLong}>
                    {next.reading_done || next.solved_practice ? 'Continue' : 'Start'}: {next.title}
                  </span>
                  <span className={styles.actionShort} aria-hidden="true">
                    {next.reading_done || next.solved_practice ? 'Continue' : 'Start'}
                  </span>
                  <Icon.ArrowRight size={16} />
                </button>
              ) : (
                <Link
                  className={`ac-button ac-button-primary ${styles.unitAction}`}
                  href={nodeHref(roadmap.id, next.id)}
                >
                  <span className={styles.actionLong}>
                    {next.reading_done || next.solved_practice ? 'Continue' : 'Start'}: {next.title}
                  </span>
                  <span className={styles.actionShort} aria-hidden="true">
                    {next.reading_done || next.solved_practice ? 'Continue' : 'Start'}
                  </span>
                  <Icon.ArrowRight size={16} />
                </Link>
              )
            ) : finished ? (
              <span className={styles.done}>
                <Icon.Check size={16} /> All skills complete
              </span>
            ) : null}
          </header>

          {showExplorer && (
            <div className={styles.explorerBar}>
              <div className={styles.modeTabs} role="tablist" aria-label="Journey view mode">
                <button
                  type="button"
                  role="tab"
                  className={styles.modeTab}
                  aria-selected={mode === 'guided'}
                  onClick={() => setMode('guided')}
                >
                  Guided Path
                </button>
                <button
                  type="button"
                  role="tab"
                  className={styles.modeTab}
                  aria-selected={mode === 'map'}
                  onClick={() => setMode('map')}
                >
                  Full Skill Map ({roadmap.nodes.length})
                </button>
                <button
                  type="button"
                  role="tab"
                  className={styles.modeTab}
                  aria-selected={mode === 'units'}
                  onClick={() => setMode('units')}
                >
                  Knowledge Groups ({units.length})
                </button>
              </div>

              {mode === 'guided' && (
                <div className={styles.pathTools}>
                  <input
                    type="search"
                    className="ac-input"
                    placeholder="Find skill…"
                    aria-label="Find skill in path"
                    value={skillQuery}
                    onChange={(e) => setSkillQuery(e.target.value)}
                  />
                  {units.length > 1 && (
                    <Select
                      ariaLabel="Jump to knowledge group"
                      value={unitJump}
                      minMenuWidth={250}
                      options={[
                        { value: '', label: `All units (${units.length})` },
                        ...units.map((u) => ({
                          value: u.id,
                          label: `${String(u.number).padStart(2, '0')} · ${u.title}`,
                        })),
                      ]}
                      onChange={(nextUnit) => {
                        setUnitJump(nextUnit);
                        const found = units.find((u) => u.id === nextUnit)?.nodes[0];
                        if (found) setFocusNodeId(found.id);
                      }}
                    />
                  )}
                  {next && (
                    <button
                      type="button"
                      className="ac-button ac-button-secondary ac-button-sm"
                      onClick={() => setFocusNodeId(next.id)}
                    >
                      Current skill
                    </button>
                  )}
                </div>
              )}
            </div>
          )}

          {mode === 'guided' && (
            <SkillTree
              roadmap={roadmap}
              onOpenNode={onOpenNode}
              focusNodeId={focusNodeId}
              highlightIds={highlightIds}
            />
          )}

          {mode === 'map' && <FullSkillMap roadmap={roadmap} onOpenNode={onOpenNode} />}

          {mode === 'units' && (
            <div className={styles.unitList} aria-label="Knowledge groups">
              {units.map((u) => {
                const doneCount = u.nodes.filter((n) => n.complete).length;
                return (
                  <section key={u.id} className={styles.unitSection}>
                    <header className={styles.unitSectionHead}>
                      <div>
                        <span className="ac-eyebrow">Unit {String(u.number).padStart(2, '0')}</span>
                        <h3 className={styles.unitSectionTitle}>{u.title}</h3>
                        <p className={styles.unitSectionSub}>{u.summary}</p>
                      </div>
                      <span className="ac-tabular" style={{ fontSize: 13, color: 'var(--text2)', fontWeight: 560 }}>
                        {doneCount} / {u.nodes.length} complete
                      </span>
                    </header>
                    <ol className={styles.unitSkillGrid}>
                      {u.nodes.map((n) => {
                        const status = skillStatus(n, roadmap.access);
                        const isNext = roadmap.next?.id === n.id;
                        const remaining = n.prerequisites.filter((p) => !byId.get(p)?.complete);
                        return (
                          <li key={n.id} className={styles.unitSkillRow}>
                            <div className={styles.unitSkillMain}>
                              <span
                                className={styles.outlineDot}
                                data-state={status}
                                style={
                                  isNext
                                    ? {
                                        borderColor: 'var(--accent)',
                                        background: 'var(--accent)',
                                        color: 'var(--accent-ink)',
                                      }
                                    : undefined
                                }
                                aria-hidden="true"
                              >
                                {status === 'Completed' && <Icon.Check size={11} />}
                                {status === 'Locked' && <Icon.Lock size={10} />}
                              </span>
                              <div>
                                <strong style={{ fontSize: 14, fontWeight: 560 }}>{n.title}</strong>
                                <p className={styles.unitSkillMeta}>
                                  {isNext ? 'Recommended next · ' : `${status} · `}
                                  {n.total_practice > 0
                                    ? `Reading + ${n.solved_practice}/${n.total_practice} practice`
                                    : 'Reading'}
                                  {status === 'Locked' && remaining.length > 0
                                    ? ` · Requires ${remaining.map((p) => byId.get(p)?.title || p).join(', ')}`
                                    : n.prerequisites.length > 0
                                      ? ` · Builds on ${n.prerequisites.map((p) => byId.get(p)?.title || p).join(', ')}`
                                      : ' · Entry skill'}
                                </p>
                              </div>
                            </div>
                            {status !== 'Locked' &&
                              (onOpenNode ? (
                                <button
                                  type="button"
                                  className={`ac-button ac-button-sm ${isNext ? 'ac-button-primary' : 'ac-button-secondary'}`}
                                  onClick={() => onOpenNode(n.id)}
                                >
                                  {status === 'Completed' ? 'Review' : status === 'In progress' ? 'Continue' : 'Start'}
                                </button>
                              ) : (
                                <Link
                                  href={nodeHref(roadmap.id, n.id)}
                                  className={`ac-button ac-button-sm ${isNext ? 'ac-button-primary' : 'ac-button-secondary'}`}
                                >
                                  {status === 'Completed' ? 'Review' : status === 'In progress' ? 'Continue' : 'Start'}
                                </Link>
                              ))}
                          </li>
                        );
                      })}
                    </ol>
                  </section>
                );
              })}
            </div>
          )}
        </div>

        {mode !== 'map' && (
          <aside className={styles.rail} aria-label="Journey summary">
            {(user || achievements !== undefined) && (
              <section className={styles.card}>
                <h3 className={styles.cardTitle}>Your momentum</h3>
                <LearnerStats key={user?.id ?? 'preview'} override={achievements} />
              </section>
            )}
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

            {!next && !finished && (
              <section className={styles.card}>
                <h3 className={styles.cardTitle}>Up next</h3>
                <p className={styles.cardText}>No skill is available to start right now.</p>
              </section>
            )}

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
        )}
      </div>
    </div>
  );
}

/* ------------------------------------------------------------ Reading view */

// Learning keeps stable owner IDs. Resolve slugs only from visible entries in the roadmap track.
export function PracticeLinks({
  items,
  track,
  offlinePreview = false,
  previewCatalog = null,
}: {
  track: Roadmap['track'];
  items: NonNullable<LearningNode['content']>['practice'];
  offlinePreview?: boolean;
  previewCatalog?: ReadonlyMap<string, { slug: string; title: string }> | null;
}) {
  const [links, setLinks] = useState<ReadonlyMap<string, { slug: string; title: string }> | null>(
    offlinePreview ? previewCatalog : null,
  );
  useEffect(() => {
    if (offlinePreview) {
      setLinks(previewCatalog);
      return;
    }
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
  }, [items, track, offlinePreview, previewCatalog]);
  return (
    <ul className={styles.practice}>
      {items.map((item) => {
        if (item.kind === 'design')
          return (
            <li key={'design:' + item.id}>
              <span className={styles.practiceIcon} aria-hidden="true">
                <Icon.Route size={18} />
              </span>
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

function ResourceItem({
  title,
  url,
  pending,
}: {
  title: string;
  url: string;
  pending: boolean;
}) {
  const [embedOpen, setEmbedOpen] = useState(false);
  const info = useMemo(() => classifyLearningResource(title, url), [title, url]);

  return (
    <li className={styles.resourceCard}>
      <div className={styles.resourceHead}>
        <div className={styles.resourceLinkWrap}>
          <span className={styles.resourceBadge} data-cat={info.category}>
            {info.category === 'video' ? (
              <Icon.Play size={9} />
            ) : info.category === 'book' || info.category === 'lecture' ? (
              <Icon.BookOpen size={12} />
            ) : (
              <Icon.Link size={12} />
            )}
            {info.label}
          </span>
          <a
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className={styles.resourceAnchor}
          >
            {title}
          </a>
        </div>
        <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
          {info.host && <span className={styles.resourceHost}>{info.host}</span>}
          {info.youtubeId && (
            <button
              type="button"
              className="ac-button ac-button-secondary ac-button-sm"
              disabled={pending}
              aria-expanded={embedOpen}
              onClick={() => setEmbedOpen((open) => !open)}
            >
              {embedOpen ? 'Hide video' : 'Watch lecture'}
            </button>
          )}
        </div>
      </div>
      {info.youtubeId && embedOpen && (
        <div className={styles.videoFrameWrap}>
          <iframe
            src={`https://www.youtube-nocookie.com/embed/${encodeURIComponent(info.youtubeId)}?rel=0`}
            title={title}
            loading="lazy"
            referrerPolicy="strict-origin-when-cross-origin"
            allow="accelerometer; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
            allowFullScreen
          />
        </div>
      )}
    </li>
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
  offlinePreview = false,
  previewCatalog = null,
  onBackToRoadmap,
  onOpenNode,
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
  offlinePreview?: boolean;
  previewCatalog?: ReadonlyMap<string, { slug: string; title: string }> | null;
  onBackToRoadmap?: () => void;
  onOpenNode?: (nodeId: string) => void;
}) {
  const unavailable = node.locked || !node.eligible || !node.content || roadmap?.access !== 'full';
  const order = roadmap ? orderedNodes(roadmap) : [];
  const open = (n: NodeSummary) => roadmap && skillStatus(n, roadmap.access) !== 'Locked';
  const at = order.findIndex((n) => n.id === node.id);
  const previous = [...order.slice(0, Math.max(at, 0))].reverse().find((n) => open(n));
  const following = at >= 0 ? order.slice(at + 1).find((n) => open(n)) : undefined;
  const cta = node.complete && roadmap?.next && roadmap.next.id !== node.id ? roadmap.next : null;
  const sections = useMemo(
    () => (node.content ? extractReadingSections(node.content.reading) : []),
    [node.content],
  );

  return (
    <div className={styles.reading}>
      <div className={styles.readingMain}>
        <div className={styles.topbar}>
          {onBackToRoadmap ? (
            <button
              type="button"
              className={`ac-button ac-button-ghost ac-button-sm ${styles.back}`}
              disabled={pending}
              onClick={onBackToRoadmap}
            >
              <Icon.ChevronLeft size={16} /> {roadmap?.title ?? 'Roadmap'}
            </button>
          ) : (
            <Link className={styles.back} href={roadmapHref(id)}>
              <Icon.ChevronLeft size={16} /> {roadmap?.title ?? 'Roadmap'}
            </Link>
          )}
          {roadmap && !offlinePreview && (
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
              {node.total_practice > 0
                ? `Practice ${node.solved_practice} / ${node.total_practice} solved`
                : 'Reading-only lesson'}
            </span>
            <span className={styles.fact} data-ok={node.complete || undefined}>
              {node.complete ? 'Node complete' : 'Node incomplete'}
            </span>
          </div>

          {node.prerequisites.length > 0 && (
            <p className={styles.prereq}>
              Prerequisites:{' '}
              {node.prerequisites.map((p, i) => {
                const label = roadmap?.nodes.find((n) => n.id === p)?.title ?? p;
                return (
                  <span key={p}>
                    {i ? ', ' : ''}
                    {onOpenNode ? (
                      <button
                        type="button"
                        disabled={pending}
                        onClick={() => onOpenNode(p)}
                        style={{
                          padding: 0,
                          border: 0,
                          background: 'none',
                          color: 'var(--accent-fg)',
                          font: 'inherit',
                        }}
                      >
                        {label}
                      </button>
                    ) : (
                      <Link href={nodeHref(id, p)}>{label}</Link>
                    )}
                  </span>
                );
              })}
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
              {sections.length > 1 && (
                <div className={styles.readingToc} aria-label="Lesson topics">
                  <strong>In this lesson:</strong>
                  {sections.map((sec) => (
                    <span key={sec} className={styles.readingTocChip}>
                      {sec}
                    </span>
                  ))}
                </div>
              )}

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
                    offlinePreview={offlinePreview}
                    previewCatalog={previewCatalog}
                  />
                  {user && !offlinePreview && (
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
                  <h3 className={styles.blockTitle}>Learning resources</h3>
                  <ul className={styles.resources}>
                    {node.content!.resources.map((r) => (
                      <ResourceItem key={r.url} title={r.title} url={r.url} pending={pending} />
                    ))}
                  </ul>
                </section>
              )}

              {user && !offlinePreview && (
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
              {onOpenNode ? (
                <button
                  type="button"
                  disabled={pending}
                  className="ac-button ac-button-primary"
                  onClick={() => onOpenNode(cta.id)}
                >
                  Continue: {cta.title}
                </button>
              ) : (
                <Link className="ac-button ac-button-primary" href={nodeHref(roadmap.id, cta.id)}>
                  Continue: {cta.title}
                </Link>
              )}
            </section>
          )}

          {!offlinePreview && (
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
          )}
        </article>

        {(previous || following) && (
          <nav className={styles.pager} aria-label="Neighbouring skills">
            {previous ? (
              onOpenNode ? (
                <button
                  type="button"
                  disabled={pending}
                  className="ac-button ac-button-secondary"
                  style={{ justifyContent: 'flex-start', height: 'auto', padding: '12px 14px' }}
                  onClick={() => onOpenNode(previous.id)}
                >
                  <Icon.ChevronLeft size={16} />
                  <span style={{ textAlign: 'left' }}>
                    <small style={{ display: 'block', color: 'var(--text2)' }}>Previous</small>
                    {previous.title}
                  </span>
                </button>
              ) : (
                <Link href={nodeHref(id, previous.id)} rel="prev">
                  <Icon.ChevronLeft size={16} />
                  <span>
                    <small>Previous</small>
                    {previous.title}
                  </span>
                </Link>
              )
            ) : (
              <span />
            )}
            {following ? (
              onOpenNode ? (
                <button
                  type="button"
                  disabled={pending}
                  className="ac-button ac-button-secondary"
                  style={{ justifyContent: 'flex-end', height: 'auto', padding: '12px 14px' }}
                  onClick={() => onOpenNode(following.id)}
                >
                  <span style={{ textAlign: 'right' }}>
                    <small style={{ display: 'block', color: 'var(--text2)' }}>Next</small>
                    {following.title}
                  </span>
                  <Icon.ChevronRight size={16} />
                </button>
              ) : (
                <Link href={nodeHref(id, following.id)} rel="next" data-end>
                  <span>
                    <small>Next</small>
                    {following.title}
                  </span>
                  <Icon.ChevronRight size={16} />
                </Link>
              )
            ) : (
              <span />
            )}
          </nav>
        )}
      </div>

      {roadmap && order.length > 0 && (
        <aside className={styles.outline} aria-label="In this roadmap">
          <h2 className={styles.outlineTitle}>In this roadmap ({order.length})</h2>
          <ol style={{ maxHeight: 'calc(100dvh - 140px)', overflowY: 'auto', paddingRight: 4 }}>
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
                  ) : onOpenNode ? (
                    <button
                      type="button"
                      disabled={pending}
                      aria-current={current ? 'page' : undefined}
                      onClick={() => onOpenNode(n.id)}
                      style={{
                        display: 'flex',
                        width: '100%',
                        alignItems: 'center',
                        gap: 10,
                        padding: '6px 8px',
                        border: 0,
                        borderRadius: 'var(--radius-md)',
                        background: current ? 'var(--accent-soft)' : 'transparent',
                        color: current ? 'var(--text)' : 'var(--text2)',
                        fontSize: 13,
                        fontWeight: current ? 560 : 400,
                        textAlign: 'left',
                      }}
                    >
                      {inner}
                    </button>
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
      <section className={styles.onboard} aria-labelledby="onboard-title">
        <div>
          <span className="ac-eyebrow">Astra Journey</span>
          <h3 id="onboard-title" className={styles.heroTitle}>
            No followed roadmaps yet
          </h3>
          <p className={styles.cardText}>Three ways to begin. Your progress appears here as you go.</p>
        </div>
        <ol className={styles.steps}>
          <li>
            <Link href="/library">
              <span className={styles.stepIcon} aria-hidden="true">
                <Icon.Route size={18} />
              </span>
              <span>
                <strong>Follow a roadmap</strong>
                <small>Pick a skill path in the Library</small>
              </span>
            </Link>
          </li>
          <li>
            <Link href="/problems">
              <span className={styles.stepIcon} aria-hidden="true">
                <Icon.Code size={18} />
              </span>
              <span>
                <strong>Solve a first problem</strong>
                <small>Run tests, then submit to the judge</small>
              </span>
            </Link>
          </li>
          <li>
            <Link href="/contests">
              <span className={styles.stepIcon} aria-hidden="true">
                <Icon.Trophy size={18} />
              </span>
              <span>
                <strong>Join a contest</strong>
                <small>Register for an upcoming round</small>
              </span>
            </Link>
          </li>
        </ol>
      </section>
    );
  }
  const primary = items.find((item) => item.next) ?? items[0];
  const others = items.filter((item) => item !== primary);
  const finished = primary.total > 0 && primary.completed === primary.total;
  return (
    <div className={styles.nextStep}>
      <article className={`${styles.hero} ac-inverse`}>
        <div className={styles.heroCopy}>
          <span className="ac-eyebrow">Continue your journey · {primary.title}</span>
          {primary.next ? (
            <h3 className={styles.heroTitle}>
              <Link href={nodeHref(primary.id, primary.next.id)}>{primary.next.title}</Link>
            </h3>
          ) : (
            <h3 className={styles.heroTitle}>{finished ? 'All skills complete' : primary.title}</h3>
          )}
          {primary.next && (
            <p className={styles.cardText}>
              {primary.next.total_practice > 0
                ? `Reading + ${primary.next.total_practice} practice`
                : 'Reading'}
              {primary.next.reading_done ? ' · reading done' : ''}
            </p>
          )}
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
        </div>
        <div className={styles.heroPath}>
          <Strip roadmap={primary} />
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

const LEARNING_TRACK_OPTIONS = [
  { value: '', label: 'All tracks' },
  { value: 'dsa', label: 'DSA' },
  { value: 'beyond-leetcode', label: 'Beyond LeetCode' },
  { value: 'system-design', label: 'System Design' },
] as const;

export function TrackFilter({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <div className={styles.filter}>
      <Select
        prefix="Track"
        ariaLabel="Filter roadmaps by track"
        value={value}
        options={LEARNING_TRACK_OPTIONS}
        minMenuWidth={200}
        onChange={onChange}
      />
    </div>
  );
}
