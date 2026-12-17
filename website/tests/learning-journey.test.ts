// @vitest-environment jsdom
import { SkillTree, levels } from '../src/features/learning/SkillTree';
import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { LearningJourney, ContinueLearning } from '../src/features/learning/LearningJourney';
import { learningApi, safeResource } from '../src/features/learning/api';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';

const source = vi.hoisted(() => ({
  token: {} as object | null,
  listeners: new Set<() => void>(),
  capture: () => source.token,
  isCurrent: (token: object) => source.token === token,
  subscribe: (listener: () => void) => {
    source.listeners.add(listener);
    return () => {
      source.listeners.delete(listener);
    };
  },
}));
const auth = vi.hoisted(() => ({
  user: null as Me | null,
  loading: false,
  notificationCredentials: source,
}));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
vi.mock('@/components/Header', () => ({ Header: () => null }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));
const a = { id: '11111111-1111-4111-8111-111111111111', username: 'learner-a', role: 'user' } as Me;
const b = { ...a, id: '22222222-2222-4222-8222-222222222222', username: 'learner-b' };
const summary = {
  id: 'arrays',
  title: 'Array basics',
  prerequisites: [],
  reading_done: false,
  solved_practice: 0,
  total_practice: 1,
  complete: false,
  eligible: true,
  locked: false,
};
const content = {
  reading: '# Array lesson\n\n**Read** `<script>` safely.',
  practice: [{ kind: 'problem', id: '9223372036854775807' }],
  resources: [{ title: 'Reference', url: 'https://example.com/read' }],
};
const roadmap = {
  id: 'dsa-start',
  title: 'DSA Start',
  track: 'dsa',
  access: 'full',
  followed: false,
  completed: 0,
  total: 1,
  nodes: [summary],
  next: summary,
};
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
let followed: boolean, readingDone: boolean;
function response(data: unknown, status = 200) {
  return new Response(
    JSON.stringify({
      status: status < 400 ? 'success' : 'error',
      code: status < 400 ? 20003 : status * 100,
      msg: status < 400 ? '' : 'private SQL detail',
      data,
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
}
function url(input: RequestInfo | URL) {
  return new URL(String(input), 'http://local.test');
}
function button(label: string) {
  return [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent === label,
  )!;
}
async function click(label: string) {
  await act(async () => button(label).click());
}
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  auth.user = null;
  auth.loading = false;
  source.token = {};
  followed = false;
  readingDone = false;
  window.localStorage.clear();
  window.localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: '33333333-3333-4333-8333-333333333333', phase: 'settled' }),
  );
  Object.defineProperty(navigator, 'locks', {
    configurable: true,
    value: {
      request: vi.fn(async (_name: string, _options: unknown, run: () => Promise<unknown>) =>
        run(),
      ),
    },
  });
  fetchMock = vi.fn<typeof fetch>(async (input, init) => {
    const p = url(input).pathname;
    if (p.endsWith('/follow')) {
      followed = JSON.parse(String(init?.body)).followed;
      return response({ followed });
    }
    if (p.endsWith('/reading')) {
      readingDone = true;
      return response({ reading_done: true });
    }
    if (p.endsWith('/continue')) return response({ items: [{ ...roadmap, followed: true }] });
    if (p.endsWith('/nodes/arrays'))
      return response({ ...summary, reading_done: readingDone, content });
    if (p.endsWith('/roadmaps/dsa-start')) return response({ ...roadmap, followed });
    return response({ items: [roadmap], next_cursor: '' });
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  delete (navigator as unknown as { locks?: unknown }).locks;
  window.localStorage.clear();
});

