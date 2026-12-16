'use client';

import { useEffect, useState } from 'react';
import { learningApi, type Achievements } from './api';

export type AchievementsState =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'ready'; data: Achievements }
  | { status: 'error' };

/**
 * Reads the authoritative XP / level / streak contract for the signed-in learner.
 * Presentation only: values are displayed as returned and never derived or awarded here.
 * Callers key their tree by user id, so identity changes start a fresh read.
 */
export function useAchievements(enabled: boolean): AchievementsState {
  const [state, setState] = useState<AchievementsState>({ status: enabled ? 'loading' : 'idle' });
  useEffect(() => {
    if (!enabled) {
      setState({ status: 'idle' });
      return;
    }
    const controller = new AbortController();
    setState({ status: 'loading' });
    learningApi.achievements({ signal: controller.signal }).then(
      (data) => {
        if (!controller.signal.aborted) setState({ status: 'ready', data });
      },
      () => {
        if (!controller.signal.aborted) setState({ status: 'error' });
      },
    );
    return () => controller.abort();
  }, [enabled]);
  return state;
}
