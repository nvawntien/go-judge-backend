import type { Problem } from '@/lib/types';

export interface CatalogSolvedSummary {
  primaryLabel: string;
  secondaryLabel: string;
  ringRatio: number;
}

export function computeCatalogSolvedSummary({
  problems,
  total,
  page,
  hasServerScopeFilters,
  solvedIds,
  truncated,
}: {
  problems: readonly Pick<Problem, 'id'>[];
  total: number;
  page: number;
  hasServerScopeFilters: boolean;
  solvedIds: ReadonlySet<number>;
  truncated: boolean;
}): CatalogSolvedSummary {
  const solvedOnPage = problems.reduce(
    (acc, item) => (solvedIds.has(item.id) ? acc + 1 : acc),
    0,
  );
  if (truncated) {
    return {
      primaryLabel: `${solvedIds.size}+ solved`,
      secondaryLabel: 'Sampled from latest 1,000 submissions',
      ringRatio: 0,
    };
  }
  const exactCatalogCoverage =
    !hasServerScopeFilters && page === 1 && total >= 0 && problems.length === total;
  if (exactCatalogCoverage) {
    const ratio = total > 0 ? solvedOnPage / total : 0;
    return {
      primaryLabel: `${solvedOnPage} / ${total} solved`,
      secondaryLabel: `${total > 0 ? Math.round(ratio * 100) : 0}% catalog mastery`,
      ringRatio: ratio,
    };
  }
  const pageRatio = problems.length > 0 ? solvedOnPage / problems.length : 0;
  return {
    primaryLabel: `${solvedOnPage} / ${problems.length} solved on page`,
    secondaryLabel: `${solvedIds.size} solved overall`,
    ringRatio: pageRatio,
  };
}
