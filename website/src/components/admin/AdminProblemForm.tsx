'use client';

import Link from 'next/link';
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { useToast } from '@/components/ToastProvider';
import {
  Icon,
  SearchInput,
  Select,
  StatusBadge,
  TrackSelect,
  buttonStyles,
  type SelectOption,
} from '@/components/ui';
import { ApiError, NetworkError, problemApi } from '@/lib/api';
import { tagLabel } from '@/lib/interview-tags';
import type {
  AdminProblemDetail,
  ContentTrack,
  CreateAdminProblemRequest,
  Difficulty,
  ProblemWriteExample,
  Tag,
  UpdateAdminProblemRequest,
} from '@/lib/types';
import { AdminIcon } from './AdminIcons';
import { AdminApiError, AdminLoadingState, adminCard, adminField } from './AdminStates';

type ProblemFormValues = {
  track: ContentTrack;
  title: string;
  slug: string;
  description: string;
  inputFormat: string;
  outputFormat: string;
  difficulty: Difficulty;
  tagIds: number[];
  examples: ProblemWriteExample[];
  constraints: string[];
  hints: string[];
  timeLimit: string;
  memoryLimit: string;
};

export type AuthoringStep = 1 | 2 | 3 | 4;

const STEP_META: readonly { id: AuthoringStep; title: string; subtitle: string }[] = [
  { id: 1, title: 'Problem info', subtitle: 'Track, title & difficulty' },
  { id: 2, title: 'Statement & examples', subtitle: 'Specification, constraints & I/O' },
  { id: 3, title: 'Tags, limits & testcases', subtitle: 'Topics, bounds & private ZIP' },
  { id: 4, title: 'Review & submission', subtitle: 'Readiness & moderation' },
];

const DIFFICULTY_OPTIONS: readonly SelectOption<Difficulty>[] = [
  { value: 'easy', label: 'Easy', description: 'Foundational concepts and direct implementation' },
  { value: 'medium', label: 'Medium', description: 'Algorithmic trade-offs and multi-step reasoning' },
  { value: 'hard', label: 'Hard', description: 'Advanced data structures or tight complexity bounds' },
];

const JUDGE_MODE_OPTIONS: readonly SelectOption<'standard' | 'queue'>[] = [
  { value: 'standard', label: 'Standard program', description: 'Standard stdin/stdout evaluation' },
  { value: 'queue', label: 'C++17 queue component', description: 'Component harness without disallowed headers' },
];

function errorMessage(err: unknown) {
  if (err instanceof NetworkError) return 'Cannot reach the API gateway.';
  if (err instanceof ApiError) return err.message || `Request failed with ${err.httpStatus}.`;
  return 'Request failed.';
}

function emptyExample(): ProblemWriteExample {
  return { input: '', expected_output: '', explanation: '' };
}

function fromProblem(problem?: AdminProblemDetail): ProblemFormValues {
  return {
    track: problem?.track ?? 'dsa',
    title: problem?.title ?? '',
    slug: problem?.slug ?? '',
    description: problem?.description ?? '',
    inputFormat: problem?.input_format ?? '',
    outputFormat: problem?.output_format ?? '',
    difficulty: problem?.difficulty ?? 'easy',
    tagIds: problem?.tags?.map((tag) => tag.id) ?? [],
    examples: problem?.examples?.length
      ? problem.examples.map((example) => ({
          input: example.input,
          expected_output: example.expected_output,
          explanation: example.explanation ?? '',
        }))
      : [emptyExample()],
    constraints: problem?.constraints ?? [],
    hints: problem?.hints ?? [],
    timeLimit: String(problem?.time_limit ?? 1),
    memoryLimit: String(problem?.memory_limit ?? 256),
  };
}

function normalizeItems(items: string[]) {
  return items.map((item) => item.trim());
}

