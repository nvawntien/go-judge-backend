'use client';

import { EmptyState, ErrorState } from '@/components/ui';

type QueueRow = {
  id: string;
  revisionId: string;
  status: string;
  claim: string;
};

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
      <p role="status" style={{ fontSize: 13.5, color: 'var(--text2)' }}>
        Loading the review queue…
      </p>
    );
  if (state === 'unavailable') {
    return <ErrorState title="Review queue unavailable" onRetry={onRetry} />;
  }
  return (
    <section aria-label="Quiz review queue" style={{ display: 'grid', gap: 14 }}>
      {rows.length === 0 ? (
        <EmptyState title="No Quiz reviews in this view" />
      ) : (
        <ul style={{ listStyle: 'none', padding: 0, margin: 0, display: 'grid', gap: 10 }}>
          {rows.map((row) => {
            const selected = selectedId === row.id;
            return (
              <li
                key={row.id}
                className="ac-panel"
                style={{
                  padding: '14px 16px',
                  overflowWrap: 'anywhere',
                  display: 'flex',
                  flexWrap: 'wrap',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 14,
                  borderColor: selected ? 'var(--accent)' : undefined,
                  background: selected ? 'var(--accent-soft)' : undefined,
                }}
              >
                <div style={{ display: 'grid', gap: 4, minWidth: 220, flex: 1 }}>
                  <p
                    style={{
                      margin: 0,
                      fontFamily: 'var(--font-mono)',
                      fontSize: 11.5,
                      fontWeight: 700,
                      color: 'var(--accent-fg)',
                    }}
                  >
                    {row.status} · {row.claim}
                  </p>
                  <p style={{ margin: 0, fontSize: 12.5, color: 'var(--text2)' }}>
                    Review <code style={{ fontFamily: 'var(--font-mono)' }}>{row.id}</code>
                  </p>
                  <p style={{ margin: 0, fontSize: 12.5, color: 'var(--text3)' }}>
                    Revision{' '}
                    <code style={{ fontFamily: 'var(--font-mono)' }}>{row.revisionId}</code>
                  </p>
                </div>
                <button
                  className={
                    selected
                      ? 'ac-button ac-button-primary ac-button-sm'
                      : 'ac-button ac-button-secondary ac-button-sm'
                  }
                  type="button"
                  aria-current={selected ? 'true' : undefined}
                  onClick={() => onSelect(row.id)}
                >
                  Inspect Quiz
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {(previous || next) && (
        <nav
          aria-label="Review queue pages"
          style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}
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
