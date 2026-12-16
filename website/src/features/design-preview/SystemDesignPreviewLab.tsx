'use client';

import Link from 'next/link';
import { useState } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useTheme } from '@/components/ThemeProvider';
import { Icon } from '@/components/ui';
import { blank, type Drawing } from '@/features/learning/Board';
import {
  SystemDesignAccessGate,
  SystemDesignStudioView,
  type DesignBrief,
  type DesignCommand,
  type DesignStudioPage,
} from '@/features/learning/SystemDesignStudio';
import styles from './PreviewLab.module.css';

export type SystemDesignScenarioKey =
  | 'empty-canvas'
  | 'populated-diagram'
  | 'pending-review'
  | 'graded-result'
  | 'premium-restriction'
  | 'moderator-grading';

const CHALLENGE_SHORT_LINKS: DesignBrief = {
  id: '11111111-1111-4111-8111-111111111501',
  title: 'Expiring Short Links at 50k RPS',
  prompt:
    'Design an expiring short-URL redirect service handling 50,000 redirects/sec and 1,500 writes/sec. Links carry an exact UTC deadline after which redirects must stop immediately without serving stale cache entries.',
  rubric: [
    'Capacity assumptions',
    'Data model & ID allocation',
    'Read/write request flow',
    'Cache TTL & expiry safety',
    'Failure handling & trade-offs',
  ],
  status: 'published',
};

const CHALLENGE_PENDING_PROPOSAL: DesignBrief = {
  id: '11111111-1111-4111-8111-111111111502',
  title: 'Multi-Region Webhook Delivery Engine',
  prompt:
    'Design an outbound webhook delivery platform guaranteeing at-least-once delivery with bounded exponential backoff, tenant isolation, and replay protection across 10,000 subscriber endpoints.',
  reference:
    'Persist webhook intents via transactional outbox, partition worker queues by tenant tier, enforce circuit breakers on slow endpoints, and sign payloads with timestamped HMAC headers.',
  rubric: [
    'Capacity assumptions',
    'Outbox & queue partitioning',
    'Retry & backoff policy',
    'Tenant isolation & noisy neighbors',
    'Idempotency & security trade-offs',
  ],
  status: 'pending',
};

const POPULATED_DRAWING: Drawing = {
  nodes: [
    { id: 'client', label: 'Client', x: 36, y: 120 },
    { id: 'cdn', label: 'Edge CDN', x: 245, y: 50 },
    { id: 'gateway', label: 'API Gateway', x: 245, y: 210 },
    { id: 'service', label: 'Redirect Service', x: 470, y: 210 },
    { id: 'cache', label: 'Redis TTL Cache', x: 705, y: 110 },
    { id: 'db', label: 'Primary Postgres', x: 705, y: 300 },
  ],
  edges: [
    { from: 'client', to: 'cdn', label: 'GET /s/{code}' },
    { from: 'cdn', to: 'gateway', label: 'Cache miss' },
    { from: 'client', to: 'gateway', label: 'POST /links' },
    { from: 'gateway', to: 'service', label: 'mTLS RPC' },
    { from: 'service', to: 'cache', label: 'GET / SETEX min(TTL)' },
    { from: 'service', to: 'db', label: 'Read fallback + Write' },
  ],
  explanation:
    'Allocate 62-base short codes from range-leased Snowflake/sequence blocks so writes avoid cross-node coordination. On write, store expires_at in Postgres. On read miss, populate Redis with TTL = min(default_ttl, expires_at - now) only when positive, and re-verify expires_at > now before issuing 302 redirects so clock skew or stale entries never leak expired targets.',
};

