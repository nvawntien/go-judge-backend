'use client';

import Link from 'next/link';
import { useMemo, useState } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useTheme } from '@/components/ThemeProvider';
import { Icon } from '@/components/ui';
import type { Achievements, Roadmap } from '@/features/learning/api';
import {
  HeaderStats,
  ReadingView,
  RoadmapView,
  SkillMap,
  type RoadmapDisplayMode,
} from '@/features/learning/JourneyViews';
import type { Me } from '@/lib/types';
import styles from './PreviewLab.module.css';

export type ScenarioKey =
  | 'new'
  | 'partial'
  | 'completed-branch'
  | 'multiple-branches'
  | 'locked-merge'
  | 'advanced'
  | 'complete';

export interface PreviewScenario {
  roadmap: Roadmap;
  achievements: Achievements;
}

const PREVIEW_PROBLEM_CATALOG: ReadonlyMap<string, { slug: string; title: string }> = new Map([
  ['1', { slug: 'fifo-component', title: 'FIFO component' }],
]);

const SCENARIO_ORDER: { key: ScenarioKey; label: string; description: string }[] = [
  {
    key: 'new',
    label: '1 · New learner',
    description: '0 / 52 complete · Entry skill "Specify the answer" unlocked; all dependent branches locked.',
  },
  {
    key: 'partial',
    label: '2 · Partial (Queue pending)',
    description: '5 / 52 complete · Early foundations done; Queue reading marked with FIFO practice pending.',
  },
  {
    key: 'multiple-branches',
    label: '3 · Multiple branches',
    description: '3 / 52 complete · Parallel branches (Arrays, Linked Lists, Recursive Calls) simultaneously eligible.',
  },
  {
    key: 'completed-branch',
    label: '4 · Completed branch',
    description: '8 / 52 complete · Prefix-sum branch finished through 2D grid sums; Hash Sets recommended next.',
  },
  {
    key: 'locked-merge',
    label: '5 · Locked merge',
    description: '7 / 52 complete · Frequency maps ready, but "Count subarrays with a target sum" waits on Prefix Sums.',
  },
  {
    key: 'advanced',
    label: '6 · Advanced frontier',
    description: '44 / 52 complete · Graphs, Trees, and Heaps complete; DAG DP and Capstone frontier active.',
  },
  {
    key: 'complete',
    label: '7 · All 52 complete',
    description: '52 / 52 complete · Full curriculum mastered including Capstone; every reading unlocked for review.',
  },
];

const PREVIEW_LEARNER: Me = {
  id: '00000000-0000-4000-8000-000000000001',
  full_name: 'Astra Preview Learner',
  username: 'astra_learner',
  email: 'preview@astracode.local',
  role: 'user',
  rating: 1540,
  is_active: true,
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-15T00:00:00Z',
};

type SurfaceView = 'journey' | 'library' | 'reading';

