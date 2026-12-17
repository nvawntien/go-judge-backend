'use client';

import Link from 'next/link';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { Card, EmptyState, SkeletonBar } from '@/components/ui';
import { CommunityPreferences } from '@/features/notifications/CommunityPreferences';
import { InboxView } from '@/features/notifications/Inbox';
import { useNotificationRuntime } from '@/features/notifications/runtime';

export default function NotificationsPage() {
  return (
    <AppShell maxWidth={880}>
      <NotificationsPageBody />
    </AppShell>
  );
}

function NotificationsPageBody() {
  const { user, loading } = useAuth();
  const inbox = useNotificationRuntime();

  return (
    <>
      <PageHeading
        title="Notification Center"
        subtitle="Track moderation updates, graded architecture reviews, contest reminders, and community activity."
        actions={<CommunityPreferences compact />}
      />

      {loading ? (
        <Card padding={24}>
          <div style={{ display: 'grid', gap: 12 }}>
            <SkeletonBar width="36%" height={20} />
            <SkeletonBar width="100%" height={68} />
            <SkeletonBar width="100%" height={68} />
          </div>
        </Card>
      ) : !user ? (
        <Card padding={24}>
          <EmptyState
            title="Sign in to view your notifications"
            description="Your personalized inbox syncs moderation outcomes, contest starts, and community updates."
            action={
              <Link href="/login?next=/notifications" className="ac-button ac-button-primary">
                Sign in
              </Link>
            }
          />
        </Card>
      ) : inbox ? (
        <div className="ac-panel" style={{ overflow: 'visible' }}>
          <InboxView inbox={inbox} />
        </div>
      ) : (
        <Card padding={24}>
          <EmptyState
            title="Notifications are currently disabled"
            description="Live notification delivery is not enabled in this environment."
          />
        </Card>
      )}
    </>
  );
}
