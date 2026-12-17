'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import {
  Avatar,
  EmptyState,
  ErrorState,
  Icon,
  SegmentedControl,
  SkeletonBar,
  StatusBadge,
} from '@/components/ui';
import { CredentialScopeInvalidation, apiRequest } from '@/lib/api';
import { formatDate, ratingTier } from '@/lib/format';
import { contestApi } from './api';
import { Countdown } from './Countdown';
import { contestDate, contestError, contestStateLabel } from './presentation';
import { ratingApi, signedDelta, type RatingHistory } from './ratings/api';
import type { Contest, ContestPage } from './types';
import styles from './Contests.module.css';

const CARD_THEMES = ['coral', 'gold', 'navy'] as const;

function AstraTrophyArtwork() {
  return (
    <div className={styles.trophyWrap} aria-hidden="true">
      <svg width="144" height="136" viewBox="0 0 144 136" fill="none">
        <defs>
          <linearGradient id="acTrophyGold" x1="36" y1="18" x2="108" y2="96" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#FCE3A6" />
            <stop offset="52%" stopColor="#F2C879" />
            <stop offset="100%" stopColor="#C48F35" />
          </linearGradient>
          <linearGradient id="acTrophyCoral" x1="54" y1="26" x2="92" y2="74" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#FF887A" />
            <stop offset="100%" stopColor="#FF6B5B" />
          </linearGradient>
        </defs>
        {/* Geometric orbital halo */}
        <circle cx="72" cy="62" r="54" stroke="#F2C879" strokeOpacity="0.16" strokeWidth="1.2" strokeDasharray="3 5" />
        <circle cx="72" cy="62" r="42" stroke="#FF6B5B" strokeOpacity="0.22" strokeWidth="1" />
        {/* Handles */}
        <path
          d="M46 34H33C27.5 34 24 38.5 24 44C24 55 33 63 45 65"
          stroke="url(#acTrophyGold)"
          strokeWidth="4"
          strokeLinecap="round"
        />
        <path
          d="M98 34H111C116.5 34 120 38.5 120 44C120 55 111 63 99 65"
          stroke="url(#acTrophyGold)"
          strokeWidth="4"
          strokeLinecap="round"
        />
        {/* Cup body */}
        <path
          d="M44 24H100V52C100 68.5 87.5 81 72 81C56.5 81 44 68.5 44 52V24Z"
          fill="url(#acTrophyGold)"
          fillOpacity="0.18"
          stroke="url(#acTrophyGold)"
          strokeWidth="3"
          strokeLinejoin="round"
        />
        {/* Astra signature code-path star inside the cup */}
        <path
          d="M59 56L67 40L75 51L85 35"
          stroke="url(#acTrophyCoral)"
          strokeWidth="2.8"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <circle cx="59" cy="56" r="2.8" fill="#FF6B5B" />
        <circle cx="67" cy="40" r="2.8" fill="#FF6B5B" />
        <circle cx="75" cy="51" r="2.8" fill="#FF6B5B" />
        <circle cx="85" cy="35" r="2.8" fill="#FCE3A6" />
        {/* Stem & pedestal */}
        <path d="M72 81V99" stroke="url(#acTrophyGold)" strokeWidth="4.5" strokeLinecap="round" />
        <path d="M54 100H90L95 112H49L54 100Z" fill="url(#acTrophyGold)" fillOpacity="0.28" stroke="url(#acTrophyGold)" strokeWidth="2.4" strokeLinejoin="round" />
        <path d="M43 113H101" stroke="#F2C879" strokeWidth="3" strokeLinecap="round" />
      </svg>
    </div>
  );
}

function EventCardArtwork({ variant }: { variant: (typeof CARD_THEMES)[number] }) {
  const accent = variant === 'coral' ? '#FF6B5B' : variant === 'gold' ? '#F2C879' : '#9DB8FF';
  return (
    <svg width="54" height="42" viewBox="0 0 54 42" fill="none" aria-hidden="true">
      <rect x="1" y="1" width="52" height="40" rx="8" stroke={accent} strokeOpacity="0.32" />
      <path d="M12 29L21 15L29 24L41 11" stroke={accent} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="12" cy="29" r="2.4" fill={accent} />
      <circle cx="41" cy="11" r="2.4" fill="#F4EDE0" />
    </svg>
  );
}

