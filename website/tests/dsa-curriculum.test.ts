import { readFileSync } from 'node:fs';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it, vi } from 'vitest';
import { definitionDTO } from '../src/features/learning/admin/validation';
import { learningApi } from '../src/features/learning/api';
import { levels, SkillTree } from '../src/features/learning/SkillTree';
import { firstQuizDraft } from '../src/features/quizzes/authoring';

const request = vi.hoisted(() => vi.fn());
vi.mock('@/lib/api', () => ({ apiRequest: request }));
const read = (name: string) =>
  JSON.parse(readFileSync(new URL('../../scripts/dsa/' + name + '.json', import.meta.url), 'utf8'));
const definition = definitionDTO(read('roadmap'));
const preview = read('preview');

it('renders every offline state using the learner decoder and SkillTree', async () => {
  expect(preview.preview_only).toBe(true);
  expect(Object.keys(preview.states)).toHaveLength(7);
  const graph = ({
    id,
    title,
    prerequisites,
  }: {
    id: string;
    title: string;
    prerequisites: string[];
  }) => ({ id, title, prerequisites });
  for (const name of Object.keys(preview.states)) {
    const state = preview.states[name];
    request.mockResolvedValueOnce(state.roadmap).mockResolvedValueOnce(state.achievements);
    const roadmap = await learningApi.roadmap(true, definition.id, {});
    expect(roadmap).toEqual(state.roadmap);
    expect(await learningApi.achievements({})).toEqual(state.achievements);
    expect(roadmap.nodes.map(graph)).toEqual(definition.nodes.map(graph));
    expect(levels(roadmap.nodes)?.flat()).toHaveLength(52);
    const html = renderToStaticMarkup(createElement(SkillTree, { roadmap }));
    for (const node of roadmap.nodes) expect(html).toContain(node.title);
  }
});
it('keeps quiz authoring inputs independent of published practice IDs', () => {
  const questions = read('quiz-drafts');
  expect(Object.keys(questions)).toHaveLength(12);
  for (const id of Object.keys(questions)) {
    expect(definition.nodes.some((n) => n.id === id)).toBe(true);
    const { body } = firstQuizDraft(questions[id]);
    expect(new Set(body.options).size).toBe(4);
    expect(body.options[body.correct_option - 1]).toBeTruthy();
    expect(body.explanation).toBeTruthy();
  }
});
