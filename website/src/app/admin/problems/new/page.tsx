'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { AdminIcon } from '@/components/admin/AdminIcons';
import { AdminPageHeader } from '@/components/admin/AdminStates';
import { AdminProblemForm } from '@/components/admin/AdminProblemForm';
import { useToast } from '@/components/ToastProvider';
import { buttonStyles } from '@/components/ui';
import { adminProblemApi } from '@/lib/api';
import type { CreateAdminProblemRequest, UpdateAdminProblemRequest } from '@/lib/types';

export default function AdminNewProblemPage() {
  const router = useRouter();
  const { showToast } = useToast();

  const createProblem = async (body: CreateAdminProblemRequest | UpdateAdminProblemRequest) => {
    const created = await adminProblemApi.create(body as CreateAdminProblemRequest);
    showToast('Problem created — attach private testcase ZIP next', 'success');
    router.push(`/admin/problems/${created.id}`);
  };

  return (
    <>
      <AdminPageHeader
        eyebrow="Catalog Authoring"
        title="New problem"
        description="Author a problem record via problem-service admin API. After saving metadata and statement, attach the private testcase ZIP."
        icon={<AdminIcon.Problems size={19} />}
        actions={
          <Link href="/admin/problems" className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
            ← All problems
          </Link>
        }
      />
      <AdminProblemForm allowPremium mode="create" onSubmit={createProblem} />
    </>
  );
}
