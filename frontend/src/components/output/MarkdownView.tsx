import React, { useMemo } from 'react';
import DOMPurify from 'dompurify';
import { Marked } from 'marked';
import { highlightCode } from './CodeView';
import type { RendererProps } from './types';

const markdown = new Marked({
  gfm: true,
  renderer: {
    code({ text, lang }) {
      return `<pre><code>${highlightCode(text, lang?.trim().split(/\s+/)[0])}</code></pre>\n`;
    },
  },
});

// Outputs are agent-written, so the HTML is always sanitized. A private instance keeps the hook local.
const purify = DOMPurify(window);
purify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('target', '_blank');
    node.setAttribute('rel', 'noopener noreferrer');
  }
});

export const MarkdownView: React.FC<RendererProps> = ({ text, compact }) => {
  const html = useMemo(() => purify.sanitize(markdown.parse(text, { async: false })), [text]);
  return (
    <div
      className={`output-markdown${compact ? ' is-compact' : ''}`}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
};
