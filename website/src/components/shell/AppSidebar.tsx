'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react';
import { useAuth } from '@/components/AuthProvider';
import { Icon, Logo, Wordmark } from '@/components/ui';
import { ADMIN_CONSOLE_MIN_ROLE } from '@/components/admin/AdminNavigation';
import { isContributionsWorkspaceUser, roleAtLeast } from '@/components/admin/roles';
import styles from './AppSidebar.module.css';

const COLLAPSE_KEY = 'astra-sidebar';

interface NavEntry {
  label: string;
  href: string;
  icon: ReactNode;
}

/**
 * Application sidebar for the workspace layout family.
 * Desktop: persistent, collapsible to an icon rail. Compact (<1024px): off-canvas drawer
 * opened from the header, with dialog semantics, focus trap and Escape/overlay dismissal.
 */
export function AppSidebar({
  drawerMode,
  open,
  onClose,
  searchSlot,
}: {
  drawerMode: boolean;
  open: boolean;
  onClose: () => void;
  searchSlot?: ReactNode;
}) {
  const pathname = usePathname();
  const { user } = useAuth();
  const [collapsed, setCollapsed] = useState(false);
  const [ready, setReady] = useState(false);
  const panel = useRef<HTMLElement>(null);

  useEffect(() => {
    try {
      if (window.localStorage.getItem(COLLAPSE_KEY) === 'collapsed') setCollapsed(true);
    } catch {
      /* storage unavailable: stay expanded */
    }
    // Enable transitions only after the persisted state has been applied.
    const frame = window.requestAnimationFrame(() => setReady(true));
    return () => window.cancelAnimationFrame(frame);
  }, []);

  const toggleCollapsed = () => {
    setCollapsed((value) => {
      const next = !value;
      try {
        window.localStorage.setItem(COLLAPSE_KEY, next ? 'collapsed' : 'expanded');
      } catch {
        /* ignore */
      }
      return next;
    });
  };

  const primary: NavEntry[] = [
    { label: 'Overview', href: '/', icon: <Icon.Home /> },
    { label: 'Learn', href: '/library', icon: <Icon.Route /> },
    { label: 'System Design', href: '/system-design', icon: <Icon.PanelLeft /> },
    { label: 'Practice', href: '/problems', icon: <Icon.Code /> },
    { label: 'Compete', href: '/contests', icon: <Icon.Trophy /> },
  ];
  const community: NavEntry[] = [
    { label: 'Leaderboard', href: '/leaderboard', icon: <Icon.BarChart /> },
    { label: 'Community', href: '/discuss', icon: <Icon.Messages /> },
    ...(user ? [{ label: 'Submissions', href: '/submissions', icon: <Icon.History /> }] : []),
  ];
  const staff: NavEntry[] = [
    ...(isContributionsWorkspaceUser(user?.role)
      ? [{ label: 'Contributions', href: '/contributions', icon: <Icon.PenSquare /> }]
      : []),
    ...(roleAtLeast(user?.role, ADMIN_CONSOLE_MIN_ROLE)
      ? [{ label: 'Admin Console', href: '/admin', icon: <Icon.Shield /> }]
      : []),
  ];
  const account: NavEntry[] = [
    { label: 'Membership', href: '/membership', icon: <Icon.Gem /> },
    ...(user ? [{ label: 'Settings', href: '/settings', icon: <Icon.Gear size={18} /> }] : []),
  ];

  const isActive = (href: string) =>
    href === '/' ? pathname === '/' : pathname === href || pathname.startsWith(`${href}/`);

  const compactRail = collapsed && !drawerMode;

  // Drawer behaviour: focus the first link on open; trap Tab; Escape closes.
  useEffect(() => {
    if (!drawerMode || !open) return;
    panel.current?.querySelector<HTMLElement>('a[href]')?.focus();
  }, [drawerMode, open]);

  const onKeyDown = useCallback(
    (event: KeyboardEvent<HTMLElement>) => {
      if (!drawerMode || !open) return;
      if (event.key === 'Escape') {
        event.stopPropagation();
        onClose();
        return;
      }
      if (event.key !== 'Tab' || !panel.current) return;
      const focusable = [
        ...panel.current.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input'),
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
    },
    [drawerMode, open, onClose],
  );

  const renderGroup = (items: NavEntry[], label: string) =>
    items.length === 0 ? null : (
      <ul className={styles.list} aria-label={label}>
        {items.map((item) => {
          const active = isActive(item.href);
          return (
            <li key={item.href}>
              <Link
                href={item.href}
                className={styles.link}
                data-active={active || undefined}
                aria-current={active ? 'page' : undefined}
                aria-label={compactRail ? item.label : undefined}
                title={compactRail ? item.label : undefined}
              >
                <span className={styles.icon}>{item.icon}</span>
                <span className={styles.label}>{item.label}</span>
              </Link>
            </li>
          );
        })}
      </ul>
    );

  return (
    <>
      {drawerMode && open && <div className={styles.scrim} aria-hidden="true" onClick={onClose} />}
      <aside
        id="ac-app-sidebar"
        ref={panel}
        className={styles.sidebar}
        data-collapsed={compactRail || undefined}
        data-drawer={drawerMode || undefined}
        data-open={open || undefined}
        data-ready={ready || undefined}
        role={drawerMode ? 'dialog' : undefined}
        aria-modal={drawerMode && open ? true : undefined}
        aria-label={drawerMode ? 'Navigation' : undefined}
        inert={drawerMode && !open}
        onKeyDown={onKeyDown}
      >
        <div className={styles.brand}>
          <Link href="/" aria-label="AstraCode home" className={styles.brandLink}>
            <Logo size={24} />
            <span className={styles.label}>
              <Wordmark fontSize={17} />
            </span>
          </Link>
          {drawerMode && (
            <button
              type="button"
              className={styles.closer}
              onClick={onClose}
              aria-label="Close navigation"
            >
              <Icon.X size={18} />
            </button>
          )}
        </div>

        {drawerMode && searchSlot && <div className={styles.search}>{searchSlot}</div>}

        <nav aria-label="Primary" className={styles.nav}>
          {renderGroup(primary, 'Learn, practice, compete')}
          <hr className={styles.rule} />
          {renderGroup(community, 'Community')}
          {staff.length > 0 && <hr className={styles.rule} />}
          {renderGroup(staff, 'Workspace tools')}
        </nav>

        <div className={styles.foot}>
          {renderGroup(account, 'Account')}
          {!drawerMode && (
            <button
              type="button"
              className={styles.collapse}
              onClick={toggleCollapsed}
              aria-pressed={collapsed}
              aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
              title={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
            >
              <span className={styles.icon}>
                <Icon.PanelLeft />
              </span>
              <span className={styles.label}>Collapse</span>
            </button>
          )}
        </div>
      </aside>
    </>
  );
}
