import type { NodeSummary } from './api';

/**
 * Presentation-only knowledge groupings for large flat roadmaps.
 * IMPORTANT: The backend owns a flat prerequisite graph. These units are purely
 * visual landmarks and navigation anchors; they never add, hide, or alter
 * authoritative prerequisite dependencies or unlock semantics.
 */
export interface KnowledgeUnitDef {
  id: string;
  number: number;
  title: string;
  summary: string;
  nodeIds: readonly string[];
}

export const DSA_KNOWLEDGE_UNITS: readonly KnowledgeUnitDef[] = [
  {
    id: 'unit-01-foundations',
    number: 1,
    title: 'Algorithm Foundations & Complexity',
    summary: 'Problem contracts, asymptotic work counting, and loop invariants.',
    nodeIds: ['contracts', 'growth', 'invariant'],
  },
  {
    id: 'unit-02-arrays-prefix',
    number: 2,
    title: 'Arrays, Strings & Prefix Sums',
    summary: 'Contiguous memory, zero-copy scanning, prefix sums, difference arrays, and 2D inclusion-exclusion.',
    nodeIds: ['arrays', 'strings', 'prefix', 'difference', 'grid-sums'],
  },
  {
    id: 'unit-03-hashing',
    number: 3,
    title: 'Hash Sets & Frequency Maps',
    summary: 'Distinct key tracking, frequency distributions, and prefix-hash subarray counting.',
    nodeIds: ['sets', 'maps', 'sum-count'],
  },
  {
    id: 'unit-04-pointers-windows',
    number: 4,
    title: 'Two Pointers & Sliding Windows',
    summary: 'Converging pointers, fixed-width windows, and variable-width invariant maintenance.',
    nodeIds: ['ends', 'window', 'unique'],
  },
  {
    id: 'unit-05-linear-structures',
    number: 5,
    title: 'Linked Lists, Stacks & Queues',
    summary: 'Pointer rewiring, LIFO bracket matching, FIFO queues, and monotonic deques.',
    nodeIds: ['lists', 'stack', 'queue', 'mono'],
  },
  {
    id: 'unit-06-sorting-search',
    number: 6,
    title: 'Sorting & Binary Search',
    summary: 'Sorted prefix invariants, monotonic predicate search, and parametric capacity search.',
    nodeIds: ['sort', 'binary', 'capacity'],
  },
  {
    id: 'unit-07-recursion-backtracking',
    number: 7,
    title: 'Recursion, Divide & Conquer, Backtracking',
    summary: 'Call-tree tracing, merge runs, pivot partitioning, subset decisions, and branch pruning.',
    nodeIds: ['calls', 'merge', 'partition', 'choices', 'prune'],
  },
  {
    id: 'unit-08-trees-tries',
    number: 8,
    title: 'Trees, Balanced BSTs & Tries',
    summary: 'Binary tree traversal, ordered BST operations, rotation balance, and prefix tries.',
    nodeIds: ['tree', 'bst', 'balance', 'trie'],
  },
  {
    id: 'unit-09-heaps',
    number: 9,
    title: 'Heaps & Priority Queues',
    summary: 'Binary heap sift invariants and online top-k selection.',
    nodeIds: ['heap', 'top-k'],
  },
  {
    id: 'unit-10-graphs',
    number: 10,
    title: 'Graph Algorithms & Disjoint Sets',
    summary: 'Adjacency representations, BFS, DFS, grid graphs, topological order, shortest paths, and DSU.',
    nodeIds: ['graphs', 'bfs', 'dfs', 'islands', 'topo', 'relax', 'dijkstra', 'bellman', 'dsu'],
  },
  {
    id: 'unit-11-greedy-dp',
    number: 11,
    title: 'Greedy Algorithms & Dynamic Programming',
    summary: 'Interval exchange arguments, MSTs, memoization, DAG DP, knapsack, LCS, and LIS.',
    nodeIds: ['greedy', 'mst', 'memo', 'dag-paths', 'knapsack', 'lcs', 'lis'],
  },
  {
    id: 'unit-12-advanced',
    number: 12,
    title: 'Range Structures, String Matching & Capstone',
    summary: 'Fenwick trees, segment trees, KMP prefix reuse, and state-space shortest-path capstone.',
    nodeIds: ['fenwick', 'segment', 'kmp', 'capstone'],
  },
] as const;

export interface ResolvedUnit<T extends Pick<NodeSummary, 'id' | 'title' | 'prerequisites'>> {
  id: string;
  number: number;
  title: string;
  summary: string;
  nodes: T[];
}

const DSA_NODE_TO_UNIT = new Map<string, KnowledgeUnitDef>();
for (const unit of DSA_KNOWLEDGE_UNITS) {
  for (const nodeId of unit.nodeIds) {
    DSA_NODE_TO_UNIT.set(nodeId, unit);
  }
}

export function getUnitForNodeId(nodeId: string): KnowledgeUnitDef | undefined {
  return DSA_NODE_TO_UNIT.get(nodeId);
}

/**
 * Groups roadmap nodes into presentation units when known (e.g. DSA 52-node curriculum),
 * or falls back cleanly to prerequisite depth bands for arbitrary roadmaps.
 */
