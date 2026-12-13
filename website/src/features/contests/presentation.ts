import { ApiError, NetworkError } from '@/lib/api';
import type { ContestState } from './types';

export function contestError(error: unknown): string {
  if (error instanceof NetworkError) return 'Check your connection and try again.';
  if (error instanceof ApiError) {
    if (error.httpStatus === 401) return 'Sign in again to continue.';
    if (error.httpStatus === 403) return 'Your account cannot perform this action.';
    if (error.httpStatus === 409) return 'The contest has changed. Refresh and try again.';
    if (error.httpStatus === 404) return 'This contest or service is not available.';
    if (error.httpStatus === 429) return 'Too many requests. Please try again shortly.';
  }
  return 'Contest information is temporarily unavailable. Please try again.';
}

export function contestDate(value: string): string {
  return new Intl.DateTimeFormat(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
    timeZoneName: 'short',
  }).format(new Date(value));
}

export function contestStateLabel(state: ContestState): string {
  return {
    draft: 'Draft',
    scheduling: 'Schedule pending',
    upcoming: 'Upcoming',
    running: 'In progress',
    reconciling: 'Results pending',
    finished: 'Finished',
  }[state];
}
