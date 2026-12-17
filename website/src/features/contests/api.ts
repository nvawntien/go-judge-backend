import { apiRequest } from '@/lib/api';
import type {
  Contest,
  ContestPage,
  ContestRegistration,
  ContestStanding,
  ContestStandings,
} from './types';

const MAX_INT64 = 9223372036854775807n;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const ZERO_UUID = '00000000-0000-0000-0000-000000000000';

export function isContestId(value: unknown): value is string {
  return typeof value === 'string' && UUID.test(value) && value !== ZERO_UUID;
}

function invalid(): never {
  throw new Error('Invalid contest response');
}
function record(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return invalid();
  return value as Record<string, unknown>;
}
function integer(value: unknown, minimum = 0): number {
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < minimum)
    return invalid();
  return value;
}
function decimal(value: unknown, zero = false): string {
  if (
    typeof value !== 'string' ||
    !/^(0|[1-9][0-9]*)$/.test(value) ||
    value.length > 19 ||
    BigInt(value) > MAX_INT64 ||
    (!zero && value === '0')
  )
    return invalid();
  return value;
}
function uuid(value: unknown): string {
  return isContestId(value) ? value : invalid();
}
function boolean(value: unknown): boolean {
  return typeof value === 'boolean' ? value : invalid();
}
function timestamp(value: unknown): string {
  if (
    typeof value !== 'string' ||
    !/^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-2][0-9]:[0-5][0-9]:[0-5][0-9](?:\.[0-9]{1,9})?Z$/.test(
      value,
    ) ||
    value.startsWith('0000-')
  )
    return invalid();
  const date = new Date(value);
  if (!Number.isFinite(date.getTime()) || date.toISOString().slice(0, 19) !== value.slice(0, 19))
    return invalid();
  return value;
}
function contest(raw: unknown, expectedId?: string, administration = false): Contest {
  const value = record(raw);
  const id = uuid(value.contest_id);
  if (expectedId && expectedId !== id) return invalid();
  if (typeof value.title !== 'string' || !value.title.trim() || [...value.title].length > 200)
    return invalid();
  const states = administration
    ? ['draft', 'scheduling', 'upcoming', 'running', 'reconciling', 'finished']
    : ['upcoming', 'running', 'reconciling', 'finished'];
  if (!states.includes(value.state as string)) return invalid();
  const starts = timestamp(value.starts_at),
    ends = timestamp(value.ends_at);
  if (Date.parse(ends) <= Date.parse(starts)) return invalid();
  if (!Array.isArray(value.problem_ids)) return invalid();
  const problems = value.problem_ids.map((id) => decimal(id));
  if (
    new Set(problems).size !== problems.length ||
    (!administration && value.state === 'upcoming' ? problems.length !== 0 : problems.length !== 4)
  )
    return invalid();
  const capabilities = record(value.capabilities);
  if (capabilities.reminders !== false) return invalid();
  return {
    contest_id: id,
    ...(value.tab_switch_rule === undefined
      ? {}
      : { tab_switch_rule: boolean(value.tab_switch_rule) }),
    title: value.title,
    starts_at: starts,
    ends_at: ends,
    schedule_revision: decimal(value.schedule_revision, administration),
    state: value.state as Contest['state'],
    problem_ids: problems,
    capabilities: {
      registration: boolean(capabilities.registration),
      submission: boolean(capabilities.submission),
      reminders: false,
    },
  };
}

/** Private endpoint projection only; public calls retain the strict default above. */
export function parseAdminContest(raw: unknown, expectedId: string): Contest {
  return contest(raw, expectedId, true);
}

export function parseAdminContestPage(raw: unknown, page: number): ContestPage {
  integer(page, 1);
  const value = record(raw);
  if (!Array.isArray(value.items) || value.page !== page || value.page_size !== 20)
    return invalid();
  const total = integer(value.total),
    items = value.items.map((item) => contest(item, undefined, true));
  if (
    items.length > 20 ||
    items.length > total ||
    new Set(items.map((item) => item.contest_id)).size !== items.length
  )
    return invalid();
  return { items, total, page, page_size: 20 };
}

