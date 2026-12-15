import Markdown from 'react-markdown';
import { common, createLowlight } from 'lowlight';
import type { RootContent } from 'hast';
import type { ReactNode } from 'react';

const languages = createLowlight(common);
function tokens(nodes: RootContent[]): ReactNode {
  return nodes.map((node, index) => {
    if (node.type === 'text') return node.value;
    if (node.type !== 'element' || node.tagName !== 'span') return null;
    const value = String(node.properties.className);
    const color = /keyword|built_in|type/.test(value)
      ? 'var(--accent)'
      : /string|number|literal/.test(value)
        ? 'var(--success, #22864a)'
        : undefined;
    return (
      <span key={index} style={{ color }}>
        {tokens(node.children)}
      </span>
    );
  });
}

export function PostMarkdown({ body }: { body: string }) {
  return (
    <div style={{ overflowWrap: 'anywhere' }}>
      <Markdown
        skipHtml
        allowedElements={[
          'p',
          'em',
          'strong',
          'a',
          'ul',
          'ol',
          'li',
          'blockquote',
          'code',
          'pre',
          'h1',
          'h2',
          'h3',
          'h4',
          'hr',
          'br',
        ]}
        components={{
          a({ href, children }) {
            return href && /^https?:\/\//i.test(href) ? (
              <a href={href} rel="noopener noreferrer nofollow" target="_blank">
                {children}
              </a>
            ) : (
              <>{children}</>
            );
          },
          pre({ children }) {
            return <pre style={{ overflowX: 'auto', padding: 12 }}>{children}</pre>;
          },
          code({ className, children }) {
            const lang = /^language-([\w+-]+)$/.exec(className ?? '')?.[1];
            if (
              !lang ||
              typeof children !== 'string' ||
              children.length > 16384 ||
              !languages.registered(lang)
            )
              return <code>{children}</code>;
            return <code>{tokens(languages.highlight(lang, children).children)}</code>;
          },
        }}
      >
        {body}
      </Markdown>
    </div>
  );
}