it('browses the Guest catalog, uses exclusive cursors and resets pagination on track change', async () => {
  fetchMock.mockImplementation(async (input) =>
    response({
      items: [roadmap],
      next_cursor: url(input).searchParams.has('after') ? '' : 'dsa-start',
    }),
  );
  view = await renderReact(createElement(LearningJourney));
  expect(view.container.querySelector('a[href="/library/dsa-start"]')?.textContent).toBe(
    'DSA Start',
  );
  expect(url(fetchMock.mock.calls[0][0]).pathname).toBe('/api/v1/learning/roadmaps');
  await click('Next');
  expect(url(fetchMock.mock.calls[1][0]).searchParams.get('after')).toBe('dsa-start');
  expect(button('Next').disabled).toBe(true);
  await click('Previous');
  await act(async () => {
    const trigger = view!.container.querySelector<HTMLButtonElement>(
      'button[aria-label="Filter roadmaps by track"]',
    )!;
    trigger.click();
  });
  await act(async () => {
    const option = [...document.querySelectorAll<HTMLButtonElement>('[role="option"]')].find((el) =>
      el.textContent?.includes('Beyond LeetCode'),
    )!;
    option.click();
  });
  const last = url(fetchMock.mock.calls.at(-1)![0]);
  expect(last.searchParams.get('track')).toBe('beyond-leetcode');
  expect(last.searchParams.has('after')).toBe(false);
  expect(last.searchParams.get('limit')).toBe('20');
});

it('opens a safe reading with sign-in return and exact practice references without guessed links', async () => {
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start', nodeId: 'arrays' }));
  expect(view.container.textContent).toContain('Array lesson');
  expect(view.container.querySelector('script')).toBeNull();
  expect(view.container.textContent).toContain('9223372036854775807');
  expect(view.container.querySelector('a[href*="9223372036854775807"]')).toBeNull();
  expect(view.container.querySelector('a[href^="/login?next="]')?.getAttribute('href')).toContain(
    encodeURIComponent('/library/dsa-start/nodes/arrays'),
  );
  expect(
    view.container.querySelector('a[href="https://example.com/read"]')?.getAttribute('rel'),
  ).toBe('noopener noreferrer');
  expect(
    [...view.container.querySelectorAll('button')].some(
      (b) => b.textContent === 'Mark reading done',
    ),
  ).toBe(false);
  expect(fetchMock.mock.calls.every(([p]) => url(p).pathname.startsWith('/api/v1/learning/'))).toBe(
    true,
  );
});

it('follows, marks reading and refetches authoritative progress without claiming practice solved', async () => {
  auth.user = a;
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start', nodeId: 'arrays' }));
  await click('Follow roadmap');
  expect(button('Unfollow roadmap')).toBeDefined();
  await click('Mark reading done');
  expect(button('Reading marked done').disabled).toBe(true);
  expect(view.container.textContent).toContain('Practice 0 / 1 solved');
  expect(view.container.textContent).toContain('Node incomplete');
  const follow = fetchMock.mock.calls.find(([p]) => url(p).pathname.endsWith('/follow'))!;
  expect(follow[1]).toMatchObject({
    method: 'PUT',
    body: '{"followed":true}',
    credentials: 'include',
    cache: 'no-store',
  });
  const reading = fetchMock.mock.calls.find(([p]) => url(p).pathname.endsWith('/reading'))!;
  expect(reading[1]).toMatchObject({ method: 'POST', body: '{}' });
  expect(
    fetchMock.mock.calls.every(([p]) => url(p).pathname.startsWith('/api/v1/me/learning/')),
  ).toBe(true);
  expect(navigator.locks.request).toHaveBeenCalled();
});

it('serializes reading clicks, keeps pending visible and makes no optimistic completion claim', async () => {
  auth.user = a;
  const pending = deferred<Response>();
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    url(p).pathname.endsWith('/reading') ? pending.promise : original(p, o),
  );
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start', nodeId: 'arrays' }));
  await click('Mark reading done');
  expect(view.container.textContent).toContain('Saving…');
  expect(view.container.textContent).not.toContain('Reading marked done');
  expect([...view.container.querySelectorAll('button')].every((b) => b.disabled)).toBe(true);
  await act(async () => {
    readingDone = true;
    pending.resolve(response({ reading_done: true }));
  });
  expect(button('Reading marked done')).toBeDefined();
  expect(fetchMock.mock.calls.filter(([p]) => url(p).pathname.endsWith('/reading'))).toHaveLength(
    1,
  );
});

