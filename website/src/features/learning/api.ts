import { apiRequest, ApiError, CredentialScopeInvalidation } from '@/lib/api';

export interface NodeSummary {
  id: string;
  title: string;
  prerequisites: string[];
  reading_done: boolean;
  solved_practice: number;
  total_practice: number;
  complete: boolean;
  eligible: boolean;
  locked: boolean;
}
export interface LearningNode extends NodeSummary {
  content?: {
    reading: string;
    practice: { kind: 'problem' | 'quiz' | 'design'; id: string }[];
    resources: { title: string; url: string }[];
  };
}
export interface Roadmap {
  id: string;
  title: string;
  track: 'dsa' | 'beyond-leetcode' | 'system-design';
  access: 'full' | 'teaser' | 'denied';
  followed: boolean;
  completed: number;
  total: number;
  nodes: LearningNode[];
  next?: NodeSummary;
}
export interface CatalogPage {
  items: Roadmap[];
  next_cursor: string;
}
export interface LearningRequest {
  signal?: AbortSignal;
  credentialScope?: () => boolean;
  credentialInvalidation?: CredentialScopeInvalidation;
}
export const isLearningId = (id: string) => /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(id);

function invalid(): never {
  throw new Error('Invalid Learning response');
}
export function object(raw: unknown): Record<string, unknown> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return invalid();
  return raw as Record<string, unknown>;
}
export function string(raw: unknown): string {
  return typeof raw === 'string' ? raw : invalid();
}
function boolean(raw: unknown): boolean {
  return typeof raw === 'boolean' ? raw : invalid();
}
function count(raw: unknown): number {
  return typeof raw === 'number' && Number.isSafeInteger(raw) && raw >= 0 ? raw : invalid();
}
export function array<T>(raw: unknown, parse: (v: unknown) => T): T[] {
  return Array.isArray(raw) ? raw.map(parse) : invalid();
}
export function safeResource(url: string): boolean {
  try {
    const parsed = new URL(url);
    return ['http:', 'https:'].includes(parsed.protocol) && !parsed.username && !parsed.password;
  } catch {
    return false;
  }
}
function summary(raw: unknown): NodeSummary {
  const v = object(raw);
  const node = {
    id: string(v.id),
    title: string(v.title),
    prerequisites: array(v.prerequisites, string),
    reading_done: boolean(v.reading_done),
    solved_practice: count(v.solved_practice),
    total_practice: count(v.total_practice),
    complete: boolean(v.complete),
    eligible: boolean(v.eligible),
    locked: boolean(v.locked),
  };
  if (
    !isLearningId(node.id) ||
    node.prerequisites.some((id) => !isLearningId(id)) ||
    node.solved_practice > node.total_practice
  )
    return invalid();
  return node;
}
function node(raw: unknown): LearningNode {
  const v = object(raw),
    result: LearningNode = summary(raw);
  if (v.content !== undefined) {
    if (result.locked || !result.eligible) return invalid();
    const c = object(v.content);
    result.content = {
      reading: string(c.reading),
      practice: array(c.practice, (raw) => {
        const p = object(raw);
        if (p.kind !== 'problem' && p.kind !== 'quiz' && p.kind !== 'design') return invalid();
        return { kind: p.kind, id: string(p.id) };
      }),
      resources: array(c.resources, (raw) => {
        const r = object(raw),
          url = string(r.url);
        if (!safeResource(url)) return invalid();
        return { title: string(r.title), url };
      }),
    };
  }
  return result;
}
function roadmap(raw: unknown, catalog = false): Roadmap {
  const v = object(raw);
  if (
    !['full', 'teaser', 'denied'].includes(String(v.access)) ||
    !['dsa', 'beyond-leetcode', 'system-design'].includes(String(v.track))
  )
    return invalid();
  const result: Roadmap = {
    id: string(v.id),
    title: string(v.title),
    track: v.track as Roadmap['track'],
    access: v.access as Roadmap['access'],
    followed: boolean(v.followed),
    completed: count(v.completed),
    total: count(v.total),
    nodes: array(v.nodes, catalog ? summary : node),
    ...(v.next === undefined ? {} : { next: summary(v.next) }),
  };
  if (
    !isLearningId(result.id) ||
    result.completed > result.total ||
    (result.access !== 'full' && result.nodes.some((n) => n.content))
  )
    return invalid();
  if (result.next && (result.access !== 'full' || result.next.locked || !result.next.eligible)) {
    delete result.next;
  }
  return result;
}
const base = (personal: boolean) => (personal ? '/api/v1/me/learning' : '/api/v1/learning');
const path = (personal: boolean, id: string, node?: string) => {
  if (!isLearningId(id) || (node !== undefined && !isLearningId(node))) return invalid();
  return `${base(personal)}/roadmaps/${encodeURIComponent(id)}${node === undefined ? '' : `/nodes/${encodeURIComponent(node)}`}`;
};

