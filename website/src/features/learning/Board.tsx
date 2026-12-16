'use client';

import { useId, useMemo, useRef, useState } from 'react';
import styles from './SystemDesign.module.css';

export type Box = { id: string; label: string; x: number; y: number };
export type Edge = { from: string; to: string; label: string };
export type Drawing = { nodes: Box[]; edges: Edge[]; explanation: string };
export const blank: Drawing = { nodes: [], edges: [], explanation: '' };

const LIBRARY = [
  'Client',
  'Gateway',
  'Service',
  'Database',
  'Cache',
  'Queue',
  'Worker',
  'Storage',
  'CDN',
] as const;

const ZOOM_STEPS = [0.75, 1, 1.25] as const;

export function isDiagramConnected(drawing: Drawing): boolean {
  if (drawing.nodes.length < 2 || drawing.edges.length < 1) return false;
  const adjacency = new Map<string, string[]>();
  for (const node of drawing.nodes) {
    if (adjacency.has(node.id)) return false;
    adjacency.set(node.id, []);
  }
  for (const edge of drawing.edges) {
    if (!adjacency.has(edge.from) || !adjacency.has(edge.to) || edge.from === edge.to) {
      return false;
    }
    adjacency.get(edge.from)!.push(edge.to);
    adjacency.get(edge.to)!.push(edge.from);
  }
  const visited = new Set<string>();
  const queue = [drawing.nodes[0].id];
  visited.add(drawing.nodes[0].id);
  while (queue.length > 0) {
    const current = queue.shift()!;
    for (const neighbor of adjacency.get(current) ?? []) {
      if (!visited.has(neighbor)) {
        visited.add(neighbor);
        queue.push(neighbor);
      }
    }
  }
  return visited.size === adjacency.size;
}

