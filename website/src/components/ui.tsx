'use client';

import type { CSSProperties, ReactNode } from 'react';

/* ------------------------------------------------------------------ logo */

export function Logo({ size = 26 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 26 26" fill="none" aria-hidden="true">
      <path
        d="M4 20 L10 6 L16 16 L22 4"
        stroke="var(--accent)"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
        fill="none"
      />
      <circle cx="4" cy="20" r="2.4" fill="var(--accent)" />
      <circle cx="10" cy="6" r="2.4" fill="var(--accent)" />
      <circle cx="16" cy="16" r="2.4" fill="var(--accent)" />
      <circle cx="22" cy="4" r="2.4" fill="var(--accent-fg)" opacity="0.55" />
    </svg>
  );
}

export function Wordmark({ fontSize = 17 }: { fontSize?: number }) {
  return (
    <span style={{ fontSize, fontWeight: 650, letterSpacing: '-0.02em' }}>
      Astra
      <span style={{ fontFamily: 'var(--font-mono)', fontWeight: 600, color: 'var(--accent-fg)' }}>
        Code
      </span>
    </span>
  );
}

/* ---------------------------------------------------------- code-path svg */

/**
 * AstraCode's signature motif: thin line, small nodes, read left to right like
 * execution through test cases. Filled nodes are progress, hollow ones ahead.
 */
export function CodePath({
  total = 5,
  done = 3,
  width = 72,
  height = 36,
  dashed = false,
}: {
  total?: number;
  done?: number;
  width?: number;
  height?: number;
  dashed?: boolean;
}) {
  const nodes = Array.from({ length: total }, (_, i) => i);
  const step = total > 1 ? (width - 12) / (total - 1) : 0;
  const y = height / 2;

  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} aria-hidden="true">
      <path
        d={`M6 ${y} H${width - 6}`}
        stroke={dashed ? 'var(--border2)' : 'var(--accent-soft2)'}
        strokeWidth="1.6"
        fill="none"
        strokeDasharray={dashed ? '3 4' : undefined}
      />
      {nodes.map((i) => (
        <circle
          key={i}
          cx={6 + i * step}
          cy={y}
          r="3.5"
          fill={i < done ? 'var(--accent)' : 'var(--surface3)'}
          stroke={i < done ? 'none' : 'var(--border2)'}
        />
      ))}
    </svg>
  );
}

/* ------------------------------------------------------------- skeletons */

export function SkeletonBar({
  width = '100%',
  height = 12,
  radius = 6,
  style,
}: {
  width?: number | string;
  height?: number;
  radius?: number;
  style?: CSSProperties;
}) {
  return (
    <span
      className="ac-skeleton"
      style={{ display: 'block', width, height, borderRadius: radius, ...style }}
    />
  );
}

/* ------------------------------------------------------------ empty/error */

export function EmptyState({
  title,
  description,
  action,
  nodes = 4,
  done = 0,
}: {
  title: string;
  description?: ReactNode;
  action?: ReactNode;
  nodes?: number;
  done?: number;
}) {
  return (
    <div className="ac-state">
      <div style={{ marginBottom: 10, opacity: 0.68, display: 'flex', justifyContent: 'center' }}>
        <CodePath total={nodes} done={done} width={72} height={36} dashed />
      </div>
      <p className="ac-state-title">{title}</p>
      {description && <p className="ac-state-description">{description}</p>}
      {action && <div className="ac-state-action">{action}</div>}
    </div>
  );
}

export function ErrorState({
  title,
  detail,
  onRetry,
}: {
  title: string;
  detail?: string;
  onRetry?: () => void;
}) {
  return (
    <div role="alert" className="ac-state" style={{ animation: 'acFadeUp .2s ease' }}>
      <span
        aria-hidden="true"
        style={{
          display: 'inline-flex',
          width: 36,
          height: 36,
          borderRadius: '50%',
          background: 'var(--error-bg)',
          color: 'var(--error)',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: 16,
          fontWeight: 700,
          marginBottom: 10,
        }}
      >
        !
      </span>
      <p className="ac-state-title">{title}</p>
      {detail && <p className="ac-state-description">{detail}</p>}
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="ac-button ac-button-primary ac-state-action"
        >
          Retry
        </button>
      )}
    </div>
  );
}

