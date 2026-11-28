import React from 'react';
import { FileCode2, Folder } from 'lucide-react';

interface ChatMarkdownProps {
  text: string;
  isOperator?: boolean;
}

const ENTITY_MENTION_PATTERN = '@([gtnoaGTNOA]):([A-Za-z0-9_-]+)';
const DEVICE_MENTION_PATTERN = '@([A-Za-z0-9._-]+)>([^\\s,;()[\\]{}"\'`]+)';
const COMBINED_MENTION_PATTERN = `${DEVICE_MENTION_PATTERN}|${ENTITY_MENTION_PATTERN}`;

function compactMentionPath(rawPath: string): string {
  const parts = rawPath.split('/').filter(Boolean);
  if (parts.length <= 3) return rawPath;
  return `…/${parts.slice(-2).join('/')}`;
}

function renderMentionsInPlainText(
  text: string,
  isOperator: boolean,
  keyPrefix: string
): React.ReactNode[] {
  const nodes: React.ReactNode[] = [];
  const mentionRegex = new RegExp(COMBINED_MENTION_PATTERN, 'g');
  let lastIdx = 0;
  let match: RegExpExecArray | null;
  while ((match = mentionRegex.exec(text)) !== null) {
    const start = match.index;

    // Entity mention: @g:id, @t:id, @n:id, @o:id, @a:id
    if (match[3] && match[4]) {
      const prefix = match[3].toLowerCase();
      let rawId = match[4];
      let trailing = '';
      while (rawId.length > 0 && /[.,?!:;]/.test(rawId[rawId.length - 1])) {
        trailing = rawId[rawId.length - 1] + trailing;
        rawId = rawId.slice(0, -1);
      }
      if (!rawId) continue;

      if (start > lastIdx) {
        nodes.push(text.slice(lastIdx, start));
      }
      const tag = `@${prefix}:${rawId.toLowerCase()}`;
      nodes.push(
        <span
          key={`${keyPrefix}-em-${start}`}
          title={tag}
          className={`inline-flex items-center px-1.5 py-0.5 mx-0.5 rounded-md font-mono text-[11px] align-baseline ${
            isOperator
              ? 'bg-white/15 dark:bg-[#0F1218]/15 text-white dark:text-[#0F1218]'
              : 'bg-[#2563EB]/10 text-[#1D4ED8] dark:text-[#93C5FD] border border-[#2563EB]/25'
          }`}
        >
          {tag}
        </span>
      );
      if (trailing) nodes.push(trailing);
      lastIdx = match.index + match[0].length;
      continue;
    }

    const handle = match[1];
    let rawPath = match[2];
    let trailing = '';
    while (rawPath.length > 0 && /[?!:]/.test(rawPath[rawPath.length - 1])) {
      trailing = rawPath[rawPath.length - 1] + trailing;
      rawPath = rawPath.slice(0, -1);
    }
    while (rawPath.endsWith('.') && !rawPath.endsWith('/.') && !rawPath.endsWith('..')) {
      trailing = '.' + trailing;
      rawPath = rawPath.slice(0, -1);
    }
    if (!rawPath) continue;

    if (start > lastIdx) {
      nodes.push(text.slice(lastIdx, start));
    }
    const full = `@${handle}>${rawPath}`;
    const isFolder = rawPath.endsWith('/');
    nodes.push(
      <span
        key={`${keyPrefix}-m-${start}`}
        title={full}
        className={`inline-flex items-center gap-1 px-1.5 py-0.5 mx-0.5 rounded-md font-mono text-[11px] align-baseline max-w-full ${
          isOperator
            ? 'bg-white/15 dark:bg-[#0F1218]/15 text-white dark:text-[#0F1218]'
            : 'bg-[#E05A47]/12 text-[#C94937] dark:text-[#FDBA74] border border-[#E05A47]/25'
        }`}
      >
        {isFolder ? (
          <Folder className="w-3 h-3 shrink-0 opacity-85" />
        ) : (
          <FileCode2 className="w-3 h-3 shrink-0 opacity-85" />
        )}
        <span className="truncate max-w-[240px]">
          {handle}&gt;{compactMentionPath(rawPath)}
        </span>
      </span>
    );
    if (trailing) {
      nodes.push(trailing);
    }
    lastIdx = match.index + match[0].length;
  }
  if (lastIdx === 0) return [text];
  if (lastIdx < text.length) {
    nodes.push(text.slice(lastIdx));
  }
  return nodes;
}

// Inline Markdown tokenizer: inline code, links, bold, italic, strikethrough, and @device>/path chips.
// Always instantiate a fresh RegExp per call so recursive inline calls never reset an outer loop's lastIndex.
const INLINE_TOKEN_PATTERN =
  '(`[^`\\n]+`)|(\\[([^\\]\\n]+)\\]\\((https?:\\/\\/[^\\s)]+)\\))|(\\*\\*([^*\\n]+?)\\*\\*)|(__([^_\\n]+?)__)|(~~([^~\\n]+?)~~)|(\\*([^*\\n]+?)\\*)';

