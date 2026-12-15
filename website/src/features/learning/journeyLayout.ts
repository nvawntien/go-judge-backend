/**
 * Pure geometry for the Astra Journey path. It only positions nodes that already come from the
 * authoritative roadmap (see `levels()` in SkillTree.tsx); it never adds, reorders across levels,
 * or infers prerequisites. All numbers are CSS pixels inside a lane of `lane` px width.
 */

export interface JourneySkill {
  id: string;
  prerequisites: string[];
}

export type LabelSide = 'left' | 'right' | 'below';

export interface JourneyNodeLayout {
  id: string;
  row: number;
  x: number;
  y: number;
  size: number;
  side: LabelSide;
  final: boolean;
}

export interface JourneyEdgeLayout {
  from: string;
  to: string;
  d: string;
}

export interface JourneyLayout {
  nodes: JourneyNodeLayout[];
  edges: JourneyEdgeLayout[];
  height: number;
}

/** Horizontal offsets (percent of lane, from the centre) for consecutive single-node rows. */
export const ZIGZAG = [0, 18, 26, 18, 0, -18, -26, -18] as const;

const TOP_PAD = 56; // room for the "current node" bubble
const BOTTOM_PAD = 24;
const LABEL_BELOW = 84; // extra pitch for the label block under a node in a branch row
const BELOW_START = 78; // an edge leaves a below-labelled node under its label
const BUBBLE_CLEARANCE = 34; // an edge into the current node stops above its Start/Continue bubble
const BASE_GAP = 52;
const clamp = (value: number, min: number, max: number) => Math.max(min, Math.min(max, value));
const round = (value: number) => Math.round(value * 10) / 10;

export function layoutJourney(
  rows: JourneySkill[][],
  lane: number,
  compact: boolean,
  currentId?: string | null,
): JourneyLayout {
  const all = rows.flat();
  const required = new Set(all.flatMap((skill) => skill.prerequisites));
  const sinks = all.filter((skill) => !required.has(skill.id));
  const finalId = all.length >= 3 && sinks.length === 1 ? sinks[0].id : null;

  const standard = compact ? 60 : 64;
  const major = compact ? 72 : 76;
  const wide = 52;
  const scale = compact ? 0.75 : 1;

  const nodes: JourneyNodeLayout[] = [];
  let single = 0;
  let cursor = TOP_PAD;
  let previous: { size: number; below: boolean } | null = null;

  rows.forEach((row, rowIndex) => {
    const k = row.length;
    const branch = k > 1;
    const sizes = row.map((skill) =>
      skill.id === finalId ? major : branch && k >= 3 ? wide : standard,
    );
    const rowSize = Math.max(...sizes);
    if (previous) {
      // The row holding the current node gets extra room for its Start/Continue bubble.
      const bubble =
        currentId && row.some((skill) => skill.id === currentId) ? BUBBLE_CLEARANCE : 0;
      cursor +=
        previous.size / 2 + (previous.below ? LABEL_BELOW : 0) + BASE_GAP + bubble + rowSize / 2;
    } else {
      cursor += rowSize / 2;
    }

    row.forEach((skill, j) => {
      const size = sizes[j];
      let x: number;
      let side: LabelSide;
      if (branch) {
        const spread = Math.min(36, 76 / (k - 1));
        x = lane * ((50 + (j - (k - 1) / 2) * spread) / 100);
        side = 'below';
      } else {
        x = lane * ((50 + ZIGZAG[single % ZIGZAG.length] * scale) / 100);
        side = x <= lane / 2 + 1 ? 'right' : 'left';
      }
      x = clamp(x, size / 2 + 4, lane - size / 2 - 4);
      nodes.push({
        id: skill.id,
        row: rowIndex,
        x: round(x),
        y: round(cursor),
        size,
        side,
        final: skill.id === finalId,
      });
    });

    if (!branch) single += 1;
    previous = { size: rowSize, below: branch };
  });

  const byId = new Map(nodes.map((node) => [node.id, node]));
  const edges: JourneyEdgeLayout[] = [];
  for (const skill of all) {
    const to = byId.get(skill.id);
    if (!to) continue;
    for (const prerequisite of skill.prerequisites) {
      const from = byId.get(prerequisite);
      if (!from) continue;
      const startY = from.y + from.size / 2 + (from.side === 'below' ? BELOW_START : 4);
      const endY = to.y - to.size / 2 - 6 - (to.id === currentId ? BUBBLE_CLEARANCE : 0);
      const span = to.row - from.row;
      let d: string;
      if (span > 1) {
        // Skips a level: arc through the nearest lane edge so it never crosses intermediate nodes.
        const edgeX = (from.x + to.x) / 2 < lane / 2 ? 14 : lane - 14;
        const dy = endY - startY;
        d = `M${round(from.x)} ${round(startY)} C${edgeX} ${round(startY + dy * 0.25)} ${edgeX} ${round(endY - dy * 0.25)} ${round(to.x)} ${round(endY)}`;
      } else {
        const mid = (startY + endY) / 2;
        d = `M${round(from.x)} ${round(startY)} C${round(from.x)} ${round(mid)} ${round(to.x)} ${round(mid)} ${round(to.x)} ${round(endY)}`;
      }
      edges.push({ from: from.id, to: to.id, d });
    }
  }

  const last = previous as { size: number; below: boolean } | null;
  const height = round(
    cursor + (last ? last.size / 2 + (last.below ? LABEL_BELOW : 0) : 0) + BOTTOM_PAD,
  );
  return { nodes, edges, height };
}