export function resolveKnowledgeUnits<T extends Pick<NodeSummary, 'id' | 'title' | 'prerequisites'>>(
  nodes: readonly T[],
  rows: readonly T[][] | null,
): ResolvedUnit<T>[] {
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const matchedCount = nodes.filter((n) => DSA_NODE_TO_UNIT.has(n.id)).length;

  if (matchedCount >= Math.max(3, Math.ceil(nodes.length * 0.75))) {
    const used = new Set<string>();
    const result: ResolvedUnit<T>[] = [];
    for (const unit of DSA_KNOWLEDGE_UNITS) {
      const unitNodes = unit.nodeIds
        .map((id) => byId.get(id))
        .filter((n): n is T => Boolean(n));
      if (unitNodes.length > 0) {
        unitNodes.forEach((n) => used.add(n.id));
        result.push({
          id: unit.id,
          number: unit.number,
          title: unit.title,
          summary: unit.summary,
          nodes: unitNodes,
        });
      }
    }
    const leftover = nodes.filter((n) => !used.has(n.id));
    if (leftover.length > 0) {
      result.push({
        id: 'unit-additional',
        number: result.length + 1,
        title: 'Additional Skills',
        summary: 'Supplementary skills in this roadmap.',
        nodes: [...leftover],
      });
    }
    return result;
  }

  if (rows && rows.length > 0) {
    return rows.map((row, index) => ({
      id: `stage-${index + 1}`,
      number: index + 1,
      title: index === 0 ? 'Foundations' : `Stage ${index + 1}`,
      summary:
        index === 0
          ? 'Entry skills with no prior prerequisites.'
          : `Unlocks after Stage ${index} prerequisites.`,
      nodes: [...row],
    }));
  }

  return [
    {
      id: 'stage-all',
      number: 1,
      title: 'Curriculum Skills',
      summary: 'All skills in this roadmap.',
      nodes: [...nodes],
    },
  ];
}

/* ------------------------------------------- Validated resource classifier */

export type ResourceCategory = 'video' | 'lecture' | 'book' | 'docs' | 'resource';

export interface ClassifiedResource {
  category: ResourceCategory;
  label: string;
  youtubeId: string | null;
  host: string;
}

const YOUTUBE_ID_RE = /^[A-Za-z0-9_-]{11}$/;
const YOUTUBE_HOSTS = new Set([
  'youtube.com',
  'www.youtube.com',
  'm.youtube.com',
  'youtu.be',
  'www.youtube-nocookie.com',
]);

export function parseValidatedYouTubeId(rawUrl: string): string | null {
  let parsed: URL;
  try {
    parsed = new URL(rawUrl);
  } catch {
    return null;
  }
  if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') return null;
  const host = parsed.hostname.toLowerCase();
  if (!YOUTUBE_HOSTS.has(host)) return null;

  let candidate = '';
  if (host === 'youtu.be') {
    candidate = parsed.pathname.replace(/^\/+/, '').split('/')[0] ?? '';
  } else if (parsed.pathname === '/watch') {
    candidate = parsed.searchParams.get('v') ?? '';
  } else if (parsed.pathname.startsWith('/embed/')) {
    candidate = parsed.pathname.slice('/embed/'.length).split('/')[0] ?? '';
  }
  return YOUTUBE_ID_RE.test(candidate) ? candidate : null;
}

/**
 * Classifies an attached learning resource ONLY when reliable hostname or title evidence exists.
 * Unknown hosts receive the neutral 'Reference' label rather than guessed categories.
 */
export function classifyLearningResource(title: string, rawUrl: string): ClassifiedResource {
  const youtubeId = parseValidatedYouTubeId(rawUrl);
  let host = '';
  try {
    host = new URL(rawUrl).hostname.toLowerCase().replace(/^www\./, '');
  } catch {
    host = '';
  }

  if (youtubeId) {
    return { category: 'video', label: 'Video', youtubeId, host: host || 'youtube.com' };
  }
  if (host === 'algs4.cs.princeton.edu' || /^book\b/i.test(title)) {
    return { category: 'book', label: 'Book', youtubeId: null, host };
  }
  if (host === 'ocw.mit.edu') {
    return { category: 'lecture', label: 'Course Notes', youtubeId: null, host };
  }
  if (
    host === 'cp-algorithms.com' ||
    host === 'usaco.guide' ||
    host === 'en.cppreference.com' ||
    host === 'cppreference.com' ||
    host === 'go.dev' ||
    host === 'docs.python.org' ||
    host.startsWith('docs.')
  ) {
    return { category: 'docs', label: 'Documentation', youtubeId: null, host };
  }
  return { category: 'resource', label: 'Resource', youtubeId: null, host };
}

/** Extracts h2/h3 headings from reading markdown for a compact lesson outline. */
export function extractReadingSections(markdown: string): string[] {
  const sections: string[] = [];
  for (const line of markdown.split(/\r?\n/)) {
    const match = /^(?:##|###)\s+(.+?)\s*$/.exec(line);
    if (match && match[1]) {
      const clean = match[1].replace(/[`*_~]/g, '').trim();
      if (clean && !sections.includes(clean)) sections.push(clean);
    }
  }
  return sections;
}
