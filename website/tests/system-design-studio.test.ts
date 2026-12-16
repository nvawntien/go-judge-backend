// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { Board, blank, isDiagramConnected, type Drawing } from '../src/features/learning/Board';
import {
  SystemDesignAccessGate,
  SystemDesignStudioView,
  type DesignBrief,
  type DesignStudioPage,
} from '../src/features/learning/SystemDesignStudio';
import { renderReact } from './helpers/react-dom';

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));

const brief: DesignBrief = {
  id: '11111111-1111-4111-8111-111111111501',
  title: 'Short links',
  prompt: 'Design an expiring short link redirect service.',
  rubric: ['Capacity', 'Data model', 'Request flow', 'Resilience', 'Trade-offs'],
  status: 'published',
};

let view: Awaited<ReturnType<typeof renderReact>> | undefined;

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.unstubAllGlobals();
});

it('validates connected vs disconnected architecture diagrams accurately', () => {
  expect(isDiagramConnected(blank)).toBe(false);
  const disconnected: Drawing = {
    nodes: [
      { id: 'a', label: 'Client', x: 10, y: 10 },
      { id: 'b', label: 'Gateway', x: 200, y: 10 },
      { id: 'c', label: 'Cache', x: 400, y: 10 },
    ],
    edges: [{ from: 'a', to: 'b', label: 'HTTPS' }],
    explanation: 'Client calls Gateway.',
  };
  expect(isDiagramConnected(disconnected)).toBe(false);
  expect(
    isDiagramConnected({
      ...disconnected,
      edges: [...disconnected.edges, { from: 'b', to: 'c', label: 'GET' }],
    }),
  ).toBe(true);
});

it('inserts, nudges with arrow keys, connects, edits labels, and disconnects components', async () => {
  let latest: Drawing = blank;
  function Harness() {
    return createElement(Board, {
      value: latest,
      onChange: (next) => {
        latest = next;
      },
    });
  }
  view = await renderReact(createElement(Harness));
  const btn = (name: string) =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === name,
    )!;

  await act(async () => btn('+ Client').click());
  await view.rerender(createElement(Harness));
  await act(async () => btn('+ Gateway').click());
  await view.rerender(createElement(Harness));
  expect(latest.nodes).toHaveLength(2);

  // Nudge Gateway right by 10px via ArrowRight
  const gatewayNode = btn('Gateway');
  const initialX = latest.nodes[1].x;
  await act(async () => {
    gatewayNode.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
  });
  expect(latest.nodes[1].x).toBe(initialX + 10);

  // Connect Client -> Gateway with label
  await view.rerender(createElement(Harness));
  await act(async () => btn('Client').click());
  await view.rerender(createElement(Harness));
  const connInput = view.container.querySelector<HTMLInputElement>('input[placeholder="HTTPS"]')!;
  await act(async () => {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
    setter.call(connInput, 'GET /s');
    connInput.dispatchEvent(new Event('input', { bubbles: true }));
    connInput.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await view.rerender(createElement(Harness));
  await act(async () => btn('Connect').click());
  await view.rerender(createElement(Harness));
  await act(async () => btn('Gateway').click());
  await view.rerender(createElement(Harness));

  expect(latest.edges).toEqual([
    { from: latest.nodes[0].id, to: latest.nodes[1].id, label: 'GET /s' },
  ]);
  expect(isDiagramConnected(latest)).toBe(true);

  await act(async () => btn('Disconnect').click());
  await view.rerender(createElement(Harness));
  expect(latest.edges).toHaveLength(0);
});

it('renders graded human rubric breakdown and moderator grading form without leaking hidden references to learners', async () => {
  const learnerData: DesignStudioPage = {
    staff: false,
    can_propose: false,
    challenges: [brief],
    answers: [
      {
        id: '22222222-2222-4222-8222-222222222602',
        challenge_id: brief.id,
        drawing: {
          nodes: [
            { id: 'c', label: 'Client', x: 20, y: 20 },
            { id: 'g', label: 'Gateway', x: 220, y: 20 },
          ],
          edges: [{ from: 'c', to: 'g', label: 'HTTPS' }],
          explanation: 'Bound cache TTL by remaining link lifetime.',
        },
        grade: {
          scores: [19, 18, 19, 20, 15],
          feedback: 'Add a rate limit for cold cache bursts.',
        },
      },
    ],
  };

  view = await renderReact(
    createElement(SystemDesignStudioView, {
      data: learnerData,
      current: brief.id,
      drawing: blank,
      busy: false,
      message: '',
      onRefresh: () => {},
      onChooseChallenge: () => {},
      onDrawChange: () => {},
      onSaveCommand: () => {},
      stableId: (k) => k,
    }),
  );

  expect(view.container.textContent).toContain('Graded · 91 / 100 XP');
  expect(view.container.textContent).toContain('Add a rate limit for cold cache bursts.');
  expect(view.container.textContent).not.toContain('Publish final grade');

  await view.rerender(createElement(SystemDesignAccessGate, { mode: 'forbidden' }));
  expect(view.container.textContent).toContain('Premium membership is required.');
  expect(view.container.textContent).not.toContain('Short links');
});
