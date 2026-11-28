import type { MediaNode, NodeType } from '../types/board';

export const IMAGE_EXTENSIONS = ['.png', '.jpg', '.jpeg', '.gif', '.webp'] as const;

export const IMAGE_DEFAULT_SIZE = { width: 360, height: 280 };
export const IMAGE_MIN_SIZE = { width: 160, height: 120 };
/** Height of the caption footer; the image area is the rest of the node. */
export const IMAGE_FOOTER_HEIGHT = 36;

/** Node types the Operator may delete or duplicate. */
export function isOperatorEditableType(type: NodeType): boolean {
  return type === 'sticky' || type === 'frame' || type === 'memory' || type === 'media';
}

export function isImagePath(path: string): boolean {
  const lower = path.toLowerCase();
  return IMAGE_EXTENSIONS.some((ext) => lower.endsWith(ext));
}

export function imageBaseName(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, '');
  return trimmed.split(/[\\/]/).pop() || trimmed;
}

export function imageRawUrl(deviceId: string, filePath: string, download = false): string {
  const base = `/api/devices/${encodeURIComponent(deviceId)}/files/raw?path=${encodeURIComponent(filePath)}`;
  return download ? `${base}&download=1` : base;
}

export function imageCaption(node: Pick<MediaNode, 'title' | 'filePath'>): string {
  return node.title?.trim() || imageBaseName(node.filePath);
}

// Natural width/height per node, recorded when the image loads so resizing can keep its aspect.
const ratioCache = new Map<string, number>();

export function setImageRatio(nodeId: string, naturalWidth: number, naturalHeight: number): void {
  if (naturalWidth > 0 && naturalHeight > 0) ratioCache.set(nodeId, naturalWidth / naturalHeight);
}

export function getImageRatio(nodeId: string): number | undefined {
  return ratioCache.get(nodeId);
}

/**
 * Size for a resize drag: width follows the pointer, the image area keeps `ratio`.
 * Without a known ratio (image not loaded yet) the drag is free-form.
 */
export function fitImageSize(
  width: number,
  height: number,
  ratio?: number
): { width: number; height: number } {
  const w = Math.max(IMAGE_MIN_SIZE.width, Math.round(width));
  if (!ratio || !Number.isFinite(ratio) || ratio <= 0) {
    return { width: w, height: Math.max(IMAGE_MIN_SIZE.height, Math.round(height)) };
  }
  // Pointer may lead on either axis: take whichever implies the larger box.
  const fromHeight = (Math.max(0, height) - IMAGE_FOOTER_HEIGHT) * ratio;
  const fitW = Math.max(IMAGE_MIN_SIZE.width, Math.round(Math.max(w, fromHeight)));
  const h = Math.round(fitW / ratio) + IMAGE_FOOTER_HEIGHT;
  return { width: fitW, height: Math.max(IMAGE_MIN_SIZE.height, h) };
}

/** Turn a failed raw-image response into a readable message. */
export function describeImageFailure(status: number, serverMessage?: string): string {
  if (serverMessage) return serverMessage;
  switch (status) {
    case 401:
      return 'Sign in again to view this image';
    case 403:
      return 'Outside the device’s shared folders';
    case 404:
      return 'File not found on the device';
    case 413:
      return 'Image is larger than 20 MB';
    case 415:
      return 'Not a supported image (PNG, JPEG, GIF, WebP)';
    case 503:
      return 'Device is offline';
    case 504:
      return 'Device did not respond';
    default:
      return status ? `Could not load image (${status})` : 'Could not load image';
  }
}

const CASCADE_STEP = 32;

// cascadePosition moves a new node's top-left corner down and right until no existing node
// starts at the same spot, so images added at the viewport centre do not hide each other.
export function cascadePosition(
  nodes: ReadonlyArray<{ x: number; y: number }>,
  x: number,
  y: number
): { x: number; y: number } {
  const taken = (px: number, py: number) => nodes.some((n) => Math.abs(n.x - px) < 4 && Math.abs(n.y - py) < 4);
  for (let i = 0; i < 50 && taken(x, y); i++) {
    x += CASCADE_STEP;
    y += CASCADE_STEP;
  }
  return { x, y };
}