function buildCreate(values: ProblemFormValues): CreateAdminProblemRequest {
  return {
    track: values.track,
    title: values.title.trim(),
    description: values.description.trim(),
    input_format: values.inputFormat.trim(),
    output_format: values.outputFormat.trim(),
    difficulty: values.difficulty,
    tag_ids: values.tagIds,
    examples: values.examples.map((example) => ({
      input: example.input,
      expected_output: example.expected_output,
      explanation: example.explanation?.trim() || undefined,
    })),
    constraints: normalizeItems(values.constraints),
    hints: normalizeItems(values.hints),
    time_limit: Number(values.timeLimit),
    memory_limit: Number(values.memoryLimit),
  };
}

function buildUpdate(values: ProblemFormValues): UpdateAdminProblemRequest {
  return {
    ...buildCreate(values),
    slug: values.slug.trim(),
  };
}

function validateWithStep(values: ProblemFormValues, mode: 'create' | 'edit'): { step: AuthoringStep; message: string } | null {
  if (values.title.trim().length < 3) {
    return { step: 1, message: 'Title must be at least 3 characters.' };
  }
  if (mode === 'edit' && !values.slug.trim()) {
    return { step: 1, message: 'Slug is required.' };
  }
  if (values.description.trim().length < 3) {
    return { step: 2, message: 'Description must be at least 3 characters.' };
  }
  if (!values.inputFormat.trim()) {
    return { step: 2, message: 'Input format is required.' };
  }
  if (!values.outputFormat.trim()) {
    return { step: 2, message: 'Output format is required.' };
  }
  if (!values.examples.length) {
    return { step: 2, message: 'At least one example is required.' };
  }
  if (values.examples.some((example) => !example.input.trim() || !example.expected_output.trim())) {
    return { step: 2, message: 'Every example needs input and expected output.' };
  }
  if (values.constraints.some((constraint) => !constraint.trim())) {
    return { step: 2, message: 'Complete or remove empty constraints before saving.' };
  }
  if (values.hints.some((hint) => !hint.trim())) {
    return { step: 2, message: 'Complete or remove empty hints before saving.' };
  }
  if (Number(values.timeLimit) <= 0 || Number(values.timeLimit) > 30) {
    return { step: 3, message: 'Time limit must be between 1 and 30 seconds.' };
  }
  if (Number(values.memoryLimit) < 16 || Number(values.memoryLimit) > 1024) {
    return { step: 3, message: 'Memory limit must be between 16 and 1024 MB.' };
  }
  return null;
}

