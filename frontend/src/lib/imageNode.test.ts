import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  IMAGE_FOOTER_HEIGHT,
  cascadePosition,
  describeImageFailure,
  fitImageSize,
  imageBaseName,
  imageCaption,
  imageRawUrl,
  isImagePath,
} from './imageNode';

// Run with: JITI_JSX=1 node --import jiti/register --test src/lib/imageNode.test.ts

describe('imageNode helpers', () => {
  it('builds an encoded raw URL', () => {
    assert.equal(
      imageRawUrl('dev 1', '/Users/a b/shot#1.png'),
      '/api/devices/dev%201/files/raw?path=%2FUsers%2Fa%20b%2Fshot%231.png'
    );
  });

  it('adds the download flag to the raw URL', () => {
    assert.equal(imageRawUrl('d', '/a.zip', true), '/api/devices/d/files/raw?path=%2Fa.zip&download=1');
  });

  it('accepts only allowlisted extensions, case-insensitively', () => {
    assert.equal(isImagePath('/x/a.PNG'), true);
    assert.equal(isImagePath('/x/a.webp'), true);
    assert.equal(isImagePath('/x/a.svg'), false);
    assert.equal(isImagePath('/x/png'), false);
  });

  it('falls back to the base name for the caption', () => {
    assert.equal(imageBaseName('/a/b/shot.png'), 'shot.png');
    assert.equal(imageCaption({ title: '  ', filePath: '/a/shot.png' }), 'shot.png');
    assert.equal(imageCaption({ title: 'Login page', filePath: '/a/shot.png' }), 'Login page');
  });

  it('keeps the image aspect ratio when resizing', () => {
    const r = fitImageSize(400, 0, 2);
    assert.equal(r.width, 400);
    assert.equal(r.height, 200 + IMAGE_FOOTER_HEIGHT);
  });

  it('follows the pointer height when it leads', () => {
    const r = fitImageSize(200, 336, 2); // height implies a 600 wide image
    assert.equal(r.width, 600);
    assert.equal(r.height, 300 + IMAGE_FOOTER_HEIGHT);
  });

  it('clamps to the minimum size and resizes freely without a ratio', () => {
    assert.deepEqual(fitImageSize(10, 10), { width: 160, height: 120 });
    assert.deepEqual(fitImageSize(500, 300), { width: 500, height: 300 });
    assert.equal(fitImageSize(10, 10, 1).width >= 160, true);
  });

  it('prefers the server message, then maps statuses', () => {
    assert.equal(describeImageFailure(404, 'nope'), 'nope');
    assert.equal(describeImageFailure(503), 'Device is offline');
    assert.equal(describeImageFailure(0), 'Could not load image');
  });

  it('cascades new images placed on an occupied spot', () => {
    assert.deepEqual(cascadePosition([], 100, 100), { x: 100, y: 100 });
    const nodes = [
      { x: 100, y: 100 },
      { x: 132, y: 132 },
      { x: 500, y: 500 },
    ];
    assert.deepEqual(cascadePosition(nodes, 100, 100), { x: 164, y: 164 });
    assert.deepEqual(cascadePosition(nodes, 102, 98), { x: 166, y: 162 });
    assert.deepEqual(cascadePosition(nodes, 300, 100), { x: 300, y: 100 });
  });
});
