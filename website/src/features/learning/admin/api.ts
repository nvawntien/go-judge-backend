import { apiRequest } from '@/lib/api';
import { isLearningId, type LearningRequest } from '../api';
import { definitionDTO, type RoadmapDefinition } from './validation';
const path = (id: string) => {
  if (!isLearningId(id)) throw new Error('Invalid roadmap ID');
  return `/api/v1/admin/learning/roadmaps/${id}`;
};
export const staffLearningApi = {
  async templates(options: LearningRequest) {
    const raw = await apiRequest<{ items: unknown[] }>('/api/v1/admin/learning/templates', options);
    if (!Array.isArray(raw?.items)) throw new Error('Invalid templates');
    return raw.items.map((item) => {
      const d = definitionDTO(item);
      if (d.published) throw new Error('Template must be unpublished');
      return d;
    });
  },
  async get(id: string, options: LearningRequest) {
    const d = definitionDTO(await apiRequest<unknown>(path(id), options));
    if (d.id !== id) throw new Error('Mismatched roadmap identity');
    return d;
  },
  async save(
    draft: RoadmapDefinition,
    existing: { id: string; track: string } | null,
    options: LearningRequest,
  ) {
    const body = definitionDTO(draft);
    if (existing && (body.id !== existing.id || body.track !== existing.track))
      throw new Error('Existing roadmap ID and track are immutable');
    const raw = await apiRequest<{ id: string }>(
      existing ? path(existing.id) : '/api/v1/admin/learning/roadmaps',
      { ...options, method: existing ? 'PUT' : 'POST', body, noRetry: true },
    );
    if (raw?.id !== body.id) throw new Error('Save outcome could not be verified');
  },
};