/* -------------------------------------------------------------- fragments */

export function Card({
  children,
  label,
  padding = 20,
  style,
}: {
  children: ReactNode;
  label?: string;
  padding?: number | string;
  style?: CSSProperties;
}) {
  return (
    <section
      aria-label={label}
      className="ac-panel"
      style={{
        padding,
        ...style,
      }}
    >
      {children}
    </section>
  );
}

export function DifficultyBadge({
  label,
  color,
  bg,
  small = false,
}: {
  label: string;
  color: string;
  bg: string;
  small?: boolean;
}) {
  return (
    <span
      style={{
        fontSize: small ? 11 : 11.5,
        fontWeight: 600,
        color,
        background: bg,
        borderRadius: 6,
        padding: small ? '1px 7px' : '2px 8px',
        whiteSpace: 'nowrap',
      }}
    >
      {label}
    </span>
  );
}

export function Spinner({ size = 14, color = 'var(--accent)' }: { size?: number; color?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke={color}
      strokeWidth="2.4"
      strokeLinecap="round"
      aria-hidden="true"
      style={{ animation: 'acSpin .9s linear infinite' }}
    >
      <path d="M21 12a9 9 0 1 1-6.2-8.56" />
    </svg>
  );
}

/** Primary / secondary / ghost button styles as plain objects. */
export const buttonStyles = {
  primary: (height = 38): CSSProperties => ({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 7,
    height,
    boxSizing: 'border-box',
    padding: '0 16px',
    border: 'none',
    borderRadius: 'var(--radius-md)',
    background: 'var(--accent)',
    color: 'var(--accent-ink)',
    fontSize: 13,
    fontWeight: 600,
    lineHeight: 1,
    textAlign: 'center',
    textDecoration: 'none',
    whiteSpace: 'nowrap',
    cursor: 'pointer',
    transition: 'background-color .15s, border-color .15s, color .15s',
  }),
  secondary: (height = 38): CSSProperties => ({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 7,
    height,
    boxSizing: 'border-box',
    padding: '0 16px',
    border: '1px solid var(--border2)',
    borderRadius: 'var(--radius-md)',
    background: 'var(--surface)',
    color: 'var(--text)',
    fontSize: 13,
    fontWeight: 600,
    lineHeight: 1,
    textAlign: 'center',
    textDecoration: 'none',
    whiteSpace: 'nowrap',
    cursor: 'pointer',
  }),
  ghost: (height = 38): CSSProperties => ({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 7,
    height,
    boxSizing: 'border-box',
    padding: '0 16px',
    border: 'none',
    borderRadius: 'var(--radius-md)',
    background: 'none',
    color: 'var(--accent-fg)',
    fontSize: 13,
    fontWeight: 600,
    lineHeight: 1,
    textAlign: 'center',
    textDecoration: 'none',
    whiteSpace: 'nowrap',
    cursor: 'pointer',
  }),
  iconButton: (size = 36): CSSProperties => ({
    width: size,
    height: size,
    padding: 0,
    boxSizing: 'border-box',
    flexShrink: 0,
    borderRadius: 'var(--radius-md)',
    border: '1px solid var(--border)',
    background: 'var(--surface)',
    color: 'var(--text2)',
    cursor: 'pointer',
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
  }),
};

/* ------------------------------------------------------------------ icons */

const strokeProps = {
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 2,
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
  'aria-hidden': true,
};

