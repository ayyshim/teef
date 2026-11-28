import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  TEXT_PREVIEW_BYTES,
  buildTextPreview,
  describeMediaFailure,
  formatBytes,
  mediaCanExpand,
  mediaKeepsAspect,
  migrateLegacyImageNode,
  parseContentRange,
  textPreviewRange,
  undecodableMessage,
} from './mediaNode.ts';
import type { CanvasNode } from '../types/board.ts';

// Run with: JITI_JSX=1 node --import jiti/register --test src/lib/mediaNode.test.ts

const enc = (s: string) => new TextEncoder().encode(s);

describe('mediaNode helpers', () => {
  it('formats sizes', () => {
    assert.equal(formatBytes(0), '0 B');
    assert.equal(formatBytes(999), '999 B');
    assert.equal(formatBytes(262144), '262 KB');
    assert.equal(formatBytes(3_400_000), '3.4 MB');
    assert.equal(formatBytes(-1), '');
  });

  it('asks for the head of a file and the tail of a log', () => {
    assert.equal(textPreviewRange('/a/notes.md'), `bytes=0-${TEXT_PREVIEW_BYTES - 1}`);
    assert.equal(textPreviewRange('/a/run.LOG'), `bytes=-${TEXT_PREVIEW_BYTES}`);
  });

  it('parses Content-Range', () => {
    assert.deepEqual(parseContentRange('bytes 0-9/100'), { start: 0, end: 9, total: 100 });
    assert.deepEqual(parseContentRange('bytes 5-9/*'), { start: 5, end: 9, total: undefined });
    assert.equal(parseContentRange('bytes */10'), null);
    assert.equal(parseContentRange('bytes 9-5/10'), null);
    assert.equal(parseContentRange(null), null);
  });

  it('keeps aspect only where content has one, and expands the visual kinds', () => {
    assert.equal(mediaKeepsAspect('image'), true);
    assert.equal(mediaKeepsAspect('video'), true);
    assert.equal(mediaKeepsAspect('pdf'), false);
    assert.equal(mediaKeepsAspect(undefined), false);
    assert.equal(mediaCanExpand('text'), true);
    assert.equal(mediaCanExpand('audio'), false);
    assert.equal(mediaCanExpand('file'), false);
  });

  it('maps failure statuses to messages', () => {
    assert.equal(describeMediaFailure(404, 'video', 'nope'), 'nope');
    assert.equal(describeMediaFailure(403), 'Outside the device’s shared folders');
    assert.equal(describeMediaFailure(404), 'File not found on the device');
    assert.equal(describeMediaFailure(413, 'video'), 'This video is too large to show');
    assert.equal(describeMediaFailure(415), 'File content doesn’t match its extension');
    assert.equal(describeMediaFailure(503), 'Device is offline');
    assert.equal(describeMediaFailure(504), 'Device did not respond');
    assert.equal(describeMediaFailure(0), 'Could not load file');
    assert.match(undecodableMessage('video'), /Download it instead/);
    assert.equal(undecodableMessage('image'), 'Image could not be decoded');
  });
});

describe('buildTextPreview', () => {
  it('shows a small file whole, with no notice', () => {
    const p = buildTextPreview({ bytes: enc('hi'), status: 200, contentLength: '2', tail: false });
    assert.deepEqual(p, { text: 'hi' });
  });

  it('notes truncation from Content-Range', () => {
    const p = buildTextPreview({
      bytes: enc('abc'),
      status: 206,
      contentRange: `bytes 0-${TEXT_PREVIEW_BYTES - 1}/3400000`,
      tail: false,
    });
    assert.equal(p.notice, 'Showing the first 262 KB of 3.4 MB');
  });

  it('drops the partial first line of a tail and says "last"', () => {
    const p = buildTextPreview({
      bytes: enc('rtial line\nline 2\nline 3'),
      status: 206,
      contentRange: 'bytes 1000000-1000022/1000023',
      tail: true,
    });
    assert.equal(p.text, 'line 2\nline 3');
    assert.match(p.notice ?? '', /^Showing the last 262 KB of 1.0 MB$/);
  });

  it('falls back to the head when a server ignores Range for a log', () => {
    const big = new Uint8Array(TEXT_PREVIEW_BYTES + 10).fill(97);
    const p = buildTextPreview({ bytes: big, status: 200, contentLength: String(big.length), tail: true });
    assert.equal(p.text.length, TEXT_PREVIEW_BYTES);
    assert.match(p.notice ?? '', /^Showing the first/);
  });

  it('turns a multi-byte character cut at the edge into U+FFFD', () => {
    const bytes = enc('é').subarray(0, 1);
    assert.equal(buildTextPreview({ bytes, status: 200, tail: false }).text, '�');
  });

  it('does not treat a whole-file 206 as truncated', () => {
    const p = buildTextPreview({ bytes: enc('ok'), status: 206, contentRange: 'bytes 0-1/2', tail: true });
    assert.deepEqual(p, { text: 'ok' });
  });
});

describe('migrateLegacyImageNode', () => {
  const legacy = {
    id: 'image-1', type: 'image', deviceId: 'd', filePath: '/a.png', title: 'Shot', createdBy: 'operator',
    x: 1, y: 2, width: 360, height: 280, zIndex: 11,
  } as unknown as CanvasNode;

  it('turns an old image node into a media image, keeping everything else', () => {
    const out = migrateLegacyImageNode(legacy);
    assert.deepEqual(out, { ...legacy, type: 'media', mediaKind: 'image' });
  });

  it('is idempotent and leaves other nodes alone', () => {
    const once = migrateLegacyImageNode(legacy);
    assert.equal(migrateLegacyImageNode(once), once);
    const sticky = { id: 's', type: 'sticky' } as unknown as CanvasNode;
    assert.equal(migrateLegacyImageNode(sticky), sticky);
  });

  it('keeps a kind the hub already stamped', () => {
    const stamped = { ...legacy, mediaKind: 'svg' } as unknown as CanvasNode;
    assert.equal((migrateLegacyImageNode(stamped) as { mediaKind: string }).mediaKind, 'svg');
  });
});
