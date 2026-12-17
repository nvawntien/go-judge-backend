'use client';

import { createContext, useContext, useMemo, type ReactNode } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { createScopedNotificationApi, type ScopedNotificationApi } from './api';
import { createNotificationInvalidationAdapter } from './stream';
import type { NotificationInvalidationAdapter } from './types';
import { useNotificationInbox, type NotificationInboxController } from './useNotificationInbox';

const NotificationRuntimeContext = createContext<NotificationInboxController | null>(null);

export interface NotificationRuntimeProviderProps {
  children?: ReactNode;
  enabled?: boolean;
  reviewDetailsEnabled?: boolean;
  api?: ScopedNotificationApi;
  invalidationAdapter?: NotificationInvalidationAdapter;
}

/** Disabled composition never mounts Auth, the inbox hook, or a stream. */
export function NotificationRuntimeProvider({
  enabled = process.env.NEXT_PUBLIC_NOTIFICATIONS_ENABLED === 'true',
  children,
  ...dependencies
}: NotificationRuntimeProviderProps) {
  if (!enabled) {
    return (
      <NotificationRuntimeContext.Provider value={null}>
        {children}
      </NotificationRuntimeContext.Provider>
    );
  }
  return <EnabledNotificationRuntime {...dependencies}>{children}</EnabledNotificationRuntime>;
}

function EnabledNotificationRuntime({
  children,
  api,
  invalidationAdapter,
  reviewDetailsEnabled = process.env.NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS === 'true',
}: NotificationRuntimeProviderProps) {
  const { notificationCredentials } = useAuth();
  const scopedApi = useMemo(
    () => api ?? createScopedNotificationApi(notificationCredentials),
    [api, notificationCredentials],
  );
  const stream = useMemo(
    () => invalidationAdapter ?? createNotificationInvalidationAdapter(notificationCredentials),
    [invalidationAdapter, notificationCredentials],
  );
  const inbox = useNotificationInbox({
    credentialSource: notificationCredentials,
    api: scopedApi,
    invalidationAdapter: stream,
    reviewDetailsEnabled,
  });
  return (
    <NotificationRuntimeContext.Provider value={inbox}>
      {children}
    </NotificationRuntimeContext.Provider>
  );
}

export function useNotificationRuntime(): NotificationInboxController | null {
  return useContext(NotificationRuntimeContext);
}
