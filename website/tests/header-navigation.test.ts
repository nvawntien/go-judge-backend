// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Header } from '../src/components/Header';
import type { Membership } from '../src/features/membership/api';
import type { NotificationInboxController } from '../src/features/notifications/useNotificationInbox';
import type { Me, Role } from '../src/lib/types';
import { renderReact } from './helpers/react-dom';

const mocks = vi.hoisted(() => ({
  user: null as Me | null,
  pathname: '/library',
  theme: 'dark' as 'dark' | 'light',
  inbox: null as NotificationInboxController | null,
  toggleTheme: vi.fn(),
  logout: vi.fn(async () => {}),
  push: vi.fn(),
  showToast: vi.fn(),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => mocks.pathname,
  useRouter: () => ({ push: mocks.push, replace: vi.fn() }),
}));

vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    ...rest
  }: {
    href: string;
    children: ReactNode;
    [key: string]: unknown;
  }) => createElement('a', { href, ...rest }, children),
}));

vi.mock('@/components/AuthProvider', () => ({
  useAuth: () => ({
    user: mocks.user,
    loading: false,
    logout: mocks.logout,
  }),
}));

vi.mock('@/components/ThemeProvider', () => ({
  useTheme: () => ({
    resolved: mocks.theme,
    toggle: mocks.toggleTheme,
  }),
}));

vi.mock('@/components/ToastProvider', () => ({
  useToast: () => ({ showToast: mocks.showToast }),
}));

vi.mock('@/features/notifications/runtime', () => ({
  useNotificationRuntime: () => mocks.inbox,
}));

function makeAccount(role: Role, username = `${role}-fixture`, seq = 1): Me {
  return {
    id: `11111111-1111-4111-8111-11111111111${seq}`,
    full_name: `Fixture ${role}`,
    username,
    email: `${username}@astracode.local`,
    role,
    rating: 1620,
    is_active: true,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  };
}

function makeInbox(unreadCount: number): NotificationInboxController {
  return {
    state: {
      items: [],
      unreadCount,
      loading: false,
      loadingMore: false,
      hasMore: false,
      connection: 'live',
      error: null,
      markingIds: new Set(),
      markingAll: false,
    },
    refresh: vi.fn(async () => {}),
    loadMore: vi.fn(async () => {}),
    markRead: vi.fn(async () => {}),
    markAllRead: vi.fn(async () => {}),
  } as unknown as NotificationInboxController;
}

