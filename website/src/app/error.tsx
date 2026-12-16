'use client';

import Link from 'next/link';
import { AppShell } from '@/components/AppShell';
import { ErrorState } from '@/components/ui';

export default function GlobalRouteError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <AppShell maxWidth={960}>
      <div className="ac-panel" style={{ maxWidth: 560, margin: '48px auto', padding: 24 }}>
        <ErrorState
          title="Something interrupted this view"
          detail={
            error.digest
              ? `Reference: ${error.digest}. Retry loading the screen or return to Overview.`
              : 'Retry loading this screen or return to Overview.'
          }
          onRetry={reset}
        />
        <div style={{ display: 'flex', justifyContent: 'center', marginTop: 8 }}>
          <Link href="/" className="ac-button ac-button-ghost ac-button-sm">
            Return to Overview
          </Link>
        </div>
      </div>
    </AppShell>
  );
}