/** NON-BREAKING learner operations, Codex4 PR15145873510 formal OpenAPI. */
export interface Achievements {
  xp: number;
  level: number;
  current_streak: number;
  longest_streak: number;
}

export interface ProfileBreakdown {
  easy: number;
  medium: number;
  hard: number;
  days: { date: string; problems: number; quizzes: number; contests: number }[];
  tags: { slug: string; name: string; solved: number }[];
}

export const learningApi = {
  async profileActivity(options: LearningRequest): Promise<ProfileBreakdown> {
    const data = object(await apiRequest<unknown>('/api/v1/me/learning/profile-activity', options));
    const days = array(data.days, (raw) => {
      const d = object(raw);
      return {
        date: string(d.date),
        problems: count(d.problems),
        quizzes: count(d.quizzes),
        contests: count(d.contests),
      };
    });
    const tags = array(data.tags, (raw) => {
      const t = object(raw);
      return { slug: string(t.slug), name: string(t.name), solved: count(t.solved) };
    });
    return {
      easy: count(data.easy),
      medium: count(data.medium),
      hard: count(data.hard),
      days,
      tags,
    };
  },
  async achievements(options: LearningRequest): Promise<Achievements> {
    const data = object(await apiRequest<unknown>('/api/v1/me/learning/achievements', options));
    const xp = count(data.xp);
    const level = count(data.level);
    const current = count(data.current_streak);
    const longest = count(data.longest_streak);
    if (level < 1 || longest < current) return invalid();
    return { xp, level, current_streak: current, longest_streak: longest };
  },
  async catalog(
    personal: boolean,
    track: string,
    after: string,
    options: LearningRequest,
  ): Promise<CatalogPage> {
    const v = object(
      await apiRequest<unknown>(`${base(personal)}/roadmaps`, {
        ...options,
        query: { track, after, limit: 20 },
      }),
    );
    return {
      items: array(v.items, (raw) => roadmap(raw, true)),
      next_cursor: string(v.next_cursor),
    };
  },
  async roadmap(personal: boolean, id: string, options: LearningRequest): Promise<Roadmap> {
    const result = roadmap(await apiRequest<unknown>(path(personal, id), options));
    return result.id === id ? result : invalid();
  },
  async node(
    personal: boolean,
    id: string,
    nodeId: string,
    options: LearningRequest,
  ): Promise<LearningNode> {
    const result = node(await apiRequest<unknown>(path(personal, id, nodeId), options));
    return result.id === nodeId ? result : invalid();
  },
  async continue(options: LearningRequest): Promise<Roadmap[]> {
    const v = object(await apiRequest<unknown>('/api/v1/me/learning/continue', options));
    return array(v.items, (raw) => roadmap(raw));
  },
  async follow(id: string, followed: boolean, options: LearningRequest) {
    const v = object(
      await apiRequest<unknown>(`${path(true, id)}/follow`, {
        ...options,
        method: 'PUT',
        body: { followed },
        noRetry: true,
      }),
    );
    if (v.followed !== followed) return invalid();
  },
  async reading(id: string, nodeId: string, options: LearningRequest) {
    const v = object(
      await apiRequest<unknown>(`${path(true, id, nodeId)}/reading`, {
        ...options,
        method: 'POST',
        body: {},
        noRetry: true,
      }),
    );
    if (v.reading_done !== true) return invalid();
  },
};
export function learningError(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.httpStatus === 401) return 'Sign in again to load your current learning progress.';
    if (error.httpStatus === 403)
      return 'Access has changed. Reload to check your current membership.';
    if (error.httpStatus === 409) return 'Complete the prerequisites, then reload this reading.';
    if (error.httpStatus === 404) return 'This content is unavailable or has not been published.';
  }
  return 'Learning is unavailable. Please try again.';
}