function FeaturedContestCard({
  contest,
  index,
  onBoundary,
}: {
  contest: Contest;
  index: number;
  onBoundary: () => void;
}) {
  const theme = CARD_THEMES[index % CARD_THEMES.length];
  const durationMinutes = Math.round(
    (Date.parse(contest.ends_at) - Date.parse(contest.starts_at)) / 60000,
  );
  const isRunning = contest.state === 'running';

  return (
    <article className={styles.eventCard}>
      <div className={`${styles.eventBanner} ${styles[`eventBanner_${theme}`]}`}>
        <div style={{ display: 'grid', gap: 8 }}>
          <p className={styles.stateBadge} data-state={contest.state}>
            <span className={styles.stateDot} aria-hidden="true" />
            {contestStateLabel(contest.state)}
          </p>
          {contest.state === 'reconciling' ? (
            <p className={styles.countdown}>Finalizing official standings…</p>
          ) : (
            <Countdown contest={contest} onBoundary={onBoundary} />
          )}
        </div>
        <EventCardArtwork variant={theme} />
      </div>

      <div className={styles.eventBody}>
        <h3 className={styles.cardTitle}>
          <Link href={`/contests/${contest.contest_id}`}>{contest.title}</Link>
        </h3>
        <p className={styles.metaRow}>
          <time dateTime={contest.starts_at}>{contestDate(contest.starts_at)}</time>
        </p>
        <p className={styles.metaMuted}>Four problems · {durationMinutes} minutes · Rated round</p>

        <div className={styles.cardActions}>
          <Link
            href={`/contests/${contest.contest_id}`}
            className={
              isRunning
                ? 'ac-button ac-button-primary ac-button-sm'
                : 'ac-button ac-button-secondary ac-button-sm'
            }
          >
            {isRunning ? 'Enter arena' : contest.capabilities.registration ? 'Register & details' : 'View contest'}
          </Link>
          <Link
            href={`/contests/${contest.contest_id}/standings`}
            className="ac-button ac-button-ghost ac-button-sm"
          >
            Standings
          </Link>
        </div>
      </div>
    </article>
  );
}

type EloRow = { rank: number; username: string; score: number };
type EloBoard = { items: EloRow[]; mine?: EloRow; total: number; page: number };

