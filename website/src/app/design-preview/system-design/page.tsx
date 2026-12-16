import { notFound } from 'next/navigation';

export const dynamic = 'force-dynamic';

export default async function DesignPreviewSystemDesignPage({
  searchParams,
}: {
  searchParams: Promise<{ state?: string }>;
}) {
  if (process.env.NODE_ENV === 'production') {
    notFound();
  }

  const [{ SystemDesignPreviewLab }, params] = await Promise.all([
    import('@/features/design-preview/SystemDesignPreviewLab'),
    searchParams,
  ]);

  return <SystemDesignPreviewLab initialState={params.state} />;
}
