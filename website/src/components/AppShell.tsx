'use client';

import type { CSSProperties, ReactNode } from 'react';
import { Header } from './Header';
import {
  NotificationRuntimeProvider,
  type NotificationRuntimeProviderProps,
} from '@/features/notifications/runtime';

/**
 * Every screen except the auth page renders inside the sticky header shell.
 * `flush` is for the workspace, which manages its own full-height layout.
 */
export function AppShell({
  children,
  maxWidth = 1240,
  flush = false,
  layout = 'workspace',
  style,
  notificationRuntime,
}: {
  children?: ReactNode;
  maxWidth?: number;
  flush?: boolean;
  /** `workspace` renders the sidebar layout family; `focus` uses the compact focus header; `classic` keeps the top-navigation shell. */
  layout?: 'classic' | 'workspace' | 'focus';
  style?: CSSProperties;
  notificationRuntime?: Omit<NotificationRuntimeProviderProps, 'children'>;
}) {
  if (layout === 'workspace') {
    return (
      <NotificationRuntimeProvider {...notificationRuntime}>
        <div className="ac-workspace-shell">
          <Header variant="workspace" />
          <main className="ac-workspace-main" style={{ maxWidth, ...style }}>
            {children}
          </main>
        </div>
      </NotificationRuntimeProvider>
    );
  }
  return (
    <NotificationRuntimeProvider {...notificationRuntime}>
      <div className="ac-app-shell">
        <Header variant={layout === 'focus' ? 'focus' : 'classic'} />
        {flush ? (
          children
        ) : (
          <main className="ac-page-main" style={{ maxWidth, ...style }}>
            {children}
          </main>
        )}
      </div>
    </NotificationRuntimeProvider>
  );
}

export function PageHeading({
  title,
  subtitle,
  actions,
}: {
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="ac-page-header">
      <div className="ac-page-header-copy">
        <h1 className="ac-page-title">{title}</h1>
        {subtitle && <p className="ac-page-subtitle">{subtitle}</p>}
      </div>
      {actions}
    </div>
  );
}
