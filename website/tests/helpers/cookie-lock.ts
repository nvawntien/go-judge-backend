import { vi } from 'vitest';

// jsdom does not implement Web Locks. These single-realm tests dispatch immediately.
// The cross-tab credential suite supplies a real queue and exercises lock denial.
export function stubCookieLock() {
  const { window } = (globalThis as typeof globalThis & { jsdom: { window: Window } }).jsdom;
  vi.stubGlobal('localStorage', window.localStorage);
  vi.stubGlobal('navigator', {
    onLine: navigator.onLine,
    locks: {
      request: async (
        _name: string,
        options: { signal?: AbortSignal } | (() => unknown),
        callback?: () => unknown,
      ) => {
        if (typeof options === 'function') return options();
        options.signal?.throwIfAborted();
        return callback!();
      },
    },
  });
}
