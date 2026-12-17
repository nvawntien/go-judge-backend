import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { it, expect } from 'vitest';
import { PostMarkdown } from '@/features/discussion/Markdown';

it('keeps Markdown, executable URLs and embedded content separate', () => {
  const body = [
    '**safe** [bad](javascript:alert%281%29) [ok](https://example.org)',
    '<script>alert(1)</script>',
    '![bad](https://invalid.test/tracker)',
    '<img src=x onerror=alert(1)>',
  ].join('\n\n');
  const html = renderToStaticMarkup(createElement(PostMarkdown, { body }));
  expect(html).toContain('<strong>safe</strong>');
  expect(html).toContain('href="https://example.org"');
  expect(html).not.toMatch(/<img|<script|javascript:|onerror|tracker/);
});
it('highlights fenced code as text and ignores unsupported grammars', () => {
  const body = [
    '```go',
    'func main(){ println("<script>") }',
    '```',
    '```unknown',
    '<iframe>',
    '```',
  ].join('\n');
  const html = renderToStaticMarkup(createElement(PostMarkdown, { body }));
  expect(html).toContain('<span');
  expect(html).toContain('&lt;script&gt;');
  expect(html).toContain('&lt;iframe&gt;');
  expect(html).not.toMatch(/<script|<iframe/);
});
