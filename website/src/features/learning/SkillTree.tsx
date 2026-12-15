'use client';

import Link from 'next/link';
import { useEffect, useMemo, useRef, useState } from 'react';
import { Icon } from '@/components/ui';
import type { NodeSummary, Roadmap } from './api';
import { layoutJourney, type JourneyNodeLayout } from './journeyLayout';
import styles from './Journey.module.css';

type Skill = Pick<NodeSummary, 'id' | 'title' | 'prerequisites'>;

// Longest prerequisite path determines depth. Preserve the author's ordering
// within each depth, including when a prerequisite appears later in the input.
export function levels(nodes: Skill[]) {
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
  const rows: Skill[][] = [];
  for (const n of nodes) (rows[depth.get(n.id)!] ??= []).push(n);
  return rows;
}

const MAX_LANE = 560;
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

export function SkillTree(
  props: { roadmap: Roadmap } | { draft: Skill[]; onSelect: (index: number) => void },
) {
  const [selected, setSelected] = useState('');
  const roadmap = 'roadmap' in props ? props.roadmap : null;
  const skills = 'draft' in props ? props.draft : props.roadmap.nodes;
  const rows = useMemo(() => levels(skills), [skills]);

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
    if (!selected) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setSelected('');
    };
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Element | null;
      if (target?.closest('[data-journey-node], [data-journey-popover]')) return;
      setSelected('');
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointer);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointer);
    };
  }, [selected]);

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
  const states = new Map(roadmap?.nodes.map((n) => [n.id, n]));
  const byId = new Map(skills.map((n) => [n.id, n]));
  const active = skills.find((n) => n.id === selected);
  const title = (id: string) => byId.get(id)?.title || id;
  const remaining = active?.prerequisites.filter((id) => !states.get(id)?.complete) ?? [];
  const activeLayout = layout.nodes.find((node) => node.id === selected);
  const popoverLeft = activeLayout ? Math.max(0, Math.min(lane - 264, activeLayout.x - 132)) : 0;
  const popoverTop = activeLayout
    ? activeLayout.y + activeLayout.size / 2 + (activeLayout.side === 'below' ? 64 : 14)
    : 0;

  return (
    <section aria-label={roadmap ? 'Skill tree' : 'Roadmap preview'} className={styles.tree}>
      <div
        className={styles.lane}
        ref={setLaneEl}
        data-measured={measured || undefined}
        style={{ height: layout.height }}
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
            return (
              <path
                key={`${edge.from}>${edge.to}`}
                d={edge.d}
                className={styles.edge}
                data-done={done || undefined}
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
            const locked = state && (state.locked || !state.eligible || roadmap?.access !== 'full');
            const status = !state
              ? 'Preview'
              : state.complete
                ? 'Completed'
                : locked
                  ? 'Locked'
                  : state.reading_done || state.solved_practice
                    ? 'In progress'
                    : 'Available';
            const recommended = roadmap?.next?.id === n.id;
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
            const content = (
              <>
                <span
                  className={styles.disc}
                  data-state={status}
                  data-next={recommended}
                  data-final={pos.final || undefined}
                  data-progress={progress !== null || undefined}
                  data-fresh={(status === 'Completed' && fresh.has(n.id)) || undefined}
                  data-reveal={(recommended && fresh.size > 0) || undefined}
                  style={
                    progress !== null
                      ? ({ '--p': `${progress}%` } as React.CSSProperties)
                      : undefined
                  }
                >
                  <span className={styles.face}>
                    <NodeIcon pos={pos} status={status} practice={state?.total_practice ?? 0} />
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
              </>
            );
            const attrs = {
              className: styles.node,
              'data-journey-node': true,
              'data-state': status,
              'data-next': recommended,
              title: requires,
            };
            return (
              <li
                className={styles.item}
                key={n.id}
                style={{ left: pos.x, top: pos.y, width: pos.size, height: pos.size }}
              >
                {roadmap && !locked ? (
                  <Link
                    {...attrs}
                    href={`/library/${encodeURIComponent(roadmap.id)}/nodes/${encodeURIComponent(n.id)}`}
                  >
                    {content}
                  </Link>
                ) : (
                  <button
                    {...attrs}
                    type="button"
                    aria-expanded={roadmap ? selected === n.id : undefined}
                    onClick={() =>
                      'onSelect' in props
                        ? props.onSelect(skills.indexOf(n))
                        : setSelected(selected === n.id ? '' : n.id)
                    }
                  >
                    {content}
                  </button>
                )}
              </li>
            );
          })}
        </ol>

        <div
          role="status"
          aria-live="polite"
          className={styles.popover}
          data-journey-popover
          data-open={active ? true : undefined}
          style={active ? { left: popoverLeft, top: popoverTop } : undefined}
        >
          {active && (
            <p className={styles.reason}>
              <strong>{active.title}</strong> ·{' '}
              {roadmap?.access !== 'full'
                ? 'Membership required.'
                : remaining.length
                  ? 'Complete ' + remaining.map(title).join(', ') + ' to unlock this skill.'
                  : 'This skill is currently unavailable.'}
            </p>
          )}
        </div>
      </div>
    </section>
  );
}

function labelWidth(pos: JourneyNodeLayout, lane: number) {
  if (pos.side === 'below') return Math.min(150, Math.max(96, Math.round(lane * 0.34 - 12)));
  const room =
    pos.side === 'right' ? lane - (pos.x + pos.size / 2 + 14) - 4 : pos.x - pos.size / 2 - 14 - 4;
  return Math.max(96, Math.min(220, Math.floor(room)));
}

function NodeIcon({
  pos,
  status,
  practice,
}: {
  pos: JourneyNodeLayout;
  status: string;
  practice: number;
}) {
  const size = pos.final ? 28 : pos.size < 56 ? 20 : 24;
  if (status === 'Locked') return <Icon.Lock size={size} />;
  if (pos.final) return <Icon.Trophy size={size} />;
  if (status === 'Completed') return <Icon.Check size={size} />;
  return practice > 0 ? <Icon.Code size={size} /> : <Icon.BookOpen size={size} />;
}
