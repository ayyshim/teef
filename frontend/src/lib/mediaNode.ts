import type { CanvasNode, MediaKind, MediaNode } from '../types/board';

/** Bytes a text node previews; matches the Range request in docs/media-nodes.md §1.3. */
export const TEXT_PREVIEW_BYTES = 256 * 1024;

/** Kinds whose resize keeps the aspect ratio of the content. */
export function mediaKeepsAspect(kind?: MediaKind): boolean {
  return kind === 'image' || kind === 'svg' || kind === 'video';
}

/** Kinds that open in the expand/lightbox view. */
export function mediaCanExpand(kind?: MediaKind): boolean {
  return kind === 'image' || kind === 'svg' || kind === 'video' || kind === 'pdf' || kind === 'text';
}

/** Kinds the browser can show on its own, so "Open in new tab" makes sense. */
export function mediaCanOpenInTab(kind?: MediaKind): boolean {
  return kind !== undefined && kind !== 'file';
}

export function mediaKindLabel(kind?: MediaKind): string {
  switch (kind) {
    case 'image':
      return 'image';
    case 'svg':
      return 'SVG image';
    case 'video':
      return 'video';
    case 'audio':
      return 'audio';
    case 'pdf':
      return 'PDF';
    case 'text':
      return 'text file';
    default:
      return 'file';
  }
}

export function mediaExtension(filePath: string): string {
  const base = filePath.split(/[\\/]/).pop() ?? '';
  const dot = base.lastIndexOf('.');
  return dot > 0 ? base.slice(dot + 1).toUpperCase() : '';
}

/** Human readable size, e.g. 3.4 MB. Decimal units, like the rest of the UI. */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1000) return `${Math.round(bytes)} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let value = bytes / 1000;
  let i = 0;
  while (value >= 1000 && i < units.length - 1) {
    value /= 1000;
    i++;
  }
  return `${value >= 100 || Number.isInteger(value) ? Math.round(value) : value.toFixed(1)} ${units[i]}`;
}

/** Text previews of logs show the end of the file, where the newest lines are. */
export function previewsTail(filePath: string): boolean {
  return /\.log$/i.test(filePath);
}

export function textPreviewRange(filePath: string): string {
  return previewsTail(filePath) ? `bytes=-${TEXT_PREVIEW_BYTES}` : `bytes=0-${TEXT_PREVIEW_BYTES - 1}`;
}

export interface ContentRange {
  start: number;
  end: number;
  /** Total file size; undefined when the server answers `*`. */
  total?: number;
}

/** Parses `bytes a-b/total`. Returns null for anything else, including `bytes *\/total`. */
export function parseContentRange(header: string | null | undefined): ContentRange | null {
  const m = /^bytes (\d+)-(\d+)\/(\d+|\*)$/i.exec((header ?? '').trim());
  if (!m) return null;
  const start = Number(m[1]);
  const end = Number(m[2]);
  if (end < start) return null;
  return { start, end, total: m[3] === '*' ? undefined : Number(m[3]) };
}

export interface TextPreview {
  text: string;
  /** Shown above the text when the file is longer than the preview. */
  notice?: string;
}

interface PreviewInput {
  bytes: Uint8Array;
  status: number;
  contentRange?: string | null;
  contentLength?: string | null;
  tail: boolean;
}

/**
 * Builds the preview from a (partial) response. A server that ignores Range answers 200 with
 * the whole body; the caller reads only the first bytes, so a tail preview falls back to the head.
 */
export function buildTextPreview({ bytes, status, contentRange, contentLength, tail }: PreviewInput): TextPreview {
  const range = status === 206 ? parseContentRange(contentRange) : null;
  const total = range?.total ?? (status === 200 && contentLength ? Number(contentLength) : undefined);
  const capped = bytes.length > TEXT_PREVIEW_BYTES ? bytes.subarray(0, TEXT_PREVIEW_BYTES) : bytes;
  const fromTail = tail && range !== null && range.start > 0;
  let text = new TextDecoder('utf-8').decode(capped);
  if (fromTail) {
    // The tail starts mid-line; drop the partial first line.
    const nl = text.indexOf('\n');
    text = nl >= 0 ? text.slice(nl + 1) : '';
  }
  const size = total !== undefined && Number.isFinite(total) ? total : undefined;
  const truncated = size !== undefined ? size > capped.length : bytes.length > TEXT_PREVIEW_BYTES;
  if (!truncated) return { text };
  const part = fromTail ? 'last' : 'first';
  const of = size !== undefined ? ` of ${formatBytes(size)}` : '';
  return { text, notice: `Showing the ${part} ${formatBytes(TEXT_PREVIEW_BYTES)}${of}` };
}

/** Message for a failed raw-file response. `kind` tunes wording for size and type errors. */
export function describeMediaFailure(status: number, kind?: MediaKind, serverMessage?: string): string {
  if (serverMessage) return serverMessage;
  switch (status) {
    case 401:
      return 'Sign in again to view this file';
    case 403:
      return 'Outside the device’s shared folders';
    case 404:
      return 'File not found on the device';
    case 413:
      return `This ${mediaKindLabel(kind)} is too large to show`;
    case 415:
      return 'File content doesn’t match its extension';
    case 416:
      return 'File is empty';
    case 503:
      return 'Device is offline';
    case 504:
      return 'Device did not respond';
    default:
      return status ? `Could not load file (${status})` : 'Could not load file';
  }
}

/** Shown when the file is reachable but the browser can't decode or play it. */
export function undecodableMessage(kind?: MediaKind): string {
  return kind === 'image' || kind === 'svg'
    ? 'Image could not be decoded'
    : 'Can’t play this file here. Download it instead.';
}

type LegacyNode = Omit<MediaNode, 'type'> & { type: 'image' | 'media' };

/**
 * Boards saved before media nodes carry `type: 'image'`. The hub rewrites them on load; this
 * covers a stale tab or older hub so those canvases keep rendering. Every legacy node is an image.
 */
export function migrateLegacyImageNode<T extends CanvasNode>(node: T): T | MediaNode {
  const legacy = node as unknown as LegacyNode;
  if (legacy.type !== 'image') return node;
  return { ...legacy, type: 'media', mediaKind: legacy.mediaKind ?? 'image' };
}