export function LearningPreviewLab({
  states,
  initialScenario = 'partial',
  initialSurface = 'journey',
  initialMode = 'guided',
}: {
  states: Record<ScenarioKey, PreviewScenario>;
  initialScenario?: ScenarioKey;
  initialSurface?: SurfaceView;
  initialMode?: RoadmapDisplayMode;
}) {
  const { resolved, toggle } = useTheme();
  const [scenarioKey, setScenarioKey] = useState<ScenarioKey>(initialScenario);
  const [surface, setSurface] = useState<SurfaceView>(initialSurface);
  const [readingNodeId, setReadingNodeId] = useState<string>('contracts');
  const [roadmapMode, setRoadmapMode] = useState<RoadmapDisplayMode>(initialMode);

  const current = states[scenarioKey] ?? states.partial;
  const { roadmap, achievements } = current;

  const activeMeta =
    SCENARIO_ORDER.find((item) => item.key === scenarioKey) ?? SCENARIO_ORDER[1];

  const selectedReadingNode = useMemo(() => {
    const exact = roadmap.nodes.find((n) => n.id === readingNodeId);
    if (exact && exact.content) return exact;
    const withContent = roadmap.nodes.find((n) => Boolean(n.content));
    return withContent ?? roadmap.nodes[0];
  }, [roadmap.nodes, readingNodeId]);

  // Also grab full content fallback from `complete` state if learner clicks an unlocked reading
  // or inspects reading typography across scenarios without mutating backend state.
  const completeNodesById = useMemo(
    () => new Map(states.complete.roadmap.nodes.map((n) => [n.id, n])),
    [states.complete.roadmap.nodes],
  );

  const openReading = (nodeId: string) => {
    setReadingNodeId(nodeId);
    setSurface('reading');
    window.scrollTo({ top: 0, behavior: 'auto' });
  };

  const nodeForReading = useMemo(() => {
    const base = roadmap.nodes.find((n) => n.id === selectedReadingNode.id) ?? selectedReadingNode;
    if (base.content || base.locked || !base.eligible) return base;
    const full = completeNodesById.get(base.id);
    return full?.content ? { ...base, content: full.content } : base;
  }, [roadmap.nodes, selectedReadingNode, completeNodesById]);

  const libraryItems = useMemo<Roadmap[]>(
    () => [
      roadmap,
      {
        id: 'design-studio',
        title: 'System Design Studio — Architecture & Trade-Offs',
        track: 'system-design',
        access: 'teaser',
        followed: false,
        completed: 0,
        total: 6,
        nodes: roadmap.nodes.slice(0, 6).map((n) => ({
          ...n,
          complete: false,
          reading_done: false,
          solved_practice: 0,
          locked: true,
          eligible: false,
        })),
      },
      {
        id: 'beyond-distributed-systems',
        title: 'Systems & Distributed Reliability — Teaser Preview',
        track: 'beyond-leetcode',
        access: 'teaser',
        followed: false,
        completed: 0,
        total: 12,
        nodes: roadmap.nodes.slice(0, 8).map((n) => ({
          ...n,
          complete: false,
          reading_done: false,
          solved_practice: 0,
          locked: true,
          eligible: false,
        })),
      },
    ],
    [roadmap],
  );

  return (
    <AppShell layout="workspace" maxWidth={1320}>
      <div className={styles.labBanner} role="region" aria-label="Development preview controls">
        <div className={styles.labIdentity}>
          <span className={styles.devChip}>DEV FIXTURE</span>
          <span className={styles.labNote}>
            Offline Codex DSA package (<strong>52 nodes · 98 edges</strong>) · Zero backend calls or
            writes
          </span>
        </div>
        <div className={styles.labActions}>
          <Link
            href="/design-preview/system-design"
            className="ac-button ac-button-secondary ac-button-sm"
          >
            System Design Lab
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

      <section className={styles.scenarioDeck} aria-label="Learner state selector">
        <div className={styles.scenarioTop}>
          <h2 className={styles.scenarioTitle}>Learner Scenario ({SCENARIO_ORDER.length} states)</h2>
          <div className={styles.surfaceTabs} role="group" aria-label="Learning experience surface">
            <button
              type="button"
              className={`ac-button ac-button-sm ${surface === 'journey' && roadmapMode === 'guided' ? 'ac-button-primary' : 'ac-button-secondary'}`}
              onClick={() => {
                setSurface('journey');
                setRoadmapMode('guided');
              }}
            >
              Guided Path
            </button>
            <button
              type="button"
              className={`ac-button ac-button-sm ${surface === 'journey' && roadmapMode === 'map' ? 'ac-button-primary' : 'ac-button-secondary'}`}
              onClick={() => {
                setSurface('journey');
                setRoadmapMode('map');
              }}
            >
              Full 52-Node Skill Map
            </button>
            <button
              type="button"
              className={`ac-button ac-button-sm ${surface === 'library' ? 'ac-button-primary' : 'ac-button-secondary'}`}
              onClick={() => setSurface('library')}
            >
              Learning Library
            </button>
            <button
              type="button"
              className={`ac-button ac-button-sm ${surface === 'reading' ? 'ac-button-primary' : 'ac-button-secondary'}`}
              onClick={() => {
                const candidate =
                  roadmap.next?.id ??
                  roadmap.nodes.find((n) => !n.locked && n.eligible)?.id ??
                  'contracts';
                setReadingNodeId(candidate);
                setSurface('reading');
              }}
            >
              Reading & YouTube Resources
            </button>
          </div>
        </div>

        <div className={styles.scenarioPills}>
          {SCENARIO_ORDER.map((item) => {
            const st = states[item.key];
            return (
              <button
                key={item.key}
                type="button"
                className={styles.scenarioPill}
                aria-pressed={scenarioKey === item.key}
                onClick={() => setScenarioKey(item.key)}
              >
                <span>{item.label}</span>
                {st && (
                  <span className="ac-tabular" style={{ opacity: 0.72, fontSize: 11.5 }}>
                    {st.roadmap.completed}/{st.roadmap.total}
                  </span>
                )}
              </button>
            );
          })}
        </div>

        <div className={styles.scenarioMeta}>
          <span>{activeMeta.description}</span>
          {surface === 'reading' && (
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
              <span>Inspect lesson:</span>
              <select
                className="ac-select"
                style={{ height: 32, padding: '0 8px', fontSize: 12.5 }}
                value={nodeForReading.id}
                onChange={(e) => setReadingNodeId(e.target.value)}
              >
                {roadmap.nodes.map((n, idx) => (
                  <option key={n.id} value={n.id}>
                    {String(idx + 1).padStart(2, '0')}. {n.title} {n.locked ? '(Locked)' : ''}
                  </option>
                ))}
              </select>
            </label>
          )}
        </div>
      </section>

      {surface === 'library' && (
        <>
          <PageHeading
            title="Astra Journey"
            subtitle="Curated skill roadmaps — structural prerequisite overview, progress, and direct continuation."
            actions={<HeaderStats userId={`preview-${scenarioKey}`} data={achievements} />}
          />
          <SkillMap
            items={libraryItems}
            onOpenRoadmap={() => {
              setSurface('journey');
              setRoadmapMode('guided');
            }}
            onOpenNode={(_rmId, nodeId) => openReading(nodeId)}
          />
        </>
      )}

      {surface === 'journey' && (
        <RoadmapView
          key={`${scenarioKey}:${roadmapMode}`}
          roadmap={roadmap}
          user={PREVIEW_LEARNER}
          pending={false}
          onFollow={() => {}}
          signInHref="/login"
          achievements={achievements}
          initialMode={roadmapMode}
          onOpenNode={openReading}
        />
      )}

      {surface === 'reading' && (
        <ReadingView
          key={`${scenarioKey}:${nodeForReading.id}`}
          id={roadmap.id}
          node={nodeForReading}
          roadmap={roadmap}
          user={PREVIEW_LEARNER}
          pending={false}
          offlinePreview
          previewCatalog={PREVIEW_PROBLEM_CATALOG}
          onMark={() => {}}
          onReload={() => {}}
          onFollow={() => {}}
          signInHref="/login"
          onBackToRoadmap={() => setSurface('journey')}
          onOpenNode={openReading}
        />
      )}
    </AppShell>
  );
}