export function Board({
  value,
  onChange,
}: {
  value: Drawing;
  onChange?: (next: Drawing) => void;
}) {
  const marker = useId().replaceAll(':', '');
  const markerActive = `${marker}-active`;
  const [selected, pick] = useState('');
  const [selectedEdgeKey, setSelectedEdgeKey] = useState('');
  const [from, connect] = useState('');
  const [label, setLabel] = useState('');
  const [zoomIndex, setZoomIndex] = useState(1);
  const scale = ZOOM_STEPS[zoomIndex];
  const drag = useRef<{
    id: string;
    startClientX: number;
    startClientY: number;
    startX: number;
    startY: number;
  } | null>(null);

  const { nodes, edges } = value;
  const active = nodes.find((n) => n.id === selected);
  const selectedEdge = useMemo(
    () => edges.find((e) => `${e.from}:${e.to}` === selectedEdgeKey),
    [edges, selectedEdgeKey],
  );
  const allConnected = useMemo(() => isDiagramConnected(value), [value]);

  const move = (id: string, x: number, y: number) =>
    onChange?.({
      ...value,
      nodes: nodes.map((n) =>
        n.id === id
          ? {
              ...n,
              x: Math.round(Math.min(840, Math.max(0, x))),
              y: Math.round(Math.min(550, Math.max(0, y))),
            }
          : n,
      ),
    });

  function select(id: string) {
    if (
      from &&
      from !== id &&
      !edges.some((e) => e.from === from && e.to === id) &&
      edges.length < 96
    ) {
      onChange?.({ ...value, edges: [...edges, { from, to: id, label }] });
      setLabel('');
    }
    connect('');
    setSelectedEdgeKey('');
    pick(id);
  }

  function removeActiveNode() {
    if (!onChange || !active) return;
    onChange({
      ...value,
      nodes: nodes.filter((n) => n !== active),
      edges: edges.filter((e) => e.from !== selected && e.to !== selected),
    });
    pick('');
    connect('');
    setSelectedEdgeKey('');
  }

  return (
    <div className={styles.boardShell}>
      {onChange && (
        <div className={styles.boardToolbar}>
          <div className={styles.boardToolbarTop}>
            <p className={styles.boardGuidance}>
              Insert components, drag or nudge with Arrow keys. Select a source, enter an optional
              connection label, click <strong>Connect</strong>, then click the target component.
            </p>
            <div className={styles.boardControlsRight}>
              <span className={styles.boardCounter}>
                {nodes.length}/32 nodes · {edges.length}/96 edges
              </span>
              <button
                type="button"
                className="ac-button ac-button-secondary ac-button-sm"
                disabled={zoomIndex === 0}
                aria-label="Zoom out canvas"
                onClick={() => setZoomIndex((i) => Math.max(0, i - 1))}
              >
                −
              </button>
              <button
                type="button"
                className="ac-button ac-button-ghost ac-button-sm ac-tabular"
                aria-label="Reset canvas zoom"
                onClick={() => setZoomIndex(1)}
              >
                {Math.round(scale * 100)}%
              </button>
              <button
                type="button"
                className="ac-button ac-button-secondary ac-button-sm"
                disabled={zoomIndex === ZOOM_STEPS.length - 1}
                aria-label="Zoom in canvas"
                onClick={() => setZoomIndex((i) => Math.min(ZOOM_STEPS.length - 1, i + 1))}
              >
                +
              </button>
              {(nodes.length > 0 || edges.length > 0) && (
                <button
                  type="button"
                  className="ac-button ac-button-ghost ac-button-sm"
                  onClick={() => {
                    if (window.confirm('Clear all components and connections from the canvas?')) {
                      onChange({ ...value, nodes: [], edges: [] });
                      pick('');
                      connect('');
                      setSelectedEdgeKey('');
                    }
                  }}
                >
                  Reset diagram
                </button>
              )}
            </div>
          </div>

          <div className={styles.palette} role="group" aria-label="Architecture component palette">
            {LIBRARY.map((name) => (
              <button
                type="button"
                key={name}
                className={styles.paletteBtn}
                disabled={nodes.length >= 32}
                onClick={() => {
                  const id = crypto.randomUUID();
                  let slot = 0;
                  while (
                    nodes.some(
                      (n) =>
                        n.x === 20 + (slot % 5) * 195 && n.y === 20 + Math.floor(slot / 5) * 80,
                    )
                  )
                    slot++;
                  onChange({
                    ...value,
                    nodes: [
                      ...nodes,
                      {
                        id,
                        label: name,
                        x: 20 + (slot % 5) * 195,
                        y: 20 + Math.floor(slot / 5) * 80,
                      },
                    ],
                  });
                  pick(id);
                  setSelectedEdgeKey('');
                  connect('');
                }}
              >
                + {name}
              </button>
            ))}
          </div>

          {active && (
            <div className={styles.inspectorBar} role="region" aria-label="Selected component">
              <label className={styles.inspectorField}>
                Name
                <input
                  className="ac-input"
                  maxLength={40}
                  value={active.label}
                  onChange={(e) =>
                    onChange({
                      ...value,
                      nodes: nodes.map((n) => (n === active ? { ...n, label: e.target.value } : n)),
                    })
                  }
                />
              </label>
              <label className={styles.inspectorField}>
                Connection label
                <input
                  className="ac-input"
                  maxLength={48}
                  placeholder="HTTPS"
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                />
              </label>
              <div className={styles.inspectorActions}>
                <button
                  type="button"
                  className={
                    from
                      ? 'ac-button ac-button-secondary ac-button-sm'
                      : 'ac-button ac-button-primary ac-button-sm'
                  }
                  onClick={() => connect(from ? '' : selected)}
                >
                  {from ? 'Cancel connection' : 'Connect'}
                </button>
                <button
                  type="button"
                  className="ac-button ac-button-danger ac-button-sm"
                  onClick={removeActiveNode}
                >
                  Remove component
                </button>
                {from && (
                  <span className={styles.connectingHint} role="status">
                    Select destination node…
                  </span>
                )}
              </div>
            </div>
          )}

          {!active && selectedEdge && (
            <div className={styles.inspectorBar} role="region" aria-label="Selected connection">
              <label className={styles.inspectorField}>
                Edit connection label
                <input
                  className="ac-input"
                  maxLength={48}
                  placeholder="Protocol / payload"
                  value={selectedEdge.label}
                  onChange={(e) =>
                    onChange({
                      ...value,
                      edges: edges.map((edge) =>
                        edge === selectedEdge ? { ...edge, label: e.target.value } : edge,
                      ),
                    })
                  }
                />
              </label>
              <div className={styles.inspectorActions}>
                <button
                  type="button"
                  className="ac-button ac-button-secondary ac-button-sm"
                  onClick={() => setSelectedEdgeKey('')}
                >
                  Done
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {!onChange && (
        <div className={styles.boardToolbarTop}>
          <span className={styles.boardCounter}>
            Architecture diagram · {nodes.length} components · {edges.length} connections
          </span>
          <div className={styles.boardControlsRight}>
            <button
              type="button"
              className="ac-button ac-button-secondary ac-button-sm"
              disabled={zoomIndex === 0}
              aria-label="Zoom out canvas"
              onClick={() => setZoomIndex((i) => Math.max(0, i - 1))}
            >
              −
            </button>
            <button
              type="button"
              className="ac-button ac-button-ghost ac-button-sm ac-tabular"
              onClick={() => setZoomIndex(1)}
            >
              {Math.round(scale * 100)}%
            </button>
            <button
              type="button"
              className="ac-button ac-button-secondary ac-button-sm"
              disabled={zoomIndex === ZOOM_STEPS.length - 1}
              aria-label="Zoom in canvas"
              onClick={() => setZoomIndex((i) => Math.min(ZOOM_STEPS.length - 1, i + 1))}
            >
              +
            </button>
          </div>
        </div>
      )}

      <div className={styles.canvasViewport}>
        <div
          style={{
            width: Math.round(1000 * scale),
            height: Math.round(620 * scale),
            overflow: 'hidden',
          }}
        >
          <div
            className={styles.canvasZoomWrap}
            style={{ transform: scale === 1 ? undefined : `scale(${scale})` }}
          >
            <div className={styles.canvasStage}>
              {nodes.length === 0 && onChange && (
                <div className={styles.canvasEmptyHint} aria-hidden="true">
                  <div className={styles.canvasEmptyCard}>
                    <strong>Architecture Canvas Ready</strong>
                    <br />
                    Add components from the toolbar above (for example <code>+ Client</code>,{' '}
                    <code>+ Gateway</code>, <code>+ Database</code>) and connect every block into a
                    coherent system flow.
                  </div>
                </div>
              )}
              <svg
                width="1000"
                height="620"
                aria-hidden="true"
                className={styles.canvasSvg}
              >
                <defs>
                  <marker
                    id={marker}
                    markerWidth="8"
                    markerHeight="8"
                    refX="7"
                    refY="4"
                    orient="auto"
                  >
                    <path d="M0 0L8 4L0 8z" fill="var(--border-strong, var(--text3))" />
                  </marker>
                  <marker
                    id={markerActive}
                    markerWidth="8"
                    markerHeight="8"
                    refX="7"
                    refY="4"
                    orient="auto"
                  >
                    <path d="M0 0L8 4L0 8z" fill="var(--accent)" />
                  </marker>
                </defs>
                {edges.map((e) => {
                  const a = nodes.find((n) => n.id === e.from);
                  const b = nodes.find((n) => n.id === e.to);
                  if (!a || !b) return null;
                  const key = `${e.from}:${e.to}`;
                  const isSelected = key === selectedEdgeKey || e.from === selected || e.to === selected;
                  const dx = b.x - a.x;
                  const dy = b.y - a.y;
                  const ratio = Math.min(0.49, 1 / Math.max(Math.abs(dx) / 78, Math.abs(dy) / 32));
                  return (
                    <g key={key}>
                      <line
                        x1={a.x + 75}
                        y1={a.y + 30}
                        x2={b.x + 75 - dx * ratio}
                        y2={b.y + 30 - dy * ratio}
                        className={styles.edgeLine}
                        data-selected={isSelected || undefined}
                        markerEnd={`url(#${isSelected ? markerActive : marker})`}
                      />
                    </g>
                  );
                })}
              </svg>
              {nodes.map((n) => (
                <button
                  key={n.id}
                  type="button"
                  disabled={!onChange}
                  aria-label={n.label}
                  className={styles.canvasNode}
                  data-selected={n.id === selected || undefined}
                  data-source={n.id === from || undefined}
                  style={{
                    left: n.x,
                    top: n.y,
                    cursor: onChange ? (from ? 'crosshair' : 'move') : 'default',
                  }}
                  onClick={() => select(n.id)}
                  onPointerDown={(e) => {
                    if (!onChange || from) return;
                    e.currentTarget.setPointerCapture(e.pointerId);
                    drag.current = {
                      id: n.id,
                      startClientX: e.clientX,
                      startClientY: e.clientY,
                      startX: n.x,
                      startY: n.y,
                    };
                  }}
                  onLostPointerCapture={() => {
                    drag.current = null;
                  }}
                  onPointerMove={(e) => {
                    const d = drag.current;
                    if (d?.id === n.id) {
                      move(
                        n.id,
                        d.startX + (e.clientX - d.startClientX) / scale,
                        d.startY + (e.clientY - d.startClientY) / scale,
                      );
                    }
                  }}
                  onKeyDown={(e) => {
                    const step = e.shiftKey ? 25 : 10;
                    if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
                      e.preventDefault();
                      move(
                        n.id,
                        n.x + (e.key === 'ArrowRight' ? step : e.key === 'ArrowLeft' ? -step : 0),
                        n.y + (e.key === 'ArrowDown' ? step : e.key === 'ArrowUp' ? -step : 0),
                      );
                    } else if (e.key === 'Escape' && from) {
                      e.preventDefault();
                      connect('');
                    }
                  }}
                >
                  {n.label}
                </button>
              ))}
              <svg
                width="1000"
                height="620"
                aria-hidden="true"
                className={styles.canvasLabelsSvg}
              >
                {edges.map((e) => {
                  if (!e.label) return null;
                  const a = nodes.find((n) => n.id === e.from);
                  const b = nodes.find((n) => n.id === e.to);
                  if (!a || !b) return null;
                  const dx = b.x - a.x;
                  const dy = b.y - a.y;
                  const ratio = Math.min(0.45, 1 / Math.max(Math.abs(dx) / 78, Math.abs(dy) / 32));
                  const x1 = a.x + 75 + dx * ratio;
                  const y1 = a.y + 30 + dy * ratio;
                  const x2 = b.x + 75 - dx * ratio;
                  const y2 = b.y + 30 - dy * ratio;
                  const midX = (x1 + x2) / 2;
                  const midY = (y1 + y2) / 2;
                  const pillW = Math.min(220, Math.max(44, e.label.length * 7.2 + 16));
                  return (
                    <g key={`lbl:${e.from}:${e.to}`}>
                      <rect
                        x={midX - pillW / 2}
                        y={midY - 10}
                        width={pillW}
                        height={20}
                        rx={6}
                        className={styles.edgePillBg}
                      />
                      <text
                        x={midX}
                        y={midY + 4}
                        textAnchor="middle"
                        className={styles.edgePillText}
                      >
                        {e.label}
                      </text>
                    </g>
                  );
                })}
              </svg>
            </div>
          </div>
        </div>
      </div>

      <ul className={styles.edgeList} aria-label="Diagram connections">
        {edges.map((e, i) => {
          const key = `${e.from}:${e.to}`;
          const fromLabel = nodes.find((n) => n.id === e.from)?.label ?? e.from;
          const toLabel = nodes.find((n) => n.id === e.to)?.label ?? e.to;
          return (
            <li
              key={key + ':' + i}
              className={styles.edgeChip}
              data-selected={key === selectedEdgeKey || undefined}
            >
              <span>
                {fromLabel} → {toLabel}
                {e.label ? ` · ${e.label}` : ''}
              </span>
              {onChange && (
                <>
                  <button
                    type="button"
                    className={styles.edgeDisconnect}
                    onClick={() => {
                      pick('');
                      setSelectedEdgeKey(key === selectedEdgeKey ? '' : key);
                    }}
                  >
                    {key === selectedEdgeKey ? 'Close' : 'Label'}
                  </button>
                  <button
                    type="button"
                    className={styles.edgeDisconnect}
                    onClick={() => {
                      onChange({ ...value, edges: edges.filter((edge) => edge !== e) });
                      if (selectedEdgeKey === key) setSelectedEdgeKey('');
                    }}
                  >
                    Disconnect
                  </button>
                </>
              )}
            </li>
          );
        })}
      </ul>

      {onChange ? (
        <div className={styles.explanationSection}>
          <label className={styles.explanationLabel}>
            <span className={styles.explanationHead}>
              <span>Explain the flow, failure handling and trade-offs</span>
              <span className={styles.charCount}>{value.explanation.length} / 6,000 chars</span>
            </span>
            <textarea
              className="ac-input"
              style={{ width: '100%', minHeight: 132, lineHeight: 1.6 }}
              rows={5}
              required
              minLength={20}
              maxLength={6000}
              placeholder="Describe request/data flow, capacity bottlenecks, caching or storage invariants, failure recovery, and key architectural trade-offs (minimum 20 characters)…"
              value={value.explanation}
              onChange={(e) => onChange({ ...value, explanation: e.target.value })}
            />
          </label>
          <div className={styles.readinessChecks} aria-label="Diagram readiness">
            <span className={styles.checkPill} data-ok={String(nodes.length >= 2)}>
              {nodes.length >= 2 ? '✓' : '○'} ≥ 2 components
            </span>
            <span className={styles.checkPill} data-ok={String(allConnected)}>
              {allConnected ? '✓' : '○'} All components connected
            </span>
            <span
              className={styles.checkPill}
              data-ok={String(value.explanation.trim().length >= 20)}
            >
              {value.explanation.trim().length >= 20 ? '✓' : '○'} Explanation ≥ 20 chars
            </span>
          </div>
        </div>
      ) : (
        <p className={styles.readonlyExplanation}>{value.explanation}</p>
      )}
    </div>
  );
}
