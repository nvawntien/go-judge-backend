import { AppShell } from '@/components/AppShell';
import { ContestWorkspace } from '@/features/contests/participation/ContestWorkspace';
export default async function ContestProblemPage({
  params,
}: {
  params: Promise<{ id: string; problemId: string }>;
}) {
  const { id, problemId } = await params;
  return (
    <AppShell layout="focus" maxWidth={1440}>
      <ContestWorkspace contestId={id} problemId={problemId} />
    </AppShell>
  );
}
