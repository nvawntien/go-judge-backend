'use client';

import { useParams } from 'next/navigation';
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import { ProfileRatings } from '@/features/contests/ratings/RatingViews';
import { isContestId } from '@/features/contests/api';
import { AppShell } from '@/components/AppShell';
import { Connections } from '@/components/profile/Connections';
import {
  ProfileActivity,
  ProfileHero,
  ProfileLanguages,
  ProfileSectionError,
  ProfileCompetitiveOverview,
  ProfileStatsLoading,
  PublicPrivacyNote,
} from '@/components/profile/ProfileViews';
import { useToast } from '@/components/ToastProvider';
import { EmptyState, ErrorState, SkeletonBar } from '@/components/ui';
import { ApiError, CredentialScopeInvalidation, submissionApi, userApi } from '@/lib/api';
import type { MyProfileStats, PublicProfile } from '@/lib/types';

export default function PublicProfilePage() {
  const params = useParams<{ username: string }>();
  const username = params?.username ?? '';
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  if (loading || (user && (!token || !credentials.isCurrent(token))))
    return <PublicProfileLoading />;
  return (
    <PublicProfileSession
      key={JSON.stringify([username, user?.id, user?.role])}
      username={username}
      signedIn={!!user}
      credentials={credentials}
      token={token}
    />
  );
}

