'use client';

import type { CSSProperties, ReactNode } from 'react';
import { buttonStyles } from '@/components/ui';
import { difficultyMeta, formatDateTime, languageLabel, verdictMeta } from '@/lib/format';
import type { AdminUser, AdminUserStatus, Difficulty, Role, SubmissionStatus } from '@/lib/types';

export function AdminTableShell({ children }: { children: ReactNode }) {
  return (
    <div className="ac-data-frame" style={{ overflowX: 'auto' }}>
      {children}
    </div>
  );
}

export function DifficultyPill({ value }: { value: Difficulty | string }) {
  const meta = difficultyMeta(value);
  return (
    <span
      style={{
        color: meta.color,
        background: meta.bg,
        borderRadius: 6,
        padding: '2px 8px',
        fontSize: 11,
        fontWeight: 700,
        whiteSpace: 'nowrap',
      }}
    >
      {meta.label}
    </span>
  );
}

export function StatusPill({ status }: { status: SubmissionStatus | string }) {
  const meta = verdictMeta(status);
  return (
    <span
      style={{
        color: meta.color,
        background: meta.bg,
        borderRadius: 6,
        padding: '2px 8px',
        fontSize: 11,
        fontWeight: 700,
        whiteSpace: 'nowrap',
      }}
    >
      {meta.label}
    </span>
  );
}

export function BooleanPill({ value, trueLabel, falseLabel }: { value: boolean; trueLabel: string; falseLabel: string }) {
  return (
    <span
      style={{
        color: value ? 'var(--success)' : 'var(--text3)',
        background: value ? 'var(--success-bg)' : 'var(--surface2)',
        borderRadius: 6,
        padding: '2px 8px',
        fontSize: 11,
        fontWeight: 700,
        whiteSpace: 'nowrap',
      }}
    >
      {value ? trueLabel : falseLabel}
    </span>
  );
}

const USER_STATUS_META: Record<AdminUserStatus, { label: string; color: string; background: string }> = {
  active: { label: 'Active', color: 'var(--success)', background: 'var(--success-bg)' },
  unverified: { label: 'Unverified', color: 'var(--warn)', background: 'var(--warn-bg)' },
  suspended: { label: 'Suspended', color: 'var(--error)', background: 'var(--error-bg)' },
};

export function adminUserStatus(user: Pick<AdminUser, 'is_active' | 'is_suspended'>): AdminUserStatus {
  if (user.is_suspended) return 'suspended';
  return user.is_active ? 'active' : 'unverified';
}

export function AdminUserStatusPill({ user }: { user: Pick<AdminUser, 'is_active' | 'is_suspended'> }) {
  const meta = USER_STATUS_META[adminUserStatus(user)];
  return (
    <span
      style={{
        display: 'inline-flex',
        alignItems: 'center',
        gap: 6,
        color: meta.color,
        background: meta.background,
        borderRadius: 6,
        padding: '2px 8px',
        fontSize: 11,
        fontWeight: 700,
        whiteSpace: 'nowrap',
      }}
    >
      <span aria-hidden="true" style={{ width: 6, height: 6, borderRadius: '50%', background: 'currentColor' }} />
      {meta.label}
    </span>
  );
}

export function RolePill({ role }: { role: Role }) {
  const tone =
    role === 'admin'
      ? { bg: 'var(--accent-soft)', color: 'var(--accent-fg)' }
      : role === 'moderator'
        ? { bg: 'var(--info-bg, rgba(59, 130, 246, 0.14))', color: 'var(--info, #3b82f6)' }
        : { bg: 'var(--surface2)', color: 'var(--text2)' };
  return (
    <span
      style={{
        display: 'inline-flex',
        alignItems: 'center',
        borderRadius: 999,
        padding: '2px 9px',
        background: tone.bg,
        color: tone.color,
        fontSize: 11.5,
        fontWeight: 650,
        textTransform: 'capitalize',
        whiteSpace: 'nowrap',
      }}
    >
      {role}
    </span>
  );
}

export function LanguageText({ code }: { code: string }) {
  return <span style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>{languageLabel(code)}</span>;
}

export function DateText({ value }: { value?: string | Date | null }) {
  if (!value) return <span style={{ color: 'var(--text3)' }}>—</span>;
  return <span style={{ color: 'var(--text2)', fontSize: 12.5, fontVariantNumeric: 'tabular-nums', whiteSpace: 'nowrap' }}>{formatDateTime(value)}</span>;
}

export function AdminPagination({
  page,
  totalPages,
  total,
  onPage,
}: {
  page: number;
  totalPages: number;
  total?: number;
  onPage: (page: number) => void;
}) {
  const canPrev = page > 1;
  const canNext = totalPages > 0 && page < totalPages;
  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10, marginTop: 12 }}>
      <span style={{ color: 'var(--text2)', fontSize: 12.5, fontWeight: 500, fontVariantNumeric: 'tabular-nums' }}>
        Page <strong style={{ color: 'var(--text)', fontWeight: 650 }}>{page}</strong>
        {totalPages > 0 ? ` of ${totalPages}` : ''}
        {typeof total === 'number' ? ` · ${total.toLocaleString()} total` : ''}
      </span>
      <span style={{ display: 'flex', gap: 8 }}>
        <button
          type="button"
          disabled={!canPrev}
          onClick={() => onPage(Math.max(1, page - 1))}
          className="ac-hover-surface2"
          style={{ ...buttonStyles.secondary(34), opacity: canPrev ? 1 : 0.45 }}
        >
          Previous
        </button>
        <button
          type="button"
          disabled={!canNext}
          onClick={() => onPage(page + 1)}
          className="ac-hover-surface2"
          style={{ ...buttonStyles.secondary(34), opacity: canNext ? 1 : 0.45 }}
        >
          Next
        </button>
      </span>
    </div>
  );
}

export const adminTh: CSSProperties = {
  padding: '10px 14px',
  color: 'var(--text3)',
  background: 'var(--surface2)',
  fontSize: 11,
  fontWeight: 700,
  textAlign: 'left',
  textTransform: 'uppercase',
  letterSpacing: '0.04em',
  borderBottom: '1px solid var(--border)',
  whiteSpace: 'nowrap',
};

export const adminTd: CSSProperties = {
  padding: '11px 14px',
  borderBottom: '1px solid var(--border)',
  verticalAlign: 'middle',
  fontSize: 13.5,
  fontVariantNumeric: 'tabular-nums',
};
