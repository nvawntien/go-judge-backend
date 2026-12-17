'use client';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { roleAtLeast } from '@/components/admin/roles';
import { Select, StatusBadge } from '@/components/primitives';
import { ErrorState, EmptyState } from '@/components/ui';
import { SkillTree } from '../SkillTree';
import { ApiError, CredentialScopeInvalidation } from '@/lib/api';
import { isLearningId, learningError } from '../api';
import { staffLearningApi } from './api';
import {
  blankDefinition,
  blankNode,
  validationError,
  type RoadmapDefinition,
  type DefinitionNode,
} from './validation';
import { NodeEditor } from './NodeEditor';
import styles from './StaffLearning.module.css';

type Mode = { mode: 'home' | 'new' | 'edit'; id?: string; template?: string };
const editHref = (id: string) => `/admin/learning/edit/${encodeURIComponent(id)}`;
export function StaffLearning(props: Mode) {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  if (loading) return <AdminLoadingState />;
  if (!roleAtLeast(user?.role, 'moderator')) return <AdminForbiddenState />;
  return (
    <StaffSession
      key={JSON.stringify([user!.id, user!.role, props.mode, props.id, props.template])}
      {...props}
      credentials={credentials}
      token={token}
    />
  );
}
function StaffSession({
  mode,
  id,
  template,
  credentials,
  token,
}: Mode & { credentials: NotificationCredentialSource; token: object | null }) {
  const router = useRouter();
  const scope = useMemo(
    () => ({ mode, id, template, credentials, token }),
    [mode, id, template, credentials, token],
  );
  const current = useRef(scope);
  current.current = scope;
  const live = useRef<object | null>(null);
  const requests = useRef(new Set<CredentialScopeInvalidation>());
  const [owner, setOwner] = useState<object | null>(null);
  const [templates, setTemplates] = useState<RoadmapDefinition[] | null>(null);
  const [draft, setDraft] = useState<RoadmapDefinition | null>(null);
  const [existing, setExisting] = useState<{ id: string; track: string } | null>(null);
  const [lookup, setLookup] = useState('');
  const [selected, setSelected] = useState(0);
  const [pending, setPending] = useState(false);
  const [uncertain, setUncertain] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [denied, setDenied] = useState(false);
  const [saved, setSaved] = useState(false);
  const [reconciled, setReconciled] = useState(false);
  // React-local edits belong to this exact account/role/route component. They
  // stay hidden until a renewed lease authorizes a fresh owning read.
  const edits = useRef<RoadmapDefinition | null>(null);
  const knownId = useRef<string | null>(null);
  const pendingSaveId = useRef<string | null>(null);
  const [reload, setReload] = useState(0);
  const operation = useRef(false);
  const request = () => {
    const invalidation = new CredentialScopeInvalidation();
    requests.current.add(invalidation);
    const isCurrent = () =>
      live.current === scope &&
      current.current === scope &&
      !!token &&
      credentials.isCurrent(token) &&
      !invalidation.signal.aborted;
    return {
      options: { credentialScope: isCurrent, credentialInvalidation: invalidation },
      isCurrent,
      finish: () => requests.current.delete(invalidation),
    };
  };
  const failure = useCallback((e: unknown) => {
    setSaved(false);
    setReconciled(false);
    if (e instanceof ApiError && [401, 403].includes(e.httpStatus)) {
      requests.current.forEach((r) => r.invalidate());
      requests.current.clear();
      setDraft(null);
      setTemplates(null);
      setExisting(null);
      setUncertain(null);
      setLookup('');
      setDenied(true);
      edits.current = null;
      pendingSaveId.current = null;
    }
    setError(
      e instanceof ApiError && [400, 413].includes(e.httpStatus)
        ? 'The server rejected this definition. Review its fields and size before saving again.'
        : e instanceof ApiError && e.httpStatus === 403
          ? 'Your account cannot access this definition. Check staff permissions and ownership.'
          : e instanceof ApiError && e.httpStatus === 401
            ? 'Sign in again to continue authoring.'
            : learningError(e),
    );
  }, []);
  useEffect(() => {
    const activeRequests = requests.current;
    live.current = scope;
    setOwner(scope);
    setDraft(null);
    setTemplates(null);
    setExisting(null);
    setLookup('');
    setPending(false);
    setUncertain(null);
    setError(null);
    setDenied(false);
    setSaved(false);
    setReconciled(false);
    setSelected(0);
    operation.current = false;
    if (!token)
      return () => {
        if (live.current === scope) live.current = null;
      };
    const invalidation = new CredentialScopeInvalidation();
    activeRequests.add(invalidation);
    const isCurrent = () =>
      live.current === scope &&
      current.current === scope &&
      credentials.isCurrent(token) &&
      !invalidation.signal.aborted;
    const options = { credentialScope: isCurrent, credentialInvalidation: invalidation };
    const load = async () => {
      if (mode === 'edit' && !id) throw new Error('Invalid roadmap ID');
      const target = pendingSaveId.current ?? knownId.current ?? (mode === 'edit' ? id : undefined);
      if (target) {
        const d = await staffLearningApi.get(target, options);
        if (!isCurrent()) return;
        const recovery = pendingSaveId.current !== null;
        const local = edits.current;
        setDraft(
          !recovery && local?.id === d.id && local.track === d.track
            ? { ...local, published: d.published }
            : d,
        );
        setExisting({ id: d.id, track: d.track });
        knownId.current = d.id;
        if (recovery) {
          edits.current = null;
          pendingSaveId.current = null;
          setReconciled(true);
        }
      } else if (mode === 'home' || template) {
        const items = await staffLearningApi.templates(options);
        if (!isCurrent()) return;
        if (mode === 'home') setTemplates(items);
        else {
          const item = items.find((d) => d.id === template);
          if (!item) throw new Error('Template unavailable');
          setDraft({ ...(edits.current ?? item), published: false });
        }
      } else if (isCurrent()) setDraft(edits.current ?? blankDefinition());
    };
    void load()
      .catch((e) => {
        if (isCurrent()) failure(e);
      })
      .finally(() => activeRequests.delete(invalidation));
    return () => {
      if (live.current === scope) live.current = null;
      activeRequests.forEach((r) => r.invalidate());
      activeRequests.clear();
    };
  }, [scope, reload, mode, template, id, credentials, token, failure]);
  const reconcile = async (target: string) => {
    if (operation.current) return;
    operation.current = true;
    setPending(true);
    setError(null);
    setSaved(false);
    const r = request();
    try {
      const d = await staffLearningApi.get(target, r.options);
      if (r.isCurrent()) {
        setDraft(d);
        setExisting({ id: d.id, track: d.track });
        setUncertain(null);
        setSaved(false);
        setReconciled(true);
        edits.current = null;
        pendingSaveId.current = null;
        knownId.current = d.id;
        setSelected(0);
      }
    } catch (e) {
      if (r.isCurrent()) failure(e);
    } finally {
      r.finish();
      if (r.isCurrent()) {
        operation.current = false;
        setPending(false);
      }
    }
  };
  const save = async (published: boolean) => {
    if (!draft || operation.current || uncertain || denied) return;
    const body = { ...draft, published };
    const invalid = validationError(body);
    if (invalid) {
      setError(invalid);
      return;
    }
    operation.current = true;
    setPending(true);
    setError(null);
    setSaved(false);
    setReconciled(false);
    pendingSaveId.current = body.id;
    const r = request();
    try {
      await staffLearningApi.save(body, existing, r.options);
      const d = await staffLearningApi.get(body.id, r.options);
      if (r.isCurrent()) {
        setDraft(d);
        setSelected(
          Math.max(
            0,
            d.nodes.findIndex((n) => n.id === body.nodes[selected]?.id),
          ),
        );
        setExisting({ id: d.id, track: d.track });
        setSaved(true);
        edits.current = null;
        pendingSaveId.current = null;
        knownId.current = d.id;
      }
    } catch (e) {
      if (r.isCurrent()) {
        if (!(e instanceof ApiError && [400, 413].includes(e.httpStatus))) setUncertain(body.id);
        else pendingSaveId.current = null;
        failure(e);
      }
    } finally {
      r.finish();
      if (r.isCurrent()) {
        operation.current = false;
        setPending(false);
      }
    }
  };
  if (owner !== scope || !token || !credentials.isCurrent(token)) return <AdminLoadingState />;
  if (denied)
    return (
      <>
        <ErrorState
          title="Staff access denied"
          detail={error ?? undefined}
          onRetry={() => setReload((v) => v + 1)}
        />
        <p>Your access may have changed. Reload to check your current staff permissions.</p>
      </>
    );
  if (mode === 'home')
    return (
      <div className={styles.workspace}>
        <AdminPageHeader
          eyebrow="Curriculum Studio"
          title="Learning authoring"
          description="Author structured reading roadmaps, prerequisite DAGs, and resource attachments. Drafts remain private until explicitly published."
          icon={<AdminIcon.Learning size={19} />}
          actions={
            <Link href="/admin/learning/new" className="ac-button ac-button-primary" style={{ gap: 6 }}>
              <AdminIcon.Plus size={15} /> Create blank roadmap
            </Link>
          }
        />
        <section className={`ac-panel ${styles.panel}`}>
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10, marginBottom: 10 }}>
            <h2 style={{ margin: 0, fontSize: 16 }}>Open a definition</h2>
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 6, fontSize: 12 }}>
              <span style={{ color: 'var(--text3)' }}>Quick open:</span>
              <Link
                href={editHref('dsa-zero-to-advanced')}
                className="ac-hover-surface2"
                style={{
                  padding: '3px 9px',
                  borderRadius: 6,
                  border: '1px solid var(--border)',
                  background: 'var(--surface2)',
                  fontFamily: 'var(--font-mono)',
                  fontSize: 11.5,
                  color: 'var(--text)',
                  textDecoration: 'none',
                }}
              >
                dsa-zero-to-advanced
              </Link>
              <Link
                href={editHref('design-studio')}
                className="ac-hover-surface2"
                style={{
                  padding: '3px 9px',
                  borderRadius: 6,
                  border: '1px solid var(--border)',
                  background: 'var(--surface2)',
                  fontFamily: 'var(--font-mono)',
                  fontSize: 11.5,
                  color: 'var(--text)',
                  textDecoration: 'none',
                }}
              >
                design-studio
              </Link>
            </div>
          </div>
          <form
            className={styles.actions}
            onSubmit={(e) => {
              e.preventDefault();
              if (!isLearningId(lookup)) {
                setError('Enter an exact valid roadmap ID.');
                return;
              }
              router.push(editHref(lookup));
            }}
          >
            <label style={{ flex: '1 1 240px' }}>
              Roadmap ID
              <input
                className="ac-input"
                value={lookup}
                onChange={(e) => setLookup(e.target.value)}
                placeholder="e.g. dsa-foundations"
              />
            </label>
            <button className="ac-button ac-button-secondary" type="submit">
              Open definition
            </button>
          </form>
          <p className={styles.hint}>Use the exact ID from a saved roadmap to reopen it.</p>
        </section>
        {error && (
          <ErrorState
            title="Learning unavailable"
            detail={error}
            onRetry={() => setReload((v) => v + 1)}
          />
        )}
        <section>
          <h2>Start from a template</h2>
          <p className={styles.hint}>
            Templates are unpublished starting points. Selecting one does not save or publish it.
          </p>
          {!templates && !error && <AdminLoadingState title="Loading templates" />}
          {templates?.length === 0 && (
            <EmptyState
              title="No templates available"
              description="Create a blank roadmap instead."
            />
          )}
          <div className={styles.grid}>
            {templates?.map((t) => (
              <article key={t.id} className={`ac-panel ${styles.panel}`} style={{ display: 'grid', gap: 10 }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                  <h3 style={{ margin: 0, fontSize: 15.5 }}>{t.title}</h3>
                  <StatusBadge tone="neutral">Unpublished</StatusBadge>
                </div>
                <p style={{ margin: 0, fontSize: 13, color: 'var(--text2)' }}>
                  {t.track === 'dsa' ? 'DSA' : t.track === 'system-design' ? 'System Design' : 'Beyond LeetCode'} · {t.nodes.length} nodes ·
                  Unpublished
                </p>
                <div>
                  <Link
                    className="ac-button ac-button-secondary"
                    href={`/admin/learning/new?template=${t.id}`}
                  >
                    Use {t.title}
                  </Link>
                </div>
              </article>
            ))}
          </div>
        </section>
      </div>
    );
  if (!draft)
    return (
      <>
        {error ? (
          <ErrorState
            title="Definition unavailable"
            detail={error}
            onRetry={() => setReload((v) => v + 1)}
          />
        ) : (
          <AdminLoadingState title="Loading definition" />
        )}
        <Link href="/admin/learning">Back to Learning authoring</Link>
      </>
    );
  const editDraft = (value: RoadmapDefinition) => {
    edits.current = value;
    setDraft(value);
    setSaved(false);
    setReconciled(false);
  };
  const updateNode = (index: number, n: DefinitionNode) => {
    editDraft({
      ...draft,
      nodes: draft.nodes.map((v, i) => (i === index ? n : v)),
    });
    setSaved(false);
  };
  return (
    <div className={styles.workspace}>
      <AdminPageHeader
        eyebrow="Curriculum Studio"
        title={existing ? 'Edit roadmap' : 'Create roadmap'}
        icon={<AdminIcon.Learning size={19} />}
        description={
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            <Link href="/admin/learning">Learning authoring</Link>
            <span>/</span>
            <StatusBadge tone={draft.published ? 'success' : 'neutral'} dot>
              {draft.published ? 'Published' : 'Draft'}
            </StatusBadge>
          </span>
        }
      />
      {saved && (
        <p role="status">
          Saved and verified from the server.{' '}
          {draft.published ? 'Published for learners.' : 'Draft is private.'}{' '}
          <Link href={editHref(draft.id)}>Open saved definition</Link>
        </p>
      )}
      {reconciled && (
        <p role="status">
          Definition reconciled from the server. Review its current state before further changes.
        </p>
      )}
      {error && (
        <p id="definition-error" role="alert" className={styles.error}>
          {error}
        </p>
      )}
      {uncertain && (
        <section className={`ac-panel ${styles.panel}`}>
          <h2>Save outcome uncertain</h2>
          <p>
            Reconcile definition {uncertain} before editing or saving again. No mutation will replay
            automatically.
          </p>
          <button
            type="button"
            disabled={pending}
            className="ac-button ac-button-primary"
            onClick={() => void reconcile(uncertain)}
          >
            {pending ? 'Reconciling…' : 'Reconcile from server'}
          </button>
        </section>
      )}
      <form
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          void save(draft.published);
        }}
      >
        <fieldset
          disabled={pending || !!uncertain}
          aria-describedby={error ? 'definition-error' : undefined}
          onBlur={() => {
            if (!pending && !uncertain) setError(validationError(draft));
          }}
        >
          <legend>Roadmap definition</legend>
          <section className={`${styles.grid} ${styles.panel}`}>
            <label>
              Roadmap ID
              <input
                className="ac-input"
                value={draft.id}
                disabled={!!existing}
                onChange={(e) => {
                  editDraft({ ...draft, id: e.target.value });
                  setSaved(false);
                }}
              />
            </label>
            <label>
              Roadmap title
              <input
                className="ac-input"
                value={draft.title}
                onChange={(e) => {
                  editDraft({ ...draft, title: e.target.value });
                  setSaved(false);
                }}
              />
            </label>
            <div>
              <span style={{ display: 'block', marginBottom: 6, color: 'var(--text2)', fontSize: 12.5, fontWeight: 560 }}>
                Track
              </span>
              <Select
                ariaLabel="Track"
                value={draft.track}
                disabled={!!existing}
                options={[
                  { value: 'dsa', label: 'DSA' },
                  { value: 'beyond-leetcode', label: 'Beyond LeetCode' },
                  { value: 'system-design', label: 'System Design' },
                ]}
                onChange={(nextTrack) => {
                  editDraft({ ...draft, track: nextTrack });
                  setSaved(false);
                }}
              />
            </div>
          </section>
          <details>
            <summary>Preview skill tree</summary>
            <SkillTree draft={draft.nodes} onSelect={setSelected} />
          </details>
          <div className={styles.editor}>
            <aside className={styles.outline} aria-label="Ordered nodes">
              <h2>Nodes</h2>
              {draft.nodes.map((n, i) => (
                <button
                  className="ac-button ac-button-secondary"
                  type="button"
                  aria-pressed={selected === i}
                  key={i}
                  onClick={() => setSelected(i)}
                >
                  {i + 1}. {n.title || 'Untitled node'}
                </button>
              ))}
              <button
                className="ac-button ac-button-secondary"
                type="button"
                onClick={() => {
                  setSelected(draft.nodes.length);
                  editDraft({ ...draft, nodes: [...draft.nodes, blankNode()] });
                  setSaved(false);
                }}
              >
                Add node
              </button>
            </aside>
            <section className={styles.fields} aria-label="Selected node">
              <div className={styles.actions}>
                <button
                  type="button"
                  className="ac-button ac-button-secondary"
                  disabled={selected === 0}
                  onClick={() => {
                    const nodes = [...draft.nodes];
                    [nodes[selected - 1], nodes[selected]] = [nodes[selected], nodes[selected - 1]];
                    editDraft({ ...draft, nodes });
                    setSelected(selected - 1);
                    setSaved(false);
                  }}
                >
                  Move node up
                </button>
                <button
                  type="button"
                  className="ac-button ac-button-secondary"
                  disabled={selected === draft.nodes.length - 1}
                  onClick={() => {
                    const nodes = [...draft.nodes];
                    [nodes[selected], nodes[selected + 1]] = [nodes[selected + 1], nodes[selected]];
                    editDraft({ ...draft, nodes });
                    setSelected(selected + 1);
                    setSaved(false);
                  }}
                >
                  Move node down
                </button>
                <button
                  type="button"
                  className="ac-button ac-button-secondary"
                  disabled={draft.nodes.length === 1}
                  onClick={() => {
                    const removed = draft.nodes[selected].id;
                    editDraft({
                      ...draft,
                      nodes: draft.nodes
                        .filter((_, i) => i !== selected)
                        .map((n) => ({
                          ...n,
                          prerequisites: n.prerequisites.filter((p) => p !== removed),
                        })),
                    });
                    setSelected(0);
                    setSaved(false);
                  }}
                >
                  Remove node
                </button>
              </div>
              <NodeEditor
                key={selected}
                node={draft.nodes[selected]}
                nodes={draft.nodes}
                onChange={(n) => updateNode(selected, n)}
              />
            </section>
          </div>
          <hr />
          <div className={styles.actions}>
            <button type="submit" className="ac-button ac-button-primary">
              {pending ? 'Saving…' : draft.published ? 'Save changes' : 'Save draft'}
            </button>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              onClick={() => void save(!draft.published)}
            >
              {draft.published ? 'Unpublish' : 'Publish roadmap'}
            </button>
            <p className={styles.hint}>Publication is explicit. Preview never saves.</p>
          </div>
        </fieldset>
      </form>
    </div>
  );
}
