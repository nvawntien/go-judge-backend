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
  if (state === 'loading') return <p role="status">Loading the review queue…</p>;
  if (state === 'unavailable') {
    return <ErrorState title="Review queue unavailable" onRetry={onRetry} />;
  }
  return (
    <section aria-label="Quiz review queue">
      {rows.length === 0 ? (
        <EmptyState title="No Quiz reviews in this view" />
      ) : (
        <ul style={{ listStyle: 'none', padding: 0, display: 'grid', gap: 'var(--space-3)' }}>
          {rows.map((row) => (
            <li
              key={row.id}
              className="ac-panel ac-panel-section"
              style={{ overflowWrap: 'anywhere' }}
            >
              <p>
                {row.status} · {row.claim}
              </p>
              <p>
                Review <code>{row.id}</code>
              </p>
              <p>
                Revision <code>{row.revisionId}</code>
              </p>
              <button
                className="ac-button ac-button-secondary"
                type="button"
                aria-current={selectedId === row.id ? 'true' : undefined}
                onClick={() => onSelect(row.id)}
              >
                Inspect Quiz
              </button>
            </li>
          ))}
        </ul>
      )}
      {(previous || next) && (
        <nav
          aria-label="Review queue pages"
          style={{ display: 'flex', flexWrap: 'wrap', gap: 'var(--space-2)' }}
        >
          <button
            className="ac-button ac-button-secondary"
            type="button"
            disabled={!previous}
            onClick={previous}
          >
            Previous page
          </button>
          <button
            className="ac-button ac-button-secondary"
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
