import { isLearningId, safeResource } from '../api';

export interface DefinitionNode {
  id: string;
  title: string;
  prerequisites: string[];
  reading: string;
  practice: { kind: 'problem' | 'quiz' | 'design'; id: string }[];
  resources: { title: string; url: string }[];
}
export interface RoadmapDefinition {
  id: string;
  title: string;
  track: 'dsa' | 'beyond-leetcode' | 'system-design';
  published: boolean;
  nodes: DefinitionNode[];
}
export const blankNode = (): DefinitionNode => ({
  id: '',
  title: '',
  reading: '',
  prerequisites: [],
  practice: [],
  resources: [],
});
export const blankDefinition = (): RoadmapDefinition => ({
  id: '',
  title: '',
  track: 'dsa',
  published: false,
  nodes: [blankNode()],
});
export function validationError(d: RoadmapDefinition): string | null {
  if (!isLearningId(d.id))
    return 'Use a roadmap ID of 1–64 letters, digits, underscores or hyphens, starting with a letter or digit.';
  if (!d.title.trim()) return 'Enter a roadmap title.';
  if (!d.nodes.length) return 'Add at least one node.';
  const nodes = new Map(d.nodes.map((n) => [n.id, n]));
  if (nodes.size !== d.nodes.length) return 'Node IDs must be unique.';
  for (const n of d.nodes) {
    if (!isLearningId(n.id)) return 'Every node needs a valid 1–64 character ID.';
    if (!n.title.trim() || !n.reading.trim()) return `Enter a title and reading for node ${n.id}.`;
    if (new Set(n.prerequisites).size !== n.prerequisites.length)
      return `Duplicate prerequisite in ${n.id}.`;
    if (n.prerequisites.some((p) => p === n.id)) return `Node ${n.id} cannot depend on itself.`;
    if (n.prerequisites.some((p) => !nodes.has(p))) return `Unknown prerequisite in ${n.id}.`;
    if (
      n.practice.some(
        (p) =>
          !(d.track === 'system-design' ? ['design', 'quiz'] : ['problem', 'quiz']).includes(
            p.kind,
          ) || !p.id.trim(),
      )
    )
      return `Enter an exact Problem or Quiz reference for ${n.id}.`;
    if (new Set(n.practice.map((p) => JSON.stringify([p.kind, p.id]))).size !== n.practice.length)
      return `Duplicate practice reference in ${n.id}.`;
    if (n.resources.some((r) => !r.title.trim() || !safeResource(r.url)))
      return `Resources in ${n.id} need a title and an HTTP(S) URL without credentials.`;
  }
  const visiting = new Set<string>(),
    visited = new Set<string>();
  const visit = (id: string): boolean => {
    if (visiting.has(id)) return false;
    if (visited.has(id)) return true;
    visiting.add(id);
    for (const p of nodes.get(id)!.prerequisites) if (!visit(p)) return false;
    visiting.delete(id);
    visited.add(id);
    return true;
  };
  if (!d.nodes.every((n) => visit(n.id)))
    return 'Prerequisites contain a cycle. Remove a dependency before saving.';
  return null;
}
/** Pick exact contract fields; never forward owner, identity or progress. */
export function definitionDTO(raw: unknown): RoadmapDefinition {
  const fail = (): never => {
    throw new Error('Invalid roadmap definition');
  };
  const obj = (v: unknown): Record<string, unknown> =>
    v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : fail();
  const str = (v: unknown): string => (typeof v === 'string' ? v : fail());
  const arr = <T>(v: unknown, f: (r: unknown) => T): T[] => (Array.isArray(v) ? v.map(f) : fail());
  const d = obj(raw);
  if (
    (d.track !== 'dsa' && d.track !== 'beyond-leetcode' && d.track !== 'system-design') ||
    typeof d.published !== 'boolean'
  )
    return fail();
  const result: RoadmapDefinition = {
    id: str(d.id),
    title: str(d.title),
    track: d.track,
    published: d.published,
    nodes: arr(d.nodes, (r) => {
      const n = obj(r);
      return {
        id: str(n.id),
        title: str(n.title),
        reading: str(n.reading),
        prerequisites: arr(n.prerequisites, str),
        practice: arr(n.practice, (p) => {
          const item = obj(p);
          if (item.kind !== 'problem' && item.kind !== 'quiz' && item.kind !== 'design')
            return fail();
          return { kind: item.kind, id: str(item.id) };
        }),
        resources: arr(n.resources, (r) => {
          const item = obj(r);
          return { title: str(item.title), url: str(item.url) };
        }),
      };
    }),
  };
  const error = validationError(result);
  if (error) throw new Error(error);
  return result;
}
