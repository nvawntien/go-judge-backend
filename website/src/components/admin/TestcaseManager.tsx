'use client';

import { useId, useRef, useState } from 'react';
import { useToast } from '@/components/ToastProvider';
import { Icon, Modal, Spinner, StatusBadge, buttonStyles } from '@/components/ui';
import { ApiError, NetworkError } from '@/lib/api';
import type { AdminTestCaseMetadata } from '@/lib/types';
import { adminCard } from './AdminStates';

function errorMessage(err: unknown) {
  if (err instanceof NetworkError) return 'Cannot reach the API gateway.';
  if (err instanceof ApiError) return err.message || `Request failed with ${err.httpStatus}.`;
  return 'Testcase request failed.';
}

function formatFileBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function TestcaseManager({
  problemId,
  testcase,
  onUpload,
  onDelete,
}: {
  problemId: number;
  testcase: AdminTestCaseMetadata;
  onUpload: (file: File) => Promise<void>;
  onDelete: () => Promise<void>;
}) {
  const { showToast } = useToast();
  const inputId = useId();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const [error, setError] = useState('');
  const [confirmDelete, setConfirmDelete] = useState(false);

  const runMutation = async (action: () => Promise<void>, successMessage: string) => {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(true);
    setError('');
    try {
      await action();
      showToast(successMessage, 'success');
    } catch (err) {
      const message = errorMessage(err);
      setError(message);
      showToast(message, 'error');
    } finally {
      setBusy(false);
      busyRef.current = false;
    }
  };

  const handleFilePick = (picked: File | null) => {
    setError('');
    if (!picked) {
      setFile(null);
      return;
    }
    if (!picked.name.toLowerCase().endsWith('.zip') && picked.type && !picked.type.includes('zip')) {
      setError('Select a .zip archive containing consecutive n.in and n.out files.');
      setFile(null);
      return;
    }
    if (picked.size <= 0) {
      setError('The selected ZIP archive is empty.');
      setFile(null);
      return;
    }
    setFile(picked);
  };

  const upload = async () => {
    if (!file) return;
    await runMutation(async () => {
      await onUpload(file);
      setFile(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }, testcase.has_testcase ? 'Testcase replaced' : 'Testcase uploaded');
  };

  const remove = async () => {
    await runMutation(async () => {
      await onDelete();
      setConfirmDelete(false);
    }, 'Testcase deleted');
  };

  const versionLabel = testcase.version ? `v${testcase.version}` : 'Uploaded';
  const datasetLabel = testcase.has_testcase
    ? `${testcase.test_count ?? 0} official test${testcase.test_count === 1 ? '' : 's'} · ${versionLabel}`
    : 'No private testcase package uploaded yet.';

  return (
    <section
      aria-labelledby="testcase-manager-heading"
      style={{ ...adminCard, padding: 18, display: 'grid', gap: 14 }}
    >
      <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'flex-start', justifyContent: 'space-between', gap: 10 }}>
        <div style={{ display: 'grid', gap: 4 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <h2 id="testcase-manager-heading" style={{ margin: 0, fontSize: 15, fontWeight: 600 }}>
              Private testcase package
            </h2>
            <StatusBadge
              label={testcase.has_testcase ? `${testcase.test_count ?? 0} tests · ${versionLabel}` : 'Required before publication'}
              tone={testcase.has_testcase ? 'success' : 'warning'}
              dot
            />
          </div>
          <p style={{ margin: 0, color: 'var(--text2)', fontSize: 13, lineHeight: 1.5 }}>{datasetLabel}</p>
        </div>

        {testcase.has_testcase && (
          <button
            type="button"
            disabled={busy}
            onClick={() => setConfirmDelete(true)}
            className="ac-button ac-button-secondary ac-button-sm"
            style={{ color: 'var(--error)' }}
          >
            Delete testcase
          </button>
        )}
      </div>

      <div
        style={{
          padding: '10px 12px',
          borderRadius: 8,
          border: '1px solid var(--border)',
          background: 'var(--surface-soft)',
          display: 'grid',
          gap: 4,
          fontSize: 12.5,
          color: 'var(--text2)',
          lineHeight: 1.5,
        }}
      >
        <strong style={{ color: 'var(--text)', fontSize: 12.5 }}>ZIP archive specification</strong>
        <span>
          Include consecutive pairs starting at 1: <code>1.in</code> + <code>1.out</code>, <code>2.in</code> + <code>2.out</code>, … at the archive root. Official inputs and expected outputs remain strictly private on the judge storage boundary and are never exposed to learners.
        </span>
      </div>

      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10, alignItems: 'center' }}>
        <label
          htmlFor={inputId}
          style={{
            flex: '1 1 260px',
            display: 'flex',
            alignItems: 'center',
            gap: 10,
            minHeight: 42,
            padding: '6px 12px',
            borderRadius: 8,
            border: '1px dashed var(--border-strong)',
            background: 'var(--surface)',
            cursor: busy ? 'not-allowed' : 'pointer',
            fontSize: 13,
          }}
        >
          <Icon.ListChecks size={16} />
          <span style={{ minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', fontWeight: 500 }}>
            {file ? `${file.name} (${formatFileBytes(file.size)})` : 'Choose testcase .zip archive…'}
          </span>
          <input
            ref={fileInputRef}
            id={inputId}
            type="file"
            aria-label="Testcase ZIP"
            accept=".zip,application/zip"
            disabled={busy}
            onChange={(event) => handleFilePick(event.target.files?.[0] ?? null)}
            style={{ position: 'absolute', width: 1, height: 1, opacity: 0, pointerEvents: 'none' }}
          />
        </label>

        <button
          type="button"
          disabled={busy || !file}
          aria-busy={busy}
          onClick={() => void upload()}
          className="ac-button ac-button-primary"
        >
          {busy && <Spinner size={13} color="var(--accent-ink)" />}
          {busy ? 'Uploading package…' : testcase.has_testcase ? 'Replace ZIP' : 'Upload ZIP'}
        </button>
      </div>

      {error && (
        <p role="alert" style={{ margin: 0, color: 'var(--error)', fontSize: 12.5, fontWeight: 500 }}>
          {error}
        </p>
      )}

      {confirmDelete && (
        <Modal
          title={`Delete testcase for problem #${problemId}?`}
          onClose={() => !busy && setConfirmDelete(false)}
        >
          <p style={{ margin: '0 0 16px', color: 'var(--text2)', fontSize: 13.5, lineHeight: 1.55 }}>
            This permanently removes the stored testcase package and its metadata. Official testcase contents remain unexposed.
          </p>
          <div style={{ display: 'flex', justifyContent: 'flex-end', flexWrap: 'wrap', gap: 8 }}>
            <button
              type="button"
              onClick={() => setConfirmDelete(false)}
              disabled={busy}
              style={buttonStyles.secondary(36)}
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={() => void remove()}
              disabled={busy}
              aria-busy={busy}
              className="ac-button ac-button-danger"
            >
              {busy ? 'Deleting…' : 'Delete testcase'}
            </button>
          </div>
        </Modal>
      )}
    </section>
  );
}
