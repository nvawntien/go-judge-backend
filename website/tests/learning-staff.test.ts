// @vitest-environment jsdom
import { act, createElement, type ReactNode } from 'react';
import { beforeEach, afterEach, expect, it, vi } from 'vitest';
import { StaffLearning } from '../src/features/learning/admin/StaffLearning';
import {
  definitionDTO,
  validationError,
  type RoadmapDefinition,
} from '../src/features/learning/admin/validation';
import { staffLearningApi } from '../src/features/learning/admin/api';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';
const source = vi.hoisted(() => ({
  token: {} as object | null,
  listeners: new Set<() => void>(),
  capture: () => source.token,
  isCurrent: (t: object) => t === source.token,
  subscribe: (fn: () => void) => {
    source.listeners.add(fn);
    return () => {
      source.listeners.delete(fn);
    };
  },
}));
const auth = vi.hoisted(() => ({
  user: {
    id: '11111111-1111-4111-8111-111111111111',
    role: 'moderator',
    username: 'staff',
  } as Me | null,
  loading: false,
  notificationCredentials: source,
}));
const nav = vi.hoisted(() => ({ push: vi.fn() }));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
vi.mock('next/navigation', () => ({ useRouter: () => nav }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));
const fixture: RoadmapDefinition = {
  id: 'dsa-starter',
  title: 'DSA foundation',
  track: 'dsa',
  published: false,
  nodes: [
    {
      id: 'intro',
      title: 'Introduction',
      reading: '# Intro\n\n**Read** <script> safely.',
      prerequisites: [],
      practice: [],
      resources: [],
    },
  ],
};
let stored: RoadmapDefinition | null;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
function response(data: unknown, status = 200) {
  return new Response(
    JSON.stringify({
      status: status < 400 ? 'success' : 'error',
      code: status < 400 ? 20003 : status * 100,
      msg: status < 400 ? '' : 'private owner diagnostics',
      data,
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
}
const path = (p: RequestInfo | URL) => new URL(String(p), 'http://local.test').pathname;
function button(s: string) {
  return [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent === s,
  )!;
}
async function click(s: string) {
  await act(async () => button(s).click());
}
async function field(label: string, value: string) {
  await act(async () => {
    const n = [...view!.container.querySelectorAll('label')]
      .find((n) => n.firstChild?.textContent?.trim() === label)!
      .querySelector('input,textarea,select')!;
    const proto =
      n instanceof HTMLTextAreaElement
        ? HTMLTextAreaElement.prototype
        : n instanceof HTMLSelectElement
          ? HTMLSelectElement.prototype
          : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(n, value);
    n.dispatchEvent(new Event('input', { bubbles: true }));
    n.dispatchEvent(new Event('change', { bubbles: true }));
  });
}
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  auth.user = {
    id: '11111111-1111-4111-8111-111111111111',
    role: 'moderator',
    username: 'staff',
  } as Me;
  auth.loading = false;
  source.token = {};
  nav.push.mockReset();
  stored = null;
  localStorage.clear();
  localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: '33333333-3333-4333-8333-333333333333', phase: 'settled' }),
  );
  Object.defineProperty(navigator, 'locks', {
    configurable: true,
    value: {
      request: vi.fn(async (_n: string, _o: unknown, run: () => Promise<unknown>) => run()),
    },
  });
  fetchMock = vi.fn<typeof fetch>(async (p, o) => {
    if (path(p).endsWith('/templates')) return response({ items: [fixture] });
    if (o?.method === 'POST' || o?.method === 'PUT') {
      stored = JSON.parse(String(o.body));
      return response({ id: stored!.id });
    }
    return stored ? response(stored) : response(null, 404);
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  delete (navigator as unknown as { locks?: unknown }).locks;
  localStorage.clear();
});

