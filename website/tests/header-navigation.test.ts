// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { NotificationCredentialSource } from '../src/components/AuthProvider';
import { Header } from '../src/components/Header';
import type { Membership } from '../src/features/membership/api';
import type { NotificationInboxController } from '../src/features/notifications/useNotificationInbox';
import type { Me, Role } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';

function createCredentialHarness() {
  let token: object | null = null;
  const listeners = new Set<() => void>();
  const source: NotificationCredentialSource = {
    capture: () => token,
    isCurrent: (candidate) => token !== null && candidate === token,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
  return {
    source,
    get current() {
      return token;
    },
    set(next: object | null) {
      token = next;
      for (const listener of listeners) listener();
    },
    rotate() {
      const next = {};
      this.set(next);
      return next;
    },
    retire() {
      this.set(null);
    },
  };
}

const mocks = vi.hoisted(() => ({
  user: null as Me | null,
  credentials: undefined as NotificationCredentialSource | undefined,
  pathname: '/library',
  theme: 'dark' as 'dark' | 'light',
  inbox: null as NotificationInboxController | null,
  membershipMe: vi.fn(),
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
    notificationCredentials: mocks.credentials,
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

vi.mock('@/features/membership/api', () => ({
  membershipApi: {
    me: (...args: unknown[]) => mocks.membershipMe(...args),
  },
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
    mocks.credentials = undefined;
    mocks.theme = 'dark';
    mocks.inbox = null;
  });

  afterEach(async () => {
    await view?.unmount();
    view = undefined;
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('keeps theme toggle and notification buttons identical in size, border, padding and icon dimensions regardless of unread count', async () => {
    const creds = createCredentialHarness();
    creds.rotate();
    mocks.credentials = creds.source;
    mocks.user = makeAccount('user');
    mocks.membershipMe.mockResolvedValue({
      user_id: mocks.user.id,
      active: false,
      premium_until: null,
    } satisfies Membership);

    mocks.inbox = makeInbox(0);
    view = await renderReact(createElement(Header, {}));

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
    await view.rerender(createElement(Header, {}));
    const notif1 = getNotifBtn();
    expect(notif1.getAttribute('aria-label')).toBe('Notifications (1 unread)');
    expect(notif1.style.width).toBe(theme0.style.width);
    expect(notif1.style.height).toBe(theme0.style.height);
    expect(notif1.querySelector('span')?.textContent).toBe('1');

    mocks.inbox = makeInbox(128);
    await view.rerender(createElement(Header, {}));
    const notif99 = getNotifBtn();
    expect(notif99.style.width).toBe(theme0.style.width);
    expect(notif99.style.height).toBe(theme0.style.height);
    expect(notif99.querySelector('span')?.textContent).toBe('99+');
  });

  it('binds Premium badge strictly to the active credential scope, suppresses retired/rotated/logged-out state, ignores stale responses, and expires mid-session', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-16T06:00:00.000Z'));

    const creds = createCredentialHarness();
    mocks.credentials = creds.source;
    const learner = makeAccount('user', 'gold-learner', 1);
    mocks.user = learner;

    const profileTrigger = () =>
      [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((btn) =>
        (btn.getAttribute('aria-label') ?? '').startsWith('Account menu for '),
      )!;

    // 1. Null/pending credential: must NOT issue any membership request or show Premium.
    view = await renderReact(createElement(Header, {}));
    expect(mocks.membershipMe).not.toHaveBeenCalled();
    expect(profileTrigger().querySelector('svg')).toBeNull();
    expect(profileTrigger().textContent).not.toContain('Premium');

    // 2. Credential scope 1 settles -> delayed response ignored if scope retires first.
    const delayed = deferred<Membership>();
    mocks.membershipMe.mockImplementationOnce(() => delayed.promise);
    await act(async () => {
      creds.rotate();
    });
    expect(mocks.membershipMe).toHaveBeenCalledTimes(1);

    // Retire scope before delayed response resolves: delayed response must NOT populate badge or cache.
    await act(async () => {
      creds.retire();
      delayed.resolve({
        user_id: learner.id,
        active: true,
        premium_until: '2026-12-16T06:00:10.000Z',
      });
    });
    expect(profileTrigger().textContent).not.toContain('Premium');

    // 3. Scope 2 activates with valid 10-second Premium membership.
    mocks.membershipMe.mockResolvedValueOnce({
      user_id: learner.id,
      active: true,
      premium_until: '2026-12-16T06:00:10.000Z',
    } satisfies Membership);
    await act(async () => {
      creds.rotate();
    });
    expect(mocks.membershipMe).toHaveBeenCalledTimes(2);
    expect(profileTrigger().querySelector('svg')).toBeNull();
    expect(profileTrigger().textContent).toContain('Premium');

    // Re-rendering within the same active scope reuses the WeakMap cache without extra requests.
    await view.rerender(createElement(Header, {}));
    expect(mocks.membershipMe).toHaveBeenCalledTimes(2);
    expect(profileTrigger().textContent).toContain('Premium');

    // Clicking the Premium badge inside the borderless profile section opens the Account menu.
    const badgeEl = [...profileTrigger().querySelectorAll('span')].find(
      (el) => el.textContent === 'Premium',
    )!;
    await act(async () => {
      badgeEl.click();
    });
    const accountMenu = view.container.querySelector('[role="menu"][aria-label="Account"]');
    expect(accountMenu).toBeTruthy();
    expect(
      [...accountMenu!.querySelectorAll('[role="menuitem"]')].map((el) => el.textContent?.trim()),
    ).toEqual(['Profile', 'Membership', 'Settings', 'Sign out']);
    expect(accountMenu!.textContent).not.toContain('Dashboard');

    // 4. Mid-session timer expiry hides Premium automatically without user/token change.
    await act(async () => {
      vi.advanceTimersByTime(11_000);
    });
    expect(profileTrigger().textContent).not.toContain('Premium');

    // 5. Scope 3 activates active Premium, then credential rotation / sign-out / same-user pending return must suppress immediately.
    mocks.membershipMe.mockResolvedValueOnce({
      user_id: learner.id,
      active: true,
      premium_until: '2026-12-20T00:00:00.000Z',
    } satisfies Membership);
    await act(async () => {
      creds.rotate();
    });
    expect(profileTrigger().textContent).toContain('Premium');

    // Retire credentials -> badge immediately suppressed.
    await act(async () => {
      creds.retire();
    });
    expect(profileTrigger().textContent).not.toContain('Premium');

    // Sign out and return as same user with pending (null) credential -> must NOT show stale badge or fire request.
    mocks.user = null;
    await view.rerender(createElement(Header, {}));
    mocks.user = learner;
    await view.rerender(createElement(Header, {}));
    expect(profileTrigger().textContent).not.toContain('Premium');
    expect(mocks.membershipMe).toHaveBeenCalledTimes(3);

    // New scope 4 resolves inactive while pending -> remains hidden throughout.
    const pendingRevoked = deferred<Membership>();
    mocks.membershipMe.mockImplementationOnce(() => pendingRevoked.promise);
    await act(async () => {
      creds.rotate();
    });
    expect(profileTrigger().textContent).not.toContain('Premium');
    await act(async () => {
      pendingRevoked.resolve({
        user_id: learner.id,
        active: false,
        premium_until: null,
      });
    });
    expect(profileTrigger().textContent).not.toContain('Premium');
  });

  it('supports click-operated horizontal disclosures, same-tab track sync guard, keyboard navigation and role-aware links', async () => {
    mocks.pathname = '/library';
    mocks.user = makeAccount('admin', 'chief-admin', 3);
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
    // Disclosure triggers do not falsely advertise menu role popups.
    expect(triggers[0].hasAttribute('aria-haspopup')).toBe(false);
    expect(triggers[0].hasAttribute('data-active')).toBe(true);

    const learnPanel = view.container.querySelector<HTMLDivElement>('#ac-nav-group-learn')!;
    expect(learnPanel.hidden).toBe(true);

    await act(async () => {
      triggers[0].click();
    });
    expect(triggers[0].getAttribute('aria-expanded')).toBe('true');
    expect(learnPanel.hidden).toBe(false);

    const trackEvents: string[] = [];
    const onTrack = (event: Event) => {
      trackEvents.push((event as CustomEvent<string>).detail);
    };
    window.addEventListener('astracode:library-track', onTrack);
    try {
      const dsaLink = learnPanel.querySelector<HTMLAnchorElement>('a[href="/library?track=dsa"]')!;
      // Modifier click (Ctrl/Cmd+click to open new tab) must NOT mutate current tab track filter or close menu.
      await act(async () => {
        dsaLink.dispatchEvent(
          new MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ctrlKey: true }),
        );
      });
      expect(trackEvents).toEqual([]);
      expect(learnPanel.hidden).toBe(false);

      // Plain left click performs same-tab track synchronization and closes the disclosure.
      await act(async () => {
        dsaLink.dispatchEvent(
          new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }),
        );
      });
      expect(trackEvents).toEqual(['dsa']);
      expect(learnPanel.hidden).toBe(true);
    } finally {
      window.removeEventListener('astracode:library-track', onTrack);
    }

    // Reopen via keyboard ArrowDown and dismiss via Escape restoring focus to trigger without delayed rAF theft.
    const queuedFrames: FrameRequestCallback[] = [];
    const rafSpy = vi
      .spyOn(window, 'requestAnimationFrame')
      .mockImplementation((cb: FrameRequestCallback) => {
        queuedFrames.push(cb);
        return queuedFrames.length;
      });
    try {
      await act(async () => {
        triggers[0].dispatchEvent(
          new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }),
        );
      });
      expect(learnPanel.hidden).toBe(false);
      expect(document.activeElement).toBe(learnPanel.querySelector('a[href="/library"]'));
      await act(async () => {
        learnPanel.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      });
      expect(learnPanel.hidden).toBe(true);
      expect(document.activeElement).toBe(triggers[0]);
      await act(async () => {
        for (const cb of queuedFrames.splice(0)) cb(16.67);
      });
      expect(document.activeElement).toBe(triggers[0]);
    } finally {
      rafSpy.mockRestore();
    }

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

  it('traps focus, wraps Tab/Shift+Tab, restores trigger focus and supports Ctrl+K search inside the mobile drawer below 1024px', async () => {
    Object.defineProperty(window, 'innerWidth', { value: 390, configurable: true });
    window.dispatchEvent(new Event('resize'));
    mocks.user = null;
    view = await renderReact(createElement(Header, { membershipCheckEnabled: false }));

    expect(view.container.querySelector('nav[aria-label="Primary"]')).toBeNull();
    const openBtn = view.container.querySelector<HTMLButtonElement>(
      'button[aria-label="Open navigation"]',
    )!;
    expect(openBtn).toBeTruthy();

    // Ctrl+K on mobile opens the drawer and focuses the mobile search input.
    await act(async () => {
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }),
      );
    });
    const drawer = view.container.querySelector<HTMLElement>(
      '[role="dialog"][aria-label="Navigation menu"]',
    )!;
    expect(drawer).toBeTruthy();
    const mobileSearch = drawer.querySelector<HTMLInputElement>('#ac-global-search-mobile')!;
    expect(document.activeElement).toBe(mobileSearch);

    // Stub offsetParent on drawer focusables (JSDOM returns null for offsetParent by default).
    const focusables = [
      ...drawer.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input'),
    ];
    for (const el of focusables) {
      Object.defineProperty(el, 'offsetParent', { value: drawer, configurable: true });
    }
    const first = focusables[0];
    const last = focusables[focusables.length - 1];

    // Forward Tab on last element wraps to first.
    last.focus();
    await act(async () => {
      drawer.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }),
      );
    });
    expect(document.activeElement).toBe(first);

    // Reverse Shift+Tab on first element wraps to last.
    first.focus();
    await act(async () => {
      drawer.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'Tab',
          shiftKey: true,
          bubbles: true,
          cancelable: true,
        }),
      );
    });
    expect(document.activeElement).toBe(last);

    // Escape closes the drawer and restores focus to the hamburger trigger button.
    await act(async () => {
      drawer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(
      view.container.querySelector('[role="dialog"][aria-label="Navigation menu"]'),
    ).toBeNull();
    expect(document.activeElement).toBe(openBtn);
  });
});
