import type { Tag } from './types';

export const isCompany = (slug: string) => slug.startsWith('company-');

export function tagLabel(tag: Tag) {
  return isCompany(tag.slug) ? `Company · ${tag.name}` : tag.name;
}

export function findTag(tags: Tag[], query: string) {
  const value = query.trim().toLowerCase();
  return tags.find((tag) => tag.slug === value) ??
    tags.find((tag) => tagLabel(tag).toLowerCase() === value) ??
    tags.find((tag) => tag.name.toLowerCase() === value);
}
