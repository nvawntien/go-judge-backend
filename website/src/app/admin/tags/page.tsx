'use client';

import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminPageHeader,
  AdminApiError,
  AdminLoadingState,
  adminCard,
  adminField,
} from '@/components/admin/AdminStates';
import { AdminTableShell, DateText, adminTd, adminTh } from '@/components/admin/AdminData';
import {
  ActionMenu,
  FilterToolbar,
  MetricCard,
  Modal,
  SearchInput,
  SegmentedControl,
  StatusBadge,
} from '@/components/primitives';
import { useToast } from '@/components/ToastProvider';
import { buttonStyles } from '@/components/ui';
import { ApiError, NetworkError, adminTagApi } from '@/lib/api';
import { isCompany } from '@/lib/interview-tags';
import type { AdminTag, CreateAdminTagRequest, UpdateAdminTagRequest } from '@/lib/types';

type TagForm = {
  name: string;
  slug: string;
  description: string;
  is_active: boolean;
};

type TagKindFilter = 'all' | 'topics' | 'companies' | 'inactive';

const KIND_TABS: readonly { value: TagKindFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'topics', label: 'Topics' },
  { value: 'companies', label: 'Companies' },
  { value: 'inactive', label: 'Inactive' },
];

const emptyTagForm: TagForm = { name: '', slug: '', description: '', is_active: true };

