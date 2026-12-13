import { MembershipPage } from '@/features/membership/MembershipPage';
import { AppShell } from '@/components/AppShell';

export default function Page() {
  return (
    <AppShell maxWidth={900}>
      <MembershipPage />
    </AppShell>
  );
}
