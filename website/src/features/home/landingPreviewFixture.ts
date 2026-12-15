import type { LearningNode, Roadmap } from '@/features/learning/api';

/**
 * DEVELOPMENT-ONLY illustrative roadmap for the landing preview.
 * Used solely when `process.env.NODE_ENV !== 'production'` and no sufficiently populated
 * published roadmap is available, so the hero can be art-directed before the curriculum
 * ships. It is visibly labelled as illustrative and is never rendered by production builds.
 */
const node = (
  id: string,
  title: string,
  prerequisites: string[],
  total_practice: number,
  state: Partial<LearningNode> = {},
): LearningNode => ({
  id,
  title,
  prerequisites,
  reading_done: false,
  solved_practice: 0,
  total_practice,
  complete: false,
  eligible: false,
  locked: true,
  ...state,
});

const done = { reading_done: true, complete: true, eligible: true, locked: false };

export function illustrativeRoadmap(): Roadmap {
  const nodes = [
    node('contracts', 'Specify the answer', [], 0, { ...done }),
    node('growth', 'Count work, not seconds', ['contracts'], 0, { ...done }),
    node('invariant', 'Prove a loop invariant', ['contracts'], 0, {
      eligible: true,
      locked: false,
    }),
    node('arrays', 'Index and resize an array', ['growth'], 0, {
      eligible: true,
      locked: false,
    }),
    node('strings', 'Scan text without slicing', ['arrays', 'invariant'], 0),
    node('prefix', 'Build an exclusive prefix sum', ['arrays', 'invariant'], 0),
  ];
  const { content: _content, ...next } = nodes[2];
  void _content;
  return {
    id: 'illustrative',
    title: 'DSA — Zero to Advanced',
    track: 'dsa',
    access: 'full',
    followed: false,
    completed: 2,
    total: 52,
    nodes,
    next,
  };
}