function renderInline(
  text: string,
  isOperator: boolean,
  keyPrefix: string,
  depth = 0
): React.ReactNode {
  if (depth > 4) {
    return renderMentionsInPlainText(text, isOperator, `${keyPrefix}-max`);
  }
  const regex = new RegExp(INLINE_TOKEN_PATTERN, 'g');
  const out: React.ReactNode[] = [];
  let lastIdx = 0;
  let m: RegExpExecArray | null;
  let tokenIdx = 0;

  while ((m = regex.exec(text)) !== null) {
    if (m[0].length === 0) {
      regex.lastIndex++;
      continue;
    }
    if (m.index > lastIdx) {
      out.push(
        ...renderMentionsInPlainText(
          text.slice(lastIdx, m.index),
          isOperator,
          `${keyPrefix}-p-${tokenIdx}`
        )
      );
    }
    const k = `${keyPrefix}-t-${tokenIdx++}`;
    if (m[1]) {
      const code = m[1].slice(1, -1);
      out.push(
        <code
          key={k}
          className={`px-1 py-0.5 rounded font-mono text-[11px] break-all ${
            isOperator
              ? 'bg-white/15 dark:bg-[#0F1218]/15'
              : 'bg-[#ECEAE3] dark:bg-[#11151E] text-[#14171F] dark:text-[#F1F4F9] border border-[#E0DDD4] dark:border-[#2A3346]'
          }`}
        >
          {code}
        </code>
      );
    } else if (m[2]) {
      out.push(
        <a
          key={k}
          href={m[4]}
          target="_blank"
          rel="noreferrer"
          className={`underline underline-offset-2 ${
            isOperator
              ? 'text-white dark:text-[#0F1218]'
              : 'text-[#2563EB] dark:text-[#60A5FA] hover:opacity-80'
          }`}
        >
          {m[3]}
        </a>
      );
    } else if (m[5] || m[7]) {
      const inner = m[6] ?? m[8] ?? '';
      out.push(
        <strong key={k} className="font-semibold">
          {renderInline(inner, isOperator, `${k}-b`, depth + 1)}
        </strong>
      );
    } else if (m[9]) {
      out.push(
        <del key={k} className="opacity-70">
          {renderInline(m[10], isOperator, `${k}-s`, depth + 1)}
        </del>
      );
    } else if (m[11]) {
      out.push(
        <em key={k} className="italic">
          {renderInline(m[12], isOperator, `${k}-i`, depth + 1)}
        </em>
      );
    }
    lastIdx = m.index + m[0].length;
  }

  if (lastIdx < text.length) {
    out.push(
      ...renderMentionsInPlainText(text.slice(lastIdx), isOperator, `${keyPrefix}-end`)
    );
  }
  return out;
}

function isTableSeparator(line: string): boolean {
  const t = line.trim();
  if (!t.includes('|')) return false;
  return /^\|?(\s*:?-{2,}:?\s*\|)+\s*:?-{2,}:?\s*\|?$/.test(t);
}

function splitTableCells(line: string): string[] {
  const t = line.trim().replace(/^\|/, '').replace(/\|$/, '');
  return t.split('|').map((c) => c.trim());
}