function StringListField({
  label,
  description,
  items,
  onChange,
  multiline = false,
}: {
  label: 'Constraints' | 'Hints';
  description: string;
  items: string[];
  onChange: (items: string[]) => void;
  multiline?: boolean;
}) {
  const itemName = label === 'Constraints' ? 'constraint' : 'hint';

  const updateItem = (index: number, value: string) => {
    onChange(items.map((item, currentIndex) => (currentIndex === index ? value : item)));
  };

  return (
    <section style={{ ...adminCard, padding: 16 }}>
      <div style={{ display: 'grid', gap: 3, marginBottom: items.length ? 12 : 10 }}>
        <h3 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>{label}</h3>
        <p style={{ margin: 0, color: 'var(--text3)', fontSize: 12.5, lineHeight: 1.5 }}>{description}</p>
      </div>
      {items.length > 0 && (
        <div style={{ display: 'grid', gap: 8 }}>
          {items.map((item, index) => {
            const inputId = `${itemName}-${index + 1}`;
            const field = multiline ? (
              <textarea
                id={inputId}
                value={item}
                onChange={(event) => updateItem(index, event.target.value)}
                className="ac-input"
                rows={2}
                style={{ ...adminField, height: 'auto', minHeight: 68, padding: 10, lineHeight: 1.5, resize: 'vertical' }}
              />
            ) : (
              <input
                id={inputId}
                value={item}
                onChange={(event) => updateItem(index, event.target.value)}
                className="ac-input"
                spellCheck={false}
                placeholder="e.g. 1 <= n <= 2 * 10^5"
                style={{ ...adminField, fontFamily: 'var(--font-mono)' }}
              />
            );

            return (
              <div key={index} style={{ display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) auto', gap: 8, alignItems: 'end' }}>
                <label htmlFor={inputId} style={{ display: 'grid', gap: 5, minWidth: 0, fontSize: 12, fontWeight: 600 }}>
                  {label.slice(0, -1)} {index + 1}
                  {field}
                </label>
                <button
                  type="button"
                  aria-label={`Remove ${itemName} ${index + 1}`}
                  title={`Remove ${itemName} ${index + 1}`}
                  onClick={() => onChange(items.filter((_, currentIndex) => currentIndex !== index))}
                  className="ac-hover-surface2"
                  style={{ ...buttonStyles.iconButton(36), color: 'var(--text2)' }}
                >
                  <AdminIcon.X size={16} />
                </button>
              </div>
            );
          })}
        </div>
      )}
      <button
        type="button"
        onClick={() => onChange([...items, ''])}
        className="ac-button ac-button-secondary ac-button-sm"
        style={{ marginTop: items.length ? 10 : 0 }}
      >
        <AdminIcon.Plus size={14} />
        Add {itemName}
      </button>
    </section>
  );
}

export function AdminProblemForm({
  mode,
  problem,
  onSubmit,
  allowPremium = false,
  cancelHref = '/admin/problems',
  wizard = false,
  initialStep = 1,
  step3Slot,
  step4Slot,
  submitLabel,
}: {
  mode: 'create' | 'edit';
  problem?: AdminProblemDetail;
  onSubmit: (body: CreateAdminProblemRequest | UpdateAdminProblemRequest) => Promise<void>;
  allowPremium?: boolean;
  cancelHref?: string;
  wizard?: boolean;
  initialStep?: AuthoringStep;
  step3Slot?: ReactNode;
  step4Slot?: ReactNode;
  submitLabel?: string;
}) {
  const { showToast } = useToast();
  const [step, setStep] = useState<AuthoringStep>(initialStep);
  const [component, setComponent] = useState(false);
  const [restricted, setRestricted] = useState(true);
  const [starter, setStarter] = useState('void queue_push(int value) {\n}\n\nint queue_pop() {\n  return 0;\n}\n');
  const [values, setValues] = useState<ProblemFormValues>(() => fromProblem(problem));
  const [tags, setTags] = useState<Tag[]>([]);
  const [tagQuery, setTagQuery] = useState('');
  const [tagsLoading, setTagsLoading] = useState(true);
  const [tagsError, setTagsError] = useState('');
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);

  const loadTags = useCallback((signal?: AbortSignal) => {
    setTagsLoading(true);
    problemApi
      .tags(signal)
      .then((response) => {
        setTags(response.items ?? []);
        setTagsError('');
      })
      .catch((err) => {
        if (!signal?.aborted) setTagsError(errorMessage(err));
      })
      .finally(() => {
        if (!signal?.aborted) setTagsLoading(false);
      });
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    loadTags(controller.signal);
    return () => controller.abort();
  }, [loadTags]);

  const setValue = <K extends keyof ProblemFormValues>(key: K, value: ProblemFormValues[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
  };

  const updateExample = (index: number, patch: Partial<ProblemWriteExample>) => {
    setValues((current) => ({
      ...current,
      examples: current.examples.map((example, currentIndex) =>
        currentIndex === index ? { ...example, ...patch } : example,
      ),
    }));
  };

  const filteredTags = useMemo(() => {
    const q = tagQuery.trim().toLowerCase();
    if (!q) return tags;
    return tags.filter(
      (tag) => tagLabel(tag).toLowerCase().includes(q) || tag.slug.toLowerCase().includes(q),
    );
  }, [tagQuery, tags]);

  const step1Ready = values.title.trim().length >= 3 && (mode === 'create' || Boolean(values.slug.trim()));
  const step2Ready =
    values.description.trim().length >= 3 &&
    Boolean(values.inputFormat.trim()) &&
    Boolean(values.outputFormat.trim()) &&
    values.examples.length > 0 &&
    values.examples.every((ex) => Boolean(ex.input.trim()) && Boolean(ex.expected_output.trim()));
  const step3Ready =
    Number(values.timeLimit) > 0 &&
    Number(values.timeLimit) <= 30 &&
    Number(values.memoryLimit) >= 16 &&
    Number(values.memoryLimit) <= 1024;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (savingRef.current) return;
    const validationError = validateWithStep(values, mode);
    if (validationError) {
      if (wizard) setStep(validationError.step);
      showToast(validationError.message, 'error');
      return;
    }
    savingRef.current = true;
    setSaving(true);
    try {
      await onSubmit(
        mode === 'create'
          ? {
              ...buildCreate(values),
              ...(component
                ? { judge_mode: 'cpp-queue-v1' as const, starter_code: starter, forbid_includes: restricted }
                : {}),
            }
          : buildUpdate(values),
      );
    } catch (err) {
      showToast(errorMessage(err), 'error');
    } finally {
      setSaving(false);
      savingRef.current = false;
    }
  };

  if (
    mode === 'edit' &&
    problem?.track !== 'dsa' &&
    !(allowPremium && problem?.track === 'beyond-leetcode')
  ) {
    return <p>Inspection only.</p>;
  }

  const fixedTrackText = `Track: ${values.track === 'dsa' ? 'DSA' : 'Beyond LeetCode'} (fixed)`;

  return (
    <form onSubmit={submit} style={{ display: 'grid', gap: 16 }}>
      {wizard && (
        <nav
          aria-label="Authoring steps"
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fit, minmax(185px, 1fr))',
            gap: 8,
            padding: 10,
            borderRadius: 12,
            border: '1px solid var(--border)',
            background: 'var(--surface)',
          }}
        >
          {STEP_META.map((item) => {
            const active = step === item.id;
            const done =
              (item.id === 1 && step1Ready) ||
              (item.id === 2 && step2Ready) ||
              (item.id === 3 && step3Ready && Boolean(problem?.testcase?.has_testcase));
            return (
              <button
                key={item.id}
                type="button"
                aria-current={active ? 'step' : undefined}
                onClick={() => setStep(item.id)}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 10,
                  padding: '9px 12px',
                  borderRadius: 9,
                  border: `1px solid ${active ? 'var(--accent)' : 'var(--border)'}`,
                  background: active ? 'var(--accent-soft)' : 'var(--surface-soft)',
                  color: 'var(--text)',
                  textAlign: 'left',
                }}
              >
                <span
                  aria-hidden="true"
                  style={{
                    display: 'inline-grid',
                    placeItems: 'center',
                    width: 24,
                    height: 24,
                    borderRadius: '50%',
                    flexShrink: 0,
                    fontSize: 12,
                    fontWeight: 600,
                    background: active
                      ? 'var(--accent)'
                      : done
                        ? 'var(--success-bg)'
                        : 'var(--surface2)',
                    color: active
                      ? 'var(--accent-ink)'
                      : done
                        ? 'var(--success)'
                        : 'var(--text2)',
                  }}
                >
                  {done && !active ? <Icon.Check size={13} /> : item.id}
                </span>
                <span style={{ minWidth: 0, display: 'grid' }}>
                  <span style={{ fontSize: 13, fontWeight: 600, lineHeight: 1.25 }}>{item.title}</span>
                  <span style={{ fontSize: 11.5, color: 'var(--text3)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {item.subtitle}
                  </span>
                </span>
              </button>
            );
          })}
        </nav>
      )}

      {/* STEP 1: Problem Information */}
      <div hidden={wizard && step !== 1} style={{ display: wizard && step !== 1 ? 'none' : 'grid', gap: 14 }}>
        <section style={{ ...adminCard, padding: 18, display: 'grid', gap: 14 }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
            <div>
              <h2 style={{ margin: 0, fontSize: 15.5, fontWeight: 600 }}>Problem information</h2>
              <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text3)' }}>
                Establish the title, difficulty tier, and track identity.
              </p>
            </div>
            {!(allowPremium && mode === 'create') && (
              <StatusBadge label={fixedTrackText} tone="neutral" />
            )}
          </div>

          {allowPremium && mode === 'create' && process.env.NEXT_PUBLIC_CPP_TEMPLATE === 'true' && (
            <div style={{ display: 'grid', gap: 10, padding: 12, borderRadius: 8, border: '1px solid var(--border)', background: 'var(--surface-soft)' }}>
              <div style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
                <span>Judge mode</span>
                <Select<'standard' | 'queue'>
                  ariaLabel="Judge mode"
                  value={component ? 'queue' : 'standard'}
                  options={JUDGE_MODE_OPTIONS}
                  onChange={(val) => setComponent(val === 'queue')}
                />
              </div>
              {component && (
                <>
                  <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
                    Starter code
                    <textarea
                      className="ac-input"
                      rows={8}
                      required
                      maxLength={16384}
                      value={starter}
                      onChange={(e) => setStarter(e.target.value)}
                      style={{ ...adminField, height: 'auto', padding: 10, fontFamily: 'var(--font-mono)' }}
                    />
                  </label>
                  <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12.5 }}>
                    <input
                      type="checkbox"
                      checked={restricted}
                      onChange={(e) => setRestricted(e.target.checked)}
                    />
                    Forbid all preprocessor markers, including library includes
                  </label>
                  <p style={{ margin: 0, fontSize: 12, color: 'var(--text3)', lineHeight: 1.5 }}>
                    Use up to 100,000 operations. Start with the count, then use 1 x to push an integer or 2 to pop a nonempty queue. Mode and starter are fixed after creation.
                  </p>
                </>
              )}
            </div>
          )}

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 12 }}>
            {allowPremium && mode === 'create' && (
              <div style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
                <span>Track</span>
                <TrackSelect<ContentTrack>
                  value={values.track}
                  includeAll={false}
                  ariaLabel="Track"
                  onChange={(val) => setValue('track', val)}
                />
              </div>
            )}

            <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
              Title
              <input
                required
                placeholder="e.g. Monotone Window Median"
                value={values.title}
                onChange={(event) => setValue('title', event.target.value)}
                className="ac-input"
                style={adminField}
              />
            </label>

            {mode === 'edit' && (
              <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
                Slug
                <input
                  required
                  value={values.slug}
                  onChange={(event) => setValue('slug', event.target.value)}
                  className="ac-input"
                  style={{ ...adminField, fontFamily: 'var(--font-mono)', fontSize: 12.5 }}
                />
              </label>
            )}

            <div style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
              <span>Difficulty</span>
              <Select<Difficulty>
                ariaLabel="Difficulty"
                value={values.difficulty}
                options={DIFFICULTY_OPTIONS}
                onChange={(val) => setValue('difficulty', val)}
              />
            </div>
          </div>
        </section>
      </div>

      {/* STEP 2: Statement, Formats, Constraints, Hints & Examples */}
      <div hidden={wizard && step !== 2} style={{ display: wizard && step !== 2 ? 'none' : 'grid', gap: 14 }}>
        <section style={{ ...adminCard, padding: 18, display: 'grid', gap: 14 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 15.5, fontWeight: 600 }}>Problem statement & I/O specification</h2>
            <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text3)' }}>
              Write a clear, unambiguous specification and at least one verified public example.
            </p>
          </div>
          <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
            Description
            <textarea
              required
              placeholder="Describe the problem context, formal task, and edge conditions…"
              value={values.description}
              onChange={(event) => setValue('description', event.target.value)}
              className="ac-input"
              rows={7}
              style={{ ...adminField, height: 'auto', minHeight: 150, padding: 10, lineHeight: 1.55, resize: 'vertical' }}
            />
          </label>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: 12 }}>
            <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
              Input format
              <textarea
                required
                placeholder="Explain each line and parameter of stdin…"
                value={values.inputFormat}
                onChange={(event) => setValue('inputFormat', event.target.value)}
                className="ac-input"
                rows={4}
                style={{ ...adminField, height: 'auto', minHeight: 104, padding: 10, lineHeight: 1.55, resize: 'vertical' }}
              />
            </label>
            <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
              Output format
              <textarea
                required
                placeholder="Specify the exact stdout format expected from solutions…"
                value={values.outputFormat}
                onChange={(event) => setValue('outputFormat', event.target.value)}
                className="ac-input"
                rows={4}
                style={{ ...adminField, height: 'auto', minHeight: 104, padding: 10, lineHeight: 1.55, resize: 'vertical' }}
              />
            </label>
          </div>
        </section>

        <StringListField
          label="Constraints"
          description="Add one technical bound per row (rendered in monospace for solvers)."
          items={values.constraints}
          onChange={(constraints) => setValue('constraints', constraints)}
        />

        <section style={{ ...adminCard, padding: 18 }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10, marginBottom: 12 }}>
            <div>
              <h3 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>Public examples</h3>
              <p style={{ margin: '2px 0 0', fontSize: 12, color: 'var(--text3)' }}>
                Shown on the problem page and preloaded into the code workspace Run tab.
              </p>
            </div>
            <button
              type="button"
              onClick={() => setValue('examples', [...values.examples, emptyExample()])}
              className="ac-button ac-button-secondary ac-button-sm"
            >
              <AdminIcon.Plus size={14} />
              Add example
            </button>
          </div>
          <div style={{ display: 'grid', gap: 12 }}>
            {values.examples.map((example, index) => (
              <fieldset
                key={index}
                style={{
                  display: 'grid',
                  gap: 10,
                  margin: 0,
                  padding: 12,
                  border: '1px solid var(--border)',
                  borderRadius: 8,
                  background: 'var(--surface-soft)',
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                  <span style={{ fontSize: 12.5, fontWeight: 600 }}>Example {index + 1}</span>
                  {values.examples.length > 1 && (
                    <button
                      type="button"
                      onClick={() =>
                        setValue(
                          'examples',
                          values.examples.filter((_, currentIndex) => currentIndex !== index),
                        )
                      }
                      className="ac-button ac-button-secondary ac-button-sm"
                      style={{ color: 'var(--error)' }}
                    >
                      Remove
                    </button>
                  )}
                </div>
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 10 }}>
                  <label style={{ display: 'grid', gap: 5, fontSize: 12, fontWeight: 600 }}>
                    Input
                    <textarea
                      required
                      value={example.input}
                      onChange={(event) => updateExample(index, { input: event.target.value })}
                      className="ac-input"
                      rows={3}
                      spellCheck={false}
                      style={{ ...adminField, height: 'auto', minHeight: 84, padding: 10, fontFamily: 'var(--font-mono)', fontSize: 12.5, resize: 'vertical' }}
                    />
                  </label>
                  <label style={{ display: 'grid', gap: 5, fontSize: 12, fontWeight: 600 }}>
                    Output
                    <textarea
                      required
                      value={example.expected_output}
                      onChange={(event) => updateExample(index, { expected_output: event.target.value })}
                      className="ac-input"
                      rows={3}
                      spellCheck={false}
                      style={{ ...adminField, height: 'auto', minHeight: 84, padding: 10, fontFamily: 'var(--font-mono)', fontSize: 12.5, resize: 'vertical' }}
                    />
                  </label>
                </div>
                <label style={{ display: 'grid', gap: 5, fontSize: 12, fontWeight: 600 }}>
                  Explanation <span style={{ color: 'var(--text3)', fontWeight: 400 }}>(optional)</span>
                  <textarea
                    value={example.explanation ?? ''}
                    onChange={(event) => updateExample(index, { explanation: event.target.value })}
                    className="ac-input"
                    rows={2}
                    style={{ ...adminField, height: 'auto', minHeight: 64, padding: 10, resize: 'vertical' }}
                  />
                </label>
              </fieldset>
            ))}
          </div>
        </section>

        <StringListField
          label="Hints"
          description="Optional progressive hints for learners."
          items={values.hints}
          onChange={(hints) => setValue('hints', hints)}
          multiline
        />
      </div>

      {/* STEP 3: Tags, Execution Limits & Private Testcase Package */}
      <div hidden={wizard && step !== 3} style={{ display: wizard && step !== 3 ? 'none' : 'grid', gap: 14 }}>
        <section style={{ ...adminCard, padding: 18, display: 'grid', gap: 12 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 15.5, fontWeight: 600 }}>Execution limits</h2>
            <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text3)' }}>
              Enforced inside the isolated judge sandbox for every official testcase.
            </p>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))', gap: 12 }}>
            <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
              Time limit (seconds)
              <input
                type="number"
                min={1}
                max={30}
                step={0.5}
                value={values.timeLimit}
                onChange={(event) => setValue('timeLimit', event.target.value)}
                className="ac-input"
                style={{ ...adminField, fontFamily: 'var(--font-mono)' }}
              />
            </label>
            <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 600 }}>
              Memory limit (MB)
              <input
                type="number"
                min={16}
                max={1024}
                value={values.memoryLimit}
                onChange={(event) => setValue('memoryLimit', event.target.value)}
                className="ac-input"
                style={{ ...adminField, fontFamily: 'var(--font-mono)' }}
              />
            </label>
          </div>
        </section>

        <section style={{ ...adminCard, padding: 18, display: 'grid', gap: 12 }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
            <div>
              <h2 style={{ margin: 0, fontSize: 15.5, fontWeight: 600 }}>
                Topic & company tags{' '}
                {values.tagIds.length > 0 && (
                  <span style={{ color: 'var(--accent-fg)', fontSize: 13 }}>({values.tagIds.length} selected)</span>
                )}
              </h2>
              <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text3)' }}>
                Classify algorithmic patterns so learners can filter the practice catalog.
              </p>
            </div>
            {tags.length > 10 && (
              <SearchInput
                value={tagQuery}
                onChange={setTagQuery}
                placeholder="Filter tags…"
                ariaLabel="Filter available tags"
                style={{ maxWidth: 220 }}
              />
            )}
          </div>

          {tagsLoading ? (
            <AdminLoadingState title="Loading tags" />
          ) : tagsError ? (
            <AdminApiError title="Could not load tags" error={tagsError} onRetry={() => loadTags()} />
          ) : tags.length === 0 ? (
            <p style={{ margin: 0, color: 'var(--text2)', fontSize: 13 }}>No tags are available.</p>
          ) : (
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 7 }}>
              {filteredTags.map((tag) => {
                const selected = values.tagIds.includes(tag.id);
                return (
                  <label
                    key={tag.id}
                    style={{
                      minHeight: 32,
                      display: 'inline-flex',
                      alignItems: 'center',
                      gap: 6,
                      padding: '0 10px',
                      borderRadius: 999,
                      border: `1px solid ${selected ? 'var(--accent)' : 'var(--border2)'}`,
                      background: selected ? 'var(--accent-soft)' : 'var(--surface)',
                      color: selected ? 'var(--accent-fg)' : 'var(--text)',
                      fontSize: 12.5,
                      fontWeight: selected ? 600 : 500,
                      cursor: 'pointer',
                    }}
                  >
                    <input
                      type="checkbox"
                      checked={selected}
                      onChange={(event) => {
                        setValue(
                          'tagIds',
                          event.target.checked
                            ? [...values.tagIds, tag.id]
                            : values.tagIds.filter((id) => id !== tag.id),
                        );
                      }}
                      style={{ accentColor: 'var(--accent)' }}
                    />
                    {tagLabel(tag)}
                  </label>
                );
              })}
            </div>
          )}
        </section>

        {step3Slot}
      </div>

      {/* STEP 4: Review & Submission Readiness */}
      {wizard && (
        <div hidden={step !== 4} style={{ display: step !== 4 ? 'none' : 'grid', gap: 14 }}>
          <section style={{ ...adminCard, padding: 18, display: 'grid', gap: 14 }}>
            <div>
              <h2 style={{ margin: 0, fontSize: 15.5, fontWeight: 600 }}>Authoring readiness summary</h2>
              <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text3)' }}>
                Verify every required section before saving your draft or submitting for moderation.
              </p>
            </div>
            <div
              style={{
                display: 'grid',
                gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
                gap: 10,
              }}
            >
              <div style={{ padding: 12, borderRadius: 8, border: '1px solid var(--border)', background: 'var(--surface-soft)', display: 'grid', gap: 4 }}>
                <span style={{ fontSize: 11.5, color: 'var(--text3)' }}>1. Problem identity</span>
                <strong style={{ fontSize: 13.5 }}>{values.title.trim() || 'Untitled draft'}</strong>
                <StatusBadge
                  label={step1Ready ? `${values.difficulty.toUpperCase()} · Ready` : 'Title required'}
                  tone={step1Ready ? 'success' : 'warning'}
                  dot
                />
              </div>
              <div style={{ padding: 12, borderRadius: 8, border: '1px solid var(--border)', background: 'var(--surface-soft)', display: 'grid', gap: 4 }}>
                <span style={{ fontSize: 11.5, color: 'var(--text3)' }}>2. Statement & examples</span>
                <strong style={{ fontSize: 13.5 }}>
                  {values.examples.length} example{values.examples.length === 1 ? '' : 's'} · {values.constraints.length} constraint{values.constraints.length === 1 ? '' : 's'}
                </strong>
                <StatusBadge
                  label={step2Ready ? 'Specification complete' : 'Complete statement & examples'}
                  tone={step2Ready ? 'success' : 'warning'}
                  dot
                />
              </div>
              <div style={{ padding: 12, borderRadius: 8, border: '1px solid var(--border)', background: 'var(--surface-soft)', display: 'grid', gap: 4 }}>
                <span style={{ fontSize: 11.5, color: 'var(--text3)' }}>3. Limits & tags</span>
                <strong style={{ fontSize: 13.5 }} className="ac-tabular">
                  {values.timeLimit}s · {values.memoryLimit} MB · {values.tagIds.length} tags
                </strong>
                <StatusBadge
                  label={step3Ready ? 'Limits valid' : 'Check time/memory bounds'}
                  tone={step3Ready ? 'success' : 'warning'}
                  dot
                />
              </div>
            </div>
          </section>
          {step4Slot}
        </div>
      )}

      {/* Footer Navigation & Save Bar */}
      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 10,
          paddingTop: 4,
        }}
      >
        <div style={{ display: 'flex', gap: 8 }}>
          <Link href={cancelHref} className="ac-button ac-button-secondary">
            Cancel
          </Link>
          {wizard && step > 1 && (
            <button
              type="button"
              onClick={() => setStep((s) => Math.max(1, s - 1) as AuthoringStep)}
              className="ac-button ac-button-secondary"
            >
              Previous step
            </button>
          )}
        </div>

        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
          {wizard && step < 4 && (
            <button
              type="button"
              onClick={() => setStep((s) => Math.min(4, s + 1) as AuthoringStep)}
              className="ac-button ac-button-secondary"
            >
              Next: {STEP_META[step].title}
            </button>
          )}
          <button
            type="submit"
            disabled={saving}
            aria-busy={saving}
            className="ac-button ac-button-primary"
          >
            {saving
              ? 'Saving…'
              : submitLabel ?? (mode === 'create' ? 'Create problem' : 'Save changes')}
          </button>
        </div>
      </div>
    </form>
  );
}