it('loads templates and safe preview without persisting or publishing', async () => {
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: 'dsa-starter' }));
  await click('Preview reading');
  expect(view.container.querySelector('[aria-label="Reading preview"]')?.textContent).toContain(
    'Intro',
  );
  expect(view.container.querySelector('script')).toBeNull();
  expect(view.container.textContent).toContain('Draft');
  expect(fetchMock).toHaveBeenCalledOnce();
  expect(fetchMock.mock.calls[0][1]?.method).toBe('GET');
});
it('creates a draft, refetches, explicitly publishes/unpublishes using immutable PUT identity', async () => {
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: 'dsa-starter' }));
  await click('Save draft');
  expect(view.container.textContent).toContain('Saved and verified');
  expect(stored?.published).toBe(false);
  const id = [...view.container.querySelectorAll('label')]
    .find((l) => l.firstChild?.textContent === 'Roadmap ID')!
    .querySelector('input')!;
  expect(id.disabled).toBe(true);
  await click('Publish roadmap');
  expect(stored?.published).toBe(true);
  await click('Unpublish');
  expect(stored?.published).toBe(false);
  const mutations = fetchMock.mock.calls.filter(([, o]) => o?.method !== 'GET');
  expect(mutations.map(([, o]) => o?.method)).toEqual(['POST', 'PUT', 'PUT']);
  expect(JSON.parse(String(mutations[0][1]?.body))).toEqual(fixture);
  expect(fetchMock.mock.calls.filter(([, o]) => o?.method === 'GET')).toHaveLength(4);
});
it('opens exact IDs without inventing a listing and routes valid reserved ID new through edit', async () => {
  view = await renderReact(createElement(StaffLearning, { mode: 'home' }));
  await field('Roadmap ID', 'new');
  await act(async () =>
    view!.container
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true })),
  );
  expect(nav.push).toHaveBeenCalledWith('/admin/learning/edit/new');
  expect(fetchMock.mock.calls.every(([p]) => path(p).endsWith('/templates'))).toBe(true);
});
it('edits existing content with immutable ID/track and strips non-contract fields', async () => {
  stored = structuredClone(fixture);
  view = await renderReact(createElement(StaffLearning, { mode: 'edit', id: fixture.id }));
  await field('Roadmap title', 'Revised roadmap');
  await click('Save draft');
  expect(stored?.title).toBe('Revised roadmap');
  expect(
    definitionDTO({
      ...fixture,
      owner: 'forbidden',
      solved: true,
      nodes: fixture.nodes.map((n) => ({ ...n, reading_done: true })),
    }),
  ).toEqual(fixture);
  await expect(
    staffLearningApi.save(
      { ...fixture, track: 'beyond-leetcode' },
      { id: fixture.id, track: 'dsa' },
      {},
    ),
  ).rejects.toThrow('immutable');
});
it('supports node addition, order, removal and validation before mutation', async () => {
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: 'dsa-starter' }));
  await click('Add node');
  await field('Node ID', 'second');
  await field('Node title', 'Second');
  await field('Markdown reading', 'Second reading');
  await click('Move node up');
  await click('Save draft');
  expect(stored?.nodes.map((n) => n.id)).toEqual(['second', 'intro']);
  await click('Remove node');
  await click('Save draft');
  expect(stored?.nodes.map((n) => n.id)).toEqual(['intro']);
});
it('holds pending saves and never claims saved before authoritative refetch', async () => {
  const saved = deferred<Response>(),
    read = deferred<Response>();
  let write = false;
  fetchMock.mockImplementation(async (p, o) => {
    if (path(p).endsWith('/templates')) return response({ items: [fixture] });
    if (o?.method === 'POST') {
      write = true;
      return saved.promise;
    }
    return read.promise;
  });
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: 'dsa-starter' }));
  await click('Save draft');
  expect(button('Saving…')).toBeDefined();
  expect(view.container.textContent).not.toContain('Saved and verified');
  await act(async () => saved.resolve(response({ id: fixture.id })));
  expect(write).toBe(true);
  expect(view.container.textContent).not.toContain('Saved and verified');
  await act(async () => read.resolve(response(fixture)));
  expect(view.container.textContent).toContain('Saved and verified');
  expect(fetchMock.mock.calls.filter(([, o]) => o?.method === 'POST')).toHaveLength(1);
});
it('keeps the editor usable when authoritative refetch removes the selected node', async () => {
  stored = {
    ...structuredClone(fixture),
    nodes: [
      ...structuredClone(fixture.nodes),
      { ...structuredClone(fixture.nodes[0]), id: 'second', title: 'Second' },
    ],
  };
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) => {
    if (o?.method === 'PUT') {
      stored = structuredClone(fixture);
      return Promise.resolve(response({ id: fixture.id }));
    }
    return original(p, o);
  });
  view = await renderReact(createElement(StaffLearning, { mode: 'edit', id: fixture.id }));
  await click('2. Second');
  await click('Save draft');
  expect(view.container.textContent).toContain('Saved and verified');
  expect(view.container.querySelector('textarea')?.value).toBe(fixture.nodes[0].reading);
});

