import type { DiffLine } from '../../types/board';

/** How an output file is presented. Picked from the file extension. */
export type OutputKind =
  | 'markdown'
  | 'code'
  | 'json'
  | 'csv'
  | 'html'
  | 'image'
  | 'video'
  | 'audio'
  | 'pdf'
  | 'text';

const KIND_BY_EXT: Record<string, OutputKind> = {};
const register = (kind: OutputKind, exts: string) =>
  exts.split(' ').forEach((ext) => (KIND_BY_EXT[ext] = kind));

register('markdown', 'md markdown mdx');
register('json', 'json');
register('csv', 'csv tsv');
register('html', 'html htm');
register('image', 'png jpg jpeg gif webp avif bmp ico svg');
register('video', 'mp4 webm mov m4v ogv');
register('audio', 'mp3 wav ogg oga m4a aac flac opus');
register('pdf', 'pdf');

/** highlight.js language per extension. Any extension listed here (and not above) renders as code. */
const LANGUAGE_BY_EXT: Record<string, string> = {
  sh: 'bash', bash: 'bash', zsh: 'bash',
  c: 'c', h: 'c',
  cc: 'cpp', cpp: 'cpp', cxx: 'cpp', hpp: 'cpp',
  cs: 'csharp',
  css: 'css', scss: 'scss',
  go: 'go',
  ini: 'ini', toml: 'ini',
  java: 'java',
  js: 'javascript', jsx: 'javascript', mjs: 'javascript', cjs: 'javascript',
  json: 'json',
  kt: 'kotlin', kts: 'kotlin',
  md: 'markdown', markdown: 'markdown', mdx: 'markdown',
  php: 'php',
  py: 'python',
  rb: 'ruby',
  rs: 'rust',
  sql: 'sql',
  swift: 'swift',
  ts: 'typescript', tsx: 'typescript', mts: 'typescript', cts: 'typescript',
  html: 'xml', htm: 'xml', svg: 'xml', xml: 'xml',
  yaml: 'yaml', yml: 'yaml',
};

export function fileExtension(filePath: string): string {
  const base = filePath.split(/[\\/]/).pop() ?? '';
  const dot = base.lastIndexOf('.');
  return dot > 0 ? base.slice(dot + 1).toLowerCase() : '';
}

export function outputKind(filePath: string): OutputKind {
  const ext = fileExtension(filePath);
  return KIND_BY_EXT[ext] ?? (LANGUAGE_BY_EXT[ext] ? 'code' : 'text');
}

/** highlight.js language for a file's source, if known. */
export function codeLanguage(filePath: string): string | undefined {
  return LANGUAGE_BY_EXT[fileExtension(filePath)];
}

/**
 * Current file text captured in a diff. `partial` is true when the diff only holds
 * changed sections (line numbers don't run 1..n), so a preview may miss content.
 */
export function outputText(lines: DiffLine[] = []): { text: string; partial: boolean } {
  const kept = lines.filter((l) => l.type !== 'remove');
  return {
    text: kept.map((l) => l.content).join('\n'),
    partial: kept.some((l, i) => l.lineNumber !== i + 1),
  };
}

/** Diffs are kept only for real code changes: edits to an existing code file. */
export function prefersDiff(kind: OutputKind, lines: DiffLine[] = []): boolean {
  return kind === 'code' && lines.some((l) => l.type !== 'add');
}
