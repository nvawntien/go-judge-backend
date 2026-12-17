'use client';

import Link from 'next/link';
import { useEffect, useId, useMemo, useRef, useState, type CSSProperties } from 'react';
import { Icon } from '@/components/ui';
import type { LearningNode, NodeSummary, Roadmap } from './api';
import { layoutJourney, type JourneyNodeLayout } from './journeyLayout';
import styles from './Journey.module.css';

type Skill = Pick<NodeSummary, 'id' | 'title' | 'prerequisites'>;

// Longest prerequisite path determines depth. Preserve the author's ordering
// within each depth, including when a prerequisite appears later in the input.
export function levels<T extends Skill>(nodes: readonly T[]): T[][] | null {
  const depth = new Map<string, number>();
  if (new Set(nodes.map((n) => n.id)).size !== nodes.length) return null;
  while (depth.size < nodes.length) {
    const before = depth.size;
    for (const node of nodes) {
      if (!node.id) return null;
      if (depth.has(node.id) || !node.prerequisites.every((id) => depth.has(id))) continue;
      depth.set(
        node.id,
        node.prerequisites.reduce((rank, id) => Math.max(rank, depth.get(id)! + 1), 0),
      );
    }
    if (before === depth.size) return null;
  }
  const rows: T[][] = [];
  for (const n of nodes) (rows[depth.get(n.id)!] ??= []).push(n);
  return rows;
}

/** Display state of a skill, read 1:1 from the roadmap payload. Nothing is unlocked client-side. */
export type SkillStatus = 'Completed' | 'In progress' | 'Available' | 'Locked';
export function skillStatus(node: NodeSummary, access: Roadmap['access']): SkillStatus {
  if (node.complete) return 'Completed';
  if (node.locked || !node.eligible || access !== 'full') return 'Locked';
  return node.reading_done || node.solved_practice ? 'In progress' : 'Available';
}

export const skillHref = (roadmapId: string, nodeId: string) =>
  `/library/${encodeURIComponent(roadmapId)}/nodes/${encodeURIComponent(nodeId)}`;

const MAX_LANE = 600;
const COMPACT_BELOW = 480;

function readSeen(roadmapId: string): string[] | null {
  try {
    const raw = window.sessionStorage.getItem(`astra-journey-seen:${roadmapId}`);
    const value = raw ? JSON.parse(raw) : null;
    return Array.isArray(value) ? value.filter((id): id is string => typeof id === 'string') : null;
  } catch {
    return null;
  }
}

function writeSeen(roadmapId: string, ids: string[]) {
  try {
    window.sessionStorage.setItem(`astra-journey-seen:${roadmapId}`, JSON.stringify(ids));
  } catch {
    /* storage unavailable: the choreography simply will not replay */
  }
}

export function skillActivityLabel(node: NodeSummary) {
  if (!node.total_practice) return 'Reading';
  return `Reading + ${node.total_practice} practice`;
}

export type SkillTreeProps =
  | {
      roadmap: Roadmap;
      onOpenNode?: (nodeId: string) => void;
      focusNodeId?: string;
      highlightIds?: ReadonlySet<string> | null;
    }
  | { draft: Skill[]; onSelect: (index: number) => void };