function PublicProfileSession({
  username,
  signedIn,
  credentials,
  token,
}: {
  username: string;
  signedIn: boolean;
  credentials: NotificationCredentialSource;
  token: object | null;
}) {
  const { showToast } = useToast();
  const [profileReload, setProfileReload] = useState(0);
  const [statsReload, setStatsReload] = useState(0);
  const scope = useMemo(
    () => ({ token, credentials, profileReload }),
    [token, credentials, profileReload],
  );
  const current = useRef(scope);
  current.current = scope;
  const [profileResult, setProfileResult] = useState<{
    scope: object;
    data?: PublicProfile;
    error?: 'notfound' | 'error';
  } | null>(null);
  const [statsResult, setStatsResult] = useState<{
    scope: object;
    reload: number;
    data?: MyProfileStats;
    error?: boolean;
  } | null>(null);
  useEffect(() => {
    if (!username) return;
    let active = true;
    const controller = new AbortController(),
      invalidation = new CredentialScopeInvalidation();
    const isCurrent = () =>
      active &&
      current.current === scope &&
      (!signedIn || (!!token && credentials.isCurrent(token)));
    const options = signedIn
      ? { credentialScope: isCurrent, credentialInvalidation: invalidation }
      : {};
    void userApi.profile(username, signedIn ? undefined : controller.signal, options).then(
      (data) => {
        if (isCurrent()) setProfileResult({ scope, data });
      },
      (error) => {
        if (isCurrent())
          setProfileResult({
            scope,
            error: error instanceof ApiError && error.isNotFound ? 'notfound' : 'error',
          });
      },
    );
    return () => {
      active = false;
      invalidation.invalidate();
      controller.abort();
    };
  }, [scope, username, signedIn, token, credentials]);
  useEffect(() => {
    if (!username) return;
    let active = true;
    const controller = new AbortController(),
      invalidation = new CredentialScopeInvalidation();
    const isCurrent = () =>
      active &&
      current.current === scope &&
      (!signedIn || (!!token && credentials.isCurrent(token)));
    const options = signedIn
      ? { credentialScope: isCurrent, credentialInvalidation: invalidation }
      : {};
    void submissionApi
      .getPublicProfileStats(username, signedIn ? undefined : controller.signal, options)
      .then(
        (data) => {
          if (isCurrent()) setStatsResult({ scope, reload: statsReload, data });
        },
        () => {
          if (isCurrent()) setStatsResult({ scope, reload: statsReload, error: true });
        },
      );
    return () => {
      active = false;
      invalidation.invalidate();
      controller.abort();
    };
  }, [scope, username, statsReload, signedIn, token, credentials]);
  const visible =
    profileResult?.scope === scope && (!signedIn || (!!token && credentials.isCurrent(token)))
      ? profileResult
      : null;
  const profile = visible?.data;
  const state = visible ? (visible.error ?? 'ready') : 'loading';
  const currentStats =
    statsResult?.scope === scope && statsResult.reload === statsReload ? statsResult : null;
  const stats = currentStats?.data;
  const statsLoading = !currentStats;
  const statsError = !!currentStats?.error;

  if (state === 'loading') return <PublicProfileLoading />;
  if (state !== 'ready' || !profile) {
    return (
      <AppShell maxWidth={900}>
        {state === 'notfound' ? (
          <EmptyState title="User not found" description="This public profile is unavailable." />
        ) : (
          <ErrorState
            title="Couldn't load this profile"
            detail="Check your connection and try again."
            onRetry={() => setProfileReload((value) => value + 1)}
          />
        )}
      </AppShell>
    );
  }

  const copyLink = async () => {
    try {
      await navigator.clipboard.writeText(
        `${window.location.origin}/u/${encodeURIComponent(profile.username)}`,
      );
      showToast('Profile link copied', 'success');
    } catch {
      showToast('Clipboard is unavailable', 'error');
    }
  };

  return (
    <AppShell maxWidth={1180}>
      <div className="ac-profile-page">
        <ProfileHero
          profile={profile}
          eyebrow="Public competitive profile"
          actions={
            <button type="button" onClick={copyLink} className="ac-profile-action-link">
              Copy profile link
            </button>
          }
        />

        <Connections username={profile.username} />
        {isContestId(profile.id) ? (
          <ProfileRatings key={profile.id} userId={profile.id} />
        ) : (
          <ProfileSectionError
            title="Rating unavailable"
            detail="This profile does not currently provide a canonical rating identity."
            onRetry={() => setProfileReload((value) => value + 1)}
          />
        )}

        {statsLoading ? (
          <ProfileStatsLoading />
        ) : statsError || !stats ? (
          <ProfileSectionError
            title="Could not load competitive statistics"
            detail="Profile details are still available."
            onRetry={() => setStatsReload((value) => value + 1)}
          />
        ) : (
          <ProfileCompetitiveOverview stats={stats} />
        )}

        {statsLoading ? (
          <PublicInsightsLoading />
        ) : statsError || !stats ? null : (
          <div className="ac-profile-content-grid">
            <ProfileActivity stats={stats} emptyCopy="No public competitive activity yet." />
            <ProfileLanguages stats={stats} />
          </div>
        )}

        {profile.bio && (
          <section className="ac-profile-about" aria-labelledby="public-profile-about">
            <h2 id="public-profile-about">About</h2>
            <p>{profile.bio}</p>
          </section>
        )}
        <PublicPrivacyNote />
      </div>
    </AppShell>
  );
}

function PublicProfileLoading() {
  return (
    <AppShell maxWidth={1180}>
      <div className="ac-profile-page" aria-busy="true" aria-label="Loading public profile">
        <section className="ac-profile-hero">
          <SkeletonBar width={84} height={84} radius={42} />
          <div style={{ flex: 1 }}>
            <SkeletonBar width={108} height={11} />
            <SkeletonBar width="45%" height={30} style={{ marginTop: 9 }} />
            <SkeletonBar width="70%" height={12} style={{ marginTop: 14 }} />
          </div>
        </section>
        <ProfileStatsLoading />
      </div>
    </AppShell>
  );
}

function PublicInsightsLoading() {
  return (
    <div className="ac-profile-content-grid">
      <section className="ac-profile-panel">
        <SkeletonBar width={80} height={16} />
        <SkeletonBar width="100%" height={88} style={{ marginTop: 18 }} />
      </section>
      <section className="ac-profile-panel">
        <SkeletonBar width={96} height={16} />
        <SkeletonBar width="100%" height={9} style={{ marginTop: 18 }} />
      </section>
    </div>
  );
}
