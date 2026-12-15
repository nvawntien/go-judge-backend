import { expect, it } from 'vitest';
import { ZIGZAG, layoutJourney, type JourneySkill } from '../src/features/learning/journeyLayout';

const skill = (id: string, ...prerequisites: string[]): JourneySkill => ({ id, prerequisites });

// start -> {data, math} -> merge -> cost  (the real published roadmap shape)
const rows = [
  [skill('start')],
  [skill('data', 'start'), skill('math', 'start')],
  [skill('merge', 'math', 'data')],
  [skill('cost', 'merge')],
];

it('places every node inside the lane for wide and compact lanes', () => {
  for (const [lane, compact] of [
    [560, false],
    [358, true],
    [320, true],
  ] as const) {
    const layout = layoutJourney(rows, lane, compact);
    expect(layout.nodes).toHaveLength(5);
    for (const node of layout.nodes) {
      expect(node.x - node.size / 2).toBeGreaterThanOrEqual(0);
      expect(node.x + node.size / 2).toBeLessThanOrEqual(lane);
    }
    expect(layout.height).toBeGreaterThan(layout.nodes.at(-1)!.y);
  }
});

it('creates exactly one edge per authored prerequisite and none for absent ones', () => {
  const layout = layoutJourney(rows, 560, false);
  expect(layout.edges.map((edge) => `${edge.from}>${edge.to}`).sort()).toEqual([
    'data>merge',
    'math>merge',
    'merge>cost',
    'start>data',
    'start>math',
  ]);
  expect(layoutJourney([[skill('only')]], 560, false).edges).toHaveLength(0);
});

it('zigzags single-node rows, lays branches out below-labelled and keeps rows ordered', () => {
  const chain = [[skill('a')], [skill('b', 'a')], [skill('c', 'b')], [skill('d', 'c')]];
  const layout = layoutJourney(chain, 500, false);
  expect(layout.nodes.map((node) => Math.round(((node.x / 500) * 100 - 50) * 10) / 10)).toEqual(
    ZIGZAG.slice(0, 4).map((value) => value),
  );
  expect(layout.nodes[0].side).toBe('right');
  expect(layout.nodes[2].side).toBe('left');
  const branch = layoutJourney(rows, 560, false);
  const [data, math] = branch.nodes.filter((node) => node.row === 1);
  expect(data.side).toBe('below');
  expect(data.x).toBeLessThan(math.x);
  const ys = branch.nodes.map((node) => node.y);
  expect([...ys].sort((a, b) => a - b)).toEqual(ys);
});

it('marks a unique sink as the final node only when the roadmap has three or more skills', () => {
  expect(
    layoutJourney(rows, 560, false)
      .nodes.filter((node) => node.final)
      .map((n) => n.id),
  ).toEqual(['cost']);
  const two = layoutJourney([[skill('a')], [skill('b', 'a')]], 560, false);
  expect(two.nodes.some((node) => node.final)).toBe(false);
  const twoSinks = layoutJourney([[skill('a')], [skill('b', 'a'), skill('c', 'a')]], 560, false);
  expect(twoSinks.nodes.some((node) => node.final)).toBe(false);
});

it('routes an edge that skips a level through the lane edge', () => {
  const skip = [[skill('a')], [skill('b', 'a')], [skill('c', 'a', 'b')]];
  const layout = layoutJourney(skip, 500, false);
  const edge = layout.edges.find((item) => item.from === 'a' && item.to === 'c')!;
  expect(edge.d).toMatch(/^M[\d. ]+C(14|486) /);
});

it('stops the edge into the current node above its Start/Continue bubble', () => {
  const gap = (current?: string) => {
    const layout = layoutJourney(rows, 560, false, current);
    const edge = layout.edges.find((item) => item.to === 'merge')!;
    const node = layout.nodes.find((item) => item.id === 'merge')!;
    const endY = Number(edge.d.trim().split(' ').at(-1));
    return node.y - node.size / 2 - endY;
  };
  // The current node's row also moves down to make room, so compare clearance, not absolute Y.
  expect(gap('merge')).toBeGreaterThanOrEqual(gap() + 30);
});
