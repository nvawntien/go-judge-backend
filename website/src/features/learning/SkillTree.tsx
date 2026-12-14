import Link from 'next/link';
import { useState } from 'react';
import type { NodeSummary, Roadmap } from './api';
import styles from './SkillTree.module.css';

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

export function SkillTree(
  props: { roadmap: Roadmap } | { draft: Skill[]; onSelect: (index: number) => void },
) {
  const [selected, setSelected] = useState('');
  const roadmap = 'roadmap' in props ? props.roadmap : null;
  const skills = 'draft' in props ? props.draft : props.roadmap.nodes;
  const rows = levels(skills);
  if (!rows)
    return (
      <p role="status">
        Give every skill a unique ID and resolve missing or circular prerequisites to preview this
        tree.
      </p>
    );
  if (!rows.length) return <p>No skills yet.</p>;
  const width = Math.max(...rows.map((row) => row.length)) * 100;
  const points = new Map<string, { x: number; y: number }>();
  rows.forEach((row, rank) =>
    row.forEach((skill, i) =>
      points.set(skill.id, { x: width / 2 + (i - (row.length - 1) / 2) * 100, y: rank * 100 }),
    ),
  );
  const states = new Map(roadmap?.nodes.map((n) => [n.id, n]));
  const active = skills.find((n) => n.id === selected);
  const title = (id: string) => skills.find((n) => n.id === id)?.title || id;
  const remaining = active?.prerequisites.filter((id) => !states.get(id)?.complete) ?? [];
  return (
    <section aria-label={roadmap ? 'Skill tree' : 'Roadmap preview'} className={styles.tree}>
      <div
        className={styles.scroll}
        tabIndex={0}
        role="region"
        aria-label="Skills and prerequisites"
      >
        <div
          className={styles.map}
          style={{
            minWidth: width * 1.46,
            maxWidth: Math.max(320, width * 2.45),
            height: rows.length * 160,
          }}
        >
          <svg
            aria-hidden="true"
            viewBox={`0 0 ${width} ${rows.length * 100}`}
            preserveAspectRatio="none"
          >
            {skills.map((n) =>
              n.prerequisites.map((id) => {
                const a = points.get(id)!,
                  b = points.get(n.id)!;
                const y = a.y + 74;
                const mid = (y + b.y) / 2;
                const route =
                  b.y - a.y === 100
                    ? `M${a.x} ${y} C${a.x} ${mid} ${b.x} ${mid} ${b.x} ${b.y}`
                    : `M${a.x} ${y} V${y + 12} H3 V${b.y - 12} H${b.x} V${b.y}`;
                return (
                  <path
                    key={id}
                    d={route}
                    vectorEffect="non-scaling-stroke"
                    stroke={states.get(id)?.complete ? 'var(--accent)' : 'var(--text2)'}
                    strokeDasharray={roadmap && !states.get(id)?.complete ? '5 4' : undefined}
                  />
                );
              }),
            )}
          </svg>
          {rows.map((row, rank) => (
            <div key={rank} className={styles.row}>
              {row.map((n) => {
                const state = states.get(n.id);
                const locked =
                  state && (state.locked || !state.eligible || roadmap?.access !== 'full');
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
                const content = (
                  <>
                    <span className={styles.badge}>
                      {state?.complete ? '✓ ' : locked ? '◇ ' : ''}
                      {status}
                    </span>
                    <strong>{n.title || n.id}</strong>
                    <small>
                      {recommended
                        ? 'Recommended'
                        : state?.total_practice
                          ? `${state.solved_practice} / ${state.total_practice} practice`
                          : state
                            ? 'Reading'
                            : `${n.prerequisites.length} prerequisites`}
                    </small>
                  </>
                );
                const attrs = {
                  className: styles.tile,
                  'data-state': status,
                  'data-next': recommended,
                  title: n.prerequisites.length
                    ? 'Requires ' + n.prerequisites.map(title).join(', ')
                    : 'Starting skill',
                };
                return (
                  <div className={styles.slot} key={n.id} style={{ width: 10000 / width + '%' }}>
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
                  </div>
                );
              })}
            </div>
          ))}
        </div>
      </div>
      <div role="status" aria-live="polite">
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
    </section>
  );
}
