'use client';

import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import {
  Fragment,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent as ReactKeyboardEvent,
  type MouseEvent as ReactMouseEvent,
  type ReactNode,
} from 'react';
import { useAuth } from './AuthProvider';
import { useTheme } from './ThemeProvider';
import { useToast } from './ToastProvider';
import { API_BASE_URL, CredentialScopeInvalidation, problemApi, userApi } from '@/lib/api';
import { useDebounced, useDismissable, useViewportWidth } from '@/lib/hooks';
import { avatarUrl, difficultyMeta, initials } from '@/lib/format';
import type { Me, Problem, PublicUserSearchItem } from '@/lib/types';
import { Icon, Logo, Wordmark, buttonStyles } from './ui';
import { ADMIN_CONSOLE_MIN_ROLE } from './admin/AdminNavigation';
import { isContributionsWorkspaceUser, roleAtLeast, roleLabel } from './admin/roles';
import { membershipApi, type Membership } from '@/features/membership/api';
import { NotificationMenu } from '@/features/notifications/NotificationMenu';
import styles from './Header.module.css';

type GlobalSearchResult =
  | { key: string; kind: 'problem'; problem: Problem }
  | { key: string; kind: 'user'; user: PublicUserSearchItem };

export type HeaderVariant = 'classic' | 'workspace' | 'focus' | 'public';

type NavGroupId = 'learn' | 'practice' | 'compete' | 'community';

interface NavSubItem {
  label: string;
  description: string;
  href: string;
  icon: ReactNode;
  tag?: string;
  current: boolean;
}

interface NavGroup {
  id: NavGroupId;
  label: string;
  active: boolean;
  items: NavSubItem[];
}

const noopSubscribe = () => () => {};
const membershipScopeCache = new WeakMap<
  object,
  { userId: string; membership: Membership }
>();

function isPlainLeftNavigationClick(event: ReactMouseEvent<HTMLAnchorElement>): boolean {
  return (
    !event.defaultPrevented &&
    event.button === 0 &&
    !event.metaKey &&
    !event.ctrlKey &&
    !event.shiftKey &&
    !event.altKey
  );
}

function isMembershipActive(membership: Membership | null, now: number): boolean {
  if (!membership?.active || !membership.premium_until) return false;
  const expiry = Date.parse(membership.premium_until);
  return Number.isFinite(expiry) && expiry > now;
}

function readScopedCache(
  token: object | null,
  userId: string | undefined,
  credentials?: {
    isCurrent(scope: object): boolean;
  },
): Membership | null {
  if (!token || !userId || !credentials || !credentials.isCurrent(token)) return null;
  const hit = membershipScopeCache.get(token);
  return hit && hit.userId === userId ? hit.membership : null;
}

function useActivePremiumStatus({
  userId,
  enabled,
  credentials,
}: {
  userId?: string;
  enabled: boolean;
  credentials?: {
    capture(): object | null;
    isCurrent(scope: object): boolean;
    subscribe(onChange: () => void): () => void;
  };
}): boolean {
  const unmountController = useRef<AbortController | null>(null);
  if (!unmountController.current) {
    unmountController.current = new AbortController();
  }
  useEffect(() => {
    if (unmountController.current?.signal.aborted) {
      unmountController.current = new AbortController();
    }
    return () => {
      unmountController.current?.abort();
    };
  }, []);

  const captured = useSyncExternalStore(
    credentials?.subscribe ?? noopSubscribe,
    () => credentials?.capture() ?? null,
    () => null,
  );
  const token =
    enabled && userId && captured && credentials?.isCurrent(captured) ? captured : null;
  const [state, setState] = useState<{
    userId: string;
    token: object;
    membership: Membership;
  } | null>(() => {
    const cached = readScopedCache(token, userId, credentials);
    return token && userId && cached ? { userId, token, membership: cached } : null;
  });
  const [now, setNow] = useState(Date.now);

  useEffect(() => {
    if (!enabled || !userId || !token || !credentials || !credentials.isCurrent(token)) {
      setState(null);
      return;
    }
    const cached = readScopedCache(token, userId, credentials);
    if (cached) {
      setState({ userId, token, membership: cached });
      return;
    }

    let active = true;
    const callerSignal = unmountController.current?.signal;
    const invalidation = new CredentialScopeInvalidation();
    setState(null);

    const isCurrent = () =>
      active &&
      !callerSignal?.aborted &&
      !invalidation.signal.aborted &&
      credentials.isCurrent(token);

    void membershipApi
      .me(callerSignal, userId, {
        credentialScope: isCurrent,
        credentialInvalidation: invalidation,
      })
      .then(
        (membership) => {
          if (!isCurrent() || membership.user_id !== userId) return;
          membershipScopeCache.set(token, { userId, membership });
          setNow(Date.now());
          setState({ userId, token, membership });
        },
        () => {
          if (active && !callerSignal?.aborted) {
            setState(null);
          }
        },
      );

    return () => {
      active = false;
      invalidation.invalidate();
    };
  }, [credentials, enabled, token, userId]);

  const currentMembership =
    token &&
    userId &&
    credentials?.isCurrent(token) &&
    state &&
    state.token === token &&
    state.userId === userId
      ? state.membership
      : readScopedCache(token, userId, credentials);

  useEffect(() => {
    if (!currentMembership?.active || !currentMembership.premium_until) return;
    const expiry = Date.parse(currentMembership.premium_until);
    if (!Number.isFinite(expiry)) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const tick = () => {
      const current = Date.now();
      setNow(current);
      if (expiry > current) {
        timer = setTimeout(tick, Math.min(expiry - current, 60_000));
      }
    };
    tick();
    return () => clearTimeout(timer);
  }, [currentMembership]);

  return isMembershipActive(currentMembership, Math.max(now, Date.now()));
}

