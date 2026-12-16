'use client';

import Link from 'next/link';
import { AppShell } from '@/components/AppShell';
import { CodePath, Icon } from '@/components/ui';

export default function NotFound() {
  return (
    <AppShell maxWidth={960}>
      <section
        className="ac-panel"
        aria-labelledby="not-found-title"
        style={{
          maxWidth: 560,
          margin: '48px auto',
          padding: '40px 32px',
          textAlign: 'center',
          display: 'grid',
          justifyItems: 'center',
          gap: 12,
        }}
      >
        <CodePath total={5} done={2} width={88} height={36} dashed />
        <span
          className="ac-tabular"
          style={{
            fontFamily: 'var(--font-mono)',
            fontSize: 12,
            fontWeight: 600,
            color: 'var(--accent-fg)',
          }}
        >
          404 · Page not found
        </span>
        <h1
          id="not-found-title"
          style={{
            margin: 0,
            fontSize: 'clamp(22px, 2.5vw, 28px)',
            fontWeight: 620,
            letterSpacing: '-0.02em',
            lineHeight: 1.25,
          }}
        >
          This path leads nowhere.
        </h1>
        <p
          style={{
            margin: 0,
            maxWidth: 420,
            color: 'var(--text2)',
            fontSize: 14.5,
            lineHeight: 1.6,
          }}
        >
          The page may have moved, been unpublished, or require an active session. Return to your
          roadmap or browse problems.
        </p>
        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            justifyContent: 'center',
            gap: 10,
            marginTop: 10,
          }}
        >
          <Link href="/library" className="ac-button ac-button-primary">
            Open Learning Library <Icon.ArrowRight size={15} />
          </Link>
          <Link href="/problems" className="ac-button ac-button-secondary">
            Browse problems
          </Link>
          <Link href="/" className="ac-button ac-button-ghost">
            Home
          </Link>
        </div>
      </section>
    </AppShell>
  );
}
