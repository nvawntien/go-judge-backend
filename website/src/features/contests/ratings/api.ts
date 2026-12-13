import { apiRequest, ApiError } from '@/lib/api';
import { isContestId } from '../api';
export type RatingRequest = NonNullable<Parameters<typeof apiRequest>[1]>;
export interface RatingEntry {
  user_id: string;
  eligible_rank: number;
  old_rating: number;
  new_rating: number;
  delta: number;
  rating_revision: string;
}
export interface RatingApplication {
  rating_application_id: string;
  rating_input_id: string;
  standings_revision: string;
  snapshot_id: string;
  algorithm: 'cf-classic-v1';
  applied_at: string;
  entries: RatingEntry[];
}
export type ContestRating =
  { status: 'pending' } | { status: 'applied'; application: RatingApplication };
export interface CurrentRating {
  user_id: string;
  rating: number;
  rating_revision: string;
  updated_at: string | null;
}
export interface RatingHistory {
  items: {
    contest_id: string;
    rating_application_id: string;
    rating_input_id: string;
    standings_revision: string;
    algorithm: 'cf-classic-v1';
    applied_at: string;
    change: RatingEntry;
  }[];
  total: number;
  page: number;
  page_size: number;
}
const fail = (): never => {
  throw new Error('Invalid rating response');
};
const obj = (v: unknown): Record<string, unknown> =>
  v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : fail();
const uuid = (v: unknown): string => (isContestId(v) ? v : fail());
const integer = (v: unknown, min = -Number.MAX_SAFE_INTEGER): number =>
  typeof v === 'number' && Number.isSafeInteger(v) && v >= min ? v : fail();
const revision = (v: unknown, zero = false): string =>
  typeof v === 'string' &&
  /^(0|[1-9][0-9]*)$/.test(v) &&
  BigInt(v) <= 9223372036854775807n &&
  (zero || v !== '0')
    ? v
    : fail();
const timestamp = (v: unknown): string =>
  typeof v === 'string' &&
  /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(v) &&
  Number.isFinite(Date.parse(v))
    ? v
    : fail();
const algorithm = (v: unknown): 'cf-classic-v1' => (v === 'cf-classic-v1' ? v : fail());
function entry(raw: unknown): RatingEntry {
  const v = obj(raw);
  const result = {
    user_id: uuid(v.user_id),
    eligible_rank: integer(v.eligible_rank, 1),
    old_rating: integer(v.old_rating),
    new_rating: integer(v.new_rating),
    delta: integer(v.delta),
    rating_revision: revision(v.rating_revision),
  };
  if (result.new_rating - result.old_rating !== result.delta) return fail();
  return result;
}
const userPath = (id: string) => `/api/v1/contest-ratings/users/${uuid(id)}`;
export const ratingApi = {
  async contest(id: string, options: RatingRequest): Promise<ContestRating> {
    const v = obj(await apiRequest<unknown>(`/api/v1/contests/${uuid(id)}/ratings`, options));
    if (v.contest_id !== id) return fail();
    if (v.state === 'pending' && v.application === null) return { status: 'pending' };
    if (v.state !== 'applied') return fail();
    const a = obj(v.application);
    if (!Array.isArray(a.entries)) return fail();
    const entries = a.entries.map(entry);
    if (new Set(entries.map((e) => e.user_id)).size !== entries.length) return fail();
    return {
      status: 'applied',
      application: {
        rating_application_id: uuid(a.rating_application_id),
        rating_input_id: uuid(a.rating_input_id),
        standings_revision: revision(a.standings_revision),
        snapshot_id: uuid(a.snapshot_id),
        algorithm: algorithm(a.algorithm),
        applied_at: timestamp(a.applied_at),
        entries,
      },
    };
  },
  async current(id: string, options: RatingRequest): Promise<CurrentRating> {
    const v = obj(await apiRequest<unknown>(userPath(id), options));
    if (v.user_id !== id) return fail();
    return {
      user_id: id,
      rating: integer(v.rating),
      rating_revision: revision(v.rating_revision, true),
      updated_at: v.updated_at === null ? null : timestamp(v.updated_at),
    };
  },
  async history(id: string, page: number, options: RatingRequest): Promise<RatingHistory> {
    integer(page, 1);
    const v = obj(
      await apiRequest<unknown>(`${userPath(id)}/history`, {
        ...options,
        query: { page, page_size: 20 },
      }),
    );
    if (!Array.isArray(v.items) || v.page !== page || v.page_size !== 20) return fail();
    const items = v.items.map((raw) => {
      const h = obj(raw),
        change = entry(h.change);
      if (change.user_id !== id) return fail();
      return {
        contest_id: uuid(h.contest_id),
        rating_application_id: uuid(h.rating_application_id),
        rating_input_id: uuid(h.rating_input_id),
        standings_revision: revision(h.standings_revision),
        algorithm: algorithm(h.algorithm),
        applied_at: timestamp(h.applied_at),
        change,
      };
    });
    if (
      items.length > 20 ||
      new Set(items.map((i) => i.change.rating_revision)).size !== items.length
    )
      return fail();
    return { items, total: integer(v.total, 0), page, page_size: 20 };
  },
};
export const signedDelta = (value: number) => (value > 0 ? `+${value}` : String(value));
export function ratingError(e: unknown) {
  if (e instanceof ApiError && [401, 403, 404].includes(e.httpStatus))
    return 'This rating information is hidden or unavailable with your current access.';
  return 'Rating information is unavailable. Refresh to try again.';
}