export const ChatMarkdown: React.FC<ChatMarkdownProps> = ({ text, isOperator = false }) => {
  const lines = text.replace(/\r\n/g, '\n').split('\n');
  const blocks: React.ReactNode[] = [];
  let i = 0;
  let blockIdx = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (trimmed === '') {
      i++;
      continue;
    }

    // 1. Fenced code block
    if (trimmed.startsWith('```')) {
      const lang = trimmed.slice(3).trim();
      i++;
      const codeLines: string[] = [];
      while (i < lines.length && !lines[i].trim().startsWith('```')) {
        codeLines.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++;
      blocks.push(
        <div
          key={`b-${blockIdx++}`}
          className="rounded-lg overflow-hidden border border-[#242B3A] bg-[#0F1218] text-[#E2E8F0] my-1.5"
        >
          {lang && (
            <div className="px-2.5 py-1 text-[10px] font-mono uppercase tracking-wider text-[#94A0B8] bg-[#161B25] border-b border-[#242B3A]">
              {lang}
            </div>
          )}
          <pre className="p-2.5 overflow-x-auto font-mono text-[11px] leading-relaxed">
            <code>{codeLines.join('\n')}</code>
          </pre>
        </div>
      );
      continue;
    }

    // 2. Horizontal rule
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      blocks.push(
        <hr
          key={`b-${blockIdx++}`}
          className={`my-2 border-t ${
            isOperator
              ? 'border-white/20 dark:border-[#0F1218]/20'
              : 'border-[#E5E2D9] dark:border-[#2C3547]'
          }`}
        />
      );
      i++;
      continue;
    }

    // 3. Heading (# .. ####)
    const headingMatch = trimmed.match(/^(#{1,4})\s+(.+)$/);
    if (headingMatch) {
      const level = headingMatch[1].length;
      const content = headingMatch[2];
      const cls =
        level === 1
          ? 'text-[13.5px] font-bold mt-2 first:mt-0'
          : level === 2
            ? 'text-[12.5px] font-semibold mt-2 first:mt-0'
            : 'text-xs font-semibold mt-1.5 first:mt-0';
      const bk = `b-${blockIdx++}`;
      blocks.push(
        <div key={bk} className={cls}>
          {renderInline(content, isOperator, bk)}
        </div>
      );
      i++;
      continue;
    }

    // 4. Markdown table
    if (trimmed.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const headers = splitTableCells(line);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i].trim().includes('|') && lines[i].trim() !== '') {
        rows.push(splitTableCells(lines[i]));
        i++;
      }
      const bk = `b-${blockIdx++}`;
      blocks.push(
        <div
          key={bk}
          className="overflow-x-auto my-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#2C3547]"
        >
          <table className="w-full text-[11px] border-collapse">
            <thead>
              <tr className="bg-[#ECEAE3]/70 dark:bg-[#141821] border-b border-[#E5E2D9] dark:border-[#2C3547]">
                {headers.map((h, ci) => (
                  <th key={ci} className="px-2 py-1 text-left font-semibold whitespace-nowrap">
                    {renderInline(h, isOperator, `${bk}-h-${ci}`)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((r, ri) => (
                <tr
                  key={ri}
                  className="border-b last:border-b-0 border-[#ECEAE3] dark:border-[#242C3B]"
                >
                  {headers.map((_, ci) => (
                    <td key={ci} className="px-2 py-1 align-top">
                      {renderInline(r[ci] ?? '', isOperator, `${bk}-r-${ri}-${ci}`)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
      continue;
    }

    // 5. Blockquote
    if (trimmed.startsWith('> ')) {
      const qLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith('>')) {
        qLines.push(lines[i].trim().replace(/^>\s?/, ''));
        i++;
      }
      const bk = `b-${blockIdx++}`;
      blocks.push(
        <blockquote
          key={bk}
          className={`pl-2.5 py-0.5 my-1 border-l-2 space-y-1 ${
            isOperator
              ? 'border-white/40 dark:border-[#0F1218]/40 opacity-90'
              : 'border-[#E05A47]/60 text-[#4B5260] dark:text-[#A9B4C7]'
          }`}
        >
          {qLines.map((ql, qi) => (
            <div key={qi}>{renderInline(ql, isOperator, `${bk}-q-${qi}`)}</div>
          ))}
        </blockquote>
      );
      continue;
    }

    // 6. Unordered list (- / * / •)
    if (/^\s*[-*•]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*•]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*[-*•]\s+/, ''));
        i++;
      }
      const bk = `b-${blockIdx++}`;
      blocks.push(
        <ul key={bk} className="list-disc pl-4 space-y-1 my-1">
          {items.map((item, li) => (
            <li key={li} className="break-words">
              {renderInline(item, isOperator, `${bk}-ul-${li}`)}
            </li>
          ))}
        </ul>
      );
      continue;
    }

    // 7. Ordered list (1. 2. ...)
    if (/^\s*\d+[.)]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+[.)]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+[.)]\s+/, ''));
        i++;
      }
      const bk = `b-${blockIdx++}`;
      blocks.push(
        <ol key={bk} className="list-decimal pl-4 space-y-1 my-1">
          {items.map((item, li) => (
            <li key={li} className="break-words">
              {renderInline(item, isOperator, `${bk}-ol-${li}`)}
            </li>
          ))}
        </ol>
      );
      continue;
    }

    // 8. Paragraph (collect contiguous plain lines)
    const paraLines: string[] = [];
    while (i < lines.length) {
      const cur = lines[i];
      const ct = cur.trim();
      if (
        ct === '' ||
        ct.startsWith('```') ||
        /^#{1,4}\s+/.test(ct) ||
        /^(-{3,}|\*{3,}|_{3,})$/.test(ct) ||
        ct.startsWith('> ') ||
        /^\s*[-*•]\s+/.test(cur) ||
        /^\s*\d+[.)]\s+/.test(cur) ||
        (ct.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1]))
      ) {
        break;
      }
      paraLines.push(cur);
      i++;
    }
    if (paraLines.length === 0 && i < lines.length) {
      paraLines.push(lines[i]);
      i++;
    }
    const bk = `b-${blockIdx++}`;
    blocks.push(
      <p key={bk} className="break-words leading-relaxed">
        {paraLines.map((pl, pi) => (
          <React.Fragment key={pi}>
            {pi > 0 && <br />}
            {renderInline(pl, isOperator, `${bk}-l-${pi}`)}
          </React.Fragment>
        ))}
      </p>
    );
  }

  return <div className="space-y-1.5 break-words">{blocks}</div>;
};
