import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ShortIdBadge } from './ShortIdBadge';
import { getAttachmentMentionTag, getMemoryEntryMentionTag, getNodeMentionTag } from '../lib/shortId';

// Run with: JITI_JSX=1 node --import jiti/register --test src/components/ShortIdBadge.test.ts

describe('ShortIdBadge', () => {
  it('renders an accessible copy button carrying the mention tag', () => {
    const html = renderToStaticMarkup(React.createElement(ShortIdBadge, { tag: '@t:ab12' }));
    assert.match(html, /^<button type="button"/);
    assert.match(html, /data-short-id="@t:ab12"/);
    assert.match(html, /aria-label="Copy mention ID @t:ab12"/);
    assert.match(html, /<span>@t:ab12<\/span>/);
  });

  it('sticky variant keeps the tag and appends custom classes', () => {
    const html = renderToStaticMarkup(React.createElement(ShortIdBadge, { tag: '@n:zz99', variant: 'sticky', className: 'qa-extra' }));
    assert.match(html, /data-short-id="@n:zz99"/);
    assert.match(html, /qa-extra/);
  });
});

describe('badge tags per entity', () => {
  it('maps node types to prefixes and uses server short IDs', () => {
    const tag = (type: string, shortId?: string) =>
      getNodeMentionTag({ id: 'x', type, shortId } as never);
    assert.equal(tag('goal', 'G001'), '@g:g001');
    assert.equal(tag('agent', 't001'), '@t:t001');
    assert.equal(tag('sticky', 'n001'), '@n:n001');
    assert.equal(tag('memory', 'n002'), '@n:n002');
    assert.equal(tag('diff', 'o001'), '@o:o001');
    assert.equal(tag('attachment', 'a001'), '@a:a001');
    assert.equal(tag('frame', 'f001'), null);
  });

  it('memory entries and attachments get badges, falling back when no server ID', () => {
    assert.equal(getMemoryEntryMentionTag({ id: 'e', shortId: 'e001' } as never), '@n:e001');
    assert.match(getAttachmentMentionTag({ id: 'att-1' }), /^@a:[0-9a-z]{4}$/);
    assert.equal(getAttachmentMentionTag({ id: 'att-1' }), getAttachmentMentionTag({ id: 'att-1' }));
  });
});
