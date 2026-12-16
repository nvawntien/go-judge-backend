'use client';

import { AppShell, PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import {
  SystemDesignAccessGate,
  SystemDesignWorkspace,
} from '@/features/learning/SystemDesignStudio';

export default function DesignPage() {
  const { user, loading } = useAuth();
  return (
    <AppShell layout="workspace" maxWidth={1320}>
      <PageHeading
        title="System Design Studio"
        subtitle="Design distributed architectures, articulate trade-offs, and receive human rubric feedback."
      />
      {loading ? (
        <p role="status" style={{ fontSize: 13.5, color: 'var(--text2)' }}>
          Loading session…
        </p>
      ) : user ? (
        <SystemDesignWorkspace key={user.id} />
      ) : (
        <SystemDesignAccessGate mode="guest" />
      )}
    </AppShell>
  );
}