const SCENARIOS: readonly {
  key: SystemDesignScenarioKey;
  label: string;
  description: string;
}[] = [
  {
    key: 'empty-canvas',
    label: '1 · Empty Canvas',
    description:
      'Fresh published exercise ready for component insertion, drag positioning, arrow-key nudging, and connection drawing.',
  },
  {
    key: 'populated-diagram',
    label: '2 · Populated Diagram',
    description:
      '6-component architecture with labeled protocol edges, readiness checks satisfied, and written trade-off explanation ready to submit.',
  },
  {
    key: 'pending-review',
    label: '3 · Submission Pending Review',
    description:
      'Submitted learner solution locked for manual independent moderator review (no fabricated instant AI score).',
  },
  {
    key: 'graded-result',
    label: '4 · Graded Result (91 / 100 XP)',
    description:
      'Completed human review displaying 5 criterion scores (0–20 pts each), total XP earned, and written architectural feedback.',
  },
  {
    key: 'premium-restriction',
    label: '5 · Premium Restriction',
    description:
      'Non-Premium / expired entitlement boundary — zero challenge prompts, diagrams, or private submissions exposed.',
  },
  {
    key: 'moderator-grading',
    label: '6 · Moderator Grading & Proposal Review',
    description:
      'Independent staff workspace showing rubric finalization for a pending contributor proposal plus live 5-criterion grading.',
  },
];

function buildScenarioData(key: SystemDesignScenarioKey): {
  data: DesignStudioPage;
  drawing: Drawing;
} {
  switch (key) {
    case 'empty-canvas':
      return {
        drawing: blank,
        data: {
          staff: false,
          can_propose: true,
          challenges: [CHALLENGE_SHORT_LINKS],
          answers: [],
        },
      };
    case 'populated-diagram':
      return {
        drawing: POPULATED_DRAWING,
        data: {
          staff: false,
          can_propose: true,
          challenges: [CHALLENGE_SHORT_LINKS],
          answers: [],
        },
      };
    case 'pending-review':
      return {
        drawing: blank,
        data: {
          staff: false,
          can_propose: false,
          challenges: [CHALLENGE_SHORT_LINKS],
          answers: [
            {
              id: '22222222-2222-4222-8222-222222222601',
              challenge_id: CHALLENGE_SHORT_LINKS.id,
              drawing: POPULATED_DRAWING,
            },
          ],
        },
      };
    case 'graded-result':
      return {
        drawing: blank,
        data: {
          staff: false,
          can_propose: true,
          challenges: [CHALLENGE_SHORT_LINKS],
          answers: [
            {
              id: '22222222-2222-4222-8222-222222222602',
              challenge_id: CHALLENGE_SHORT_LINKS.id,
              drawing: POPULATED_DRAWING,
              grade: {
                scores: [19, 18, 19, 20, 15],
                feedback:
                  'Strong TTL boundary calculation and clear separation between CDN edge hits and origin fallback. To reach full trade-off marks, add single-flight request coalescing or a rate limit on cold-cache hot-key bursts when a viral link expires.',
              },
            },
          ],
        },
      };
    case 'moderator-grading':
      return {
        drawing: blank,
        data: {
          staff: true,
          can_propose: true,
          challenges: [
            {
              ...CHALLENGE_SHORT_LINKS,
              reference:
                'Cap Redis & CDN Cache-Control max-age by remaining link lifetime (expires_at - now); reject nonpositive TTLs and enforce an origin deadline check before 302.',
            },
            CHALLENGE_PENDING_PROPOSAL,
          ],
          answers: [
            {
              id: '22222222-2222-4222-8222-222222222603',
              challenge_id: CHALLENGE_SHORT_LINKS.id,
              drawing: POPULATED_DRAWING,
            },
          ],
        },
      };
    case 'premium-restriction':
    default:
      return {
        drawing: blank,
        data: { staff: false, can_propose: false, challenges: [], answers: [] },
      };
  }
}