export function SkillTree(props: SkillTreeProps) {
  const [selected, setSelected] = useState('');
  const [hovered, setHovered] = useState('');
  const roadmap = 'roadmap' in props ? props.roadmap : null;
  const onOpenNode = 'roadmap' in props ? props.onOpenNode : undefined;
  const focusNodeId = 'roadmap' in props ? props.focusNodeId : undefined;
  const highlightIds = 'roadmap' in props ? props.highlightIds : null;
  const skills = 'draft' in props ? props.draft : props.roadmap.nodes;
  const rows = useMemo(() => levels(skills), [skills]);
  const popoverId = useId();
  const returnFocus = useRef<string>('');

  const [laneEl, setLaneEl] = useState<HTMLDivElement | null>(null);
  const [lane, setLane] = useState(MAX_LANE);
  const [measured, setMeasured] = useState(false);
  const [fresh, setFresh] = useState<ReadonlySet<string>>(new Set());

  useEffect(() => {
    if (!laneEl) return;
    if (typeof ResizeObserver === 'undefined') {
      setMeasured(true);
      return;
    }
    const apply = (width: number) => {
      if (width > 0) setLane(Math.max(280, Math.min(MAX_LANE, Math.floor(width))));
      setMeasured(true);
    };
    apply(laneEl.getBoundingClientRect().width);
    const observer = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry) apply(entry.contentRect.width);
    });
    observer.observe(laneEl);
    return () => observer.disconnect();
  }, [laneEl]);

  // Completion choreography is derived only from backend state: a skill that is complete now but
  // was not when this tab last showed the roadmap animates once. First visits never animate.
  useEffect(() => {
    if (!roadmap) return;
    const done = roadmap.nodes.filter((node) => node.complete).map((node) => node.id);
    const seen = readSeen(roadmap.id);
    if (seen) {
      const added = done.filter((id) => !seen.includes(id));
      if (added.length) setFresh(new Set(added));
    }
    writeSeen(roadmap.id, done);
  }, [roadmap]);

  useEffect(() => {
    if (!focusNodeId || !laneEl) return;
    const target = laneEl.querySelector<HTMLElement>(`[data-journey-node="${focusNodeId}"]`);
    if (!target) return;
    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    target.scrollIntoView?.({ block: 'center', behavior: reduce ? 'auto' : 'smooth' });
    setSelected(focusNodeId);
  }, [focusNodeId, laneEl]);

  useEffect(() => {
    if (!selected) return;
    const close = (restore: boolean) => {
      if (restore) returnFocus.current = selected;
      setSelected('');
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') close(true);
    };
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Element | null;
      if (target?.closest('[data-journey-node], [data-journey-popover]')) return;
      close(false);
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointer);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointer);
    };
  }, [selected]);

  // Escape returns focus to the node that opened the detail.
  useEffect(() => {
    if (selected || !returnFocus.current || !laneEl) return;
    const id = returnFocus.current;
    returnFocus.current = '';
    laneEl.querySelector<HTMLElement>(`[data-journey-node="${id}"]`)?.focus();
  }, [selected, laneEl]);

  if (!rows)
    return (
      <p role="status">
        Give every skill a unique ID and resolve missing or circular prerequisites to preview this
        tree.
      </p>
    );
  if (!rows.length) return <p>No skills yet.</p>;

  const compact = lane < COMPACT_BELOW;
  const layout = layoutJourney(rows, lane, compact, roadmap?.next?.id);
  const states = new Map<string, LearningNode>(roadmap?.nodes.map((n) => [n.id, n]));
  const byId = new Map(skills.map((n) => [n.id, n]));
  const title = (id: string) => byId.get(id)?.title || id;
  const activeLayout = layout.nodes.find((node) => node.id === selected);
  const focusEdgeNode = selected || hovered;
  const popoverWidth = Math.min(308, lane - 8);
  const popoverLeft = activeLayout
    ? Math.max(0, Math.min(lane - popoverWidth, activeLayout.x - popoverWidth / 2))
    : 0;
  const popoverTop = activeLayout
    ? activeLayout.y + activeLayout.size / 2 + (activeLayout.side === 'below' ? 76 : 14)
    : 0;
  const extra = activeLayout ? Math.max(0, popoverTop + 260 - layout.height) : 0;

  return (
    <section aria-label={roadmap ? 'Skill tree' : 'Roadmap preview'} className={styles.tree}>
      <div
        className={styles.lane}
        ref={setLaneEl}
        data-measured={measured || undefined}
        style={{ height: layout.height + extra }}
      >
        <svg
          data-journey-connectors
          aria-hidden="true"
          className={styles.connectors}
          width={lane}
          height={layout.height}
          viewBox={`0 0 ${lane} ${layout.height}`}
        >
          {layout.edges.map((edge) => {
            const done = !!states.get(edge.from)?.complete;
            const replay = done && fresh.has(edge.from);
            const isConnected =
              focusEdgeNode !== '' &&
              (edge.from === focusEdgeNode || edge.to === focusEdgeNode);
            return (
              <path
                key={`${edge.from}>${edge.to}`}
                d={edge.d}
                className={styles.edge}
                data-long={edge.long || undefined}
                data-done={done || undefined}
                data-active={isConnected || undefined}
                data-dim={(focusEdgeNode !== '' && !isConnected) || undefined}
                data-replay={replay || undefined}
                pathLength={replay ? 1 : undefined}
              />
            );
          })}
        </svg>

        <ol className={styles.nodes} aria-label="Skills in learning order">
          {layout.nodes.map((pos) => {
            const n = byId.get(pos.id)!;
            const state = states.get(n.id);
            const status: SkillStatus | 'Preview' =
              state && roadmap ? skillStatus(state, roadmap.access) : 'Preview';
            const recommended = roadmap?.next?.id === n.id;
            const dimmed = Boolean(highlightIds && highlightIds.size > 0 && !highlightIds.has(n.id));
            const progress =
              state && status === 'In progress'
                ? Math.round(
                    (((state.reading_done ? 1 : 0) + state.solved_practice) /
                      (1 + state.total_practice)) *
                      100,
                  )
                : null;
            const below = pos.side === 'below';
            const detail = state?.total_practice ? (
              below ? (
                <>
                  {state.solved_practice}/{state.total_practice}
                  <span className="ac-visually-hidden"> practice</span>
                </>
              ) : (
                `${state.solved_practice} / ${state.total_practice} practice`
              )
            ) : state ? (
              'Reading'
            ) : (
              `${n.prerequisites.length} prerequisites`
            );
            const requires = n.prerequisites.length
              ? 'Requires ' + n.prerequisites.map(title).join(', ')
              : 'Starting skill';
            const bubble = recommended
              ? state && (state.reading_done || state.solved_practice > 0)
                ? 'Continue'
                : 'Start'
              : null;
            const open = selected === n.id;
            return (
              <li
                className={styles.item}
                key={n.id}
                style={{
                  left: pos.x,
                  top: pos.y,
                  width: pos.size,
                  height: pos.size,
                  opacity: dimmed ? 0.3 : undefined,
                }}
              >
                <button
                  type="button"
                  className={styles.node}
                  data-journey-node={n.id}
                  data-state={status}
                  data-next={recommended}
                  data-open={open || undefined}
                  aria-expanded={roadmap ? open : undefined}
                  aria-controls={roadmap && open ? popoverId : undefined}
                  title={requires}
                  onMouseEnter={() => setHovered(n.id)}
                  onMouseLeave={() => setHovered((curr) => (curr === n.id ? '' : curr))}
                  onClick={() =>
                    'onSelect' in props
                      ? props.onSelect(skills.indexOf(n))
                      : setSelected(open ? '' : n.id)
                  }
                >
                  <span
                    className={styles.disc}
                    data-state={status}
                    data-next={recommended}
                    data-final={pos.final || undefined}
                    data-progress={progress !== null || undefined}
                    data-fresh={(status === 'Completed' && fresh.has(n.id)) || undefined}
                    data-reveal={(recommended && fresh.size > 0) || undefined}
                    style={progress !== null ? ({ '--p': `${progress}%` } as CSSProperties) : undefined}
                  >
                    <span className={styles.face}>
                      <NodeIcon pos={pos} status={status} node={state} />
                    </span>
                  </span>
                  {bubble && (
                    <span className={styles.bubble} aria-hidden="true">
                      {bubble}
                    </span>
                  )}
                  <span
                    className={styles.label}
                    data-side={pos.side}
                    style={{ maxWidth: labelWidth(pos, lane) }}
                  >
                    <strong className={styles.title}>{n.title || n.id}</strong>
                    <small className={styles.meta}>
                      {status} · {detail}
                    </small>
                    <span className="ac-visually-hidden">{requires}</span>
                  </span>
                </button>
              </li>
            );
          })}
        </ol>

        {roadmap && activeLayout && (
          <SkillDetail
            id={popoverId}
            roadmap={roadmap}
            node={states.get(activeLayout.id)!}
            final={activeLayout.final}
            title={title}
            style={{ left: popoverLeft, top: popoverTop, width: popoverWidth }}
            onOpenNode={onOpenNode}
            onClose={() => {
              returnFocus.current = activeLayout.id;
              setSelected('');
            }}
          />
        )}
      </div>
    </section>
  );
}