export function parseContestInteger(value: unknown, zero = false): string {
  return decimal(value, zero);
}
export function parseContestRegistration(raw: unknown): ContestRegistration {
  const value = record(raw),
    registered = boolean(value.registered);
  if (!registered && value.registration_id !== null) return invalid();
  return { registered, registration_id: registered ? uuid(value.registration_id) : null };
}
function standing(raw: unknown): ContestStanding {
  const value = record(raw);
  if (!Array.isArray(value.problems) || value.problems.length > 4) return invalid();
  const problems = value.problems.map((raw) => {
    const problem = record(raw);
    return {
      problem_id: decimal(problem.problem_id),
      solved: boolean(problem.solved),
      wrong_attempts: integer(problem.wrong_attempts),
      pending:
        typeof problem.pending === 'boolean' ? problem.pending : integer(problem.pending) > 0,
      penalty_minutes: integer(problem.penalty_minutes),
    };
  });
  if (new Set(problems.map((problem) => problem.problem_id)).size !== problems.length)
    return invalid();
  const solved = integer(value.solved);
  if (solved > 4) return invalid();
  return {
    rank: integer(value.rank, 1),
    user_id: uuid(value.user_id),
    solved,
    penalty_minutes: integer(value.penalty_minutes),
    problems,
  };
}

/** Public wire appendix PR1167e03f02a; shared helper owns cookies, refresh and no-store. */
export const contestApi = {
  async list(page: number, signal: AbortSignal): Promise<ContestPage> {
    integer(page, 1);
    const value = record(
      await apiRequest<unknown>('/api/v1/contests', { query: { page, page_size: 20 }, signal }),
    );
    if (!Array.isArray(value.items) || value.page !== page || value.page_size !== 20)
      return invalid();
    const total = integer(value.total),
      items = value.items.map((item) => contest(item));
    if (
      items.length > 20 ||
      items.length > total ||
      new Set(items.map((item) => item.contest_id)).size !== items.length
    )
      return invalid();
    return { items, total, page, page_size: 20 };
  },
  async detail(id: string, signal: AbortSignal): Promise<Contest> {
    uuid(id);
    return contest(await apiRequest<unknown>(`/api/v1/contests/${id}`, { signal }), id);
  },
  async registration(
    id: string,
    signal: AbortSignal,
    canRetry: () => boolean,
  ): Promise<ContestRegistration> {
    uuid(id);
    return parseContestRegistration(
      await apiRequest<unknown>(`/api/v1/contests/${id}/registration`, { signal, canRetry }),
    );
  },
  async register(
    id: string,
    signal: AbortSignal,
    canRetry: () => boolean,
  ): Promise<ContestRegistration> {
    uuid(id);
    const result = parseContestRegistration(
      await apiRequest<unknown>(`/api/v1/contests/${id}/registrations`, {
        method: 'POST',
        body: {},
        signal,
        canRetry,
      }),
    );
    if (!result.registered) return invalid();
    return result;
  },
  async standings(id: string, signal: AbortSignal): Promise<ContestStandings> {
    uuid(id);
    const value = record(await apiRequest<unknown>(`/api/v1/contests/${id}/standings`, { signal }));
    if (value.contest_id !== id || !Array.isArray(value.rows)) return invalid();
    const rows = value.rows.map(standing),
      finalized = boolean(value.finalized);
    if (new Set(rows.map((row) => row.user_id)).size !== rows.length) return invalid();
    return {
      contest_id: id,
      schedule_revision: decimal(value.schedule_revision),
      standings_revision: decimal(value.standings_revision, !finalized),
      finalized,
      ...(value.tab_switch_rule === undefined
        ? {}
        : { tab_switch_rule: boolean(value.tab_switch_rule) }),
      rows,
    };
  },
};
