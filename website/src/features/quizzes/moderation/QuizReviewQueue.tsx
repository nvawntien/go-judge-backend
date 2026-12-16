'use client';

import { StatusBadge, type StatusTone } from '@/components/primitives';
import { EmptyState, ErrorState } from '@/components/ui';
import { timeAgo } from '@/lib/format';

export type QueueRow = {
  id: string;
  revisionId: string;
  status: string;
  claim: string;
  claimStatus?: 'unclaimed' | 'mine' | 'other';
  pendingAt?: string;
  questionPreview?: string;
  previewLoading?: boolean;
};

function claimTone(claimStatus?: QueueRow['claimStatus'], claim?: string): StatusTone {
  if (claimStatus === 'mine' || claim === 'Claimed by you') return 'brand';
  if (claimStatus === 'other' || claim === 'Claimed by another moderator') return 'warning';
  return 'info';
}

export function QuizReviewQueue({
  rows,
  state,
  selectedId,
  previous,
  next,
  onSelect,
  onRetry,
}: {
  rows: readonly QueueRow[];
  state: 'loading' | 'ready' | 'unavailable';
  selectedId?: string;
  previous?: () => void;
  next?: () => void;
  onSelect: (id: string) => void;
  onRetry: () => void;
}) {
  if (state === 'loading')
    return (
      <div
        role="status"
        style={{
          padding: 20,
          borderRadius: 12,
          border: '1px solid var(--border)',
          background: 'var(--surface)',
          fontSize: 13.5,
          color: 'var(--text2)',
        }}
      >
        Loading the review queue…
      </div>
    );
  if (state === 'unavailable') {
    return <ErrorState title="Review queue unavailable" onRetry={onRetry} />;
  }
  return (
    <section aria-label="Quiz review queue" style={{ display: 'grid', gap: 12, alignContent: 'start' }}>
      {rows.length === 0 ? (
        <EmptyState title="No Quiz reviews in this view" />
      ) : (
        <ul style={{ listStyle: 'none', padding: 0, margin: 0, display: 'grid', gap: 8 }}>
          {rows.map((row) => {
            const selected = selectedId === row.id;
            return (
              <li
                key={row.id}
                onClick={() => onSelect(row.id)}
                style={{
                  padding: '13px 15px',
                  borderRadius: 10,
                  border: `1px solid ${selected ? 'var(--accent)' : 'var(--border)'}`,
                  background: selected ? 'var(--accent-soft)' : 'var(--surface)',
                  boxShadow: selected ? '0 0 0 1px var(--accent-soft2)' : 'none',
                  cursor: 'pointer',
                  overflowWrap: 'anywhere',
                  display: 'grid',
                  gap: 8,
                  transition: 'border-color 0.14s ease, background 0.14s ease',
                }}
              >
                <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                  <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 6 }}>
                    <StatusBadge tone={row.status === 'Pending' ? 'neutral' : 'info'} dot={row.status === 'Pending'}>
                      {row.status}
                    </StatusBadge>
                    <StatusBadge tone={claimTone(row.claimStatus, row.claim)}>
                      {row.claim}
                    </StatusBadge>
                  </div>
                  {row.pendingAt && (
                    <span style={{ fontSize: 11.5, color: 'var(--text3)', fontVariantNumeric: 'tabular-nums' }}>
                      {timeAgo(row.pendingAt)}
                    </span>
                  )}
                </div>

                <div style={{ minWidth: 0 }}>
                  {row.questionPreview ? (
                    <p
                      style={{
                        margin: 0,
                        fontSize: 13.5,
                        fontWeight: 650,
                        lineHeight: 1.42,
                        color: 'var(--text)',
                        display: '-webkit-box',
                        WebkitLineClamp: 2,
                        WebkitBoxOrient: 'vertical',
                        overflow: 'hidden',
                      }}
                    >
                      {row.questionPreview}
                    </p>
                  ) : (
                    <p
                      style={{
                        margin: 0,
                        fontSize: 13,
                        fontWeight: 560,
                        color: 'var(--text2)',
                      }}
                    >
                      {row.previewLoading ? 'Loading submitted question…' : 'Multiple-choice quiz revision'}
                    </p>
                  )}
                </div>

                <div
                  style={{
                    display: 'flex',
                    flexWrap: 'wrap',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 8,
                    paddingTop: 6,
                    borderTop: '1px solid var(--border)',
                  }}
                >
                  <div style={{ display: 'grid', gap: 2, minWidth: 0, fontSize: 10.5, color: 'var(--text3)', lineHeight: 1.35 }}>
                    <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      Review <code style={{ fontFamily: 'var(--font-mono)' }}>{row.id}</code>
                    </span>
                    <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      Revision <code style={{ fontFamily: 'var(--font-mono)' }}>{row.revisionId}</code>
                    </span>
                  </div>
                  <button
                    className={
                      selected
                        ? 'ac-button ac-button-primary ac-button-sm'
                        : 'ac-button ac-button-secondary ac-button-sm'
                    }
                    type="button"
                    aria-current={selected ? 'true' : undefined}
                    onClick={(event) => {
                      event.stopPropagation();
                      onSelect(row.id);
                    }}
                    style={{ flexShrink: 0 }}
                  >
                    Inspect Quiz
                  </button>
                </div>
              </li>
            );
          })}
        </ul>
      )}
      {(previous || next) && (
        <nav
          aria-label="Review queue pages"
          style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: 8 }}
        >
          <button
            className="ac-button ac-button-secondary ac-button-sm"
            type="button"
            disabled={!previous}
            onClick={previous}
          >
            Previous page
          </button>
          <button
            className="ac-button ac-button-secondary ac-button-sm"
            type="button"
            disabled={!next}
            onClick={next}
          >
            Next page
          </button>
        </nav>
      )}
    </section>
  );
}
