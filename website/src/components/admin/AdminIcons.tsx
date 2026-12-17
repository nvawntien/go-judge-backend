const strokeProps = {
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.9,
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
  'aria-hidden': true,
};

export type AdminIconProps = { size?: number };

export const AdminIcon = {
  Dashboard: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <rect x="3" y="3" width="7" height="8" rx="1.5" />
      <rect x="14" y="3" width="7" height="5" rx="1.5" />
      <rect x="14" y="12" width="7" height="9" rx="1.5" />
      <rect x="3" y="15" width="7" height="6" rx="1.5" />
    </svg>
  ),
  Metrics: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M3 3v18h18" />
      <path d="m7 15 4-4 3 3 6-7" />
      <circle cx="20" cy="7" r="1.4" />
    </svg>
  ),
  Problems: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M8 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V5a2 2 0 0 0-2-2h-2" />
      <path d="M9 3h6v4H9zM9 13l-2 2 2 2M15 13l2 2-2 2" />
    </svg>
  ),
  Contests: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M6 9H4.5a2.5 2.5 0 0 1 0-5H6" />
      <path d="M18 9h1.5a2.5 2.5 0 0 0 0-5H18" />
      <path d="M4 22h16" />
      <path d="M10 14.66V17c0 .55-.47.98-.97 1.21C7.85 18.75 7 20.24 7 22" />
      <path d="M14 14.66V17c0 .55.47.98.97 1.21C16.15 18.75 17 20.24 17 22" />
      <path d="M18 2H6v7a6 6 0 0 0 12 0V2Z" />
    </svg>
  ),
  Interview: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <rect x="3" y="4" width="7" height="6" rx="1.5" />
      <rect x="14" y="4" width="7" height="6" rx="1.5" />
      <rect x="8.5" y="14" width="7" height="6" rx="1.5" />
      <path d="M6.5 10v2.5h11V10M12 12.5V14" />
    </svg>
  ),
  Quizzes: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <rect x="4" y="3" width="16" height="18" rx="2" />
      <path d="m8.5 10 2 2 5-4.5" />
      <path d="M8.5 16h7" />
    </svg>
  ),
  Learning: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <circle cx="6" cy="6" r="2.5" />
      <circle cx="18" cy="6" r="2.5" />
      <circle cx="12" cy="18" r="2.5" />
      <path d="M8.5 6h7M7.2 8.2l3.6 7.6M16.8 8.2l-3.6 7.6" />
    </svg>
  ),
  Tags: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M20.5 13.5 13.6 20.4a2 2 0 0 1-2.8 0L3 12.6V4h8.6l8.9 8.9a2 2 0 0 1 0 2.8Z" />
      <circle cx="7.5" cy="7.5" r="1.2" />
    </svg>
  ),
  Discussion: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M21 15a2 2 0 0 1-2 2H8l-5 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
      <path d="M8 9h8M8 13h5" />
    </svg>
  ),
  Submissions: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M9 11 12 14 22 4" />
      <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
    </svg>
  ),
  Users: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
      <circle cx="9" cy="7" r="4" />
      <path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75" />
    </svg>
  ),
  Membership: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="m12 3 2.7 5.5 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.8 1-6.1-4.4-4.3 6.1-.9L12 3Z" />
    </svg>
  ),
  Menu: ({ size = 18 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M4 7h16M4 12h16M4 17h16" />
    </svg>
  ),
  PanelLeft: ({ size = 17 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <rect x="3" y="4" width="18" height="16" rx="2" />
      <path d="M9 4v16" />
    </svg>
  ),
  X: ({ size = 18 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M18 6 6 18M6 6l12 12" />
    </svg>
  ),
  ChevronLeft: ({ size = 16 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="m15 18-6-6 6-6" />
    </svg>
  ),
  Plus: ({ size = 16 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M12 5v14M5 12h14" />
    </svg>
  ),
  Refresh: ({ size = 16 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M21 12a9 9 0 0 1-15.3 6.4L3 16" />
      <path d="M3 21v-5h5" />
      <path d="M3 12A9 9 0 0 1 18.3 5.6L21 8" />
      <path d="M21 3v5h-5" />
    </svg>
  ),
  Rejudge: ({ size = 16 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M4 4v6h6" />
      <path d="M20 20v-6h-6" />
      <path d="M20 9A8 8 0 0 0 6.3 4.7L4 7" />
      <path d="M4 15a8 8 0 0 0 13.7 4.3L20 17" />
    </svg>
  ),
  External: ({ size = 15 }: AdminIconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
      <path d="M15 3h6v6" />
      <path d="M10 14 21 3" />
    </svg>
  ),
};
