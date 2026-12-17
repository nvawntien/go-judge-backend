import { apiRequest } from '@/lib/api';
import {
  isContestId,
  parseAdminContest,
  parseAdminContestPage,
  parseContestInteger,
} from '../api';
import type { ContestPage } from '../types';

export interface CreateContest {
  contest_id: string;
  title: string;
  starts_at: string;
  problem_ids: string[];
}
export interface MutationOptions {
  signal: AbortSignal;
  canRetry: () => boolean;
}

export function contestTitle(value: string): string {
  const title = value.trim();
  if (!title || [...title].length > 200)
    throw new Error('Enter a title between 1 and 200 characters.');
  return title;
}

export function createContestInput(
  id: string,
  title: string,
  localStart: string,
  problemIDs: string[],
): CreateContest {
  if (!isContestId(id)) throw new Error('A valid draft identity is required.');
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(localStart);
  const start = new Date(localStart);
  if (
    !match ||
    !Number.isFinite(start.getTime()) ||
    Number(match[1]) < 1 ||
    start.getFullYear() !== Number(match[1]) ||
    start.getMonth() + 1 !== Number(match[2]) ||
    start.getDate() !== Number(match[3]) ||
    start.getHours() !== Number(match[4]) ||
    start.getMinutes() !== Number(match[5])
  )
    throw new Error('Choose a valid start time in your local timezone.');
  if (problemIDs.length !== 4) throw new Error('Select exactly four distinct DSA problems.');
  const ids = problemIDs.map((value) => {
    try {
      return parseContestInteger(value.trim());
    } catch {
      throw new Error('Enter valid positive problem IDs without leading zeroes.');
    }
  });
  if (new Set(ids).size !== 4) throw new Error('Select four different DSA problems.');
  return {
    contest_id: id,
    title: contestTitle(title),
    starts_at: start.toISOString(),
    problem_ids: ids,
  };
}

function path(id: string): string {
  if (!isContestId(id)) throw new Error('Invalid contest identity');
  return `/api/v1/admin/contests/${id}`;
}

export const adminContestApi = {
  async list(page: number, options: MutationOptions): Promise<ContestPage> {
    return parseAdminContestPage(
      await apiRequest<unknown>('/api/v1/admin/contests', {
        query: { page, page_size: 20 },
        ...options,
      }),
      page,
    );
  },
  async create(body: CreateContest, options: MutationOptions) {
    path(body.contest_id);
    return parseAdminContest(
      await apiRequest<unknown>('/api/v1/admin/contests', { method: 'POST', body, ...options }),
      body.contest_id,
    );
  },
  async get(id: string, options: MutationOptions) {
    return parseAdminContest(await apiRequest<unknown>(path(id), options), id);
  },
  async rename(
    id: string,
    title: string,
    revision: string,
    options: MutationOptions,
    startsAt?: string,
  ) {
    const body = {
      ...(startsAt ? { starts_at: startsAt } : {}),
      title: contestTitle(title),
      expected_revision: parseContestInteger(revision, true),
    };
    return parseAdminContest(
      await apiRequest<unknown>(path(id), { method: 'PATCH', body, ...options }),
      id,
    );
  },
  async schedule(id: string, revision: string, options: MutationOptions) {
    const body = { expected_revision: parseContestInteger(revision, true) };
    return parseAdminContest(
      await apiRequest<unknown>(`${path(id)}/schedule`, { method: 'POST', body, ...options }),
      id,
    );
  },
};
