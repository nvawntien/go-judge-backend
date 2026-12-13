import type { ReactNode } from 'react';
import type { Notification } from './types';

export interface NotificationTemplateContent {
  title: string;
  description: ReactNode;
  href: string | null;
}

/** Render only fields explicitly approved by the notification REST contract. */
export function getNotificationTemplate(notification: Notification): NotificationTemplateContent {
  switch (notification.kind) {
    case 'moderation_approved':
      return {
        title: 'Contribution approved',
        description: `${contentLabel(notification.reference.content_kind)} ${notification.reference.subject} was approved.`,
        href: null,
      };
    case 'moderation_changes_requested':
      return {
        title: 'Changes requested',
        description: `Changes were requested for your ${contentLabel(notification.reference.content_kind)} contribution ${notification.reference.subject}.`,
        href: null,
      };
    case 'moderation_rejected':
      return {
        title: 'Contribution not approved',
        description: `Your ${contentLabel(notification.reference.content_kind)} contribution ${notification.reference.subject} was not approved.`,
        href: null,
      };
    case 'precheck_failed':
      return {
        title: 'Automated checks need attention',
        description: `Automated checks did not pass for your ${contentLabel(notification.reference.content_kind)} contribution ${notification.reference.subject}.`,
        href: null,
      };
    case 'moderator_digest':
      return {
        title: 'Moderator activity digest',
        description: `${notification.reference.problem_count} problem and ${notification.reference.quiz_count} quiz reviews on ${notification.reference.local_date}.`,
        href: null,
      };
    case 'contest_starting_soon':
      return {
        title: 'Contest starting soon',
        description: `A contest is scheduled to start ${formatDate(notification.reference.starts_at)}.`,
        // This is a fixed, known internal route. No payload URL or identifier is used.
        href: '/contests',
      };
  }
}

function contentLabel(kind: 'problem' | 'quiz'): string {
  return kind === 'problem' ? 'problem' : 'quiz';
}

function formatDate(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return 'soon';
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: 'UTC',
  }).format(date);
}