function slugPreview(name: string) {
  return name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

function errorMessage(err: unknown) {
  if (err instanceof NetworkError) return 'Cannot reach the API gateway.';
  if (err instanceof ApiError) return err.message || `Request failed with ${err.httpStatus}.`;
  return 'Request failed.';
}

function toBody(form: TagForm): CreateAdminTagRequest {
  return {
    name: form.name.trim(),
    slug: form.slug.trim() || undefined,
    description: form.description.trim() || undefined,
    is_active: form.is_active,
  };
}

export default function AdminTagsPage() {
  const { showToast } = useToast();
  const [items, setItems] = useState<AdminTag[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [createForm, setCreateForm] = useState<TagForm>(emptyTagForm);
  const [company, setCompany] = useState(false);
  const companySlug = 'company-' + slugPreview(createForm.name);
  const [search, setSearch] = useState('');
  const [kindFilter, setKindFilter] = useState<TagKindFilter>('all');
  const [editTarget, setEditTarget] = useState<AdminTag | null>(null);
  const [editForm, setEditForm] = useState<TagForm>(emptyTagForm);
  const [deleteTarget, setDeleteTarget] = useState<AdminTag | null>(null);
  const [busyId, setBusyId] = useState<number | 'create' | null>(null);
  const busyRef = useRef(false);

  const stats = useMemo(() => {
    let active = 0;
    let companies = 0;
    for (const tag of items) {
      if (tag.is_active) active += 1;
      if (isCompany(tag.slug)) companies += 1;
    }
    return { total: items.length, active, companies, topics: items.length - companies };
  }, [items]);

  const filteredItems = useMemo(() => {
    const q = search.trim().toLowerCase();
    return items.filter((tag) => {
      if (kindFilter === 'topics' && isCompany(tag.slug)) return false;
      if (kindFilter === 'companies' && !isCompany(tag.slug)) return false;
      if (kindFilter === 'inactive' && tag.is_active) return false;
      if (!q) return true;
      return (
        tag.name.toLowerCase().includes(q) ||
        tag.slug.toLowerCase().includes(q) ||
        (tag.description ?? '').toLowerCase().includes(q)
      );
    });
  }, [items, kindFilter, search]);

  const load = useCallback((signal?: AbortSignal) => {
    setLoading(true);
    setError('');
    adminTagApi
      .list(signal)
      .then((res) => setItems(res.items ?? []))
      .catch((err) => {
        if (!signal?.aborted) setError(errorMessage(err));
      })
      .finally(() => {
        if (!signal?.aborted) setLoading(false);
      });
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal);
    return () => controller.abort();
  }, [load]);

  const createTag = async (event: FormEvent) => {
    event.preventDefault();
    if (busyRef.current) return;
    if (!createForm.name.trim()) {
      showToast('Tag name is required', 'error');
      return;
    }
    busyRef.current = true;
    setBusyId('create');
    try {
      await adminTagApi.create(toBody(company ? { ...createForm, slug: companySlug } : createForm));
      setCompany(false);
      showToast('Tag created', 'success');
      setCreateForm(emptyTagForm);
      load();
    } catch (err) {
      showToast(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
      busyRef.current = false;
    }
  };

  const openEdit = (tag: AdminTag) => {
    setEditTarget(tag);
    setEditForm({
      name: tag.name,
      slug: tag.slug,
      description: tag.description ?? '',
      is_active: tag.is_active,
    });
  };

  const updateTag = async (event: FormEvent) => {
    event.preventDefault();
    if (!editTarget || busyRef.current) return;
    busyRef.current = true;
    setBusyId(editTarget.id);
    try {
      await adminTagApi.update(editTarget.id, toBody(editForm) as UpdateAdminTagRequest);
      showToast('Tag updated', 'success');
      setEditTarget(null);
      load();
    } catch (err) {
      showToast(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
      busyRef.current = false;
    }
  };

  const deleteTag = async () => {
    if (!deleteTarget || busyRef.current) return;
    busyRef.current = true;
    setBusyId(deleteTarget.id);
    try {
      await adminTagApi.delete(deleteTarget.id);
      showToast('Tag deactivated', 'success');
      setDeleteTarget(null);
      load();
    } catch (err) {
      showToast(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
      busyRef.current = false;
    }
  };

  return (
    <>
      <AdminPageHeader
        eyebrow="Catalog Taxonomy"
        title="Tags"
        description="Maintain canonical topic and company slugs attached to coding problems, Beyond LeetCode exercises, and community discussions."
        icon={<AdminIcon.Tags size={19} />}
        actions={
          <button type="button" onClick={() => load()} className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
            <AdminIcon.Refresh size={15} /> Refresh
          </button>
        }
      />

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 176px), 1fr))',
          gap: 12,
          marginBottom: 16,
        }}
      >
        <MetricCard label="Total tags" value={loading && !items.length ? '—' : stats.total} sub="Taxonomy entries" accent="neutral" icon={<AdminIcon.Tags size={16} />} />
        <MetricCard label="Active tags" value={loading && !items.length ? '—' : stats.active} sub="Selectable by authors" accent="success" />
        <MetricCard label="Topic tags" value={loading && !items.length ? '—' : stats.topics} sub="Algorithm & domain tags" accent="brand" />
        <MetricCard label="Company tags" value={loading && !items.length ? '—' : stats.companies} sub="company-* attribution" accent="info" />
      </div>

      <form
        onSubmit={createTag}
        style={{
          ...adminCard,
          padding: '16px 18px',
          marginBottom: 16,
          display: 'grid',
          gap: 12,
        }}
      >
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 14.5, fontWeight: 700 }}>Create taxonomy tag</h2>
            <p style={{ margin: '2px 0 0', fontSize: 12, color: 'var(--text2)' }}>
              Enable <strong>Interview company</strong> to enforce the canonical <code>company-*</code> slug prefix and public attribution requirement.
            </p>
          </div>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 14 }}>
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: 7, fontSize: 12.5, fontWeight: 600, cursor: 'pointer' }}>
              <input type="checkbox" checked={company} onChange={(event) => setCompany(event.target.checked)} />
              Interview company
            </label>
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: 7, fontSize: 12.5, fontWeight: 600, cursor: 'pointer' }}>
              <input
                type="checkbox"
                checked={createForm.is_active}
                onChange={(event) => setCreateForm((current) => ({ ...current, is_active: event.target.checked }))}
              />
              Active immediately
            </label>
          </div>
        </div>

        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 190px), 1fr))',
            gap: 10,
            alignItems: 'end',
          }}
        >
          <label style={{ display: 'grid', gap: 5, fontSize: 12, fontWeight: 650, color: 'var(--text2)' }}>
            Name
            <input
              maxLength={64}
              placeholder={company ? 'e.g. Google' : 'e.g. Dynamic Programming'}
              value={createForm.name}
              onChange={(event) => setCreateForm((current) => ({ ...current, name: event.target.value }))}
              className="ac-input"
              style={adminField}
              required
            />
          </label>
          <label style={{ display: 'grid', gap: 5, fontSize: 12, fontWeight: 650, color: 'var(--text2)' }}>
            Slug
            <input
              maxLength={64}
              readOnly={company}
              value={company ? companySlug : createForm.slug}
              onChange={(event) => setCreateForm((current) => ({ ...current, slug: event.target.value }))}
              placeholder={slugPreview(createForm.name) || 'auto-generated'}
              className="ac-input"
              style={{ ...adminField, fontFamily: 'var(--font-mono)', fontSize: 12.5 }}
            />
          </label>
          <label style={{ display: 'grid', gap: 5, fontSize: 12, fontWeight: 650, color: 'var(--text2)', gridColumn: 'span 1' }}>
            {company ? 'Public attribution' : 'Description (optional)'}
            <input
              required={company}
              maxLength={255}
              placeholder={company ? 'Public source attribution…' : 'Short topic summary…'}
              value={createForm.description}
              onChange={(event) => setCreateForm((current) => ({ ...current, description: event.target.value }))}
              className="ac-input"
              style={adminField}
            />
          </label>
          <button
            type="submit"
            disabled={
              busyId === 'create' ||
              (company && (!slugPreview(createForm.name) || companySlug.length > 64 || !createForm.description.trim()))
            }
            className="ac-hover-accent"
            style={{ ...buttonStyles.primary(38), gap: 6 }}
          >
            <AdminIcon.Plus size={15} />
            {busyId === 'create' ? 'Creating…' : 'Create tag'}
          </button>
        </div>
      </form>

      <div style={{ marginBottom: 14 }}>
        <FilterToolbar>
          <SegmentedControl
            ariaLabel="Filter tags by taxonomy group"
            value={kindFilter}
            options={KIND_TABS}
            onChange={setKindFilter}
            size="sm"
          />
          <SearchInput
            ariaLabel="Search tags"
            value={search}
            onChange={setSearch}
            onClear={() => setSearch('')}
            placeholder="Filter tags by name, slug, or description…"
            style={{ minWidth: 230, flex: '1 1 250px' }}
          />
        </FilterToolbar>
      </div>

      {loading ? (
        <AdminLoadingState title="Loading tags" />
      ) : error ? (
        <AdminApiError title="Could not load tags" error={error} onRetry={() => load()} />
      ) : filteredItems.length === 0 ? (
        <div style={{ ...adminCard, padding: '36px 24px', textAlign: 'center' }}>
          <p style={{ margin: '0 0 5px', fontSize: 15, fontWeight: 680 }}>
            {items.length === 0 ? 'No tags yet' : 'No tags match this filter'}
          </p>
          <p style={{ margin: 0, color: 'var(--text2)', fontSize: 13.5 }}>
            {items.length === 0 ? 'Create the first taxonomy tag above.' : 'Reset the category tab or clear search.'}
          </p>
        </div>
      ) : (
        <AdminTableShell>
          <table style={{ width: '100%', minWidth: 820, borderCollapse: 'collapse' }}>
            <thead>
              <tr>
                <th style={{ ...adminTh, width: 72 }}>ID</th>
                <th style={adminTh}>Tag</th>
                <th style={{ ...adminTh, width: 200 }}>Slug</th>
                <th style={{ ...adminTh, width: 112 }}>Kind</th>
                <th style={{ ...adminTh, width: 112 }}>State</th>
                <th style={{ ...adminTh, width: 164 }}>Updated</th>
                <th style={{ ...adminTh, width: 120, textAlign: 'right' }}>Actions</th>
              </tr>
            </thead>
            <tbody>
              {filteredItems.map((tag) => {
                const companyTag = isCompany(tag.slug);
                return (
                  <tr key={tag.id}>
                    <td style={{ ...adminTd, fontFamily: 'var(--font-mono)', fontSize: 12.5, color: 'var(--text3)' }}>
                      #{tag.id}
                    </td>
                    <td style={adminTd}>
                      <strong style={{ fontWeight: 650 }}>{tag.name}</strong>
                      {tag.description && (
                        <div style={{ color: 'var(--text3)', fontSize: 12, marginTop: 2 }}>{tag.description}</div>
                      )}
                    </td>
                    <td style={{ ...adminTd, fontFamily: 'var(--font-mono)', fontSize: 12.5, color: 'var(--text2)' }}>
                      {tag.slug}
                    </td>
                    <td style={adminTd}>
                      <StatusBadge tone={companyTag ? 'info' : 'neutral'}>
                        {companyTag ? 'Company' : 'Topic'}
                      </StatusBadge>
                    </td>
                    <td style={adminTd}>
                      <StatusBadge tone={tag.is_active ? 'success' : 'neutral'} dot>
                        {tag.is_active ? 'Active' : 'Inactive'}
                      </StatusBadge>
                    </td>
                    <td style={adminTd}>
                      <DateText value={tag.updated_at} />
                    </td>
                    <td style={{ ...adminTd, textAlign: 'right' }}>
                      <span style={{ display: 'inline-flex', alignItems: 'center', justifyContent: 'flex-end', gap: 6 }}>
                        <button
                          type="button"
                          onClick={() => openEdit(tag)}
                          className="ac-hover-surface2"
                          style={buttonStyles.secondary(32)}
                        >
                          Edit
                        </button>
                        <ActionMenu
                          ariaLabel={`Actions for tag ${tag.name}`}
                          items={[
                            {
                              key: 'edit',
                              label: 'Edit tag details',
                              onSelect: () => openEdit(tag),
                            },
                            {
                              key: 'deactivate',
                              label: 'Deactivate tag',
                              tone: 'danger',
                              dividerBefore: true,
                              disabled: busyId === tag.id,
                              onSelect: () => setDeleteTarget(tag),
                            },
                          ]}
                        />
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </AdminTableShell>
      )}

      <Modal
        open={editTarget !== null}
        title={editTarget ? `Edit tag #${editTarget.id}` : 'Edit tag'}
        description={editTarget ? `Update display metadata for "${editTarget.slug}".` : undefined}
        onClose={() => setEditTarget(null)}
      >
        {editTarget && (
          <form onSubmit={updateTag} style={{ display: 'grid', gap: 12 }}>
            <TagFields company={isCompany(editTarget.slug)} form={editForm} setForm={setEditForm} />
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, paddingTop: 6 }}>
              <button
                type="button"
                onClick={() => setEditTarget(null)}
                className="ac-hover-surface2"
                style={buttonStyles.secondary(36)}
              >
                Cancel
              </button>
              <button
                type="submit"
                disabled={busyId === editTarget.id}
                className="ac-hover-accent"
                style={buttonStyles.primary(36)}
              >
                {busyId === editTarget.id ? 'Saving…' : 'Save tag'}
              </button>
            </div>
          </form>
        )}
      </Modal>

      <Modal
        open={deleteTarget !== null}
        title={deleteTarget ? `Deactivate tag #${deleteTarget.id}?` : 'Deactivate tag?'}
        description={deleteTarget ? `Deactivate "${deleteTarget.name}" (${deleteTarget.slug}).` : undefined}
        onClose={() => setDeleteTarget(null)}
        footer={
          <>
            <button
              type="button"
              onClick={() => setDeleteTarget(null)}
              className="ac-hover-surface2"
              style={buttonStyles.secondary(36)}
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={deleteTag}
              disabled={!deleteTarget || busyId === deleteTarget.id}
              className="ac-hover-accent"
              style={{ ...buttonStyles.primary(36), background: 'var(--error)' }}
            >
              {deleteTarget && busyId === deleteTarget.id ? 'Deactivating…' : 'Deactivate'}
            </button>
          </>
        }
      >
        <p style={{ margin: 0, color: 'var(--text2)', fontSize: 13.5, lineHeight: 1.55 }}>
          This calls the owning problem-service admin tag delete/deactivation endpoint. Protected or actively bound taxonomy entries may return a conflict error.
        </p>
      </Modal>
    </>
  );
}