export function SystemDesignPreviewLab({ initialState }: { initialState?: string }) {
  const { resolved, toggle } = useTheme();
  const initialKey = SCENARIOS.some((s) => s.key === initialState)
    ? (initialState as SystemDesignScenarioKey)
    : 'populated-diagram';

  const [scenario, setScenario] = useState<SystemDesignScenarioKey>(initialKey);
  const [stateSnapshot, setStateSnapshot] = useState(() => buildScenarioData(initialKey));
  const [currentId, setCurrentId] = useState<string>(CHALLENGE_SHORT_LINKS.id);
  const [message, setMessage] = useState('');

  const selectScenario = (next: SystemDesignScenarioKey) => {
    setScenario(next);
    const built = buildScenarioData(next);
    setStateSnapshot(built);
    setCurrentId(built.data.challenges[0]?.id ?? CHALLENGE_SHORT_LINKS.id);
    setMessage('');
  };

  const handlePreviewCommand = (cmd: DesignCommand) => {
    if (cmd.action === 'submit') {
      setMessage(
        'DEV FIXTURE · Simulated submission locally (0 backend calls). Switched view to pending human review.',
      );
      setStateSnapshot((prev) => ({
        drawing: blank,
        data: {
          ...prev.data,
          answers: [
            {
              id: '22222222-2222-4222-8222-222222222699',
              challenge_id: String(cmd.challenge_id),
              drawing: cmd.drawing as Drawing,
            },
          ],
        },
      }));
    } else if (cmd.action === 'grade') {
      const grade = cmd.grade as { scores: number[]; feedback: string };
      setMessage('DEV FIXTURE · Simulated moderator grade locally (0 backend writes).');
      setStateSnapshot((prev) => ({
        ...prev,
        data: {
          ...prev.data,
          answers: prev.data.answers.map((a) => (a.id === cmd.id ? { ...a, grade } : a)),
        },
      }));
    } else {
      setMessage(`DEV FIXTURE · Simulated "${String(cmd.action)}" locally (0 backend writes).`);
    }
  };

  const activeMeta = SCENARIOS.find((s) => s.key === scenario) ?? SCENARIOS[1];

  return (
    <AppShell layout="workspace" maxWidth={1340}>
      <div className={styles.labBanner} role="region" aria-label="Development preview controls">
        <div className={styles.labIdentity}>
          <span className={styles.devChip}>DEV FIXTURE</span>
          <span className={styles.labNote}>
            <strong>Offline System Design Studio Lab</strong> · Reuses production{' '}
            <code>SystemDesignStudioView</code> &amp; <code>Board</code> · Zero backend writes
          </span>
        </div>
        <div className={styles.labActions}>
          <Link href="/design-preview/learning" className="ac-button ac-button-secondary ac-button-sm">
            52-Node DSA Lab
          </Link>
          <Link href="/design-preview" className="ac-button ac-button-ghost ac-button-sm">
            All previews
          </Link>
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            onClick={toggle}
          >
            {resolved === 'dark' ? <Icon.Sun size={14} /> : <Icon.Moon size={14} />}
            {resolved === 'dark' ? 'Astra Day (Light)' : 'Astra Night (Dark)'}
          </button>
        </div>
      </div>

      <PageHeading
        title="System Design Studio — Design Lab"
        subtitle="Inspect all 6 representative learner, non-Premium, contributor, and moderator grading states."
      />

      <section className={styles.scenarioDeck} aria-label="System Design state selector">
        <div className={styles.scenarioPills}>
          {SCENARIOS.map((item) => (
            <button
              key={item.key}
              type="button"
              className={styles.scenarioPill}
              aria-pressed={scenario === item.key}
              onClick={() => selectScenario(item.key)}
            >
              {item.label}
            </button>
          ))}
        </div>
        <div className={styles.scenarioMeta}>
          <span>{activeMeta.description}</span>
          <Link href="/system-design" className="ac-button ac-button-ghost ac-button-sm">
            Open live /system-design →
          </Link>
        </div>
      </section>

      {scenario === 'premium-restriction' ? (
        <SystemDesignAccessGate mode="forbidden" onRetry={() => selectScenario('populated-diagram')} />
      ) : (
        <SystemDesignStudioView
          data={stateSnapshot.data}
          current={currentId}
          drawing={stateSnapshot.drawing}
          busy={false}
          message={message}
          onRefresh={() => selectScenario(scenario)}
          onChooseChallenge={(id) => {
            setCurrentId(id);
            setMessage('');
          }}
          onDrawChange={(next) =>
            setStateSnapshot((prev) => ({ ...prev, drawing: next }))
          }
          onSaveCommand={handlePreviewCommand}
          stableId={(k) => `preview-${k}`}
        />
      )}
    </AppShell>
  );
}
