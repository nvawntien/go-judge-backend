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
    node('arrays', 'Arrays and strings', [], 2, { ...done, solved_practice: 2 }),
    node('hashing', 'Hash maps', ['arrays'], 2, { ...done, solved_practice: 2 }),
    node('pointers', 'Two pointers', ['arrays'], 2, { reading_done: true, solved_practice: 1, eligible: true, locked: false }),
    node('stack', 'Stacks and queues', ['hashing'], 2, { eligible: true, locked: false }),
    node('search', 'Binary search', ['pointers', 'stack'], 3),
    node('trees', 'Trees', ['search'], 3),
    node('graphs', 'Graph traversal', ['trees'], 3),
  ];
  const { content: _content, ...next } = nodes[2];
  void _content;
  return {
    id: 'illustrative',
    title: 'Data Structures & Algorithms',
    track: 'dsa',
    access: 'full',
    followed: false,
    completed: 2,
    total: nodes.length,
    nodes,
    next,
  };
}
