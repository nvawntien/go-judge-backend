/**
 * Pure geometry for the Astra Journey path. It only positions nodes that already come from the
 * authoritative roadmap (see `levels()` in SkillTree.tsx); it never adds, reorders across levels,
 * or infers prerequisites. All numbers are CSS pixels inside a lane of `lane` px width.
 *
 * When a prerequisite depth row contains more skills than can fit comfortably side-by-side in a
 * vertical lane (for example 7–12 parallel skills in a 52-node curriculum), the row wraps into
 * clean visual sub-bands of at most 3 columns (desktop) or 2 columns (compact/mobile) so discs
 * and labels never collide while every prerequisite strictly precedes its dependents.
 */

export interface JourneySkill {
  id: string;
  prerequisites: string[];
}

export type LabelSide = 'left' | 'right' | 'below';

export interface JourneyNodeLayout {
  id: string;
  row: number;
  band: number;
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
  long?: boolean;
}

export interface JourneyLayout {
  nodes: JourneyNodeLayout[];
  edges: JourneyEdgeLayout[];
  height: number;
}

/** Horizontal offsets (percent of lane, from the centre) for consecutive single-node rows. */
export const ZIGZAG = [0, 18, 26, 18, 0, -18, -26, -18] as const;

const TOP_PAD = 56; // room for the "current node" bubble
const BOTTOM_PAD = 28;
const LABEL_BELOW = 86; // extra pitch for the label block under a node in a branch row
const BELOW_START = 78; // an edge leaves a below-labelled node under its label
const BUBBLE_CLEARANCE = 34; // an edge into the current node stops above its Start/Continue bubble
const BASE_GAP = 52;
const SUBBAND_GAP = 40; // tighter vertical rhythm between wrapped sub-bands of the same depth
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

  const standard = compact ? 58 : 64;
  const major = compact ? 70 : 76;
  const wide = compact ? 50 : 54;
  const scale = compact ? 0.75 : 1;
  const maxPerBand = compact || lane < 460 ? 2 : 3;

  const bands: { rowIndex: number; subIndex: number; skills: JourneySkill[]; depthBranch: boolean }[] = [];
  rows.forEach((row, rowIndex) => {
    const depthBranch = row.length > 1;
    if (row.length <= maxPerBand) {
      bands.push({ rowIndex, subIndex: 0, skills: row, depthBranch });
      return;
    }
    for (let start = 0, subIndex = 0; start < row.length; start += maxPerBand, subIndex += 1) {
      bands.push({
        rowIndex,
        subIndex,
        skills: row.slice(start, start + maxPerBand),
        depthBranch: true,
      });
    }
  });

  const nodes: JourneyNodeLayout[] = [];
  let single = 0;
  let cursor = TOP_PAD;
  let previous: { size: number; below: boolean; rowIndex: number } | null = null;

  bands.forEach((bandMeta, bandIndex) => {
    const { rowIndex, subIndex, skills: band, depthBranch } = bandMeta;
    const k = band.length;
    const branch = depthBranch || k > 1;
    const sizes = band.map((skill) =>
      skill.id === finalId ? major : branch && k >= 3 ? wide : standard,
    );
    const rowSize = Math.max(...sizes);
    if (previous) {
      const bubble =
        currentId && band.some((skill) => skill.id === currentId) ? BUBBLE_CLEARANCE : 0;
      const gap = subIndex > 0 && previous.rowIndex === rowIndex ? SUBBAND_GAP : BASE_GAP;
      cursor +=
        previous.size / 2 + (previous.below ? LABEL_BELOW : 0) + gap + bubble + rowSize / 2;
    } else {
      cursor += rowSize / 2;
    }

    band.forEach((skill, j) => {
      const size = sizes[j];
      let x: number;
      let side: LabelSide;
      if (k > 1) {
        const spread = k === 2 ? (compact ? 42 : 36) : Math.min(34, 72 / (k - 1));
        x = lane * ((50 + (j - (k - 1) / 2) * spread) / 100);
        side = 'below';
      } else if (depthBranch) {
        // Trailing single node of a wrapped multi-node depth row: center cleanly with below label
        x = lane * 0.5;
        side = 'below';
      } else {
        x = lane * ((50 + ZIGZAG[single % ZIGZAG.length] * scale) / 100);
        side = x <= lane / 2 + 1 ? 'right' : 'left';
      }
      x = clamp(x, size / 2 + 10, lane - size / 2 - 10);
      nodes.push({
        id: skill.id,
        row: rowIndex,
        band: bandIndex,
        x: round(x),
        y: round(cursor),
        size,
        side,
        final: skill.id === finalId,
      });
    });

    if (!depthBranch) single += 1;
    previous = { size: rowSize, below: branch, rowIndex };
  });

  const byId = new Map(nodes.map((node) => [node.id, node]));
  const edges: JourneyEdgeLayout[] = [];
  let leftArcCount = 0;
  let rightArcCount = 0;

  for (const skill of all) {
    const to = byId.get(skill.id);
    if (!to) continue;
    for (const prerequisite of skill.prerequisites) {
      const from = byId.get(prerequisite);
      if (!from) continue;
      const startY = from.y + from.size / 2 + (from.side === 'below' ? BELOW_START : 4);
      const endY = to.y - to.size / 2 - 6 - (to.id === currentId ? BUBBLE_CLEARANCE : 0);
      const bandSpan = to.band - from.band;
      let d: string;
      if (bandSpan > 1) {
        // Skips visual band(s): arc through the nearest lane edge; distribute parallel channels
        // gently when many long edges exist while keeping single-skip tests at 14 / lane-14 first.
        const useLeft = (from.x + to.x) / 2 < lane / 2;
        const slot = useLeft ? leftArcCount++ : rightArcCount++;
        const offset = 14 + (slot % 4) * (slot === 0 ? 0 : 4);
        const edgeX = useLeft ? offset : lane - offset;
        const dy = endY - startY;
        d = `M${round(from.x)} ${round(startY)} C${edgeX} ${round(startY + dy * 0.25)} ${edgeX} ${round(endY - dy * 0.25)} ${round(to.x)} ${round(endY)}`;
      } else {
        const mid = (startY + endY) / 2;
        d = `M${round(from.x)} ${round(startY)} C${round(from.x)} ${round(mid)} ${round(to.x)} ${round(mid)} ${round(to.x)} ${round(endY)}`;
      }
      edges.push({ from: from.id, to: to.id, d, long: bandSpan > 1 || undefined });
    }
  }

  const last = previous as { size: number; below: boolean } | null;
  const height = round(
    cursor + (last ? last.size / 2 + (last.below ? LABEL_BELOW : 0) : 0) + BOTTOM_PAD,
  );
  return { nodes, edges, height };
}