describe('Horizontal Header & Navbar UI refinement', () => {
  let view: Awaited<ReturnType<typeof renderReact>> | undefined;

  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
    Object.defineProperty(window, 'innerWidth', { value: 1440, configurable: true });
    window.dispatchEvent(new Event('resize'));
    mocks.pathname = '/library';
    mocks.user = null;
    mocks.theme = 'dark';
    mocks.inbox = null;
  });

  afterEach(async () => {
    await view?.unmount();
    view = undefined;
    vi.unstubAllGlobals();
  });

  it('keeps theme toggle and notification buttons identical in size, border, padding and icon dimensions regardless of unread count', async () => {
    mocks.user = makeAccount('user');
    const future = new Date(Date.now() + 86_400_000).toISOString();
    const reader = vi.fn(async (): Promise<Membership> => ({
      user_id: mocks.user!.id,
      active: false,
      premium_until: future,
    }));

    mocks.inbox = makeInbox(0);
    view = await renderReact(createElement(Header, { membershipReader: reader }));

    const getThemeBtn = () =>
      view!.container.querySelector<HTMLButtonElement>(
        'button[aria-label="Switch to light theme"]',
      )!;
    const getNotifBtn = () =>
      [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((btn) =>
        /^Notifications/.test(btn.getAttribute('aria-label') ?? ''),
      )!;

    const theme0 = getThemeBtn();
    const notif0 = getNotifBtn();
    expect(theme0).toBeTruthy();
    expect(notif0).toBeTruthy();
    expect(notif0.style.width).toBe('36px');
    expect(notif0.style.height).toBe('36px');
    expect(notif0.style.width).toBe(theme0.style.width);
    expect(notif0.style.height).toBe(theme0.style.height);
    expect(notif0.style.padding).toBe(theme0.style.padding);
    expect(notif0.style.borderRadius).toBe(theme0.style.borderRadius);
    expect(notif0.style.border).toBe(theme0.style.border);

    const themeSvg = theme0.querySelector('svg')!;
    const notifSvg = notif0.querySelector('svg')!;
    expect(notifSvg.getAttribute('width')).toBe('16');
    expect(notifSvg.getAttribute('height')).toBe('16');
    expect(notifSvg.getAttribute('width')).toBe(themeSvg.getAttribute('width'));
    expect(notif0.querySelectorAll('span')).toHaveLength(0);

    // Increase unread count from 0 -> 1 -> 128 ("99+"); button dimensions must not shift.
    mocks.inbox = makeInbox(1);
    await view.rerender(createElement(Header, { membershipReader: reader }));
    const notif1 = getNotifBtn();
    expect(notif1.getAttribute('aria-label')).toBe('Notifications (1 unread)');
    expect(notif1.style.width).toBe(theme0.style.width);
    expect(notif1.style.height).toBe(theme0.style.height);
    expect(notif1.querySelector('span')?.textContent).toBe('1');

    mocks.inbox = makeInbox(128);
    await view.rerender(createElement(Header, { membershipReader: reader }));
    const notif99 = getNotifBtn();
    expect(notif99.style.width).toBe(theme0.style.width);
    expect(notif99.style.height).toBe(theme0.style.height);
    expect(notif99.querySelector('span')?.textContent).toBe('99+');
  });

  it('renders a chevron-free profile trigger and shows the Premium badge strictly when authoritative membership is active', async () => {
    mocks.user = makeAccount('user', 'free-learner', 1);
    const activeUntil = new Date(Date.now() + 7 * 86_400_000).toISOString();
    let membershipState: Membership = {
      user_id: mocks.user.id,
      active: false,
      premium_until: null,
    };
    const reader = vi.fn(async () => membershipState);

    view = await renderReact(createElement(Header, { membershipReader: reader }));
    const profileTrigger = () =>
      [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((btn) =>
        (btn.getAttribute('aria-label') ?? '').startsWith('Account menu for '),
      )!;

    // Free user: no chevron SVG and no Premium badge next to avatar.
    expect(profileTrigger()).toBeTruthy();
    expect(profileTrigger().querySelector('svg')).toBeNull();
    expect(profileTrigger().textContent).not.toContain('Premium');

    // Expired membership: still must NOT show Premium badge.
    mocks.user = makeAccount('user', 'expired-learner', 2);
    membershipState = {
      user_id: mocks.user.id,
      active: true,
      premium_until: new Date(Date.now() - 60_000).toISOString(),
    };
    await view.rerender(createElement(Header, { membershipReader: reader }));
    expect(profileTrigger().textContent).not.toContain('Premium');

    // Active Premium user: shows compact Premium badge, no chevron, entire section opens Account menu.
    mocks.user = makeAccount('user', 'gold-learner', 3);
    membershipState = {
      user_id: mocks.user.id,
      active: true,
      premium_until: activeUntil,
    };
    await view.rerender(createElement(Header, { membershipReader: reader }));
    expect(profileTrigger().querySelector('svg')).toBeNull();
    expect(profileTrigger().textContent).toContain('Premium');

    // Clicking the Premium badge inside the profile section toggles the Account dropdown.
    const badgeEl = [...profileTrigger().querySelectorAll('span')].find(
      (el) => el.textContent === 'Premium',
    )!;
    await act(async () => {
      badgeEl.click();
    });

    const accountMenu = view.container.querySelector('[role="menu"][aria-label="Account"]');
    expect(accountMenu).toBeTruthy();
    const menuLabels = [...accountMenu!.querySelectorAll('[role="menuitem"]')].map((el) =>
      el.textContent?.trim(),
    );
    expect(menuLabels).toEqual(['Dashboard', 'Profile', 'Membership', 'Settings', 'Sign out']);
  });

  it('supports click-operated horizontal dropdown groups, keyboard navigation and role-aware links for staff on learner pages', async () => {
    mocks.pathname = '/problems';
    mocks.user = makeAccount('admin', 'chief-admin');
    view = await renderReact(createElement(Header, { membershipCheckEnabled: false }));

    const primaryNav = view.container.querySelector('nav[aria-label="Primary"]')!;
    expect(primaryNav).toBeTruthy();
    const triggers = [...primaryNav.querySelectorAll<HTMLButtonElement>('button')];
    expect(triggers.map((b) => b.textContent?.trim())).toEqual([
      'Learn',
      'Practice',
      'Compete',
      'Community',
    ]);
    // Practice group is marked active on /problems.
    expect(triggers[1].hasAttribute('data-active')).toBe(true);
    expect(triggers[0].hasAttribute('data-active')).toBe(false);

    // Dropdowns start closed (hidden).
    const learnPanel = view.container.querySelector<HTMLDivElement>('#ac-nav-group-learn')!;
    expect(learnPanel.hidden).toBe(true);

    // Click opens Learn dropdown with Learning Library, DSA, and Beyond LeetCode.
    await act(async () => {
      triggers[0].click();
    });
    expect(triggers[0].getAttribute('aria-expanded')).toBe('true');
    expect(learnPanel.hidden).toBe(false);
    const learnHrefs = [...learnPanel.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(learnHrefs).toEqual([
      '/library',
      '/library?track=dsa',
      '/library?track=beyond-leetcode',
    ]);

    // Escape closes the dropdown and returns focus to the trigger.
    await act(async () => {
      learnPanel.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(learnPanel.hidden).toBe(true);
    expect(document.activeElement).toBe(triggers[0]);

    // Admin on learner page does not get learner-only Contributions link, but gets Admin Console in Account menu.
    const communityPanel = view.container.querySelector<HTMLDivElement>('#ac-nav-group-community')!;
    expect(communityPanel.querySelector('a[href="/contributions"]')).toBeNull();

    const accountBtn = [...view.container.querySelectorAll<HTMLButtonElement>('button')].find((b) =>
      (b.getAttribute('aria-label') ?? '').startsWith('Account menu for '),
    )!;
    await act(async () => {
      accountBtn.click();
    });
    expect(
      view.container.querySelector('[role="menu"] a[href="/admin"]')?.textContent?.trim(),
    ).toBe('Admin Console');
  });

  it('switches to a compact bar with an accessible mobile navigation drawer below 1024px', async () => {
    Object.defineProperty(window, 'innerWidth', { value: 390, configurable: true });
    window.dispatchEvent(new Event('resize'));
    mocks.user = null;
    view = await renderReact(createElement(Header, { membershipCheckEnabled: false }));

    expect(view.container.querySelector('nav[aria-label="Primary"]')).toBeNull();
    const openBtn = view.container.querySelector<HTMLButtonElement>(
      'button[aria-label="Open navigation"]',
    )!;
    expect(openBtn).toBeTruthy();

    await act(async () => {
      openBtn.click();
    });
    const drawer = view.container.querySelector('[role="dialog"][aria-label="Navigation menu"]')!;
    expect(drawer).toBeTruthy();
    expect(drawer.querySelector('a[href="/library?track=dsa"]')).toBeTruthy();
    expect(drawer.querySelector('a[href="/system-design"]')).toBeTruthy();
    expect(drawer.querySelector('a[href="/login?mode=register"]')).toBeTruthy();

    await act(async () => {
      drawer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(
      view.container.querySelector('[role="dialog"][aria-label="Navigation menu"]'),
    ).toBeNull();
  });
});
