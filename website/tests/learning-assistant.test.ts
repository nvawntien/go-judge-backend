// @vitest-environment jsdom
import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { LearningJourney } from '../src/features/learning/LearningJourney';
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

const learner = {
  id: '11111111-1111-4111-8111-111111111111',
  username: 'learner',
  role: 'user',
} as Me;
const answered = {
  status: 'answered',
  answer: 'Use a hash map for <b>O(1)</b> lookups.',
  lessons: [{ title: 'Hash maps', url: '/library/dsa-start/nodes/hash-maps' }],
  problems: [{ title: 'Two Sum', url: '/problems/two-sum' }],
};

let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;

function response(data: unknown, status = 200) {
  return new Response(
    JSON.stringify({
      status: status < 400 ? 'success' : 'error',
      code: status < 400 ? 20000 : status * 100,
      msg: status < 400 ? '' : 'private SQL detail',
      data,
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
}
const isAsk = ([input]: Parameters<typeof fetch>) => String(input).endsWith('/assistant/ask');
function reply(data: unknown, status = 200) {
  fetchMock.mockImplementation(async (input) =>
    String(input).endsWith('/assistant/ask')
      ? response(data, status)
      : response({ items: [], next_cursor: '' }),
  );
}
function button(label: string) {
  return [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((b) =>
    b.textContent?.includes(label),
  )!;
}
const field = () => view!.container.querySelector<HTMLInputElement>('input[type="text"]')!;
async function type(question: string) {
  const input = field();
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(
      input,
      question,
    );
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}
async function ask(question: string) {
  await type(question);
  await act(async () => button('Ask').click());
}
const launcher = () =>
  view!.container.querySelector<HTMLButtonElement>(
    'button[aria-label$="learning assistant"][aria-expanded]',
  );
async function openAssistant() {
  await act(async () => launcher()!.click());
}
const renderLibrary = async (props: { id?: string; nodeId?: string } = {}) => {
  auth.user = learner;
  view = await renderReact(createElement(LearningJourney, props));
  await openAssistant();
};

beforeEach(() => {
  vi.stubEnv('NEXT_PUBLIC_AI_ENABLED', 'true');
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  auth.user = null;
  auth.loading = false;
  source.token = {};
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
  fetchMock = vi.fn<typeof fetch>();
  reply(answered);
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  delete (navigator as unknown as { locks?: unknown }).locks;
  window.localStorage.clear();
});

it('offers a launcher on every Library page to signed-in learners only', async () => {
  view = await renderReact(createElement(LearningJourney));
  expect(launcher()).toBeNull();
  await view.unmount();
  for (const props of [{}, { id: 'dsa-start' }, { id: 'dsa-start', nodeId: 'hash-maps' }]) {
    auth.user = learner;
    view = await renderReact(createElement(LearningJourney, props));
    expect(launcher()?.getAttribute('aria-label')).toBe('Open learning assistant');
    expect(launcher()?.getAttribute('aria-expanded')).toBe('false');
    expect(field()).toBeNull();
    await view.unmount();
  }
  view = undefined;
});

it('opens a chat window from the launcher and closes it with the close button or Escape', async () => {
  await renderLibrary();
  const dialog = () => view!.container.querySelector('[role="dialog"]');
  expect(dialog()?.getAttribute('aria-labelledby')).toBeTruthy();
  expect(launcher()?.getAttribute('aria-expanded')).toBe('true');
  expect(document.activeElement).toBe(field());
  await act(async () =>
    view!.container
      .querySelector<HTMLButtonElement>(
        '[role="dialog"] button[aria-label="Close learning assistant"]',
      )!
      .click(),
  );
  expect(dialog()).toBeNull();
  expect(document.activeElement).toBe(launcher());
  await openAssistant();
  await act(async () =>
    field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })),
  );
  expect(dialog()).toBeNull();
});

it('keeps the session transcript and sends each question on its own', async () => {
  await renderLibrary();
  await ask('What is a hash map?');
  expect(field().value).toBe('');
  reply({ ...answered, answer: 'Second reply.', lessons: [], problems: [] });
  await ask('When do I use one?');
  const bodies = fetchMock.mock.calls.filter(isAsk).map((c) => JSON.parse(String(c[1]?.body)));
  expect(bodies).toEqual([{ question: 'What is a hash map?' }, { question: 'When do I use one?' }]);
  const text = view!.container.textContent!;
  expect(text).toContain('What is a hash map?');
  expect(text).toContain('Use a hash map for <b>O(1)</b> lookups.');
  expect(text).toContain('When do I use one?');
  expect(text).toContain('Second reply.');
  await act(async () => launcher()!.click());
  await openAssistant();
  expect(view!.container.textContent).toContain('Second reply.');
});

it.each([undefined, '', 'false', '1', 'TRUE'])(
  'keeps the assistant out of the Library for flag %s',
  async (value) => {
    vi.stubEnv('NEXT_PUBLIC_AI_ENABLED', value);
    auth.user = learner;
    view = await renderReact(createElement(LearningJourney));
    expect(launcher()).toBeNull();
    expect(field()).toBeNull();
    expect(view!.container.textContent).not.toContain('Ask the learning assistant');
    expect(fetchMock.mock.calls.filter(isAsk)).toHaveLength(0);
  },
);

it('posts the whitespace-normalized question and renders the answer as text with validated links', async () => {
  await renderLibrary();
  expect(button('Ask').disabled).toBe(true);
  await ask('  When do I\n use   a hash map?  ');
  const call = fetchMock.mock.calls.find(isAsk)!;
  expect(new URL(String(call[0]), 'http://local.test').pathname).toBe('/api/v1/assistant/ask');
  expect(call[1]).toMatchObject({
    method: 'POST',
    body: '{"question":"When do I use a hash map?"}',
    credentials: 'include',
  });
  const text = view!.container.textContent!;
  expect(text).toContain('Use a hash map for <b>O(1)</b> lookups.');
  expect(view!.container.querySelector('b')).toBeNull();
  expect(
    view!.container.querySelector('a[href="/library/dsa-start/nodes/hash-maps"]')?.textContent,
  ).toBe('Hash maps');
  expect(view!.container.querySelector('a[href="/problems/two-sum"]')?.textContent).toBe('Two Sum');
});

it.each([
  ['no_match', 'No match found'],
  ['refused', 'Cannot answer this question'],
  ['fallback', 'Search results'],
] as const)('presents %s without claiming an answer', async (status, heading) => {
  reply({ ...answered, status, answer: 'Server note.', lessons: [], problems: [] });
  await renderLibrary();
  await ask('anything');
  expect(view!.container.querySelector('h3')?.textContent).toBe(heading);
  expect(view!.container.textContent).toContain('Server note.');
  expect(view!.container.querySelector('h4')).toBeNull();
});

it('shows fallback search results as clickable links', async () => {
  reply({ ...answered, status: 'fallback', answer: '' });
  await renderLibrary();
  await ask('hash');
  expect(view!.container.textContent).toContain('Search results');
  expect(view!.container.querySelectorAll('li a')).toHaveLength(2);
});

it.each([
  ['external lesson', { lessons: [{ title: 'x', url: 'https://evil.test/library/a/nodes/b' }] }],
  ['protocol-relative', { problems: [{ title: 'x', url: '//evil.test/problems/two-sum' }] }],
  ['javascript scheme', { problems: [{ title: 'x', url: 'javascript:alert(1)' }] }],
  ['lesson traversal', { lessons: [{ title: 'x', url: '/library/../nodes/a' }] }],
  ['lesson query', { lessons: [{ title: 'x', url: '/library/a/nodes/b?next=//evil.test' }] }],
  ['problem path', { problems: [{ title: 'x', url: '/problems/two-sum/../../admin' }] }],
  ['problem uppercase', { problems: [{ title: 'x', url: '/problems/Two-Sum' }] }],
  ['untitled link', { problems: [{ title: ' ', url: '/problems/two-sum' }] }],
  ['unknown status', { status: 'maybe' }],
  ['array status', { status: ['answered'] }],
])('rejects the whole response for a %s', async (_name, patch) => {
  reply({ ...answered, ...patch });
  await renderLibrary();
  await ask('hash');
  expect(view!.container.querySelector('[role="alert"]')?.textContent).toContain(
    'The learning assistant is unavailable.',
  );
  expect(view!.container.textContent).not.toContain('Use a hash map');
  expect(view!.container.querySelector('a[href*="evil"], a[href^="javascript"]')).toBeNull();
});

it.each([
  ['two characters', 'ab', false],
  ['whitespace only', ' \n\t ', false],
  ['three after collapsing whitespace', '  a \n  b  ', true],
  ['two after collapsing whitespace', '  a \n    ', false],
  ['three non-BMP code points', '😀😀😀', true],
  ['two non-BMP code points', '😀😀', false],
  ['500 non-BMP code points', '😀'.repeat(500), true],
  ['501 non-BMP code points', '😀'.repeat(501), false],
  ['500 characters plus padding', `  ${'a'.repeat(500)}  `, true],
  ['501 characters', 'a'.repeat(501), false],
])('validates %s against the backend 3 to 500 code point rule', async (_name, text, ok) => {
  await renderLibrary();
  await type(text);
  expect(button('Ask').disabled).toBe(!ok);
  expect(field().getAttribute('aria-invalid')).toBe(String(!!text.trim() && !ok));
  await act(async () => view!.container.querySelector('form')!.requestSubmit());
  expect(fetchMock.mock.calls.filter(isAsk)).toHaveLength(ok ? 1 : 0);
  if (ok) {
    expect(JSON.parse(String(fetchMock.mock.calls.filter(isAsk)[0][1]?.body)).question).toBe(
      text.replace(/\s+/g, ' ').trim(),
    );
  }
});

it('states the accepted question length', async () => {
  await renderLibrary();
  expect(view!.container.textContent).toContain('Ask in 3 to 500 characters.');
});

it('maps failures to safe messages and retries the same question', async () => {
  reply(null, 429);
  await renderLibrary();
  await ask('hash');
  const alert = view!.container.querySelector('[role="alert"]')!;
  expect(alert.textContent).toContain('Too many questions');
  expect(alert.textContent).not.toContain('private SQL detail');
  reply(answered);
  await act(async () => button('Try again').click());
  expect(fetchMock.mock.calls.filter(isAsk)).toHaveLength(2);
  expect(JSON.parse(String(fetchMock.mock.calls.filter(isAsk)[1][1]?.body))).toEqual({
    question: 'hash',
  });
  expect(view!.container.querySelector('[role="alert"]')).toBeNull();
  expect(view!.container.textContent).toContain('Use a hash map');
});

it('shows loading, blocks duplicate submits and keeps one request in flight', async () => {
  const pending = deferred<Response>();
  fetchMock.mockImplementation(async (input) =>
    String(input).endsWith('/assistant/ask')
      ? pending.promise
      : response({ items: [], next_cursor: '' }),
  );
  await renderLibrary();
  await ask('hash');
  expect(view!.container.querySelector('form')?.getAttribute('aria-busy')).toBe('true');
  expect(view!.container.textContent).toContain('Looking through the library…');
  expect(button('Asking').disabled).toBe(true);
  await act(async () => view!.container.querySelector('form')!.requestSubmit());
  expect(fetchMock.mock.calls.filter(isAsk)).toHaveLength(1);
  await act(async () => pending.resolve(response(answered)));
  expect(view!.container.textContent).toContain('Use a hash map');
});

it('clears the typed question and the previous answer when the credential changes', async () => {
  await renderLibrary();
  await ask('hash');
  await type('draft for the previous session');
  expect(view!.container.textContent).toContain('Use a hash map');
  await act(async () => {
    source.token = {};
    source.listeners.forEach((listener) => listener());
  });
  expect(field()).toBeNull();
  await openAssistant();
  expect(field().value).toBe('');
  expect(button('Ask').disabled).toBe(true);
  expect(view!.container.textContent).not.toContain('Use a hash map');
});

it('hides the panel and its state when the credential is revoked', async () => {
  await renderLibrary();
  await ask('hash');
  await act(async () => {
    source.token = null;
    source.listeners.forEach((listener) => listener());
  });
  expect(field()).toBeNull();
  expect(launcher()).toBeNull();
  await act(async () => {
    source.token = {};
    source.listeners.forEach((listener) => listener());
  });
  await openAssistant();
  expect(field().value).toBe('');
  expect(view!.container.textContent).not.toContain('Use a hash map');
});

it('discards an answer whose credential scope was retired mid-flight', async () => {
  const pending = deferred<Response>();
  fetchMock.mockImplementation(async (input) =>
    String(input).endsWith('/assistant/ask')
      ? pending.promise
      : response({ items: [], next_cursor: '' }),
  );
  await renderLibrary();
  await ask('hash');
  await act(async () => {
    source.token = {};
    source.listeners.forEach((listener) => listener());
  });
  await act(async () => pending.resolve(response(answered)));
  expect(view!.container.textContent).not.toContain('Use a hash map');
  expect(view!.container.querySelector('[role="alert"]')).toBeNull();
});

it('lists matching locked lessons with the prerequisites to finish first', async () => {
  reply({
    status: 'no_match',
    answer: 'No accessible lesson matched.',
    lessons: [],
    problems: [],
    citations: [],
    recommendations: [],
    locked_lessons: [
      {
        title: 'Segment trees',
        url: '/library/dsa-core/nodes/segment-tree',
        prerequisites: [{ title: 'Binary search', url: '/library/dsa-core/nodes/binary-search' }],
      },
    ],
  });
  await renderLibrary();
  await ask('segment tree');
  const text = view!.container.textContent!;
  expect(text).toContain('Locked lessons that match');
  expect(text).toContain('(locked)');
  expect(text).toContain('Finish first:');
  expect(
    view!.container.querySelector('a[href="/library/dsa-core/nodes/segment-tree"]')?.textContent,
  ).toBe('Segment trees');
  expect(
    view!.container.querySelector('a[href="/library/dsa-core/nodes/binary-search"]')?.textContent,
  ).toBe('Binary search');
});

it.each([
  ['external locked lesson', [{ title: 'x', url: 'https://evil.test/', prerequisites: [] }]],
  [
    'external prerequisite',
    [
      {
        title: 'x',
        url: '/library/a/nodes/b',
        prerequisites: [{ title: 'y', url: '//evil.test/library/a/nodes/c' }],
      },
    ],
  ],
  ['missing prerequisites', [{ title: 'x', url: '/library/a/nodes/b' }]],
  ['object instead of array', { title: 'x' }],
])('rejects the whole response for a %s', async (_name, locked) => {
  reply({ ...answered, locked_lessons: locked });
  await renderLibrary();
  await ask('hash');
  expect(view!.container.querySelector('[role="alert"]')?.textContent).toContain(
    'The learning assistant is unavailable.',
  );
  expect(view!.container.querySelector('a[href*="evil"]')).toBeNull();
});