function GlobalContestRankingPanel({
  userId,
  credentials,
}: {
  userId?: string;
  credentials: NotificationCredentialSource;
}) {
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const activeToken = userId ? token : null;
  const [rankingResult, setRankingResult] = useState<{
    token: object | null;
    board: EloBoard | null;
  } | null>(null);

  useEffect(() => {
    if (userId && !activeToken) return;
    const guard = new CredentialScopeInvalidation();
    const current = () =>
      !guard.signal.aborted && (!activeToken || credentials.isCurrent(activeToken));
    const scope = activeToken
      ? { credentialScope: current, credentialInvalidation: guard }
      : { signal: guard.signal, noRetry: true };

    void apiRequest<EloBoard>(
      '/api/v1/' + (activeToken ? 'me/' : '') + 'leaderboards/elo',
      { query: { page: 1 }, ...scope },
    ).then(
      (res) => {
        if (current()) setRankingResult({ token: activeToken, board: res });
      },
      () => {
        if (current()) setRankingResult({ token: activeToken, board: null });
      },
    );
    return () => guard.invalidate();
  }, [activeToken, credentials, userId]);

  const board =
    userId && !activeToken
      ? undefined
      : rankingResult && rankingResult.token === activeToken
        ? rankingResult.board
        : undefined;

  const topThree = useMemo(() => {
    if (!board?.items?.length) return [];
    const first = board.items.find((r) => r.rank === 1) ?? board.items[0];
    const second = board.items.find((r) => r.rank === 2) ?? board.items[1];
    const third = board.items.find((r) => r.rank === 3) ?? board.items[2];
    return [second, first, third].filter((entry): entry is EloRow => Boolean(entry));
  }, [board]);

  const remaining = useMemo(
    () => (board?.items ?? []).filter((r) => !topThree.some((p) => p.username === r.username)).slice(0, 7),
    [board, topThree],
  );

  return (
    <section className={styles.hubPanel} aria-labelledby="arena-global-ranking">
      <div className={styles.hubPanelHead}>
        <h2 id="arena-global-ranking">
          <Icon.Trophy size={16} />
          Global Contest Ranking
        </h2>
        <Link href="/leaderboard" style={{ fontSize: 12.5, fontWeight: 600 }}>
          Full leaderboard →
        </Link>
      </div>

      {activeToken && board?.mine && (
        <p className={styles.mineCallout}>
          Your global standing: #{board.mine.rank} · {board.mine.score} ELO ({ratingTier(board.mine.score)})
        </p>
      )}

      {board === undefined ? (
        <div style={{ padding: 18, display: 'grid', gap: 10 }}>
          <SkeletonBar height={96} radius={10} />
          <SkeletonBar height={36} radius={8} />
          <SkeletonBar height={36} radius={8} />
        </div>
      ) : board === null ? (
        <p style={{ margin: 0, padding: 20, fontSize: 13, color: 'var(--text2)' }}>
          Contest ELO rankings are temporarily unavailable.
        </p>
      ) : board.items.length === 0 ? (
        <EmptyState
          title="No rated competitors yet"
          description="Official Contest ELO standings populate automatically as rated rounds finalize."
        />
      ) : (
        <>
          <div className={styles.podium} aria-label="Top ranked competitors">
            {topThree.map((entry) => {
              const isFirst = entry.rank === 1;
              const ring = entry.rank === 1 ? 'gold' : entry.rank === 2 ? 'silver' : 'bronze';
              const medalClass =
                entry.rank === 1 ? styles.medal_1 : entry.rank === 2 ? styles.medal_2 : styles.medal_3;
              return (
                <div
                  key={entry.username}
                  className={`${styles.podiumSlot}${isFirst ? ` ${styles.podiumFirst}` : ''}`}
                >
                  <span className={`${styles.podiumMedal} ${medalClass}`}>#{entry.rank}</span>
                  <Avatar username={entry.username} size={isFirst ? 44 : 36} ring={ring} />
                  <Link
                    href={`/u/${encodeURIComponent(entry.username)}`}
                    className={styles.podiumHandle}
                  >
                    {entry.username}
                  </Link>
                  <span className={styles.podiumScore}>{entry.score}</span>
                  <span className={styles.podiumTier}>{ratingTier(entry.score)}</span>
                </div>
              );
            })}
          </div>

          {remaining.length > 0 && (
            <ol className={styles.rankingList}>
              {remaining.map((entry) => (
                <li key={entry.username} className={styles.rankingRow}>
                  <span className={styles.rankingRank}>#{entry.rank}</span>
                  <Avatar username={entry.username} size={26} ring="subtle" />
                  <Link
                    href={`/u/${encodeURIComponent(entry.username)}`}
                    style={{
                      fontWeight: 600,
                      color: 'var(--text)',
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {entry.username}
                  </Link>
                  <span className="ac-tabular" style={{ fontWeight: 600, color: 'var(--text2)' }}>
                    {entry.score}
                  </span>
                </li>
              ))}
            </ol>
          )}
        </>
      )}
    </section>
  );
}

function MyRatedContestsTab({ userId }: { userId: string }) {
  const [history, setHistory] = useState<RatingHistory | null | undefined>(undefined);

  useEffect(() => {
    const controller = new AbortController();
    setHistory(undefined);
    ratingApi
      .history(userId, 1, { signal: controller.signal })
      .then((res) => {
        if (!controller.signal.aborted) setHistory(res);
      })
      .catch(() => {
        if (!controller.signal.aborted) setHistory(null);
      });
    return () => controller.abort();
  }, [userId]);

  if (history === undefined) {
    return (
      <div style={{ padding: 18, display: 'grid', gap: 10 }}>
        <SkeletonBar height={48} radius={8} />
        <SkeletonBar height={48} radius={8} />
      </div>
    );
  }
  if (history === null) {
    return (
      <p style={{ margin: 0, padding: 20, fontSize: 13, color: 'var(--text2)' }}>
        Your contest rating history could not be loaded.
      </p>
    );
  }
  if (history.items.length === 0) {
    return (
      <EmptyState
        title="No finalized rated rounds yet"
        description="Register and submit in an Astra Arena contest to record your rank and official ELO trajectory."
      />
    );
  }

  return (
    <ul className={styles.archiveList}>
      {history.items.map((item) => (
        <li key={item.rating_application_id} className={styles.archiveRow}>
          <div className={styles.archiveMain}>
            <h3 className={styles.archiveTitle}>
              <Link href={`/contests/${item.contest_id}/standings`}>
                Rated Round · Rank #{item.change.eligible_rank}
              </Link>
            </h3>
            <p className={styles.archiveMeta}>
              Applied {formatDate(item.applied_at)} · Rating {item.change.old_rating} →{' '}
              <strong>{item.change.new_rating}</strong>
            </p>
          </div>
          <div className={styles.archiveActions}>
            <StatusBadge
              label={`${signedDelta(item.change.delta)} ELO`}
              tone={item.change.delta >= 0 ? 'success' : 'danger'}
            />
            <Link
              href={`/contests/${item.contest_id}/standings`}
              className="ac-button ac-button-secondary ac-button-sm"
            >
              Standings
            </Link>
          </div>
        </li>
      ))}
    </ul>
  );
}

export function ContestCatalog() {
  const auth = useAuth();
  const user = auth.user;
  const credentials = (auth as { notificationCredentials?: NotificationCredentialSource })
    .notificationCredentials;

  const [page, setPage] = useState(1);
  const [retry, setRetry] = useState(0);
  const [historyTab, setHistoryTab] = useState<'past' | 'mine'>('past');
  const [result, setResult] = useState<{
    page: number;
    data?: ContestPage;
    error?: string;
  } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setResult(null);
    void contestApi.list(page, controller.signal).then(
      (data) => {
        if (!controller.signal.aborted) setResult({ page, data });
      },
      (error: unknown) => {
        if (!controller.signal.aborted) setResult({ page, error: contestError(error) });
      },
    );
    return () => controller.abort();
  }, [page, retry]);

  const current = result?.page === page ? result : null;
  const data = current?.data;
  const totalPages = data ? Math.ceil(data.total / data.page_size) : 0;

  const { liveAndUpcoming, pastContests } = useMemo(() => {
    if (!data) return { liveAndUpcoming: [] as Contest[], pastContests: [] as Contest[] };
    const active = data.items.filter(
      (item) =>
        item.state === 'running' || item.state === 'reconciling' || item.state === 'upcoming',
    );
    const finished = data.items.filter((item) => item.state === 'finished');
    return { liveAndUpcoming: active, pastContests: finished };
  }, [data]);

  const refresh = () => setRetry((n) => n + 1);

  return (
    <div>
      {/* Astra Arena Signature Hero */}
      <section className={styles.arenaHero} aria-label="Astra Arena">
        <div className={styles.heroCopy}>
          <span className={styles.heroEyebrow}>
            <Icon.Trophy size={13} />
            Astra Arena · Rated Competition
          </span>
          <h1 className={styles.heroTitle}>AstraCode Contest</h1>
          <p className={styles.heroDesc}>
            Compete in timed 90-minute algorithmic rounds, benchmark your problem-solving speed under live standings, and build your official Contest ELO rating.
          </p>
          <div className={styles.heroActions}>
            <span className={styles.heroMetaPill}>4 DSA problems · 90 minutes</span>
            <span className={styles.heroMetaPill}>Official cf-classic-v1 ELO</span>
            {user && (
              <Link
                href={`/contest-ratings/users/${encodeURIComponent(user.id)}`}
                className="ac-button ac-button-primary ac-button-sm"
              >
                My rating profile
              </Link>
            )}
          </div>
        </div>
        <AstraTrophyArtwork />
      </section>

      {current?.error ? (
        <ErrorState
          title="Contests are unavailable"
          detail={current.error}
          onRetry={refresh}
        />
      ) : !data ? (
        <p role="status" aria-live="polite" style={{ padding: '18px 0', color: 'var(--text2)' }}>
          Loading contests…
        </p>
      ) : (
        <>
          {/* Featured Upcoming & Running Rounds */}
          <section className={styles.featuredSection} aria-labelledby="arena-schedule-heading">
            <div className={styles.sectionBar}>
              <h2 id="arena-schedule-heading" className={styles.sectionHeading}>
                <Icon.Calendar size={17} />
                Active & upcoming rounds
              </h2>
              <button
                type="button"
                className="ac-button ac-button-secondary ac-button-sm"
                onClick={refresh}
              >
                Refresh contests
              </button>
            </div>

            {data.items.length === 0 ? (
              <div className="ac-panel">
                <EmptyState
                  title="No contests scheduled"
                  description="Upcoming contests and past rounds will appear here once confirmed."
                />
              </div>
            ) : liveAndUpcoming.length === 0 ? (
              <div className={styles.noUpcomingBanner}>
                <div style={{ display: 'grid', gap: 3 }}>
                  <strong style={{ fontSize: 14 }}>
                    {data.page === 1
                      ? 'No active or upcoming round on this page'
                      : `No active or upcoming rounds on page ${data.page}`}
                  </strong>
                  <span style={{ fontSize: 12.5, color: 'var(--text2)' }}>
                    Explore finalized standings and practice past contest problems below while the next rated round is prepared.
                  </span>
                </div>
                <StatusBadge
                  label={`${pastContests.length} finished on page ${data.page}`}
                  tone="neutral"
                />
              </div>
            ) : (
              <div className={styles.featuredGrid}>
                {liveAndUpcoming.map((contest, idx) => (
                  <FeaturedContestCard
                    key={contest.contest_id}
                    contest={contest}
                    index={idx}
                    onBoundary={refresh}
                  />
                ))}
              </div>
            )}
          </section>

          {/* Competition Split: Global ELO Ranking (Left) + Past Contests & My Contests (Right) */}
          <div className={styles.competitionSplit}>
            {credentials ? (
              <GlobalContestRankingPanel userId={user?.id} credentials={credentials} />
            ) : (
              <section className={styles.hubPanel} aria-label="Global Contest Ranking">
                <div className={styles.hubPanelHead}>
                  <h2>
                    <Icon.Trophy size={16} />
                    Global Contest Ranking
                  </h2>
                  <Link href="/leaderboard" style={{ fontSize: 12.5, fontWeight: 600 }}>
                    Full leaderboard →
                  </Link>
                </div>
                <p style={{ margin: 0, padding: 18, fontSize: 13, color: 'var(--text2)' }}>
                  Open the global leaderboard to inspect official Contest ELO rankings.
                </p>
              </section>
            )}

            <section className={styles.hubPanel} aria-labelledby="arena-history-heading">
              <div className={styles.hubPanelHead}>
                <h2 id="arena-history-heading">
                  <Icon.History size={16} />
                  {historyTab === 'mine' && user ? 'My Rated Contests' : 'Past Contests'}
                </h2>
                {user && credentials && (
                  <SegmentedControl<'past' | 'mine'>
                    ariaLabel="Contest archive view"
                    value={historyTab}
                    options={[
                      { value: 'past', label: 'Past contests' },
                      { value: 'mine', label: 'My contests' },
                    ]}
                    onChange={setHistoryTab}
                  />
                )}
              </div>

              <div className={styles.toolbar}>
                <div className={styles.toolbarSummary}>
                  <span className={styles.countPill}>
                    {data.total} confirmed {data.total === 1 ? 'round' : 'rounds'}
                  </span>
                  {liveAndUpcoming.length > 0 && (
                    <span>{liveAndUpcoming.length} active / upcoming on page</span>
                  )}
                  {pastContests.length > 0 && <span>{pastContests.length} finished on page</span>}
                </div>
              </div>

              {historyTab === 'mine' && user && credentials ? (
                <MyRatedContestsTab userId={user.id} />
              ) : pastContests.length === 0 ? (
                <EmptyState
                  title="No past contests on this page"
                  description={
                    liveAndUpcoming.length > 0
                      ? 'Scheduled rounds appear above until their 90-minute competition window concludes.'
                      : 'Completed contest archives and finalized standings will appear here.'
                  }
                />
              ) : (
                <ul className={styles.archiveList}>
                  {pastContests.map((contest) => {
                    const durationMinutes = Math.round(
                      (Date.parse(contest.ends_at) - Date.parse(contest.starts_at)) / 60000,
                    );
                    return (
                      <li key={contest.contest_id} className={styles.archiveRow}>
                        <div className={styles.archiveMain}>
                          <h3 className={styles.archiveTitle}>
                            <Link href={`/contests/${contest.contest_id}`}>{contest.title}</Link>
                          </h3>
                          <p className={styles.archiveMeta}>
                            <time dateTime={contest.starts_at}>{contestDate(contest.starts_at)}</time> · Four problems · {durationMinutes} minutes
                          </p>
                        </div>
                        <div className={styles.archiveActions}>
                          <Link
                            href={`/contests/${contest.contest_id}`}
                            className="ac-button ac-button-secondary ac-button-sm"
                          >
                            View contest
                          </Link>
                          <Link
                            href={`/contests/${contest.contest_id}/standings`}
                            className="ac-button ac-button-ghost ac-button-sm"
                          >
                            Standings
                          </Link>
                        </div>
                      </li>
                    );
                  })}
                </ul>
              )}

              <nav aria-label="Contest pages" className={styles.pagination}>
                <button
                  type="button"
                  className="ac-button ac-button-secondary ac-button-sm"
                  disabled={page <= 1}
                  onClick={() => setPage((n) => n - 1)}
                >
                  Previous
                </button>
                <span>
                  Page {data.page}
                  {totalPages > 0 ? ` of ${totalPages}` : ''}
                </span>
                <button
                  type="button"
                  className="ac-button ac-button-secondary ac-button-sm"
                  disabled={page >= totalPages}
                  onClick={() => setPage((n) => n + 1)}
                >
                  Next
                </button>
              </nav>
            </section>
          </div>
        </>
      )}
    </div>
  );
}
