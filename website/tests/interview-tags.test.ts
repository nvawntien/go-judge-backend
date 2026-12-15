import { expect, test } from 'vitest';
import { findTag, tagLabel } from '@/lib/interview-tags';

const topic = { id: 1, name: 'Example', slug: 'example' };
const firm = { id: 2, name: 'Example', slug: 'company-example' };
test('company selections keep a distinct catalog identity', () => {
  const tags = [topic, firm];
  expect(tagLabel(topic)).toBe('Example');
  expect(tagLabel(firm)).toBe('Company · Example');
  expect(findTag(tags, tagLabel(firm))).toBe(firm);
  expect(findTag(tags, ' COMPANY-EXAMPLE ')).toBe(firm);
  expect(findTag([firm, topic], 'Example')).toBe(topic);
  expect(findTag(tags, 'company')).toBeUndefined();
});