it('freezes uncertain creation and reconciles through GET without automatic mutation replay', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) => {
    if (o?.method === 'POST') {
      stored = structuredClone(fixture);
      return Promise.reject(new TypeError('lost response'));
    }
    return original(p, o);
  });
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: 'dsa-starter' }));
  await click('Save draft');
  expect(view.container.textContent).toContain('Save outcome uncertain');
  expect(button('Save draft').closest('fieldset')!.disabled).toBe(true);
  await click('Reconcile from server');
  expect(view.container.textContent).toContain('Definition reconciled from the server');
  expect(fetchMock.mock.calls.filter(([, o]) => o?.method === 'POST')).toHaveLength(1);
});
it.each([401, 403])(
  'removes loaded privileged content after server %s and does not replay mutation',
  async (status) => {
    const original = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation((p, o) =>
      o?.method === 'POST' ? Promise.resolve(response(null, status)) : original(p, o),
    );
    view = await renderReact(
      createElement(StaffLearning, { mode: 'new', template: 'dsa-starter' }),
    );
    await click('Save draft');
    expect(view.container.textContent).toContain('Staff access denied');
    expect(view.container.querySelector('textarea')).toBeNull();
    expect(view.container.textContent).not.toContain('private owner');
    expect(fetchMock.mock.calls.filter(([, o]) => o?.method === 'POST')).toHaveLength(1);
  },
);
it('denies ordinary users before any API call and handles owning Moderator read denial', async () => {
  auth.user = { ...auth.user!, role: 'user' };
  view = await renderReact(createElement(StaffLearning, { mode: 'home' }));
  expect(fetchMock).not.toHaveBeenCalled();
  auth.user = { ...auth.user!, role: 'moderator' };
  fetchMock.mockResolvedValueOnce(response(null, 403));
  await view.rerender(createElement(StaffLearning, { mode: 'edit', id: 'other-owner' }));
  expect(view.container.textContent).toContain('Staff access denied');
});
it('rejects retired account saves and credential retirement removes authored content', async () => {
  const pending = deferred<Response>();
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) => (o?.method === 'POST' ? pending.promise : original(p, o)));
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: 'dsa-starter' }));
  await click('Save draft');
  auth.user = { ...auth.user!, id: '22222222-2222-4222-8222-222222222222' };
  source.token = {};
  await view.rerender(createElement(StaffLearning, { mode: 'new' }));
  await act(async () => pending.resolve(response({ id: fixture.id })));
  expect(view.container.textContent).not.toContain('Saved and verified');
  await field('Roadmap title', 'Private draft');
  await act(async () => {
    source.token = null;
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.querySelector('input')).toBeNull();
});
it('hides a suspended foreground lease and restores same-actor edits only after fresh authorization', async () => {
  stored = structuredClone(fixture);
  view = await renderReact(createElement(StaffLearning, { mode: 'edit', id: fixture.id }));
  await field('Roadmap title', 'Unsaved local changes');
  await act(async () => {
    source.token = null;
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.querySelector('input')).toBeNull();
  const authorization = deferred<Response>();
  fetchMock.mockReturnValueOnce(authorization.promise);
  await act(async () => {
    source.token = {};
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.querySelector('input')).toBeNull();
  await act(async () => authorization.resolve(response(fixture)));
  expect(
    [...view.container.querySelectorAll('input')].some((n) => n.value === 'Unsaved local changes'),
  ).toBe(true);
  expect(fetchMock.mock.calls.every(([, o]) => o?.method === 'GET')).toBe(true);
});

it('revalidates a created definition after lease renewal without reopening the original template', async () => {
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: fixture.id }));
  await field('Roadmap title', 'Created title');
  await click('Save draft');
  await act(async () => {
    source.token = null;
    source.listeners.forEach((fn) => fn());
  });
  await act(async () => {
    source.token = {};
    source.listeners.forEach((fn) => fn());
  });
  expect(
    [...view.container.querySelectorAll('input')].some((n) => n.value === 'Created title'),
  ).toBe(true);
  const id = [...view.container.querySelectorAll('label')]
    .find((l) => l.firstChild?.textContent === 'Roadmap ID')!
    .querySelector('input')!;
  expect(id.disabled).toBe(true);
  expect(fetchMock.mock.calls.filter(([, o]) => o?.method === 'POST')).toHaveLength(1);
});

