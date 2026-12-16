'use client';

import { useId, useRef, useState } from 'react';

export type Box = { id: string; label: string; x: number; y: number };
type Edge = { from: string; to: string; label: string };
export type Drawing = { nodes: Box[]; edges: Edge[]; explanation: string };
export const blank: Drawing = { nodes: [], edges: [], explanation: '' };

const library = [
  'Client',
  'Gateway',
  'Service',
  'Database',
  'Cache',
  'Queue',
  'Worker',
  'Storage',
  'CDN',
];
export function Board({ value, onChange }: { value: Drawing; onChange?: (next: Drawing) => void }) {
  const marker = useId().replaceAll(':', '');
  const [selected, pick] = useState('');
  const [from, connect] = useState('');
  const [label, setLabel] = useState('');
  const drag = useRef<{ id: string; dx: number; dy: number } | null>(null);
  const { nodes, edges } = value;
  const active = nodes.find((n) => n.id === selected);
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
    pick(id);
  }
  return (
    <>
      {onChange && (
        <>
          <p>
            Choose a component, then drag it or move it with the arrow keys. Select a source, click
            Connect, then select the destination.
          </p>
          <div>
            {library.map((name) => (
              <button
                type="button"
                key={name}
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
                  connect('');
                }}
              >
                + {name}
              </button>
            ))}
          </div>
          {active && (
            <p>
              <label>
                Name{' '}
                <input
                  maxLength={40}
                  value={active.label}
                  onChange={(e) =>
                    onChange({
                      ...value,
                      nodes: nodes.map((n) => (n === active ? { ...n, label: e.target.value } : n)),
                    })
                  }
                />
              </label>{' '}
              <label>
                Connection label{' '}
                <input
                  maxLength={48}
                  placeholder="HTTPS"
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                />
              </label>{' '}
              <button type="button" onClick={() => connect(from ? '' : selected)}>
                {from ? 'Cancel connection' : 'Connect'}
              </button>{' '}
              <button
                type="button"
                onClick={() => {
                  onChange({
                    ...value,
                    nodes: nodes.filter((n) => n !== active),
                    edges: edges.filter((e) => e.from !== selected && e.to !== selected),
                  });
                  pick('');
                  connect('');
                }}
              >
                Remove component
              </button>
            </p>
          )}
        </>
      )}
      <div style={{ overflowX: 'auto' }}>
        <div
          style={{
            position: 'relative',
            width: 1000,
            height: 620,
            border: '1px solid var(--border)',
            background: 'var(--surface2)',
          }}
        >
          <svg width="1000" height="620" aria-hidden="true">
            <defs>
              <marker id={marker} markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto">
                <path d="M0 0L8 4L0 8z" fill="currentColor" />
              </marker>
            </defs>
            {edges.map((e) => {
              const a = nodes.find((n) => n.id === e.from)!,
                b = nodes.find((n) => n.id === e.to)!;
              const dx = b.x - a.x,
                dy = b.y - a.y,
                ratio = Math.min(0.49, 1 / Math.max(Math.abs(dx) / 78, Math.abs(dy) / 32));
              return (
                <g key={e.from + ':' + e.to}>
                  <line
                    x1={a.x + 75}
                    y1={a.y + 30}
                    x2={b.x + 75 - dx * ratio}
                    y2={b.y + 30 - dy * ratio}
                    stroke="currentColor"
                    strokeWidth={2}
                    markerEnd={'url(#' + marker + ')'}
                  />
                  <text
                    x={(a.x + b.x) / 2 + 75}
                    y={(a.y + b.y) / 2 + 22}
                    textAnchor="middle"
                    fill="currentColor"
                  >
                    {e.label}
                  </text>
                </g>
              );
            })}
          </svg>
          {nodes.map((n) => (
            <button
              key={n.id}
              type="button"
              disabled={!onChange}
              style={{
                position: 'absolute',
                left: n.x,
                top: n.y,
                width: 150,
                height: 60,
                touchAction: 'none',
                overflowWrap: 'anywhere',
                overflow: 'hidden',
                background: 'var(--surface)',
                color: 'var(--text)',
                border: n.id === selected ? '2px solid var(--accent)' : '1px solid var(--border2)',
                cursor: onChange ? 'move' : 'default',
              }}
              onClick={() => select(n.id)}
              onPointerDown={(e) => {
                if (from) return;
                e.currentTarget.setPointerCapture(e.pointerId);
                drag.current = { id: n.id, dx: e.clientX - n.x, dy: e.clientY - n.y };
              }}
              onLostPointerCapture={() => {
                drag.current = null;
              }}
              onPointerMove={(e) => {
                const d = drag.current;
                if (d?.id === n.id) move(n.id, e.clientX - d.dx, e.clientY - d.dy);
              }}
              onKeyDown={(e) => {
                if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
                  e.preventDefault();
                  move(
                    n.id,
                    n.x + (e.key === 'ArrowRight' ? 10 : e.key === 'ArrowLeft' ? -10 : 0),
                    n.y + (e.key === 'ArrowDown' ? 10 : e.key === 'ArrowUp' ? -10 : 0),
                  );
                }
              }}
            >
              {n.label}
            </button>
          ))}
        </div>
      </div>
      <ul>
        {edges.map((e, i) => (
          <li key={i}>
            {nodes.find((n) => n.id === e.from)?.label} → {nodes.find((n) => n.id === e.to)?.label}{' '}
            {e.label}{' '}
            {onChange && (
              <button
                type="button"
                onClick={() => onChange({ ...value, edges: edges.filter((edge) => edge !== e) })}
              >
                Disconnect
              </button>
            )}
          </li>
        ))}
      </ul>
      {onChange ? (
        <label>
          Explain the flow, failure handling and trade-offs
          <textarea
            style={{ width: '100%' }}
            rows={5}
            required
            minLength={20}
            maxLength={6000}
            value={value.explanation}
            onChange={(e) => onChange({ ...value, explanation: e.target.value })}
          />
        </label>
      ) : (
        <p style={{ whiteSpace: 'pre-wrap' }}>{value.explanation}</p>
      )}
    </>
  );
}
