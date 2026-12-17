'use client';

import type { CSSProperties, ReactNode } from 'react';
import { Header } from './Header';
import {
  NotificationRuntimeProvider,
  type NotificationRuntimeProviderProps,
} from '@/features/notifications/runtime';

/**
 * Unified horizontal learner & public shell.
 * `classic` and `workspace` render the cohesive horizontal top navigation bar (zero persistent vertical sidebar).
 * `focus` renders the compact focus header for Coding Workspace, Contest Arena, and System Design Studio.
 * Vertical sidebar navigation is reserved exclusively for `/admin/**` via `AdminShell`.
 */
export function AppShell({
  children,
  maxWidth = 1320,
  flush = false,
  layout = 'workspace',
  style,
  notificationRuntime,
  membershipCheckEnabled,
}: {
  children?: ReactNode;
  maxWidth?: number;
  flush?: boolean;
  layout?: 'classic' | 'workspace' | 'focus';
  style?: CSSProperties;
  notificationRuntime?: Omit<NotificationRuntimeProviderProps, 'children'>;
  membershipCheckEnabled?: boolean;
}) {
  const focus = layout === 'focus';
  const checkMembership = membershipCheckEnabled ?? notificationRuntime === undefined;

  return (
    <NotificationRuntimeProvider {...notificationRuntime}>
      <div className="ac-app-shell">
        <Header
          variant={focus ? 'focus' : 'classic'}
          membershipCheckEnabled={checkMembership}
        />
        {flush ? (
          children
        ) : (
          <main id="ac-main-content" className="ac-page-main" style={{ maxWidth, ...style }}>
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
