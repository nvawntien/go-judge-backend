import type { ReactNode } from 'react';
import { isContestId } from '@/features/contests/api';
import { isUtcIsoTimestamp } from './api';
import { isValidPositiveInt64String } from './version';
import type { Notification } from './types';

export interface NotificationTemplateContent {
  title: string;
  description: ReactNode;
  href: string | null;
  refreshAt?: number;
}

/** Render only fields explicitly approved by the notification REST contract. */
export function getNotificationTemplate(notification: Notification): NotificationTemplateContent {
  switch (notification.kind) {
    case 'discussion_approved':
      return {
        title: 'Post approved',
        description: 'Your post has been approved.',
        href: '/discuss',
      };
    case 'discussion_changes_requested':
      return {
        title: 'Revision requested',
        description: 'Read the feedback in My posts.',
        href: '/discuss',
      };
    case 'discussion_rejected':
      return {
        title: 'Post rejected',
        description: 'See My posts for the review decision.',
        href: '/discuss',
      };
    case 'discussion_published':
      return {
        title: 'New post',
        description: 'An author you follow published a post.',
        href: '/discuss',
      };
    case 'discussion_liked':
      return { title: 'New like', description: 'Someone liked your post.', href: '/discuss' };
    case 'discussion_commented':
      return {
        title: 'New comment',
        description: 'Someone commented on your post.',
        href: '/discuss',
      };
    case 'discussion_replied':
      return {
        title: 'New reply',
        description: 'Someone replied to your comment.',
        href: '/discuss',
      };
    case 'premium_granted':
      return {
        title: 'Premium activated',
        description: 'Your Premium term has started or was renewed.',
        href: '/membership',
      };
    case 'premium_expiring':
      return {
        title: 'Premium expires soon',
        description: 'Check your membership for the current expiration date.',
        href: '/membership',
      };
    case 'premium_expired':
      return {
        title: 'Premium term ended',
        description: 'Visit Membership to review your access.',
        href: '/membership',
      };
    case 'design_graded':
      return {
        title: 'System design reviewed',
        description: 'Open the studio to see your feedback.',
        href: '/system-design',
      };
    case 'user_followed':
      return {
        title: 'New follower',
        description: 'Someone followed you. View your followers on your profile.',
        href: '/profile',
      };
    case 'moderation_approved':
      return {
        title: 'Contribution approved',
        description: `${contentLabel(notification.reference.content_kind)} ${notification.reference.subject} was approved.`,
        href: contributionPath(notification.reference),
      };
    case 'moderation_changes_requested':
      return {
        title: 'Changes requested',
        description: `Changes were requested for your ${contentLabel(notification.reference.content_kind)} contribution ${notification.reference.subject}.`,
        href: contributionPath(notification.reference),
      };
    case 'moderation_rejected':
      return {
        title: 'Contribution not approved',
        description: `Your ${contentLabel(notification.reference.content_kind)} contribution ${notification.reference.subject} was not approved.`,
        href: contributionPath(notification.reference),
      };
    case 'precheck_failed':
      return {
        title: 'Automated checks need attention',
        description: `Automated checks did not pass for your ${contentLabel(notification.reference.content_kind)} contribution ${notification.reference.subject}.`,
        href: contributionPath(notification.reference),
      };
    case 'moderator_digest':
      return {
        title: 'Moderator activity digest',
        description: `${notification.reference.problem_count} problem and ${notification.reference.quiz_count} quiz reviews on ${notification.reference.local_date}.`,
        href: null,
      };
    case 'contest_starting_soon':
      return {
        ...contestSchedule(notification.reference.starts_at),
        href: isContestId(notification.reference.contest_id)
          ? `/contests/${notification.reference.contest_id}`
          : null,
      };
  }
}

// The existing contribution page accepts safe numeric Problem IDs only.
// Never round an int64 or send a Quiz author to a staff review route.
function contributionPath({ content_kind, subject }: { content_kind: string; subject: string }) {
  return content_kind === 'problem' &&
    isValidPositiveInt64String(subject) &&
    BigInt(subject) <= BigInt(Number.MAX_SAFE_INTEGER)
    ? `/contributions/${subject}`
    : null;
}

function contentLabel(kind: 'problem' | 'quiz'): string {
  return kind === 'problem' ? 'problem' : 'quiz';
}

function contestSchedule(value: string) {
  const timestamp = isUtcIsoTimestamp(value) ? Date.parse(value) : NaN;
  if (!Number.isFinite(timestamp)) {
    return { title: 'Contest reminder', description: 'Scheduled start unavailable.' };
  }

  // RFC 3339 permits finer precision than the browser's millisecond clock.
  const start = timestamp + (/\.\d{3}\d*[1-9]/.test(value) ? 1 : 0);
  const upcoming = Date.now() < start;
  const scheduled = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'long',
    timeZone: 'UTC',
  }).format(timestamp);
  return {
    title: upcoming ? 'Contest starting soon' : 'Contest started',
    description: `Scheduled for ${scheduled}.`,
    refreshAt: upcoming ? start : undefined,
  };
}