export const Icon = {
  Search: ({ size = 15, color = 'currentColor' }: { size?: number; color?: string }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps} stroke={color}>
      <circle cx="11" cy="11" r="7" />
      <path d="m20 20-3.4-3.4" />
    </svg>
  ),
  Sun: ({ size = 16 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
    </svg>
  ),
  Moon: ({ size = 16 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8Z" />
    </svg>
  ),
  Bell: ({ size = 16 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
      <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
    </svg>
  ),
  Chevron: ({ size = 12, color = 'currentColor' }: { size?: number; color?: string }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps} stroke={color} strokeWidth={2.4}>
      <path d="m6 9 6 6 6-6" />
    </svg>
  ),
  Menu: ({ size = 18 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M4 7h16M4 12h16M4 17h16" />
    </svg>
  ),
  Link: ({ size = 13 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
      <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
    </svg>
  ),
  Copy: ({ size = 13 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <rect x="9" y="9" width="11" height="11" rx="2" />
      <path d="M15 9V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h3" />
    </svg>
  ),
  Bookmark: ({ size = 13, filled = false }: { size?: number; filled?: boolean }) => (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill={filled ? 'currentColor' : 'none'}
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z" />
    </svg>
  ),
  Dots: ({ size = 13 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <circle cx="5" cy="12" r="1.8" />
      <circle cx="12" cy="12" r="1.8" />
      <circle cx="19" cy="12" r="1.8" />
    </svg>
  ),
  Gear: ({ size = 14 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M12.2 2h-.4a2 2 0 0 0-2 2v.2a2 2 0 0 1-1 1.7l-.4.3a2 2 0 0 1-2 0l-.2-.1a2 2 0 0 0-2.7.7l-.2.4a2 2 0 0 0 .7 2.7l.2.1a2 2 0 0 1 1 1.8v.6a2 2 0 0 1-1 1.8l-.2.1a2 2 0 0 0-.7 2.7l.2.4a2 2 0 0 0 2.7.7l.2-.1a2 2 0 0 1 2 0l.4.3a2 2 0 0 1 1 1.7v.2a2 2 0 0 0 2 2h.4a2 2 0 0 0 2-2v-.2a2 2 0 0 1 1-1.7l.4-.3a2 2 0 0 1 2 0l.2.1a2 2 0 0 0 2.7-.7l.2-.4a2 2 0 0 0-.7-2.7l-.2-.1a2 2 0 0 1-1-1.8v-.6a2 2 0 0 1 1-1.8l.2-.1a2 2 0 0 0 .7-2.7l-.2-.4a2 2 0 0 0-2.7-.7l-.2.1a2 2 0 0 1-2 0l-.4-.3a2 2 0 0 1-1-1.7V4a2 2 0 0 0-2-2Z" />
      <circle cx="12" cy="12" r="3" />
    </svg>
  ),
  Reset: ({ size = 14 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" />
      <path d="M3 3v5h5" />
    </svg>
  ),
  Expand: ({ size = 14 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M8 3H5a2 2 0 0 0-2 2v3M21 8V5a2 2 0 0 0-2-2h-3M3 16v3a2 2 0 0 0 2 2h3M16 21h3a2 2 0 0 0 2-2v-3" />
    </svg>
  ),
  Collapse: ({ size = 14 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M8 3v3a2 2 0 0 1-2 2H3M21 8h-3a2 2 0 0 1-2-2V3M3 16h3a2 2 0 0 1 2 2v3M16 21v-3a2 2 0 0 1 2-2h3" />
    </svg>
  ),
  Play: ({ size = 11 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <path d="M8 5v14l11-7z" />
    </svg>
  ),
  Eye: ({ size = 15 }: { size?: number }) => (
    <svg width={size} height={size} viewBox="0 0 24 24" {...strokeProps}>
      <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z" />
      <circle cx="12" cy="12" r="3" />
    </svg>
  ),
  ...navIcons(),
};

/* Product-level glyphs (navigation, learning states, verdicts).
   Path geometry follows Lucide (ISC). Stroke 1.75 keeps them quieter than the legacy 2px set. */
type GlyphProps = { size?: number };
function glyph(children: React.ReactNode, defaultSize = 18) {
  const Component = ({ size = defaultSize }: GlyphProps) => (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      {...strokeProps}
      strokeWidth={1.75}
    >
      {children}
    </svg>
  );
  return Component;
}
function navIcons() {
  return {
    Home: glyph(
      <>
        <path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
        <path d="M9 22V12h6v10" />
      </>,
    ),
    Route: glyph(
      <>
        <circle cx="6" cy="19" r="3" />
        <path d="M9 19h8.5a3.5 3.5 0 0 0 0-7h-11a3.5 3.5 0 0 1 0-7H15" />
        <circle cx="18" cy="5" r="3" />
      </>,
    ),
    Code: glyph(
      <>
        <path d="m16 18 6-6-6-6" />
        <path d="m8 6-6 6 6 6" />
      </>,
    ),
    Trophy: glyph(
      <>
        <path d="M6 9H4.5a2.5 2.5 0 0 1 0-5H6" />
        <path d="M18 9h1.5a2.5 2.5 0 0 0 0-5H18" />
        <path d="M4 22h16" />
        <path d="M10 14.66V17c0 .55-.47.98-.97 1.21C7.85 18.75 7 20.24 7 22" />
        <path d="M14 14.66V17c0 .55.47.98.97 1.21C16.15 18.75 17 20.24 17 22" />
        <path d="M18 2H6v7a6 6 0 0 0 12 0V2Z" />
      </>,
    ),
    BarChart: glyph(
      <>
        <path d="M3 3v18h18" />
        <path d="M18 17V9" />
        <path d="M13 17V5" />
        <path d="M8 17v-3" />
      </>,
    ),
    Messages: glyph(
      <>
        <path d="M14 9a2 2 0 0 1-2 2H6l-4 4V4a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2z" />
        <path d="M18 9h2a2 2 0 0 1 2 2v11l-4-4h-6a2 2 0 0 1-2-2v-1" />
      </>,
    ),
    History: glyph(
      <>
        <path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" />
        <path d="M3 3v5h5" />
        <path d="M12 7v5l4 2" />
      </>,
    ),
    BookOpen: glyph(
      <>
        <path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z" />
        <path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z" />
      </>,
    ),
    ListChecks: glyph(
      <>
        <path d="m3 17 2 2 4-4" />
        <path d="m3 7 2 2 4-4" />
        <path d="M13 6h8M13 12h8M13 18h8" />
      </>,
    ),
    Lock: glyph(
      <>
        <rect width="18" height="11" x="3" y="11" rx="2" />
        <path d="M7 11V7a5 5 0 0 1 10 0v4" />
      </>,
    ),
    Check: glyph(<path d="M20 6 9 17l-5-5" />),
    Flame: glyph(
      <path d="M8.5 14.5A2.5 2.5 0 0 0 11 12c0-1.38-.5-2-1-3-1.07-2.14-.22-4.05 2-6 .5 2.5 2 4.9 4 6.5 2 1.6 3 3.5 3 5.5a7 7 0 1 1-14 0c0-1.15.43-2.29 1-3a2.5 2.5 0 0 0 2.5 2.5z" />,
    ),
    Zap: glyph(<path d="M13 2 3 14h9l-1 8 10-12h-9z" />),
    ChevronLeft: glyph(<path d="m15 18-6-6 6-6" />),
    ChevronRight: glyph(<path d="m9 18 6-6-6-6" />),
    ArrowRight: glyph(
      <>
        <path d="M5 12h14" />
        <path d="m12 5 7 7-7 7" />
      </>,
    ),
    PanelLeft: glyph(
      <>
        <rect width="18" height="18" x="3" y="3" rx="2" />
        <path d="M9 3v18" />
      </>,
    ),
    X: glyph(<path d="M18 6 6 18M6 6l12 12" />),
    Send: glyph(
      <>
        <path d="m22 2-7 20-4-9-9-4Z" />
        <path d="M22 2 11 13" />
      </>,
    ),
    Calendar: glyph(
      <>
        <rect width="18" height="18" x="3" y="4" rx="2" />
        <path d="M16 2v4M8 2v4M3 10h18" />
      </>,
    ),
    Clock: glyph(
      <>
        <circle cx="12" cy="12" r="10" />
        <path d="M12 6v6l4 2" />
      </>,
    ),
    Shield: glyph(
      <path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" />,
    ),
    PenSquare: glyph(
      <>
        <path d="M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7" />
        <path d="M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z" />
      </>,
    ),
    Gem: glyph(
      <>
        <path d="M6 3h12l4 6-10 13L2 9Z" />
        <path d="M11 3 8 9l4 13 4-13-3-6" />
        <path d="M2 9h20" />
      </>,
    ),
    Alert: glyph(
      <>
        <path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3" />
        <path d="M12 9v4M12 17h.01" />
      </>,
    ),
  };
}

export {
  ActionMenu,
  Avatar,
  CopyableId,
  FilterToolbar,
  MetricCard,
  Modal,
  Pagination,
  SearchInput,
  SegmentedControl,
  Select,
  StatusBadge,
  TrackSelect,
  formatTrackLabel,
  type ActionMenuItem,
  type BadgeTone,
  type SegmentedOption,
  type SelectOption,
  type SelectProps,
  type TrackFilterValue,
} from './primitives';
