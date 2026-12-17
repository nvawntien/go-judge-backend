// @vitest-environment jsdom
import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import AdminProblems from '../src/app/admin/problems/page';
import AdminProblemDetail from '../src/app/admin/problems/[id]/page';
import type { AdminProblemDetail as Detail, ContentTrack } from '../src/lib/types';
import { renderReact } from './helpers/react-dom';

const mocks = vi.hoisted(() => ({ list: vi.fn(), get: vi.fn(), toast: vi.fn() }));
vi.mock('@/components/AuthProvider', () => ({
  useAuth: () => ({
    user: { id: 'synthetic-author', role: 'moderator' },
    notificationCredentials: { subscribe: () => () => {}, capture: () => null },
  }),
}));
vi.mock('next/navigation', () => ({
  useParams: () => ({ id: '42' }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children: ReactNode }) =>
    createElement('a', { href }, children),
}));
vi.mock('@/components/ToastProvider', () => ({ useToast: () => ({ showToast: mocks.toast }) }));
vi.mock('@/lib/api', async (original) => ({
  ...(await original<typeof import('../src/lib/api')>()),
  adminProblemApi: { list: mocks.list, get: mocks.get },
  problemApi: { tags: vi.fn().mockResolvedValue({ items: [] }) },
}));

let mounted: Awaited<ReturnType<typeof renderReact>> | undefined;
beforeEach(() => vi.clearAllMocks());
afterEach(async () => {
  vi.unstubAllEnvs();
  await mounted?.unmount();
  mounted = undefined;
});
function fixture(hidden: boolean, track: ContentTrack = 'beyond-leetcode'): Detail {
  return {
    id: 42,
    track,
    title: 'Synthetic fixture',
    slug: 'fixture',
    description: 'Authorized inspection',
    input_format: 'Input',
    output_format: 'Output',
    difficulty: 'easy',
    examples: [],
    constraints: [],
    hints: [],
    tags: [],
    time_limit: 1,
    memory_limit: 128,
    author_id: 'synthetic-author',
    is_hidden: hidden,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    testcase: { has_testcase: true, test_count: 2 },
  };
}
for (const hidden of [true, false]) {
  it(`premium ${hidden ? 'Hidden' : 'Published'} row offers staff visibility and delete actions`, async () => {
    mocks.list.mockResolvedValue({ items: [fixture(hidden)], total: 1, page: 1, limit: 12 });
    mounted = await renderReact(createElement(AdminProblems));
    const row = mounted.container.querySelector('tbody tr');
    expect(row).not.toBeNull();
    expect(row?.querySelector('a')?.getAttribute('href')).toBe('/admin/problems/42');
    expect(row?.querySelector('a[href^="/problems/"]')).toBeNull();
    const menuTrigger = row?.querySelector<HTMLButtonElement>(
      'button[aria-label="Actions for Synthetic fixture"]',
    );
    expect(menuTrigger).not.toBeNull();
    await act(async () => menuTrigger?.click());
    const menuText = [...document.querySelectorAll('[role="menuitem"]')]
      .map((el) => el.textContent)
      .join(' ');
    expect(menuText).toContain(hidden ? 'Publish' : 'Hide');
    expect(menuText).toContain('Delete');
  });
  it(`premium ${hidden ? 'Hidden' : 'Published'} staff can edit and manage packages with a fixed track`, async () => {
    mocks.get.mockResolvedValue(fixture(hidden));
    mounted = await renderReact(createElement(AdminProblemDetail));
    expect(mounted.container.textContent).toContain('Beyond LeetCode (fixed)');
    expect(mounted.container.querySelector('form')).not.toBeNull();
    expect(mounted.container.querySelector('input[type="file"]')).not.toBeNull();
    expect(mounted.container.querySelector('a[download]')).toBeNull();
    expect(mounted.container.querySelector('a[href^="/problems/"]')).toBeNull();
  });
}
it('DSA rows preserve mutation controls', async () => {
  mocks.list.mockResolvedValue({ items: [fixture(true, 'dsa')], total: 1, page: 1, limit: 12 });
  mounted = await renderReact(createElement(AdminProblems));
  const row = mounted.container.querySelector('tbody tr');
  const menuTrigger = row?.querySelector<HTMLButtonElement>(
    'button[aria-label="Actions for Synthetic fixture"]',
  );
  await act(async () => menuTrigger?.click());
  const menuText = [...document.querySelectorAll('[role="menuitem"]')]
    .map((el) => el.textContent)
    .join(' ');
  expect(menuText).toContain('Publish');
  expect(menuText).toContain('Delete');
});
it('track selection resets pagination and reaches the catalog API', async () => {
  mocks.list.mockResolvedValue({ items: [fixture(true, 'dsa')], total: 50, page: 1, limit: 12 });
  mounted = await renderReact(createElement(AdminProblems));
  const next = [...mounted.container.querySelectorAll('button')].find(
    (button) => button.textContent?.trim() === 'Next',
  );
  await act(async () => next?.click());
  expect(mocks.list.mock.lastCall?.[0].page).toBe(2);
  const selector = mounted.container.querySelector<HTMLButtonElement>(
    'button[aria-label="Filter by track"]',
  )!;
  await act(async () => selector.click());
  const option = [...document.querySelectorAll<HTMLButtonElement>('[role="option"]')].find((el) =>
    el.textContent?.includes('Beyond LeetCode'),
  )!;
  await act(async () => option.click());
  expect(mocks.list.mock.lastCall?.[0]).toMatchObject({ page: 1, track: 'beyond-leetcode' });
});

it('DSA staff detail preserves editing and package controls', async () => {
  mocks.get.mockResolvedValue(fixture(true, 'dsa'));
  mounted = await renderReact(createElement(AdminProblemDetail));
  expect(mounted.container.querySelector('form')).not.toBeNull();
  expect(mounted.container.querySelector('input[type="file"]')).not.toBeNull();
  expect(mounted.container.textContent).toContain('Track: DSA (fixed)');
});

it.each([
  ['own hidden exercise', true, true, true, true, true],
  ['another author', false, true, true, true, false],
  ['already published', true, false, true, true, false],
  ['missing testcase', true, true, false, true, false],
  ['missing company', true, true, true, false, false],
] as const)(
  'interview submission control for %s',
  async (_, own, hidden, cases, company, visible) => {
    vi.stubEnv('NEXT_PUBLIC_CODING_REFERENCE', 'true');
    const problem = fixture(hidden);
    if (!own) problem.author_id = 'another-author';
    if (!cases) problem.testcase = { has_testcase: false, test_count: 0 };
    if (company) problem.tags = [{ id: 7, slug: 'company-example', name: 'Example' }];
    mocks.get.mockResolvedValue(problem);
    mounted = await renderReact(createElement(AdminProblemDetail));
    expect(mounted.container.textContent?.includes('Submit interview exercise')).toBe(visible);
  },
);
