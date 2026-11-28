import React, { useMemo } from 'react';
import hljs from 'highlight.js/lib/core';
import bash from 'highlight.js/lib/languages/bash';
import c from 'highlight.js/lib/languages/c';
import cpp from 'highlight.js/lib/languages/cpp';
import csharp from 'highlight.js/lib/languages/csharp';
import css from 'highlight.js/lib/languages/css';
import go from 'highlight.js/lib/languages/go';
import ini from 'highlight.js/lib/languages/ini';
import java from 'highlight.js/lib/languages/java';
import javascript from 'highlight.js/lib/languages/javascript';
import json from 'highlight.js/lib/languages/json';
import kotlin from 'highlight.js/lib/languages/kotlin';
import markdown from 'highlight.js/lib/languages/markdown';
import php from 'highlight.js/lib/languages/php';
import python from 'highlight.js/lib/languages/python';
import ruby from 'highlight.js/lib/languages/ruby';
import rust from 'highlight.js/lib/languages/rust';
import scss from 'highlight.js/lib/languages/scss';
import sql from 'highlight.js/lib/languages/sql';
import swift from 'highlight.js/lib/languages/swift';
import typescript from 'highlight.js/lib/languages/typescript';
import xml from 'highlight.js/lib/languages/xml';
import yaml from 'highlight.js/lib/languages/yaml';
import { codeLanguage } from '../../lib/output/registry';
import type { RendererProps } from './types';

const LANGUAGES = {
  bash, c, cpp, csharp, css, go, ini, java, javascript, json, kotlin,
  markdown, php, python, ruby, rust, scss, sql, swift, typescript, xml, yaml,
};
Object.entries(LANGUAGES).forEach(([name, lang]) => hljs.registerLanguage(name, lang));

// Highlighting is synchronous; skip it for very large files to keep the UI responsive.
const MAX_HIGHLIGHT_CHARS = 200_000;

const escapeHtml = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

/** Highlighted HTML for a known language (highlight.js escapes the source); escaped plain text otherwise. */
export function highlightCode(code: string, language?: string): string {
  if (!language || !hljs.getLanguage(language) || code.length > MAX_HIGHLIGHT_CHARS) {
    return escapeHtml(code);
  }
  return hljs.highlight(code, { language, ignoreIllegals: true }).value;
}

export const CodeView: React.FC<RendererProps> = ({ filePath, text }) => {
  const html = useMemo(() => highlightCode(text, codeLanguage(filePath)), [text, filePath]);
  const gutter = useMemo(
    () => Array.from({ length: text.split('\n').length }, (_, i) => i + 1).join('\n'),
    [text]
  );

  return (
    <div className="flex font-mono text-[11px] leading-[1.6] text-[#24292F] dark:text-[#C9D1D9]">
      <pre
        aria-hidden="true"
        className="select-none text-right pr-3 mr-3 border-r border-[#ECEAE3] dark:border-[#232A38] text-[#8D93A0] dark:text-[#5B667D]"
      >
        {gutter}
      </pre>
      <pre className="flex-1 min-w-0 overflow-x-auto">
        <code dangerouslySetInnerHTML={{ __html: html }} />
      </pre>
    </div>
  );
};