it('shows locked/prerequisite metadata without a reading mutation', async () => {
  auth.user = a;
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    url(p).pathname.includes('/nodes/')
      ? Promise.resolve(
          response({ ...summary, eligible: false, locked: true, prerequisites: ['intro'] }),
        )
      : original(p, o),
  );
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start', nodeId: 'arrays' }));
  expect(view.container.textContent).toContain('Complete the prerequisites');
  expect(view.container.querySelector('a[href="/library/dsa-start/nodes/intro"]')).not.toBeNull();
  expect(view.container.textContent).not.toContain('Array lesson');
  expect(
    [...view.container.querySelectorAll('button')].some(
      (b) => b.textContent === 'Mark reading done',
    ),
  ).toBe(false);
});

it('does not replay a forbidden mutation, clears old content and recovers with current locked state', async () => {
  auth.user = a;
  let expired = false;
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) => {
    if (url(p).pathname.endsWith('/reading')) {
      expired = true;
      return Promise.resolve(response(null, 403));
    }
    if (expired && url(p).pathname.includes('/nodes/'))
      return Promise.resolve(response({ ...summary, locked: true }));
    return original(p, o);
  });
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start', nodeId: 'arrays' }));
  await click('Mark reading done');
  expect(view.container.textContent).toContain('Access has changed');
  expect(view.container.textContent).not.toContain('Array lesson');
  expect(view.container.textContent).not.toContain('private SQL');
  await act(async () =>
    view!.container.querySelector<HTMLButtonElement>('[class*="button"]')!.click(),
  );
  expect(view.container.textContent).toContain('Reading locked');
  expect(fetchMock.mock.calls.filter(([p]) => url(p).pathname.endsWith('/reading'))).toHaveLength(
    1,
  );
});

it('rejects an old account read and replaces personal data with Guest on logout', async () => {
  auth.user = a;
  const old = deferred<Response>();
  fetchMock.mockReturnValueOnce(old.promise);
  view = await renderReact(createElement(LearningJourney));
  auth.user = b;
  source.token = {};
  await view.rerender(createElement(LearningJourney));
  await act(async () =>
    old.resolve(
      response({ items: [{ ...roadmap, title: 'Old account secret' }], next_cursor: '' }),
    ),
  );
  expect(view.container.textContent).not.toContain('Old account secret');
  auth.user = null;
  await view.rerender(createElement(LearningJourney));
  expect(url(fetchMock.mock.calls.at(-1)![0]).pathname).toBe('/api/v1/learning/roadmaps');
});

it('retires a pending old account mutation without current-account success or reload', async () => {
  auth.user = a;
  const old = deferred<Response>();
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    url(p).pathname.endsWith('/follow') ? old.promise : original(p, o),
  );
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start' }));
  await click('Follow roadmap');
  auth.user = b;
  source.token = {};
  await view.rerender(createElement(LearningJourney, { id: 'dsa-start' }));
  const count = fetchMock.mock.calls.length;
  await act(async () => old.resolve(response({ followed: true })));
  expect(button('Follow roadmap')).toBeDefined();
  expect(fetchMock).toHaveBeenCalledTimes(count);
});