export function SkillDetail({
  id,
  roadmap,
  node,
  final,
  title,
  style,
  inline = false,
  onOpenNode,
  onClose,
}: {
  id: string;
  roadmap: Roadmap;
  node: LearningNode;
  final: boolean;
  title: (id: string) => string;
  style?: CSSProperties;
  inline?: boolean;
  onOpenNode?: (nodeId: string) => void;
  onClose: () => void;
}) {
  const status = skillStatus(node, roadmap.access);
  const headingId = `${id}-title`;
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (inline) return;
    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    panel.current?.scrollIntoView?.({ block: 'nearest', behavior: reduce ? 'auto' : 'smooth' });
  }, [node.id, inline]);
  const remaining = node.prerequisites.filter(
    (p) => !roadmap.nodes.find((n) => n.id === p)?.complete,
  );
  const quizzes = node.content?.practice.filter((p) => p.kind === 'quiz').length ?? 0;
  const problems = node.content ? node.content.practice.length - quizzes : 0;
  const resourcesCount = node.content?.resources.length ?? 0;
  const action =
    status === 'Locked'
      ? null
      : status === 'Completed'
        ? 'Review'
        : status === 'In progress'
          ? 'Continue'
          : 'Start';
  return (
    <div
      ref={panel}
      id={id}
      role="dialog"
      aria-modal="false"
      aria-labelledby={headingId}
      className={inline ? undefined : styles.popover}
      data-journey-popover
      data-state={status}
      style={style}
    >
      <div className={styles.popHead}>
        <span className={styles.popType}>
          {final ? <Icon.Trophy size={14} /> : node.total_practice ? <Icon.Code size={14} /> : <Icon.BookOpen size={14} />}
          {final ? 'Final skill · ' : ''}
          {skillActivityLabel(node)}
        </span>
        <button type="button" className={styles.popClose} onClick={onClose} aria-label="Close skill details">
          <Icon.X size={16} />
        </button>
      </div>
      <h3 id={headingId} className={styles.popTitle}>
        {node.title || node.id}
      </h3>
      <ul className={styles.checklist} aria-label="Skill requirements">
        <li data-ok={node.reading_done || undefined}>
          {node.reading_done ? <Icon.Check size={14} /> : <Icon.BookOpen size={14} />}
          {node.reading_done ? 'Reading done' : 'Reading not done'}
        </li>
        {node.total_practice > 0 && (
          <li data-ok={node.solved_practice >= node.total_practice || undefined}>
            {node.solved_practice >= node.total_practice ? <Icon.Check size={14} /> : <Icon.Code size={14} />}
            <span className="ac-tabular">
              Practice {node.solved_practice} / {node.total_practice} solved
            </span>
            {(problems > 0 || quizzes > 0) && (
              <small>
                {[problems && `${problems} problem${problems === 1 ? '' : 's'}`, quizzes && `${quizzes} quiz${quizzes === 1 ? '' : 'zes'}`]
                  .filter(Boolean)
                  .join(' · ')}
              </small>
            )}
          </li>
        )}
        {resourcesCount > 0 && (
          <li>
            <Icon.Link size={13} />
            <span className="ac-tabular">
              {resourcesCount} attached resource{resourcesCount === 1 ? '' : 's'}
            </span>
          </li>
        )}
      </ul>
      {status === 'Locked' ? (
        <p className={styles.reason} role="status">
          <Icon.Lock size={14} />
          <span>
            {roadmap.access !== 'full' ? (
              <>
                Membership required. <Link href="/membership">View membership</Link>
              </>
            ) : remaining.length ? (
              'Complete ' + remaining.map(title).join(', ') + ' to unlock this skill.'
            ) : (
              'This skill is currently unavailable.'
            )}
          </span>
        </p>
      ) : (
        <>
          {node.prerequisites.length > 0 && (
            <p className={styles.popMeta}>Builds on {node.prerequisites.map(title).join(', ')}</p>
          )}
          {onOpenNode ? (
            <button
              type="button"
              className={`ac-button ${action === 'Review' ? 'ac-button-secondary' : 'ac-button-primary'} ${styles.popAction}`}
              onClick={() => onOpenNode(node.id)}
            >
              {action}
              {action !== 'Review' && <Icon.ArrowRight size={16} />}
            </button>
          ) : (
            <Link
              className={`ac-button ${action === 'Review' ? 'ac-button-secondary' : 'ac-button-primary'} ${styles.popAction}`}
              href={skillHref(roadmap.id, node.id)}
            >
              {action}
              {action !== 'Review' && <Icon.ArrowRight size={16} />}
            </Link>
          )}
        </>
      )}
    </div>
  );
}

function labelWidth(pos: JourneyNodeLayout, lane: number) {
  if (pos.side === 'below') return Math.min(162, Math.max(104, Math.round(lane * 0.31)));
  const room =
    pos.side === 'right' ? lane - (pos.x + pos.size / 2 + 14) - 4 : pos.x - pos.size / 2 - 14 - 4;
  return Math.max(96, Math.min(220, Math.floor(room)));
}

function NodeIcon({
  pos,
  status,
  node,
}: {
  pos: JourneyNodeLayout;
  status: string;
  node?: NodeSummary;
}) {
  const size = pos.final ? 30 : pos.size < 56 ? 20 : 24;
  if (status === 'Locked') return <Icon.Lock size={size - 2} />;
  if (status === 'Completed') return <Icon.Check size={size} />;
  if (pos.final) return <Icon.Trophy size={size} />;
  return node?.total_practice ? <Icon.Code size={size} /> : <Icon.BookOpen size={size} />;
}
