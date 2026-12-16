import { notFound } from 'next/navigation';
import type { PreviewScenario, ScenarioKey } from '@/features/design-preview/LearningPreviewLab';

export const dynamic = 'force-dynamic';

interface PreviewFixtureFile {
  preview_only: boolean;
  states: Record<ScenarioKey, PreviewScenario>;
}

export default async function DesignPreviewIndexPage({
  searchParams,
}: {
  searchParams: Promise<{ surface?: string }>;
}) {
  if (process.env.NODE_ENV === 'production') {
    notFound();
  }

  const [{ readFileSync }, { join }, { DesignPreviewHub }] = await Promise.all([
    import('node:fs'),
    import('node:path'),
    import('@/features/design-preview/DesignPreviewHub'),
  ]);
  const filePath = join(process.cwd(), '..', 'scripts', 'dsa', 'preview.json');
  const parsed = JSON.parse(readFileSync(filePath, 'utf8')) as PreviewFixtureFile;
  const params = await searchParams;

  return <DesignPreviewHub sampleScenario={parsed.states.partial} initialSurface={params.surface} />;
}
