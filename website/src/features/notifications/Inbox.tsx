'use client';

import Link from 'next/link';
import { useEffect, useId, useReducer, useRef, useState, type ComponentType } from 'react';
import { AdminIcon } from '@/components/admin/AdminIcons';
import { Icon, SkeletonBar } from '@/components/ui';
import { timeAgo } from '@/lib/format';
import type { Notification, NotificationError } from './types';
import {
  useNotificationInbox,
  type NotificationInboxController,
  type UseNotificationInboxOptions,
} from './useNotificationInbox';
import { getNotificationTemplate } from './templates';
import styles from './Inbox.module.css';

export type NotificationInboxProps = UseNotificationInboxOptions;

export function Inbox(props: NotificationInboxProps) {
  const inbox = useNotificationInbox(props);
  return (
    <main>
      <InboxView inbox={inbox} />
    </main>
  );
}

export function InboxView({
  inbox,
  onDismiss,
}: {
  inbox: NotificationInboxController;
  onDismiss?: () => void;
}) {
  const { state } = inbox;
  const titleId = useId();
  const title = useRef<HTMLHeadingElement>(null);
  const [filterView, setFilterView] = useState<'all' | 'unread'>('all');
  const [paginationRequest, setPaginationRequest] = useState<{ scope: object | null } | null>(null);
  const loadingMore = paginationRequest !== null && paginationRequest.scope === state.scopeKey;
  const canLoadMore = state.page < state.totalPages;
  const errorKind = state.streamStatus === 'unauthorized' ? 'unauthorized' : state.error?.kind;
  const expired = errorKind === 'unauthorized';
  const showItems = state.items.length > 0 && !expired;
  const visibleItems =
    filterView === 'unread' ? state.items.filter((item) => item.read_at === null) : state.items;
  const canMarkAll =
    Boolean(inbox.markAllRead) &&
    !expired &&
    state.unreadCount !== null &&
    state.unreadCount > 0 &&
    !state.markAllPending;
  const refresh = () => void inbox.refresh();
  const retry = () => {
    title.current?.focus();
    refresh();
  };

  const loadMore = async () => {
    if (loadingMore || !canLoadMore) return;
    const request = { scope: state.scopeKey };
    setPaginationRequest(request);
    try {
      await inbox.loadPage(state.page + 1, true);
    } finally {
      setPaginationRequest((current) => (current === request ? null : current));
    }
  };

  const Heading = onDismiss ? 'h2' : 'h1';

  return (
    <section className={styles.inbox} aria-labelledby={titleId}>
      <header className={styles.header}>
        <div>
          <Heading id={titleId} ref={title} tabIndex={-1}>
            Notifications
          </Heading>
          <p className={styles.summary} role="status" aria-atomic="true">
            {!expired && state.unreadCount !== null ? `${state.unreadCount} unread` : null}
          </p>
        </div>
        <div className={styles.actions}>
          {inbox.markAllRead && !expired && (state.unreadCount ?? 0) > 0 && (
            <button
              type="button"
              className={styles.markAllBtn}
              onClick={() => void inbox.markAllRead?.()}
              disabled={!canMarkAll}
              aria-busy={state.markAllPending || undefined}
            >
              <CheckIcon size={14} />
              <span>{state.markAllPending ? 'Marking all…' : 'Mark all as read'}</span>
            </button>
          )}
          <button
            type="button"
            className={styles.iconButton}
            onClick={refresh}
            aria-label="Refresh notifications"
            title="Refresh notifications"
            disabled={expired || state.status === 'loading' || state.status === 'idle'}
          >
            <AdminIcon.Refresh />
          </button>
          {onDismiss && (
            <button
              type="button"
              className={styles.iconButton}
              onClick={onDismiss}
              aria-label="Close notifications"
              title="Close notifications"
            >
              <AdminIcon.X />
            </button>
          )}
        </div>
      </header>

      {!expired && (showItems || filterView === 'unread') && (
        <div className={styles.filterBar}>
          <div className={styles.filterTabs} role="group" aria-label="Filter notifications">
            <button
              type="button"
              aria-pressed={filterView === 'all'}
              onClick={() => setFilterView('all')}
              className={`${styles.filterTab}${filterView === 'all' ? ` ${styles.filterTabActive}` : ''}`}
            >
              All
            </button>
            <button
              type="button"
              aria-pressed={filterView === 'unread'}
              onClick={() => setFilterView('unread')}
              className={`${styles.filterTab}${filterView === 'unread' ? ` ${styles.filterTabActive}` : ''}`}
            >
              Unread
              {state.unreadCount !== null && state.unreadCount > 0 && (
                <span className={styles.filterCount}>{state.unreadCount}</span>
              )}
            </button>
          </div>
        </div>
      )}

      <div
        className={styles.body}
        role="region"
        aria-label="Notification content"
        tabIndex={showItems ? 0 : undefined}
      >
        <p className={styles.connection} role="status">
          {!expired &&
            (state.streamStatus === 'reconnecting'
              ? 'Reconnecting live updates…'
              : state.streamStatus === 'unavailable'
                ? 'Live updates are unavailable. Refresh to check for notifications.'
                : state.streamStatus === 'forbidden'
                  ? 'Your account cannot receive live updates. You can refresh to check your inbox.'
                  : null)}
        </p>
        {!errorKind && state.status === 'loading' && (
          <div className={styles.feedback} role="status" aria-busy="true">
            <p>Loading notifications…</p>
            <div className={styles.skeleton} aria-hidden="true">
              <SkeletonBar width="65%" />
              <SkeletonBar width="84%" />
            </div>
          </div>
        )}
        {!errorKind && state.status === 'idle' && (
          <div className={styles.feedback} role="status">
            <h3>Sign in to view notifications.</h3>
          </div>
        )}
        {!errorKind && state.status === 'empty' && (
          <div className={styles.feedback} role="status">
            <span className={styles.emptyIcon}>
              <Icon.Bell size={22} />
            </span>
            <h3>You’re all caught up</h3>
            <p>New notifications will appear here.</p>
          </div>
        )}
        {errorKind && (
          <NotificationFeedback kind={errorKind} onRetry={retry} showItems={showItems} />
        )}
        {state.conflictError && state.error?.kind !== 'version_conflict' && !expired && (
          <p className={styles.conflict} role="alert">
            Notifications changed while loading. Refresh to sync the latest version.
          </p>
        )}
        {state.markAllNotice && !expired && (
          <p className={styles.conflict} role="alert">
            {state.markAllNotice}
          </p>
        )}
        {showItems && visibleItems.length === 0 && filterView === 'unread' && (
          <div className={styles.feedback} role="status">
            <span className={styles.emptyIcon}>
              <CheckIcon size={20} />
            </span>
            <h3>All loaded notifications are read</h3>
            <p>Switch back to All or load older pages if needed.</p>
          </div>
        )}
        {showItems && visibleItems.length > 0 && (
          <ul className={styles.list} aria-label="Notification list" aria-busy={loadingMore}>
            {visibleItems.map((notification) => (
              <NotificationItem
                key={notification.id}
                notification={notification}
                pending={state.pendingReadIds[notification.id] === true}
                onMarkRead={inbox.markRead}
                resolveDetail={inbox.resolveDetail}
                onDismiss={onDismiss}
              />
            ))}
          </ul>
        )}
        {showItems && (canLoadMore || onDismiss) && (
          <div className={styles.footer}>
            {canLoadMore && (
              <button
                type="button"
                className={`ac-button ac-button-secondary ${styles.actionButton}`}
                disabled={loadingMore}
                onClick={() => void loadMore()}
                aria-busy={loadingMore}
              >
                {loadingMore ? 'Loading more…' : 'Load more'}
              </button>
            )}
            {onDismiss && (
              <Link
                href="/notifications"
                prefetch={false}
                onNavigate={onDismiss}
                className={styles.footerViewAll}
              >
                View all notifications
              </Link>
            )}
          </div>
        )}
      </div>
    </section>
  );
}