export interface HeaderProps {
  variant?: HeaderVariant;
  membershipCheckEnabled?: boolean;
}

export function Header({
  variant = 'classic',
  membershipCheckEnabled = true,
}: HeaderProps) {
  const router = useRouter();
  const pathname = usePathname() || '/';
  const auth = useAuth();
  const { user, logout } = auth;
  const { resolved, toggle } = useTheme();
  const { showToast } = useToast();
  const width = useViewportWidth();
  const isMobile = width < 1024;
  const focus = variant === 'focus';
  const publicSurface = variant === 'public';

  const canAccessContributions = isContributionsWorkspaceUser(user?.role);
  const canAccessAdminConsole = roleAtLeast(user?.role, ADMIN_CONSOLE_MIN_ROLE);
  const isPremium = useActivePremiumStatus({
    userId: user?.id,
    enabled: membershipCheckEnabled,
    credentials: auth.notificationCredentials,
  });

  const [activeTrack, setActiveTrack] = useState('');
  useEffect(() => {
    const syncSearch = () => {
      if (typeof window === 'undefined') return;
      const raw = new URLSearchParams(window.location.search).get('track')?.trim() ?? '';
      setActiveTrack(raw);
    };
    const onCustomTrack = (event: Event) => {
      setActiveTrack((event as CustomEvent<string>).detail ?? '');
    };
    syncSearch();
    window.addEventListener('popstate', syncSearch);
    window.addEventListener('astracode:library-track', onCustomTrack);
    return () => {
      window.removeEventListener('popstate', syncSearch);
      window.removeEventListener('astracode:library-track', onCustomTrack);
    };
  }, [pathname]);

  const [openGroup, setOpenGroup] = useState<NavGroupId | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const drawerTrigger = useRef<HTMLButtonElement>(null);
  const drawerPanel = useRef<HTMLElement>(null);
  const drawerWasOpen = useRef(false);
  const pendingMobileSearchFocus = useRef(false);
  const pendingGroupFocus = useRef<{ groupId: NavGroupId; position: 'first' | 'last' } | null>(
    null,
  );
  const pendingAccountFocus = useRef(false);
  const navTriggerRefs = useRef<Record<NavGroupId, HTMLButtonElement | null>>({
    learn: null,
    practice: null,
    compete: null,
    community: null,
  });
  const navDropdownRefs = useRef<Record<NavGroupId, HTMLDivElement | null>>({
    learn: null,
    practice: null,
    compete: null,
    community: null,
  });

  const [menu, setMenu] = useState<'notif' | 'user' | null>(null);
  const [query, setQuery] = useState('');
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchLoading, setSearchLoading] = useState(false);
  const [searchError, setSearchError] = useState(false);
  const [searchResults, setSearchResults] = useState<GlobalSearchResult[]>([]);
  const [activeSearchIndex, setActiveSearchIndex] = useState(-1);
  const debouncedQuery = useDebounced(query, 250);
  const latestSearchQuery = useRef('');

  const closeMenus = useCallback(() => {
    setMenu(null);
    setOpenGroup(null);
  }, []);
  const closeAccountOrNotif = useCallback(() => setMenu(null), []);
  const closeNavGroup = useCallback(() => setOpenGroup(null), []);
  const closeSearch = useCallback(() => {
    setSearchOpen(false);
    setActiveSearchIndex(-1);
  }, []);

  const navBarRef = useDismissable<HTMLElement>(openGroup !== null, closeNavGroup);
  const userRef = useDismissable<HTMLDivElement>(menu === 'user', closeAccountOrNotif);
  const accountTriggerRef = useRef<HTMLButtonElement>(null);
  const accountMenuRef = useRef<HTMLDivElement>(null);
  const searchRef = useDismissable<HTMLDivElement>(searchOpen, closeSearch);

  // ⌘K / Ctrl+K focuses desktop search, or opens the mobile drawer and focuses mobile search.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        if (isMobile) {
          closeMenus();
          if (drawerOpen) {
            document.getElementById('ac-global-search-mobile')?.focus();
          } else {
            pendingMobileSearchFocus.current = true;
            setDrawerOpen(true);
          }
        } else {
          document.getElementById('ac-global-search')?.focus();
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [closeMenus, drawerOpen, isMobile]);

  useEffect(() => {
    closeMenus();
    setDrawerOpen(false);
    closeSearch();
  }, [pathname, closeMenus, closeSearch]);

  // Return focus to the hamburger trigger after the mobile navigation drawer closes.
  useEffect(() => {
    if (drawerOpen) {
      drawerWasOpen.current = true;
      const previousOverflow = document.body.style.overflow;
      document.body.style.overflow = 'hidden';
      if (pendingMobileSearchFocus.current) {
        pendingMobileSearchFocus.current = false;
        document.getElementById('ac-global-search-mobile')?.focus();
      } else {
        drawerPanel.current?.querySelector<HTMLElement>('input, a[href], button')?.focus();
      }
      return () => {
        document.body.style.overflow = previousOverflow;
      };
    }
    pendingMobileSearchFocus.current = false;
    if (drawerWasOpen.current) {
      drawerWasOpen.current = false;
      drawerTrigger.current?.focus();
    }
  }, [drawerOpen]);

  useEffect(() => {
    if (!isMobile) setDrawerOpen(false);
    else setOpenGroup(null);
  }, [isMobile]);

  useEffect(() => {
    const pending = pendingGroupFocus.current;
    pendingGroupFocus.current = null;
    if (!pending || openGroup !== pending.groupId) return;
    const container = navDropdownRefs.current[pending.groupId];
    if (!container || container.hidden) return;
    const links = [...container.querySelectorAll<HTMLAnchorElement>('a[href]')];
    const target = pending.position === 'first' ? links[0] : links[links.length - 1];
    target?.focus();
  }, [openGroup]);

  useEffect(() => {
    if (menu !== 'user') {
      pendingAccountFocus.current = false;
      return;
    }
    if (pendingAccountFocus.current) {
      pendingAccountFocus.current = false;
      accountMenuRef.current?.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setMenu(null);
        accountTriggerRef.current?.focus();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [menu]);

  useEffect(() => {
    const trimmed = debouncedQuery.trim();
    if (trimmed.length < 2) {
      setSearchLoading(false);
      setSearchError(false);
      setSearchResults([]);
      return;
    }

    const controller = new AbortController();
    setSearchOpen(true);
    setSearchLoading(true);
    setSearchError(false);
    setSearchResults([]);
    setActiveSearchIndex(-1);

    void Promise.allSettled([
      problemApi.list({ search: trimmed, page: 1, limit: 5 }, controller.signal),
      userApi.searchUsers({ q: trimmed, page: 1, limit: 5 }, controller.signal),
    ])
      .then(([problems, users]) => {
        if (controller.signal.aborted || latestSearchQuery.current !== trimmed) return;
        if (problems.status === 'rejected' && users.status === 'rejected') {
          setSearchError(true);
          return;
        }
        const next: GlobalSearchResult[] = [];
        if (problems.status === 'fulfilled') {
          next.push(
            ...problems.value.items.map((problem) => ({
              key: `problem-${problem.id}`,
              kind: 'problem' as const,
              problem,
            })),
          );
        }
        if (users.status === 'fulfilled') {
          next.push(
            ...users.value.items.map((foundUser) => ({
              key: `user-${foundUser.username}`,
              kind: 'user' as const,
              user: foundUser,
            })),
          );
        }
        setSearchResults(next);
      })
      .finally(() => {
        if (!controller.signal.aborted && latestSearchQuery.current === trimmed) {
          setSearchLoading(false);
        }
      });

    return () => controller.abort();
  }, [debouncedQuery]);

  const onSearchChange = (value: string) => {
    const trimmed = value.trim();
    latestSearchQuery.current = trimmed;
    setQuery(value);
    setActiveSearchIndex(-1);
    setSearchResults([]);
    setSearchError(false);
    if (trimmed.length < 2) {
      setSearchLoading(false);
      setSearchOpen(false);
    } else {
      setSearchLoading(true);
      setSearchOpen(true);
    }
  };

  const navigateToSearchResult = (result: GlobalSearchResult) => {
    closeSearch();
    setDrawerOpen(false);
    latestSearchQuery.current = '';
    setQuery('');
    setSearchResults([]);
    router.push(
      result.kind === 'problem'
        ? `/problems/${encodeURIComponent(result.problem.slug)}`
        : `/u/${encodeURIComponent(result.user.username)}`,
    );
  };

  const submitSearch = (event: React.FormEvent) => {
    event.preventDefault();
    if (activeSearchIndex >= 0 && activeSearchIndex < searchResults.length) {
      navigateToSearchResult(searchResults[activeSearchIndex]);
    }
  };

  const onSearchKeyDown = (event: ReactKeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Escape') {
      closeSearch();
      return;
    }
    if (searchResults.length === 0) return;
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      setSearchOpen(true);
      setActiveSearchIndex((index) => (index + 1) % searchResults.length);
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      setSearchOpen(true);
      setActiveSearchIndex((index) => (index <= 0 ? searchResults.length - 1 : index - 1));
    }
  };

  const onSignOut = async () => {
    setMenu(null);
    setDrawerOpen(false);
    try {
      await logout();
    } catch {
      showToast('Sign-out failed. Check site storage and your connection, then try again.', 'error');
      return;
    }
    showToast('Signed out', 'info');
    router.push('/login');
  };

  const isPrefix = useCallback(
    (href: string) => pathname === href || pathname.startsWith(`${href}/`),
    [pathname],
  );

  const navGroups = useMemo<NavGroup[]>(() => {
    const onLibrary = pathname === '/library';
    const onLibraryRoadmap = pathname.startsWith('/library/');
    const onQuiz = pathname.startsWith('/quizzes/');
    const onBeyondRoadmap =
      pathname === '/library/design-studio' || pathname.startsWith('/library/design-studio/');
    const onDsaRoadmap = onLibraryRoadmap && !onBeyondRoadmap;

    const learnItems: NavSubItem[] = [
      {
        label: 'Learning Library',
        description: 'Structured skill roadmaps & guided paths',
        href: '/library',
        icon: <Icon.Route size={15} />,
        current: onLibrary && activeTrack === '',
      },
      {
        label: 'DSA',
        description: 'Data structures & algorithms curriculum',
        href: '/library?track=dsa',
        icon: <Icon.BookOpen size={15} />,
        current: (onLibrary && activeTrack === 'dsa') || onDsaRoadmap,
      },
      {
        label: 'Beyond LeetCode',
        description: 'System architecture & engineering tracks',
        href: '/library?track=beyond-leetcode',
        icon: <Icon.ListChecks size={15} />,
        current:
          (onLibrary && (activeTrack === 'beyond-leetcode' || activeTrack === 'system-design')) ||
          onBeyondRoadmap,
      },
    ];

    const practiceItems: NavSubItem[] = [
      {
        label: 'Problems',
        description: 'Algorithmic & coding problem catalog',
        href: '/problems',
        icon: <Icon.Code size={15} />,
        current: isPrefix('/problems'),
      },
      {
        label: 'System Design',
        description: 'Architecture whiteboard & human rubric review',
        href: '/system-design',
        icon: <Icon.PanelLeft size={15} />,
        tag: 'Premium',
        current: isPrefix('/system-design'),
      },
      ...(user
        ? [
            {
              label: 'My Submissions',
              description: 'Verdict history & evaluated attempts',
              href: '/submissions',
              icon: <Icon.History size={15} />,
              current: isPrefix('/submissions'),
            },
          ]
        : []),
    ];

    const competeItems: NavSubItem[] = [
      {
        label: 'Contests',
        description: 'Live, upcoming & finished rated arenas',
        href: '/contests',
        icon: <Icon.Trophy size={15} />,
        current: isPrefix('/contests'),
      },
      {
        label: 'Leaderboard',
        description: 'Global standings & contest ratings',
        href: '/leaderboard',
        icon: <Icon.BarChart size={15} />,
        current: isPrefix('/leaderboard') || isPrefix('/contest-ratings'),
      },
    ];

    const communityItems: NavSubItem[] = [
      {
        label: 'Discussions',
        description: 'Technical threads & solution insights',
        href: '/discuss',
        icon: <Icon.Messages size={15} />,
        current: isPrefix('/discuss'),
      },
      ...(canAccessContributions
        ? [
            {
              label: 'Contributions',
              description: 'Propose problems & quizzes for moderation',
              href: '/contributions',
              icon: <Icon.PenSquare size={15} />,
              current: isPrefix('/contributions'),
            },
          ]
        : []),
    ];

    return [
      {
        id: 'learn',
        label: 'Learn',
        active: onLibrary || onLibraryRoadmap || onQuiz,
        items: learnItems,
      },
      {
        id: 'practice',
        label: 'Practice',
        active:
          isPrefix('/problems') || isPrefix('/system-design') || (Boolean(user) && isPrefix('/submissions')),
        items: practiceItems,
      },
      {
        id: 'compete',
        label: 'Compete',
        active: isPrefix('/contests') || isPrefix('/leaderboard') || isPrefix('/contest-ratings'),
        items: competeItems,
      },
      {
        id: 'community',
        label: 'Community',
        active: isPrefix('/discuss') || (canAccessContributions && isPrefix('/contributions')),
        items: communityItems,
      },
    ];
  }, [activeTrack, canAccessContributions, isPrefix, pathname, user]);

  const focusContext = useMemo(() => {
    const contestMatch = /^\/contests\/([^/]+)\//.exec(pathname);
    if (contestMatch) {
      return {
        backHref: `/contests/${encodeURIComponent(contestMatch[1])}`,
        backLabel: 'Contest',
        title: 'Arena Workspace',
      };
    }
    if (pathname.startsWith('/system-design')) {
      return {
        backHref: '/library',
        backLabel: 'Learn',
        title: 'System Design Studio',
      };
    }
    return {
      backHref: '/problems',
      backLabel: 'Problems',
      title: undefined,
    };
  }, [pathname]);

  const focusDropdownItem = useCallback((groupId: NavGroupId, position: 'first' | 'last') => {
    const container = navDropdownRefs.current[groupId];
    if (container && !container.hidden) {
      pendingGroupFocus.current = null;
      const links = [...container.querySelectorAll<HTMLAnchorElement>('a[href]')];
      const target = position === 'first' ? links[0] : links[links.length - 1];
      target?.focus();
      return;
    }
    pendingGroupFocus.current = { groupId, position };
  }, []);

  const onGroupTriggerKeyDown = (
    event: ReactKeyboardEvent<HTMLButtonElement>,
    group: NavGroup,
    index: number,
  ) => {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      setMenu(null);
      setOpenGroup(group.id);
      focusDropdownItem(group.id, 'first');
      return;
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      setMenu(null);
      setOpenGroup(group.id);
      focusDropdownItem(group.id, 'last');
      return;
    }
    if (event.key === 'Escape' && openGroup === group.id) {
      event.preventDefault();
      setOpenGroup(null);
      return;
    }
    if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
      event.preventDefault();
      const delta = event.key === 'ArrowRight' ? 1 : -1;
      const next = navGroups[(index + delta + navGroups.length) % navGroups.length];
      if (openGroup !== null) setOpenGroup(next.id);
      navTriggerRefs.current[next.id]?.focus();
    }
  };

  const onGroupDropdownKeyDown = (
    event: ReactKeyboardEvent<HTMLDivElement>,
    group: NavGroup,
    groupIndex: number,
  ) => {
    const container = navDropdownRefs.current[group.id];
    if (!container) return;
    const links = [...container.querySelectorAll<HTMLAnchorElement>('a[href]')];
    if (links.length === 0) return;
    const currentIndex = links.indexOf(document.activeElement as HTMLAnchorElement);

    if (event.key === 'Escape') {
      event.preventDefault();
      setOpenGroup(null);
      navTriggerRefs.current[group.id]?.focus();
      return;
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      const next = links[(currentIndex + 1) % links.length];
      next?.focus();
      return;
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      const prev = links[(currentIndex <= 0 ? links.length : currentIndex) - 1];
      prev?.focus();
      return;
    }
    if (event.key === 'Home') {
      event.preventDefault();
      links[0]?.focus();
      return;
    }
    if (event.key === 'End') {
      event.preventDefault();
      links[links.length - 1]?.focus();
      return;
    }
    if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
      event.preventDefault();
      const delta = event.key === 'ArrowRight' ? 1 : -1;
      const next = navGroups[(groupIndex + delta + navGroups.length) % navGroups.length];
      setOpenGroup(next.id);
      focusDropdownItem(next.id, 'first');
    }
  };

  const onAccountMenuKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const container = accountMenuRef.current;
    if (!container) return;
    const items = [...container.querySelectorAll<HTMLElement>('[role="menuitem"]')];
    if (!items.length) return;
    const currentIndex = items.indexOf(document.activeElement as HTMLElement);
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      items[(currentIndex + 1) % items.length]?.focus();
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      items[(currentIndex <= 0 ? items.length : currentIndex) - 1]?.focus();
    } else if (event.key === 'Home') {
      event.preventDefault();
      items[0]?.focus();
    } else if (event.key === 'End') {
      event.preventDefault();
      items[items.length - 1]?.focus();
    }
  };

  const onDrawerKeyDown = (event: ReactKeyboardEvent<HTMLElement>) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      setDrawerOpen(false);
      return;
    }
    if (event.key !== 'Tab' || !drawerPanel.current) return;
    const focusable = [
      ...drawerPanel.current.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input'),
    ].filter((el) => el.offsetParent !== null);
    if (!focusable.length) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };

  const onSelectNavHref = (event: ReactMouseEvent<HTMLAnchorElement>, href: string) => {
    if (!isPlainLeftNavigationClick(event)) return;
    setOpenGroup(null);
    setDrawerOpen(false);
    if (href.startsWith('/library')) {
      const qIndex = href.indexOf('?');
      const nextTrack =
        qIndex >= 0 ? (new URLSearchParams(href.slice(qIndex)).get('track')?.trim() ?? '') : '';
      setActiveTrack(nextTrack);
      if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('astracode:library-track', { detail: nextTrack }));
      }
    }
  };

  const iconButtonSize = isMobile ? 44 : 36;

  const searchControl = (mobile: boolean) => (
    <div ref={searchRef}>
      <UserSearch
        mobile={mobile}
        query={query}
        open={searchOpen && query.trim().length >= 2}
        loading={searchLoading}
        failed={searchError}
        results={searchResults}
        activeIndex={activeSearchIndex}
        onChange={onSearchChange}
        onFocus={() => query.trim().length >= 2 && setSearchOpen(true)}
        onKeyDown={onSearchKeyDown}
        onSubmit={submitSearch}
        onActivate={setActiveSearchIndex}
        onSelect={navigateToSearchResult}
      />
    </div>
  );

  return (
    <>
      {!publicSurface && !focus && (
        <a className="ac-skip-link" href="#ac-main-content">
          Skip to content
        </a>
      )}
      <header
        className={`ac-site-header ${styles.header}${focus ? ` ac-site-header-focus ${styles.headerFocus}` : ''}${publicSurface ? ` ${styles.headerPublic}` : ''}`}
      >
        <div className={`ac-site-header-inner ${styles.inner}`}>
          {isMobile && !focus && (
            <button
              type="button"
              ref={drawerTrigger}
              onClick={() => {
                closeMenus();
                setDrawerOpen(true);
              }}
              aria-label="Open navigation"
              aria-expanded={drawerOpen}
              aria-controls="ac-mobile-nav-drawer"
              className="ac-hover-surface2-text"
              style={buttonStyles.iconButton(44)}
            >
              <Icon.Menu />
            </button>
          )}

          <Link href="/" aria-label="AstraCode home" className={styles.brand}>
            <Logo size={focus ? 22 : 24} />
            {!focus && (
              <span className={styles.brandWordmark}>
                <Wordmark fontSize={16} />
              </span>
            )}
          </Link>

          {focus && (
            <div className={styles.focusTrail}>
              <span className={styles.focusDivider} aria-hidden="true" />
              <Link href={focusContext.backHref} className={styles.focusBack}>
                <Icon.ChevronLeft size={15} />
                {focusContext.backLabel}
              </Link>
              {focusContext.title && (
                <span className={styles.focusTitle}>{focusContext.title}</span>
              )}
            </div>
          )}

          {!focus && !isMobile && (
            <nav ref={navBarRef} aria-label="Primary" className={styles.primaryNav}>
              {navGroups.map((group, groupIndex) => {
                const isOpen = openGroup === group.id;
                const panelId = `ac-nav-group-${group.id}`;
                return (
                  <div
                    key={group.id}
                    className={styles.navGroup}
                    onBlur={(event) => {
                      if (isOpen && !event.currentTarget.contains(event.relatedTarget)) {
                        setOpenGroup(null);
                      }
                    }}
                  >
                    <button
                      type="button"
                      ref={(node) => {
                        navTriggerRefs.current[group.id] = node;
                      }}
                      aria-expanded={isOpen}
                      aria-controls={panelId}
                      data-active={group.active || undefined}
                      className={styles.navTrigger}
                      onClick={() => {
                        setMenu(null);
                        setOpenGroup((prev) => (prev === group.id ? null : group.id));
                      }}
                      onKeyDown={(event) => onGroupTriggerKeyDown(event, group, groupIndex)}
                    >
                      <span>{group.label}</span>
                      <span className={styles.navChevron} aria-hidden="true">
                        <Icon.Chevron size={11} />
                      </span>
                      <span className={styles.navIndicator} aria-hidden="true" />
                    </button>

                    <div
                      id={panelId}
                      ref={(node) => {
                        navDropdownRefs.current[group.id] = node;
                      }}
                      hidden={!isOpen}
                      aria-label={`${group.label} menu`}
                      className={styles.dropdown}
                      onKeyDown={(event) => onGroupDropdownKeyDown(event, group, groupIndex)}
                    >
                      {group.items.map((item) => (
                        <Link
                          key={item.href}
                          href={item.href}
                          aria-current={item.current ? 'page' : undefined}
                          data-current={item.current || undefined}
                          className={styles.dropdownItem}
                          onClick={(event) => onSelectNavHref(event, item.href)}
                        >
                          <span className={styles.dropdownIcon} aria-hidden="true">
                            {item.icon}
                          </span>
                          <span className={styles.dropdownCopy}>
                            <span className={styles.dropdownLabelRow}>
                              <span className={styles.dropdownLabel}>{item.label}</span>
                              {item.tag && <span className={styles.dropdownTag}>{item.tag}</span>}
                            </span>
                            <span className={styles.dropdownDesc}>{item.description}</span>
                          </span>
                        </Link>
                      ))}
                    </div>
                  </div>
                );
              })}
            </nav>
          )}

          <div className={styles.actions}>
            {!isMobile && searchControl(false)}

            <button
              type="button"
              onClick={toggle}
              aria-label={resolved === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
              title={resolved === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
              className="ac-hover-surface2-text"
              style={buttonStyles.iconButton(iconButtonSize)}
            >
              {resolved === 'dark' ? <Icon.Sun size={16} /> : <Icon.Moon size={16} />}
            </button>

            <NotificationMenu
              size={iconButtonSize}
              open={menu === 'notif'}
              onToggle={() => {
                setOpenGroup(null);
                setMenu(menu === 'notif' ? null : 'notif');
              }}
              onDismiss={closeAccountOrNotif}
            />

            {user ? (
              <div
                className={styles.accountWrap}
                ref={userRef}
                onBlur={(event) => {
                  if (menu === 'user' && !event.currentTarget.contains(event.relatedTarget)) {
                    setMenu(null);
                  }
                }}
              >
                <button
                  type="button"
                  ref={accountTriggerRef}
                  onClick={() => {
                    setOpenGroup(null);
                    setMenu((prev) => {
                      const next = prev === 'user' ? null : 'user';
                      return next;
                    });
                  }}
                  onKeyDown={(event) => {
                    if (event.key === 'ArrowDown') {
                      event.preventDefault();
                      setOpenGroup(null);
                      if (menu === 'user') {
                        accountMenuRef.current
                          ?.querySelector<HTMLElement>('[role="menuitem"]')
                          ?.focus();
                      } else {
                        pendingAccountFocus.current = true;
                        setMenu('user');
                      }
                    }
                  }}
                  aria-label={`Account menu for ${user.username}${isPremium ? ', Premium' : ''}`}
                  aria-expanded={menu === 'user'}
                  aria-haspopup="menu"
                  className={styles.accountTrigger}
                >
                  <AccountAvatar user={user} size={32} />
                  {isPremium && <span className={styles.premiumBadge}>Premium</span>}
                </button>

                {menu === 'user' && (
                  <div
                    ref={accountMenuRef}
                    role="menu"
                    aria-label="Account"
                    className={styles.accountMenu}
                    onKeyDown={onAccountMenuKeyDown}
                  >
                    <div className={styles.accountHeader}>
                      <AccountAvatar user={user} size={34} />
                      <div className={styles.accountIdentity}>
                        <span className={styles.accountName}>
                          {user.full_name || user.username}
                        </span>
                        <span className={styles.accountHandle}>@{user.username}</span>
                        {canAccessAdminConsole && (
                          <span className={styles.accountRoleBadge}>{roleLabel(user.role)}</span>
                        )}
                      </div>
                    </div>

                    <Link
                      role="menuitem"
                      href="/"
                      data-current={pathname === '/' || undefined}
                      onClick={() => setMenu(null)}
                      className={styles.accountItem}
                    >
                      <Icon.Home size={15} />
                      <span>Dashboard</span>
                    </Link>

                    <Link
                      role="menuitem"
                      href="/profile"
                      data-current={
                        pathname === '/profile' || pathname === `/u/${user.username}` || undefined
                      }
                      onClick={() => setMenu(null)}
                      className={styles.accountItem}
                    >
                      <Icon.Eye size={15} />
                      <span>Profile</span>
                    </Link>

                    <Link
                      role="menuitem"
                      href="/membership"
                      data-current={isPrefix('/membership') || undefined}
                      onClick={() => setMenu(null)}
                      className={styles.accountItem}
                    >
                      <Icon.Gem size={15} />
                      <span>Membership</span>
                    </Link>

                    <Link
                      role="menuitem"
                      href="/settings"
                      data-current={isPrefix('/settings') || undefined}
                      onClick={() => setMenu(null)}
                      className={styles.accountItem}
                    >
                      <Icon.Gear size={15} />
                      <span>Settings</span>
                    </Link>

                    {canAccessAdminConsole && (
                      <>
                        <div className={styles.accountDivider} aria-hidden="true" />
                        <Link
                          role="menuitem"
                          href="/admin"
                          data-current={isPrefix('/admin') || undefined}
                          onClick={() => setMenu(null)}
                          className={styles.accountItem}
                        >
                          <Icon.Shield size={15} />
                          <span>Admin Console</span>
                        </Link>
                      </>
                    )}

                    <div className={styles.accountDivider} aria-hidden="true" />
                    <button
                      type="button"
                      role="menuitem"
                      onClick={onSignOut}
                      className={`${styles.accountItem} ${styles.accountItemDanger}`}
                    >
                      Sign out
                    </button>
                  </div>
                )}
              </div>
            ) : (
              <div className={styles.guestActions}>
                <Link href="/login" className="ac-button ac-button-ghost ac-button-sm">
                  Sign in
                </Link>
                <Link
                  href="/login?mode=register"
                  className={`ac-button ac-button-primary ac-button-sm ${styles.guestGetStartedCompactHide}`}
                >
                  Get started
                </Link>
              </div>
            )}
          </div>
        </div>
      </header>

      {isMobile && drawerOpen && (
        <>
          <button
            type="button"
            className={styles.scrim}
            aria-label="Close navigation"
            tabIndex={-1}
            onClick={() => setDrawerOpen(false)}
          />
          <aside
            id="ac-mobile-nav-drawer"
            ref={drawerPanel}
            role="dialog"
            aria-modal="true"
            aria-label="Navigation menu"
            className={styles.drawer}
            onKeyDown={onDrawerKeyDown}
          >
            <div className={styles.drawerTop}>
              <Link
                href="/"
                aria-label="AstraCode home"
                className={styles.brand}
                onClick={() => setDrawerOpen(false)}
              >
                <Logo size={24} />
                <Wordmark fontSize={16} />
              </Link>
              <button
                type="button"
                aria-label="Close navigation"
                className="ac-hover-surface2-text"
                style={buttonStyles.iconButton(40)}
                onClick={() => setDrawerOpen(false)}
              >
                <Icon.X size={17} />
              </button>
            </div>

            <div className={styles.drawerSearch}>{searchControl(true)}</div>

            <nav aria-label="Mobile navigation" className={styles.drawerBody}>
              {navGroups.map((group) => (
                <section key={group.id} className={styles.drawerSection}>
                  <p className={styles.drawerSectionTitle}>{group.label}</p>
                  {group.items.map((item) => (
                    <Link
                      key={item.href}
                      href={item.href}
                      aria-current={item.current ? 'page' : undefined}
                      data-current={item.current || undefined}
                      className={styles.drawerLink}
                      onClick={(event) => onSelectNavHref(event, item.href)}
                    >
                      <span aria-hidden="true" style={{ display: 'inline-flex', flexShrink: 0 }}>
                        {item.icon}
                      </span>
                      <span>{item.label}</span>
                      {item.tag && (
                        <span className={styles.dropdownTag} style={{ marginLeft: 'auto' }}>
                          {item.tag}
                        </span>
                      )}
                    </Link>
                  ))}
                </section>
              ))}

              <section className={styles.drawerSection}>
                <p className={styles.drawerSectionTitle}>Account & Membership</p>
                <Link
                  href="/membership"
                  aria-current={isPrefix('/membership') ? 'page' : undefined}
                  data-current={isPrefix('/membership') || undefined}
                  className={styles.drawerLink}
                  onClick={() => setDrawerOpen(false)}
                >
                  <Icon.Gem size={16} />
                  <span>Premium Membership</span>
                  {isPremium && (
                    <span className={styles.premiumBadge} style={{ marginLeft: 'auto', height: 22, padding: '0 8px', fontSize: 11 }}>
                      Active
                    </span>
                  )}
                </Link>

                {user && (
                  <>
                    <Link
                      href="/"
                      aria-current={pathname === '/' ? 'page' : undefined}
                      data-current={pathname === '/' || undefined}
                      className={styles.drawerLink}
                      onClick={() => setDrawerOpen(false)}
                    >
                      <Icon.Home size={16} />
                      <span>Dashboard</span>
                    </Link>
                    <Link
                      href="/profile"
                      aria-current={pathname === '/profile' ? 'page' : undefined}
                      data-current={pathname === '/profile' || undefined}
                      className={styles.drawerLink}
                      onClick={() => setDrawerOpen(false)}
                    >
                      <Icon.Eye size={16} />
                      <span>Profile</span>
                    </Link>
                    <Link
                      href="/settings"
                      aria-current={isPrefix('/settings') ? 'page' : undefined}
                      data-current={isPrefix('/settings') || undefined}
                      className={styles.drawerLink}
                      onClick={() => setDrawerOpen(false)}
                    >
                      <Icon.Gear size={16} />
                      <span>Settings</span>
                    </Link>
                    {canAccessAdminConsole && (
                      <Link
                        href="/admin"
                        aria-current={isPrefix('/admin') ? 'page' : undefined}
                        data-current={isPrefix('/admin') || undefined}
                        className={styles.drawerLink}
                        onClick={() => setDrawerOpen(false)}
                      >
                        <Icon.Shield size={16} />
                        <span>Admin Console</span>
                      </Link>
                    )}
                    <button
                      type="button"
                      onClick={onSignOut}
                      className={`${styles.drawerLink} ${styles.drawerLinkDanger}`}
                    >
                      <span>Sign out</span>
                    </button>
                  </>
                )}
              </section>
            </nav>

            {!user && (
              <div className={styles.drawerGuestFooter}>
                <Link
                  href="/login"
                  className="ac-button ac-button-secondary"
                  onClick={() => setDrawerOpen(false)}
                >
                  Sign in
                </Link>
                <Link
                  href="/login?mode=register"
                  className="ac-button ac-button-primary"
                  onClick={() => setDrawerOpen(false)}
                >
                  Get started
                </Link>
              </div>
            )}
          </aside>
        </>
      )}
    </>
  );
}

function AccountAvatar({ user, size }: { user: Me; size: number }) {
  const source = avatarUrl(user.avatar_url, API_BASE_URL);
  const displayName = user.full_name || user.username;

  return (
    <span
      aria-hidden="true"
      style={{
        position: 'relative',
        width: size,
        height: size,
        flex: `0 0 ${size}px`,
        overflow: 'hidden',
        borderRadius: '50%',
        background: 'var(--accent-soft2)',
        color: 'var(--accent-fg)',
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        fontSize: Math.max(11, Math.round(size * 0.38)),
        fontWeight: 650,
      }}
    >
      {initials(displayName)}
      {source && (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={source}
          alt=""
          width={size}
          height={size}
          onError={(event) => {
            event.currentTarget.style.display = 'none';
          }}
          style={{
            position: 'absolute',
            inset: 0,
            width: '100%',
            height: '100%',
            objectFit: 'cover',
            background: 'var(--surface)',
          }}
        />
      )}
    </span>
  );
}

function UserSearch({
  mobile = false,
  query,
  open,
  loading,
  failed,
  results,
  activeIndex,
  onChange,
  onFocus,
  onKeyDown,
  onSubmit,
  onActivate,
  onSelect,
}: {
  mobile?: boolean;
  query: string;
  open: boolean;
  loading: boolean;
  failed: boolean;
  results: GlobalSearchResult[];
  activeIndex: number;
  onChange: (value: string) => void;
  onFocus: () => void;
  onKeyDown: (event: ReactKeyboardEvent<HTMLInputElement>) => void;
  onSubmit: (event: React.FormEvent) => void;
  onActivate: (index: number) => void;
  onSelect: (result: GlobalSearchResult) => void;
}) {
  const listboxID = mobile ? 'ac-global-search-results-mobile' : 'ac-global-search-results';
  const activeID = activeIndex >= 0 ? `${listboxID}-${activeIndex}` : undefined;

  return (
    <form
      onSubmit={onSubmit}
      className={mobile ? styles.searchFormMobile : styles.searchForm}
    >
      {!mobile && (
        <span aria-hidden="true" className={styles.searchIcon}>
          <Icon.Search color="var(--text3)" />
        </span>
      )}
      <input
        id={mobile ? 'ac-global-search-mobile' : 'ac-global-search'}
        type="search"
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={open}
        aria-controls={open ? listboxID : undefined}
        aria-activedescendant={open ? activeID : undefined}
        value={query}
        onChange={(event) => onChange(event.target.value)}
        onFocus={onFocus}
        onKeyDown={onKeyDown}
        placeholder="Search AstraCode…"
        aria-label="Search AstraCode problems and users"
        className={mobile ? styles.searchInputMobile : `ac-input ${styles.searchInput}`}
      />
      {!mobile && (
        <span aria-hidden="true" className={styles.searchKbd}>
          ⌘K
        </span>
      )}

      {open && (
        <div
          id={listboxID}
          role="listbox"
          aria-label="Problem and user search results"
          className={mobile ? styles.searchListboxMobile : styles.searchListbox}
        >
          {loading ? (
            <p
              aria-live="polite"
              style={{ margin: 0, padding: '10px 12px', fontSize: 12.5, color: 'var(--text3)' }}
            >
              Searching AstraCode…
            </p>
          ) : failed ? (
            <p
              role="alert"
              style={{ margin: 0, padding: '10px 12px', fontSize: 12.5, color: 'var(--error)' }}
            >
              Search is unavailable. Try again.
            </p>
          ) : results.length === 0 ? (
            <p style={{ margin: 0, padding: '10px 12px', fontSize: 12.5, color: 'var(--text3)' }}>
              No problems or users found.
            </p>
          ) : (
            results.map((result, index) => {
              const foundUser = result.kind === 'user' ? result.user : null;
              const avatar = foundUser ? avatarUrl(foundUser.avatar_url, API_BASE_URL) : null;
              const selected = index === activeIndex;
              const startsGroup = index === 0 || results[index - 1].kind !== result.kind;
              return (
                <Fragment key={result.key}>
                  {startsGroup && (
                    <div className="ac-search-group-label" role="presentation">
                      {result.kind === 'problem' ? 'Problems' : 'Users'}
                    </div>
                  )}
                  <button
                    id={`${listboxID}-${index}`}
                    type="button"
                    role="option"
                    aria-selected={selected}
                    onMouseEnter={() => onActivate(index)}
                    onClick={() => onSelect(result)}
                    className="ac-search-option"
                    style={{ background: selected ? 'var(--accent-soft)' : 'transparent' }}
                  >
                    {result.kind === 'problem' ? (
                      <>
                        <span className="ac-search-problem-icon" aria-hidden="true">
                          {'</>'}
                        </span>
                        <span style={{ minWidth: 0, flex: 1 }}>
                          <span className="ac-search-result-title">{result.problem.title}</span>
                          <span className="ac-search-result-meta">
                            #{result.problem.id} · {difficultyMeta(result.problem.difficulty).label}
                          </span>
                        </span>
                      </>
                    ) : (
                      <>
                        {avatar ? (
                          // eslint-disable-next-line @next/next/no-img-element
                          <img
                            src={avatar}
                            alt=""
                            width={30}
                            height={30}
                            className="ac-search-avatar"
                          />
                        ) : (
                          <span
                            aria-hidden="true"
                            className="ac-search-avatar ac-search-avatar-fallback"
                          >
                            {initials(foundUser?.full_name || foundUser?.username)}
                          </span>
                        )}
                        <span style={{ minWidth: 0 }}>
                          <span className="ac-search-result-title ac-search-result-handle">
                            @{foundUser?.username}
                          </span>
                          {foundUser?.full_name && (
                            <span className="ac-search-result-meta">{foundUser.full_name}</span>
                          )}
                        </span>
                      </>
                    )}
                  </button>
                </Fragment>
              );
            })
          )}
        </div>
      )}
    </form>
  );
}