function TagFields({ company, form, setForm }: { company: boolean; form: TagForm; setForm: (form: TagForm) => void }) {
  return (
    <>
      <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 650, color: 'var(--text2)' }}>
        Name
        <input readOnly={company} value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} className="ac-input" style={adminField} required />
      </label>
      <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 650, color: 'var(--text2)' }}>
        Slug
        <input readOnly={company} value={form.slug} onChange={(event) => setForm({ ...form, slug: event.target.value })} className="ac-input" style={{ ...adminField, fontFamily: 'var(--font-mono)' }} />
      </label>
      <label style={{ display: 'grid', gap: 6, fontSize: 12.5, fontWeight: 650, color: 'var(--text2)' }}>
        {company ? 'Public attribution' : 'Description'}
        <textarea
          required={company}
          maxLength={255}
          value={form.description}
          onChange={(event) => setForm({ ...form, description: event.target.value })}
          className="ac-input"
          rows={3}
          style={{ ...adminField, height: 'auto', padding: 10, resize: 'vertical' }}
        />
      </label>
      <label style={{ minHeight: 36, display: 'inline-flex', alignItems: 'center', gap: 8, fontSize: 12.5, fontWeight: 650 }}>
        <input type="checkbox" checked={form.is_active} onChange={(event) => setForm({ ...form, is_active: event.target.checked })} />
        Active
      </label>
    </>
  );
}