const categoryIcons = {
  premium_granted: CheckIcon,
  premium_expiring: Icon.Bell,
  premium_expired: AdminIcon.X,
  design_graded: CheckIcon,
  user_followed: AdminIcon.Users,
  discussion_approved: CheckIcon,
  discussion_changes_requested: AdminIcon.Problems,
  discussion_rejected: AdminIcon.X,
  discussion_published: ChatIcon,
  discussion_liked: ChatIcon,
  discussion_commented: ChatIcon,
  discussion_replied: ChatIcon,
  moderation_approved: CheckIcon,
  moderation_changes_requested: AdminIcon.Problems,
  moderation_rejected: AdminIcon.X,
  precheck_failed: AdminIcon.Rejudge,
  moderator_digest: AdminIcon.Submissions,
  contest_starting_soon: TrophyIcon,
} satisfies Record<Notification['kind'], ComponentType<{ size?: number }>>;

function ChatIcon({ size = 16 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path
        d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function TrophyIcon({ size = 16 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path
        d="M6 9H4.5a2.5 2.5 0 0 1 0-5H6M18 9h1.5a2.5 2.5 0 0 0 0-5H18M4 22h16M10 14.66V17c0 .55-.47.98-.97 1.21C7.85 18.75 7 20.24 7 22M14 14.66V17c0 .55.47.98.97 1.21C16.15 18.75 17 20.24 17 22M18 2H6v7a6 6 0 0 0 12 0V2Z"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function CheckIcon({ size = 16 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path
        d="m5 12 4 4L19 6"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function NotificationItem({
  notification,
  pending,
  onMarkRead,
  resolveDetail,
  onDismiss,
}: {
  notification: Notification;
  pending: boolean;
  onMarkRead: (id: string) => Promise<void>;
  resolveDetail?: NotificationInboxController['resolveDetail'];
  onDismiss?: () => void;
}) {
  const { title, description, href, refreshAt } = getNotificationTemplate(notification);
  const [, refreshSchedule] = useReducer((tick: number) => tick + 1, 0);
  useEffect(() => {
    if (refreshAt === undefined) return;
    let timer: number;
    function checkStart(start: number) {
      const remaining = start - Date.now();
      if (remaining <= 0) {
        refreshSchedule();
        return;
      }
      // Recheck on wake and cap long waits at the browser timeout limit.
      timer = window.setTimeout(() => checkStart(start), Math.min(remaining, 2_147_483_647));
    }
    checkStart(refreshAt);
    return () => window.clearTimeout(timer);
  }, [refreshAt]);
  const unread = notification.read_at === null;
  const CategoryIcon = categoryIcons[notification.kind];
  const date = new Date(notification.created_at);
  const relativeDate = timeAgo(date);
  const fullDate = relativeDate
    ? new Intl.DateTimeFormat(undefined, { dateStyle: 'full', timeStyle: 'long' }).format(date)
    : 'Date unavailable';

  return (
    <li className={styles.row} data-unread={unread}>
      <span className={styles.category} data-kind={notification.kind}>
        <CategoryIcon size={17} />
      </span>
      <div className={styles.details}>
        <h3>{title}</h3>
        <p>{description}</p>
        <div className={styles.metadata}>
          <span className={unread ? styles.unread : undefined}>{unread ? 'Unread' : 'Read'}</span>
          <time dateTime={notification.created_at} title={fullDate} aria-label={fullDate}>
            {relativeDate || fullDate}
          </time>
          {href && (
            <Link
              href={href}
              prefetch={false}
              onClick={() => {
                if (unread && !pending) void onMarkRead(notification.id);
              }}
              onNavigate={onDismiss}
            >
              {notification.kind === 'contest_starting_soon'
                ? 'View contest'
                : notification.kind === 'design_graded'
                  ? 'Open studio'
                  : notification.kind.startsWith('premium_')
                    ? 'View membership'
                    : notification.kind === 'user_followed'
                      ? 'View profile'
                      : notification.kind.startsWith('discussion_')
                        ? 'Open discussion'
                        : 'View contribution'}
            </Link>
          )}
        </div>
        {notification.kind.startsWith('moderation_') &&
          (resolveDetail ? (
            <ReviewDetails notification={notification} resolveDetail={resolveDetail} />
          ) : (
            <p>Review details are unavailable.</p>
          ))}
      </div>
      <button
        type="button"
        className={styles.markRead}
        aria-label={
          !unread ? 'Read' : pending ? `Marking ${title} as read` : `Mark ${title} as read`
        }
        title={unread && !pending ? 'Mark as read' : undefined}
        tabIndex={unread ? undefined : -1}
        aria-disabled={pending || !unread || undefined}
        aria-busy={pending}
        onClick={() => {
          if (unread && !pending) void onMarkRead(notification.id);
        }}
      >
        {pending ? <Icon.Dots size={16} /> : <CheckIcon />}
        <span>{!unread ? 'Read' : pending ? 'Marking…' : 'Mark as read'}</span>
      </button>
    </li>
  );
}

function ReviewDetails({
  notification,
  resolveDetail,
}: {
  notification: Notification;
  resolveDetail?: NotificationInboxController['resolveDetail'];
}) {
  const id = useId();
  const [request, setRequest] = useState<{
    notice: Notification;
    resolver: typeof resolveDetail;
    controller: AbortController;
    text?: string;
  } | null>(null);
  const open = request?.notice === notification && request.resolver === resolveDetail;
  const controller = open ? request.controller : null;
  useEffect(() => () => controller?.abort(), [controller]);
  if (request && !open) setRequest(null);

  async function toggle() {
    if (open) {
      setRequest(null);
      return;
    }
    const pending = {
      notice: notification,
      resolver: resolveDetail,
      controller: new AbortController(),
    };
    setRequest(pending);
    let text = 'Details are temporarily unavailable.';
    try {
      const result = await resolveDetail?.(notification, pending.controller.signal);
      if (result?.status === 'available') text = result.summary;
      if (result?.status === 'denied')
        text = 'These details are not available to your current account.';
    } catch {
      // Preserve the notice. Never surface internal transport errors.
    }
    if (!pending.controller.signal.aborted) {
      setRequest((current) => (current === pending ? { ...pending, text } : current));
    }
  }

  return (
    <div className={styles.review}>
      <button type="button" onClick={() => void toggle()} aria-expanded={open} aria-controls={id}>
        {open ? 'Hide review details' : 'View review details'}
      </button>
      <p id={id} role="status" hidden={!open}>
        {open ? (request.text ?? 'Loading review details…') : null}
      </p>
    </div>
  );
}

function NotificationFeedback({
  kind,
  onRetry,
  showItems,
}: {
  kind: NotificationError['kind'];
  onRetry: () => void;
  showItems: boolean;
}) {
  const [title, message] =
    kind === 'unauthorized'
      ? ['Your session expired', 'Sign in again to view your notifications.']
      : kind === 'forbidden'
        ? ['Notifications are unavailable', 'Your account cannot access notifications.']
        : kind === 'unavailable'
          ? ['Notifications are temporarily unavailable', 'Please try again in a moment.']
          : kind === 'network'
            ? ['Could not connect to notifications', 'Check your connection and try again.']
            : kind === 'version_conflict'
              ? ['Notifications changed while loading', 'Refresh to sync the latest version.']
              : showItems
                ? [
                    'Could not update notifications',
                    'Your previously loaded notifications are shown below.',
                  ]
                : ['Could not load notifications', 'Try again to load your inbox.'];

  return (
    <div className={styles.error}>
      <div role="alert">
        <h3>{title}</h3>
        <p>{message}</p>
      </div>
      {kind === 'unauthorized' ? (
        <a href="/login" className={`ac-button ac-button-secondary ${styles.actionButton}`}>
          Sign in
        </a>
      ) : (
        kind !== 'forbidden' && (
          <button
            type="button"
            className={`ac-button ac-button-secondary ${styles.actionButton}`}
            onClick={onRetry}
          >
            Retry
          </button>
        )
      )}
    </div>
  );
}
