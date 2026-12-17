'use client';

import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { Select } from '@/components/primitives';
import { Icon } from '@/components/ui';
import type { LearningNode, Roadmap } from './api';
import { getUnitForNodeId, resolveKnowledgeUnits } from './curriculumUnits';
import { SkillDetail, levels, skillStatus } from './SkillTree';
import styles from './FullSkillMap.module.css';

const CARD_W = 164;
const CARD_H = 54;
const COL_PITCH = 216;
const ROW_PITCH = 68;
const PAD_X = 32;
const PAD_TOP = 54;
const PAD_BOTTOM = 32;

export function FullSkillMap({
  roadmap,
  onOpenNode,
}: {
  roadmap: Roadmap;
  onOpenNode?: (nodeId: string) => void;
}) {
  const detailId = useId();
  const viewportRef = useRef<HTMLDivElement>(null);
  const [query, setQuery] = useState('');
  const [unitId, setUnitId] = useState('');
  const [zoom, setZoom] = useState(0.85);
  const [selectedId, setSelectedId] = useState<string>(roadmap.next?.id ?? '');
  const [hoveredId, setHoveredId] = useState<string>('');

  const rows = useMemo(() => levels(roadmap.nodes), [roadmap.nodes]);
  const units = useMemo(() => resolveKnowledgeUnits(roadmap.nodes, rows), [roadmap.nodes, rows]);
  const byId = useMemo(() => new Map<string, LearningNode>(roadmap.nodes.map((n) => [n.id, n])), [roadmap.nodes]);
  const titleOf = useCallback((id: string) => byId.get(id)?.title || id, [byId]);

  const geometry = useMemo(() => {
    if (!rows || rows.length === 0) return null;
    const tallest = Math.max(...rows.map((r) => r.length));
    const width = PAD_X * 2 + (rows.length - 1) * COL_PITCH + CARD_W;
    const height = PAD_TOP + PAD_BOTTOM + Math.max(1, tallest - 1) * ROW_PITCH + CARD_H;
    const required = new Set(roadmap.nodes.flatMap((s) => s.prerequisites));
    const sinks = roadmap.nodes.filter((s) => !required.has(s.id));
    const finalId = roadmap.nodes.length >= 3 && sinks.length === 1 ? sinks[0].id : null;

    const coords = new Map<string, { x: number; y: number; col: number; final: boolean }>();
    const stages: { col: number; x: number; count: number }[] = [];

    rows.forEach((colNodes, col) => {
      const cx = PAD_X + CARD_W / 2 + col * COL_PITCH;
      stages.push({ col, x: cx, count: colNodes.length });
      const midY = PAD_TOP + (height - PAD_TOP - PAD_BOTTOM) / 2;
      colNodes.forEach((skill, idx) => {
        const cy = midY + (idx - (colNodes.length - 1) / 2) * ROW_PITCH;
        coords.set(skill.id, { x: cx, y: cy, col, final: skill.id === finalId });
      });
    });

    const edges: { key: string; from: string; to: string; d: string }[] = [];
    for (const node of roadmap.nodes) {
      const target = coords.get(node.id);
      if (!target) continue;
      for (const pre of node.prerequisites) {
        const source = coords.get(pre);
        if (!source) continue;
        const x1 = source.x + CARD_W / 2;
        const y1 = source.y;
        const x2 = target.x - CARD_W / 2;
        const y2 = target.y;
        const dx = Math.max(36, (x2 - x1) * 0.48);
        edges.push({
          key: `${pre}>${node.id}`,
          from: pre,
          to: node.id,
          d: `M${x1.toFixed(1)} ${y1.toFixed(1)} C${(x1 + dx).toFixed(1)} ${y1.toFixed(1)} ${(x2 - dx).toFixed(1)} ${y2.toFixed(1)} ${x2.toFixed(1)} ${y2.toFixed(1)}`,
        });
      }
    }

    return { width, height, coords, edges, stages };
  }, [rows, roadmap.nodes]);

  const scrollToCoord = useCallback(
    (x: number, y: number, targetZoom = zoom) => {
      const vp = viewportRef.current;
      if (!vp) return;
      const left = Math.max(0, x * targetZoom - vp.clientWidth / 2);
      const top = Math.max(0, y * targetZoom - vp.clientHeight / 2);
      const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
      vp.scrollTo({ left, top, behavior: reduce ? 'auto' : 'smooth' });
    },
    [zoom],
  );

  const fitToView = useCallback(() => {
    const vp = viewportRef.current;
    if (!vp || !geometry) return;
    const ratioX = (vp.clientWidth - 16) / geometry.width;
    const ratioY = (vp.clientHeight - 16) / geometry.height;
    const nextZoom = Math.max(0.42, Math.min(1.15, Math.round(Math.min(ratioX, ratioY) * 100) / 100));
    setZoom(nextZoom);
    vp.scrollTo({ left: 0, top: 0 });
  }, [geometry]);

  useEffect(() => {
    if (!geometry) return;
    const targetId = roadmap.next?.id ?? roadmap.nodes[0]?.id;
    if (!targetId) return;
    const pos = geometry.coords.get(targetId);
    if (pos) scrollToCoord(pos.x, pos.y, zoom);
    // Initial center on mount/roadmap switch only
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [roadmap.id]);

  const trimmedQuery = query.trim().toLowerCase();
  const matchedIds = useMemo(() => {
    if (!trimmedQuery) return null;
    const set = new Set<string>();
    for (const node of roadmap.nodes) {
      if (
        node.title.toLowerCase().includes(trimmedQuery) ||
        node.id.toLowerCase().includes(trimmedQuery)
      ) {
        set.add(node.id);
      }
    }
    return set;
  }, [roadmap.nodes, trimmedQuery]);

  const selectedUnit = useMemo(
    () => (unitId ? units.find((u) => u.id === unitId) ?? null : null),
    [unitId, units],
  );
  const unitNodeIds = useMemo(
    () => (selectedUnit ? new Set(selectedUnit.nodes.map((n) => n.id)) : null),
    [selectedUnit],
  );

  if (!geometry) {
    return <p role="status">Skill map unavailable for invalid prerequisite structure.</p>;
  }

  const focusNode = hoveredId || selectedId;
  const activeNode = selectedId ? byId.get(selectedId) ?? null : null;
  const activeCoord = selectedId ? geometry.coords.get(selectedId) ?? null : null;
  const totalEdges = geometry.edges.length;

  return (
    <section className={styles.wrapper} aria-label="Full curriculum skill map">
      <div className={styles.controls}>
        <div className={styles.searchWrap}>
          <span className={styles.searchIcon} aria-hidden="true">
            <Icon.Search size={14} />
          </span>
          <input
            type="search"
            className={`ac-input ${styles.searchInput}`}
            placeholder="Search 52 skills…"
            aria-label="Search skills in map"
            value={query}
            onChange={(e) => {
              const next = e.target.value;
              setQuery(next);
              const q = next.trim().toLowerCase();
              if (!q) return;
              const first = roadmap.nodes.find(
                (n) => n.title.toLowerCase().includes(q) || n.id.toLowerCase().includes(q),
              );
              if (first) {
                const pos = geometry.coords.get(first.id);
                if (pos) scrollToCoord(pos.x, pos.y);
              }
            }}
          />
        </div>

        <Select
          className={styles.unitSelect}
          ariaLabel="Jump to knowledge group"
          value={unitId}
          minMenuWidth={260}
          options={[
            { value: '', label: `All knowledge groups (${units.length})` },
            ...units.map((u) => ({
              value: u.id,
              label: `${String(u.number).padStart(2, '0')} · ${u.title} (${u.nodes.length})`,
            })),
          ]}
          onChange={(nextId) => {
            setUnitId(nextId);
            const targetUnit = units.find((u) => u.id === nextId);
            const firstNode = targetUnit?.nodes[0];
            if (firstNode) {
              const pos = geometry.coords.get(firstNode.id);
              if (pos) scrollToCoord(pos.x, pos.y);
              setSelectedId(firstNode.id);
            }
          }}
        />

        {roadmap.next && (
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            onClick={() => {
              const id = roadmap.next!.id;
              setSelectedId(id);
              const pos = geometry.coords.get(id);
              if (pos) scrollToCoord(pos.x, pos.y);
            }}
          >
            Locate current skill
          </button>
        )}

        <div className={styles.zoomGroup} role="group" aria-label="Skill map zoom controls">
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            aria-label="Zoom out"
            onClick={() => setZoom((z) => Math.max(0.4, Math.round((z - 0.15) * 100) / 100))}
          >
            −
          </button>
          <span className={`${styles.zoomPct} ac-tabular`}>{Math.round(zoom * 100)}%</span>
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            aria-label="Zoom in"
            onClick={() => setZoom((z) => Math.min(1.4, Math.round((z + 0.15) * 100) / 100))}
          >
            +
          </button>
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            onClick={fitToView}
          >
            Fit to view
          </button>
        </div>
      </div>

      <div className={styles.metaBar}>
        <span className="ac-tabular">
          <strong>{roadmap.nodes.length}</strong> skills · <strong>{totalEdges}</strong> prerequisite
          relationships · <strong>{geometry.stages.length}</strong> dependency stages
        </span>
        {matchedIds && (
          <span role="status" className="ac-tabular">
            {matchedIds.size} matching skill{matchedIds.size === 1 ? '' : 's'}
          </span>
        )}
      </div>

      <div ref={viewportRef} className={styles.viewport}>
        <div
          className={styles.canvasSizer}
          style={{
            width: Math.ceil(geometry.width * zoom),
            height: Math.ceil(geometry.height * zoom),
          }}
        >
          <div
            className={styles.canvas}
            style={{
              width: geometry.width,
              height: geometry.height,
              transform: `scale(${zoom})`,
            }}
          >
            <div className={styles.stageHeaders} aria-hidden="true">
              {geometry.stages.map((st) => (
                <span key={st.col} className={styles.stageLabel} style={{ left: st.x }}>
                  Stage {st.col + 1} · {st.count}
                </span>
              ))}
            </div>

            <svg
              aria-hidden="true"
              className={styles.edges}
              width={geometry.width}
              height={geometry.height}
              viewBox={`0 0 ${geometry.width} ${geometry.height}`}
            >
              {geometry.edges.map((edge) => {
                const done = Boolean(byId.get(edge.from)?.complete);
                const active =
                  focusNode !== '' && (edge.from === focusNode || edge.to === focusNode);
                const dim = focusNode !== '' && !active;
                return (
                  <path
                    key={edge.key}
                    d={edge.d}
                    className={styles.edge}
                    data-done={done || undefined}
                    data-active={active || undefined}
                    data-dim={dim || undefined}
                  />
                );
              })}
            </svg>

            <ol className={styles.nodes} aria-label="All skills in topological dependency order">
              {roadmap.nodes.map((node) => {
                const pos = geometry.coords.get(node.id);
                if (!pos) return null;
                const status = skillStatus(node, roadmap.access);
                const recommended = roadmap.next?.id === node.id;
                const selected = selectedId === node.id;
                const unitMeta = getUnitForNodeId(node.id);
                const inQuery = !matchedIds || matchedIds.has(node.id);
                const inUnit = !unitNodeIds || unitNodeIds.has(node.id);
                const dimmed = !inQuery || !inUnit;

                return (
                  <li
                    key={node.id}
                    className={styles.nodeWrap}
                    style={{ left: pos.x, top: pos.y, width: CARD_W, height: CARD_H }}
                  >
                    <button
                      type="button"
                      className={styles.card}
                      data-map-node={node.id}
                      data-state={status}
                      data-next={recommended || undefined}
                      data-selected={selected || undefined}
                      data-unit-highlight={(unitNodeIds?.has(node.id) ?? false) || undefined}
                      data-dim={dimmed || undefined}
                      aria-pressed={selected}
                      onMouseEnter={() => setHoveredId(node.id)}
                      onMouseLeave={() => setHoveredId((c) => (c === node.id ? '' : c))}
                      onClick={() => setSelectedId(selected ? '' : node.id)}
                    >
                      <span className={styles.badge} aria-hidden="true">
                        {status === 'Completed' ? (
                          <Icon.Check size={13} />
                        ) : status === 'Locked' ? (
                          <Icon.Lock size={12} />
                        ) : pos.final ? (
                          <Icon.Trophy size={13} />
                        ) : (
                          <Icon.BookOpen size={13} />
                        )}
                      </span>
                      <span className={styles.cardCopy}>
                        <strong className={styles.cardTitle}>{node.title}</strong>
                        <span className={`${styles.cardMeta} ac-tabular`}>
                          {unitMeta ? `U${String(unitMeta.number).padStart(2, '0')} · ` : ''}
                          {node.prerequisites.length
                            ? `${node.prerequisites.length} req`
                            : 'Entry'}
                        </span>
                      </span>
                    </button>
                  </li>
                );
              })}
            </ol>
          </div>
        </div>
      </div>

      {activeNode && activeCoord && (
        <div className={styles.detailDock}>
          <SkillDetail
            id={detailId}
            inline
            roadmap={roadmap}
            node={activeNode}
            final={activeCoord.final}
            title={titleOf}
            onOpenNode={onOpenNode}
            onClose={() => setSelectedId('')}
          />
        </div>
      )}
    </section>
  );
}
