'use client';

import { useCallback, useEffect, useId, useRef } from 'react';
import { AdminIcon } from '@/components/admin/AdminIcons';
import { Icon, buttonStyles } from '@/components/ui';
import { useDismissable } from '@/lib/hooks';
import { InboxView } from './Inbox';
import { useNotificationRuntime } from './runtime';
import styles from './Inbox.module.css';

interface NotificationMenuProps {
  open: boolean;
  onToggle: () => void;
  onDismiss: () => void;
  size?: number;
}

export function NotificationMenu({
  open,
  onToggle,
  onDismiss,
  size = 36,
}: NotificationMenuProps) {
  const inbox = useNotificationRuntime();
  const unreadCount = inbox?.state.error?.kind === 'unauthorized' ? null : inbox?.state.unreadCount;
  const dialogId = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);

  const dismiss = useCallback(() => {
    if (panel.current?.contains(document.activeElement)) trigger.current?.focus();
    onDismiss();
  }, [onDismiss]);
  const root = useDismissable<HTMLDivElement>(open, dismiss);

  useEffect(() => {
    if (open) panel.current?.focus();
  }, [open]);

  return (
    <div
      className={styles.anchor}
      ref={root}
      onBlur={(event) => {
        if (open && !event.currentTarget.contains(event.relatedTarget)) onDismiss();
      }}
    >
      <button
        type="button"
        ref={trigger}
        onClick={onToggle}
        aria-label={unreadCount == null ? 'Notifications' : `Notifications (${unreadCount} unread)`}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-controls={open ? dialogId : undefined}
        className={`ac-hover-surface2-text ${styles.trigger}`}
        style={buttonStyles.iconButton(size)}
      >
        <Icon.Bell size={16} />
        {unreadCount != null && unreadCount > 0 && (
          <span className={styles.badge} aria-hidden="true">
            {unreadCount > 99 ? '99+' : unreadCount}
          </span>
        )}
      </button>
      {open && (
        <div
          id={dialogId}
          ref={panel}
          role="dialog"
          aria-label="Notifications"
          tabIndex={-1}
          className={styles.panel}
        >
          {inbox ? (
            <InboxView inbox={inbox} onDismiss={dismiss} />
          ) : (
            <section className={styles.inbox}>
              <header className={styles.header}>
                <h2>Notifications</h2>
                <button
                  type="button"
                  className={styles.iconButton}
                  onClick={dismiss}
                  aria-label="Close notifications"
                >
                  <AdminIcon.X />
                </button>
              </header>
              <div className={styles.feedback}>
                <h3>Notifications are unavailable</h3>
                <p>The Notification Center is currently disabled.</p>
              </div>
            </section>
          )}
        </div>
      )}
    </div>
  );
}