it('reconciles a suspended in-flight save through GET without replaying it', async () => {
  const pending = deferred<Response>();
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) => {
    if (o?.method === 'POST') {
      stored = structuredClone(fixture);
      return pending.promise;
    }
    return original(p, o);
  });
  view = await renderReact(createElement(StaffLearning, { mode: 'new', template: fixture.id }));
  await click('Save draft');
  await act(async () => {
    source.token = null;
    source.listeners.forEach((fn) => fn());
  });
  await act(async () => {
    source.token = {};
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.textContent).toContain('Definition reconciled from the server');
  expect(view.container.textContent).not.toContain('Saved and verified');
  await act(async () => pending.resolve(response({ id: fixture.id })));
  expect(fetchMock.mock.calls.filter(([, o]) => o?.method === 'POST')).toHaveLength(1);
});

it('discards suspended local edits if reauthorization is denied', async () => {
  stored = structuredClone(fixture);
  view = await renderReact(createElement(StaffLearning, { mode: 'edit', id: fixture.id }));
  await field('Roadmap title', 'Private local edit');
  await act(async () => {
    source.token = null;
    source.listeners.forEach((fn) => fn());
  });
  fetchMock.mockResolvedValueOnce(response(null, 403));
  await act(async () => {
    source.token = {};
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.textContent).toContain('Staff access denied');
  await act(async () => view!.container.querySelector('button')!.click());
  expect(
    [...view.container.querySelectorAll('input')].some((n) => n.value === 'Private local edit'),
  ).toBe(false);
});

it('handles unavailable template API without sample templates or writes', async () => {
  fetchMock.mockResolvedValueOnce(response(null, 503));
  view = await renderReact(createElement(StaffLearning, { mode: 'home' }));
  expect(view.container.textContent).toContain('Learning unavailable');
  expect(view.container.textContent).not.toContain(fixture.title);
  expect(fetchMock).toHaveBeenCalledOnce();
});
it('rejects duplicate IDs, unknown/self/cyclic prerequisites, required fields and unsafe resources', () => {
  const copy = () => structuredClone(fixture);
  let d = copy();
  d.nodes.push({ ...d.nodes[0] });
  expect(validationError(d)).toContain('unique');
  d = copy();
  d.nodes[0].prerequisites = ['missing'];
  expect(validationError(d)).toContain('Unknown');
  d = copy();
  d.nodes[0].prerequisites = ['intro'];
  expect(validationError(d)).toContain('itself');
  d = copy();
  d.nodes.push({ ...d.nodes[0], id: 'second', prerequisites: ['intro'] });
  d.nodes[0].prerequisites = ['second'];
  expect(validationError(d)).toContain('cycle');
  d = copy();
  d.nodes[0].reading = ' ';
  expect(validationError(d)).toContain('reading');
  d = copy();
  d.nodes[0].resources = [{ title: 'Bad', url: 'javascript:alert(1)' }];
  expect(validationError(d)).toContain('HTTP(S)');
  d = copy();
  d.id = 'bad/id';
  expect(validationError(d)).toContain('1–64');
  d = copy();
  d.nodes[0].practice = [
    { kind: 'problem', id: '9223372036854775807' },
    { kind: 'quiz', id: 'uuid-or-owning-key' },
  ];
  expect(definitionDTO(d).nodes[0].practice).toEqual(d.nodes[0].practice);
  d.nodes[0].practice.push(d.nodes[0].practice[0]);
  expect(validationError(d)).toContain('Duplicate practice');
});
