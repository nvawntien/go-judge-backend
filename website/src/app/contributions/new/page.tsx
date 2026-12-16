'use client';

import { useRouter } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { PageHeading } from '@/components/AppShell';
import { AdminProblemForm } from '@/components/admin/AdminProblemForm';
import { adminCard } from '@/components/admin/AdminStates';
import { useToast } from '@/components/ToastProvider';
import { Icon, StatusBadge } from '@/components/ui';
import { ApiError, NetworkError, contributionProblemApi } from '@/lib/api';
import type {
  CreateAdminProblemRequest,
  Problem,
  UpdateAdminProblemRequest,
} from '@/lib/types';

export default function NewContributionPage() {
  const router = useRouter();
  const { showToast } = useToast();
  const zipInputId = useId();
  const [pendingZip, setPendingZip] = useState<File | null>(null);
  const [zipError, setZipError] = useState('');
  const createdDraftRef = useRef<Problem | null>(null);

  const createProblem = async (body: CreateAdminProblemRequest | UpdateAdminProblemRequest) => {
    let draft = createdDraftRef.current;
    if (!draft) {
      draft = await contributionProblemApi.create(body as CreateAdminProblemRequest);
      createdDraftRef.current = draft;
      showToast('Problem draft created', 'success');
    } else {
      await contributionProblemApi.updateOwn(draft.id, {
        ...(body as CreateAdminProblemRequest),
        slug: draft.slug,
      });
    }
    const activeDraft = draft;

    if (pendingZip) {
      try {
        await contributionProblemApi.uploadTestCase(activeDraft.id, pendingZip);
        showToast('Private testcase ZIP uploaded', 'success');
      } catch (err) {
        const msg =
          err instanceof NetworkError
            ? 'Draft saved, but the gateway could not be reached for testcase upload.'
            : err instanceof ApiError
              ? err.message || 'Testcase ZIP upload failed.'
              : 'Testcase ZIP upload failed.';
        showToast(`${msg} Opening draft so you can retry.`, 'error');
      }
    }

    router.push(`/contributions/${activeDraft.id}`);
  };

  return (
    <>
      <PageHeading
        title="New problem contribution"
        subtitle="Author the problem statement, attach your private testcase ZIP, and save a draft for staff review."
      />
      <AdminProblemForm
        mode="create"
        wizard
        cancelHref="/contributions"
        submitLabel={pendingZip ? 'Create draft & upload ZIP' : 'Save draft & continue'}
        onSubmit={createProblem}
        step3Slot={
          <section style={{ ...adminCard, padding: 18, display: 'grid', gap: 12 }}>
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
              <div>
                <h2 style={{ margin: 0, fontSize: 15, fontWeight: 600 }}>Private testcase package (.zip)</h2>
                <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text3)' }}>
                  Attach your testcase archive now to upload automatically right after the draft identity is created, or upload on the next screen.
                </p>
              </div>
              <StatusBadge
                label={pendingZip ? 'Archive queued' : 'Optional at draft creation'}
                tone={pendingZip ? 'info' : 'neutral'}
                dot
              />
            </div>

            <div
              style={{
                padding: '10px 12px',
                borderRadius: 8,
                border: '1px solid var(--border)',
                background: 'var(--surface-soft)',
                fontSize: 12.5,
                color: 'var(--text2)',
                lineHeight: 1.5,
              }}
            >
              ZIP format: consecutive <code>1.in</code> / <code>1.out</code>, <code>2.in</code> / <code>2.out</code> pairs at the archive root. Official testcases remain private on the judge storage boundary.
            </div>

            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 10 }}>
              <label
                htmlFor={zipInputId}
                style={{
                  flex: '1 1 260px',
                  display: 'flex',
                  alignItems: 'center',
                  gap: 10,
                  minHeight: 40,
                  padding: '6px 12px',
                  borderRadius: 8,
                  border: '1px dashed var(--border-strong)',
                  background: 'var(--surface)',
                  cursor: 'pointer',
                  fontSize: 13,
                }}
              >
                <Icon.ListChecks size={16} />
                <span style={{ minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', fontWeight: 500 }}>
                  {pendingZip ? pendingZip.name : 'Select testcase .zip archive (optional now)…'}
                </span>
                <input
                  id={zipInputId}
                  type="file"
                  aria-label="Initial testcase ZIP"
                  accept=".zip,application/zip"
                  onChange={(event) => {
                    const picked = event.target.files?.[0] ?? null;
                    setZipError('');
                    if (picked && !picked.name.toLowerCase().endsWith('.zip')) {
                      setZipError('Please choose a valid .zip archive.');
                      setPendingZip(null);
                      return;
                    }
                    setPendingZip(picked);
                  }}
                  style={{ position: 'absolute', width: 1, height: 1, opacity: 0, pointerEvents: 'none' }}
                />
              </label>
              {pendingZip && (
                <button
                  type="button"
                  onClick={() => setPendingZip(null)}
                  className="ac-button ac-button-secondary ac-button-sm"
                >
                  Clear file
                </button>
              )}
            </div>
            {zipError && (
              <p role="alert" style={{ margin: 0, fontSize: 12.5, color: 'var(--error)' }}>
                {zipError}
              </p>
            )}
          </section>
        }
        step4Slot={
          <section style={{ ...adminCard, padding: 18, display: 'grid', gap: 8 }}>
            <h3 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>Moderation & publication workflow</h3>
            <p style={{ margin: 0, fontSize: 13, color: 'var(--text2)', lineHeight: 1.55 }}>
              Saving creates your private hidden draft. You can continue refining the statement, replace the private testcase ZIP, and verify company reference solutions before an independent Moderator or Administrator publishes the problem.
            </p>
          </section>
        }
      />
    </>
  );
}
