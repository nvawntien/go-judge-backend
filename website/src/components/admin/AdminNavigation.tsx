'use client';

import type { ReactNode } from 'react';
import type { Role } from '@/lib/types';
import { AdminIcon } from './AdminIcons';

export type AdminNavSection = 'Overview' | 'Authoring & Review' | 'Operations';

export type AdminNavItem = {
  label: string;
  href: string;
  icon: ReactNode;
  minRole: Role;
  readiness: 'available' | 'partial' | 'unavailable';
  section: AdminNavSection;
};

export const ADMIN_CONSOLE_MIN_ROLE: Role = 'moderator';

export const ADMIN_NAV_ITEMS: AdminNavItem[] = [
  { label: 'Overview', href: '/admin', icon: <AdminIcon.Dashboard />, minRole: 'moderator', readiness: 'available', section: 'Overview' },
  ...(process.env.NEXT_PUBLIC_ADMIN_DASHBOARD === 'true'
    ? [
        {
          label: 'Business metrics',
          href: '/admin/dashboard',
          icon: <AdminIcon.Metrics />,
          minRole: 'admin',
          readiness: 'available',
          section: 'Overview',
        } satisfies AdminNavItem,
      ]
    : []),
  { label: 'Problems', href: '/admin/problems', icon: <AdminIcon.Problems />, minRole: 'moderator', readiness: 'available', section: 'Authoring & Review' },
  { label: 'Contests', href: '/admin/contests', icon: <AdminIcon.Contests />, minRole: 'admin', readiness: 'available', section: 'Authoring & Review' },
  ...(process.env.NEXT_PUBLIC_CODING_REFERENCE === 'true'
    ? [
        {
          label: 'Interview reviews',
          href: '/admin/interview-reviews',
          icon: <AdminIcon.Interview />,
          minRole: 'moderator',
          readiness: 'available',
          section: 'Authoring & Review',
        } satisfies AdminNavItem,
      ]
    : []),
  { label: 'Quiz reviews', href: '/admin/quiz-reviews', icon: <AdminIcon.Quizzes />, minRole: 'moderator', readiness: 'available', section: 'Authoring & Review' },
  { label: 'Learning', href: '/admin/learning', icon: <AdminIcon.Learning />, minRole: 'moderator', readiness: 'available', section: 'Authoring & Review' },
  { label: 'Tags', href: '/admin/tags', icon: <AdminIcon.Tags />, minRole: 'moderator', readiness: 'available', section: 'Authoring & Review' },
  { label: 'Discussion', href: '/admin/discussion', icon: <AdminIcon.Discussion />, minRole: 'moderator', readiness: 'available', section: 'Operations' },
  {
    label: 'Submissions',
    href: '/admin/submissions',
    icon: <AdminIcon.Submissions />,
    minRole: 'moderator',
    readiness: 'available',
    section: 'Operations',
  },
  { label: 'Users', href: '/admin/users', icon: <AdminIcon.Users />, minRole: 'admin', readiness: 'available', section: 'Operations' },
  { label: 'Membership', href: '/admin/membership', icon: <AdminIcon.Membership />, minRole: 'admin', readiness: 'available', section: 'Operations' },
];

export function isAdminRouteActive(pathname: string, href: string) {
  if (href === '/admin') return pathname === '/admin';
  return pathname === href || pathname.startsWith(`${href}/`);
}

export function adminNavItemForPath(pathname: string) {
  return ADMIN_NAV_ITEMS
    .filter((item) => isAdminRouteActive(pathname, item.href))
    .sort((left, right) => right.href.length - left.href.length)[0];
}

export function adminPageTitle(pathname: string) {
  if (pathname === '/admin') return 'Overview';
  if (pathname.startsWith('/admin/interview-reviews')) return 'Interview reviews';
  if (pathname.startsWith('/admin/discussion')) return 'Discussion';
  if (pathname.startsWith('/admin/quiz-reviews')) return 'Quiz reviews';
  if (pathname.startsWith('/admin/learning/new')) return 'New roadmap';
  if (pathname.startsWith('/admin/learning/edit/')) return 'Edit roadmap';
  if (pathname.startsWith('/admin/learning')) return 'Learning authoring';
  if (pathname.startsWith('/admin/contests/new')) return 'New contest';
  if (pathname.startsWith('/admin/contests/')) return 'Contest management';
  if (pathname.startsWith('/admin/contests')) return 'Contests';
  if (pathname.startsWith('/admin/problems/new')) return 'New problem';
  if (pathname.startsWith('/admin/problems/')) return 'Problem detail';
  if (pathname.startsWith('/admin/problems')) return 'Problems';
  if (pathname.startsWith('/admin/tags')) return 'Tags';
  if (pathname.startsWith('/admin/submissions/')) return 'Submission detail';
  if (pathname.startsWith('/admin/submissions')) return 'Submissions';
  if (pathname.startsWith('/admin/users/')) return 'User detail';
  if (pathname.startsWith('/admin/users')) return 'Users';
  if (pathname === '/admin/dashboard') return 'Business metrics';
  if (pathname.startsWith('/admin/membership')) return 'Membership';
  return 'Admin';
}
