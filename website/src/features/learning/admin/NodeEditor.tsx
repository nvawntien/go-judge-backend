'use client';
import { useState } from 'react';
import { RichText } from '@/components/RichText';
import { Select } from '@/components/primitives';
import type { DefinitionNode } from './validation';
import styles from './StaffLearning.module.css';

export function NodeEditor({
  node,
  nodes,
  onChange,
}: {
  node: DefinitionNode;
  nodes: DefinitionNode[];
  onChange: (n: DefinitionNode) => void;
}) {
  const [preview, setPreview] = useState(false);
  return (
    <div className={styles.fields}>
      <div className={styles.grid}>
        <label>
          Node ID
          <input
            className="ac-input"
            value={node.id}
            onChange={(e) => onChange({ ...node, id: e.target.value })}
          />
        </label>
        <label>
          Node title
          <input
            className="ac-input"
            value={node.title}
            onChange={(e) => onChange({ ...node, title: e.target.value })}
          />
        </label>
      </div>
      <fieldset>
        <legend>Prerequisites</legend>
        <p className={styles.hint}>This reading unlocks after every selected node is complete.</p>
        {[
          ...nodes.filter((n) => n.id && n.id !== node.id),
          ...node.prerequisites
            .filter((p) => !nodes.some((n) => n.id === p && n.id !== node.id))
            .map((id) => ({ id, title: `Invalid prerequisite: ${id}` })),
        ].map((n, i) => (
          <label className={styles.check} key={`${n.id}:${i}`}>
            <input
              type="checkbox"
              checked={node.prerequisites.includes(n.id)}
              onChange={(e) =>
                onChange({
                  ...node,
                  prerequisites: e.target.checked
                    ? [...node.prerequisites, n.id]
                    : node.prerequisites.filter((p) => p !== n.id),
                })
              }
            />
            {n.title || n.id}
          </label>
        ))}
        {nodes.length === 1 && (
          <p className={styles.hint}>Add another node to choose prerequisites.</p>
        )}
      </fieldset>
      <div className={styles.actions}>
        <h3 style={{ margin: 0 }}>Reading</h3>
        <button
          type="button"
          className="ac-button ac-button-secondary"
          aria-pressed={preview}
          onClick={() => setPreview((v) => !v)}
        >
          {preview ? 'Hide preview' : 'Preview reading'}
        </button>
      </div>
      <div className={preview ? styles.reading : undefined}>
        <label>
          Markdown reading
          <textarea
            className="ac-input"
            rows={14}
            value={node.reading}
            onChange={(e) => onChange({ ...node, reading: e.target.value })}
          />
        </label>
        {preview && (
          <section className={styles.preview} aria-label="Reading preview">
            <h3>Preview</h3>
            <RichText text={node.reading} />
          </section>
        )}
      </div>
      <fieldset>
        <legend>Practice references</legend>
        <p className={styles.hint}>
          Use exact owning Problem/Quiz IDs. These references never mark practice solved.
        </p>
        {node.practice.map((p, i) => (
          <div key={i} className={styles.grid}>
            <div>
              <span style={{ display: 'block', marginBottom: 6, color: 'var(--text2)', fontSize: 12.5, fontWeight: 560 }}>
                Practice kind {i + 1}
              </span>
              <Select
                ariaLabel={`Practice kind ${i + 1}`}
                value={p.kind}
                options={[
                  { value: 'problem', label: 'Problem' },
                  { value: 'quiz', label: 'Quiz' },
                  { value: 'design', label: 'Design' },
                ]}
                onChange={(nextKind) =>
                  onChange({
                    ...node,
                    practice: node.practice.map((v, j) =>
                      j === i ? { ...v, kind: nextKind } : v,
                    ),
                  })
                }
              />
            </div>
            <label>
              Practice ID {i + 1}
              <input
                className="ac-input"
                value={p.id}
                onChange={(e) =>
                  onChange({
                    ...node,
                    practice: node.practice.map((v, j) =>
                      j === i ? { ...v, id: e.target.value } : v,
                    ),
                  })
                }
              />
            </label>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              onClick={() =>
                onChange({ ...node, practice: node.practice.filter((_, j) => j !== i) })
              }
            >
              Remove practice {i + 1}
            </button>
          </div>
        ))}
        <button
          type="button"
          className="ac-button ac-button-secondary"
          onClick={() =>
            onChange({ ...node, practice: [...node.practice, { kind: 'problem', id: '' }] })
          }
        >
          Add practice reference
        </button>
      </fieldset>
      <fieldset>
        <legend>External resources</legend>
        {node.resources.map((r, i) => (
          <div key={i} className={styles.grid}>
            <label>
              Resource title {i + 1}
              <input
                className="ac-input"
                value={r.title}
                onChange={(e) =>
                  onChange({
                    ...node,
                    resources: node.resources.map((v, j) =>
                      j === i ? { ...v, title: e.target.value } : v,
                    ),
                  })
                }
              />
            </label>
            <label>
              Resource URL {i + 1}
              <input
                type="url"
                className="ac-input"
                value={r.url}
                onChange={(e) =>
                  onChange({
                    ...node,
                    resources: node.resources.map((v, j) =>
                      j === i ? { ...v, url: e.target.value } : v,
                    ),
                  })
                }
              />
            </label>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              onClick={() =>
                onChange({ ...node, resources: node.resources.filter((_, j) => j !== i) })
              }
            >
              Remove resource {i + 1}
            </button>
          </div>
        ))}
        <button
          type="button"
          className="ac-button ac-button-secondary"
          onClick={() =>
            onChange({ ...node, resources: [...node.resources, { title: '', url: '' }] })
          }
        >
          Add resource
        </button>
      </fieldset>
    </div>
  );
}