it('hides content immediately when the existing credential source retires and does not dispatch while unbound', async () => {
  auth.user = a;
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start', nodeId: 'arrays' }));
  const count = fetchMock.mock.calls.length;
  await act(async () => {
    source.token = null;
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.textContent).toContain('Checking current session');
  expect(view.container.textContent).not.toContain('Array lesson');
  expect(fetchMock).toHaveBeenCalledTimes(count);
  await act(async () => {
    source.token = {};
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.textContent).toContain('Array lesson');
});

it('rejects retired route replies and cancels public work on unmount', async () => {
  const old = deferred<Response>();
  fetchMock.mockReturnValueOnce(old.promise);
  view = await renderReact(createElement(LearningJourney, { id: 'old' }));
  await view.rerender(createElement(LearningJourney));
  await act(async () => old.resolve(response({ ...roadmap, id: 'old', title: 'Old route' })));
  expect(view.container.textContent).not.toContain('Old route');
  expect((fetchMock.mock.calls[0][1]?.signal as AbortSignal).aborted).toBe(true);
});

it('handles unavailable/loading and empty catalog without fabricating data', async () => {
  const pending = deferred<Response>();
  fetchMock.mockReturnValueOnce(pending.promise);
  view = await renderReact(createElement(LearningJourney));
  expect(view.container.textContent).toContain('Loading learning');
  await act(async () => pending.resolve(response(null, 503)));
  expect(view.container.textContent).toContain('Learning unavailable');
  expect(view.container.textContent).not.toContain('private SQL');
  fetchMock.mockResolvedValueOnce(response({ items: [], next_cursor: '' }));
  await click('Retry');
  expect(view.container.textContent).toContain('No roadmaps');
});

it('retains followed progress without inviting a free learner into a locked reading', async () => {
  auth.user = a;
  const next = { ...summary, locked: true };
  const teaser = {
    ...roadmap,
    track: 'beyond-leetcode',
    access: 'teaser',
    followed: true,
    nodes: [next],
    next,
  };
  fetchMock.mockResolvedValueOnce(response({ items: [teaser] }));
  view = await renderReact(createElement(ContinueLearning));
  expect(view.container.textContent).toContain(roadmap.title);
  expect(view.container.querySelector('a[href="/membership"]')).not.toBeNull();
  expect(view.container.querySelector('a[href*="/nodes/"]')).toBeNull();
});

it('links Continue to the owning recommendation and displays empty followed state', async () => {
  auth.user = a;
  view = await renderReact(createElement(ContinueLearning));
  expect(url(fetchMock.mock.calls[0][0]).pathname).toBe('/api/v1/me/learning/continue');
  expect(view.container.querySelector('a[href="/library/dsa-start/nodes/arrays"]')).not.toBeNull();
  fetchMock.mockResolvedValueOnce(response({ items: [] }));
  auth.user = b;
  source.token = {};
  await view.rerender(createElement(ContinueLearning));
  expect(view.container.textContent).toContain('No followed roadmaps');
  auth.user = null;
  await view.rerender(createElement(ContinueLearning));
  expect(view.container.textContent).toBe('');
});

it.each(['javascript:alert(1)', 'data:text/html,x', 'https://name:pass@example.com/x'])(
  'rejects unsafe resource %s',
  async (resource) => {
    expect(safeResource(resource)).toBe(false);
    fetchMock.mockResolvedValueOnce(
      response({
        ...summary,
        content: { ...content, resources: [{ title: 'Unsafe', url: resource }] },
      }),
    );
    await expect(learningApi.node(false, 'dsa-start', 'arrays', {})).rejects.toThrow(
      'Invalid Learning response',
    );
  },
);

it('rejects locked content, wrong identities, malformed counts and unsafe path IDs', async () => {
  fetchMock.mockResolvedValueOnce(response({ ...summary, locked: true, content }));
  await expect(learningApi.node(false, 'dsa-start', 'arrays', {})).rejects.toThrow();
  fetchMock.mockResolvedValueOnce(response({ ...roadmap, id: 'another' }));
  await expect(learningApi.roadmap(false, 'dsa-start', {})).rejects.toThrow();
  fetchMock.mockResolvedValueOnce(
    response({ items: [{ ...roadmap, completed: '1' }], next_cursor: '' }),
  );
  await expect(learningApi.catalog(false, '', '', {})).rejects.toThrow();
  const count = fetchMock.mock.calls.length;
  await expect(learningApi.roadmap(false, '../admin', {})).rejects.toThrow();
  expect(fetchMock).toHaveBeenCalledTimes(count);
});

it.each(['dsa', 'beyond-leetcode'])('links practice within the %s roadmap track', async (track) => {
  if (track === 'beyond-leetcode') auth.user = a;
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation(async (input, init) => {
    const path = url(input).pathname;
    if (path.endsWith('/roadmaps/dsa-start')) return response({ ...roadmap, track });
    if (path === '/api/v1/problems' && url(input).searchParams.get('track') !== track)
      return response(null, 403);
    if (path === '/api/v1/problems')
      return response({
        items: [
          {
            id: 17,
            track: track === 'dsa' ? 'beyond-leetcode' : 'dsa',
            slug: 'wrong',
            title: 'Wrong',
          },
          { id: 17, track, slug: 'sum', title: 'Sum' },
        ],
        total: 2,
        page: 1,
        limit: 50,
      });
    if (path.endsWith('/nodes/arrays'))
      return response({
        ...summary,
        total_practice: 2,
        content: {
          ...content,
          practice: [
            { kind: 'problem', id: '17' },
            { kind: 'quiz', id: 'quiz-1' },
          ],
        },
      });
    return original(input, init);
  });
  view = await renderReact(createElement(LearningJourney, { id: 'dsa-start', nodeId: 'arrays' }));
  expect(view.container.querySelector('a[href="/problems/sum"]')?.textContent).toBe('Solve Sum');
  expect(view.container.querySelector('a[href="/quizzes/quiz-1"]')?.getAttribute('rel')).toBe(
    'noopener noreferrer',
  );
});

it('lays out branches in author order and explains an incomplete merge', async () => {
  const nodes = [
    {
      ...summary,
      id: 'merge',
      title: 'Merge',
      eligible: false,
      locked: true,
      prerequisites: ['a', 'b'],
    },
    { ...summary, id: 'b', title: 'Branch B', reading_done: true, prerequisites: ['root'] },
    { ...summary, id: 'root', title: 'Root', complete: true },
    { ...summary, id: 'a', title: 'Branch A', complete: true, prerequisites: ['root'] },
  ];
  expect(levels(nodes)?.map((row) => row.map((n) => n.id))).toEqual([
    ['root'],
    ['b', 'a'],
    ['merge'],
  ]);
  expect(levels([{ ...summary, prerequisites: ['missing'] }])).toBeNull();
  expect(levels([{ ...summary, prerequisites: ['arrays'] }])).toBeNull();
  view = await renderReact(
    createElement(SkillTree, {
      roadmap: {
        ...roadmap,
        track: 'dsa',
        access: 'full',
        nodes,
        total: 4,
        completed: 2,
        next: nodes[1],
      },
    }),
  );
  expect(view.container.querySelectorAll('svg[data-journey-connectors] path')).toHaveLength(4);
  expect(view.container.querySelector('button[data-next="true"]')?.textContent).toContain(
    'In progress',
  );
  // Nodes never link directly; actions live in the node detail and only for unlocked skills.
  expect(view.container.querySelector('a[href*="/nodes/"]')).toBeNull();
  const node = (id: string) =>
    view!.container.querySelector<HTMLButtonElement>(`[data-journey-node="${id}"]`)!;
  await act(async () => node('merge').click());
  expect(node('merge').getAttribute('aria-expanded')).toBe('true');
  expect(view.container.querySelector('[role="dialog"]')?.getAttribute('id')).toBe(
    node('merge').getAttribute('aria-controls'),
  );
  expect(view.container.querySelector('[role="status"]')?.textContent).toContain(
    'Complete Branch B to unlock',
  );
  expect(view.container.querySelector('a[href$="/merge"]')).toBeNull();
  await act(async () => node('b').click());
  expect(node('merge').getAttribute('aria-expanded')).toBe('false');
  expect(view.container.querySelector('a[href="/library/dsa-start/nodes/b"]')?.textContent).toBe(
    'Continue',
  );
  await act(async () => node('root').click());
  expect(view.container.querySelector('a[href="/library/dsa-start/nodes/root"]')?.textContent).toBe(
    'Review',
  );
  await act(async () => {
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
  });
  expect(view.container.querySelector('[role="dialog"]')).toBeNull();
  expect(document.activeElement).toBe(node('root'));
});
