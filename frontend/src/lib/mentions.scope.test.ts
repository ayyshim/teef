import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { Board, ClientDevice } from '../types/board';
import { buildMentionSuggestions, parseActiveChatMention } from './mentions';
import {
  collectWorkspaceMentionEntities,
  deriveFallbackShortId,
  formatMentionTag,
  getShortId,
} from './shortId';

// Run with: node --import jiti/register --test src/lib/mentions.scope.test.ts

function board(id: string, marker: string, extra: Partial<Board> = {}): Board {
  return {
    id,
    name: id,
    subtitle: '',
    activeTeamId: '',
    mountedDirectories: [],
    viewport: { x: 0, y: 0, zoom: 1 },
    edges: [],
    inboxItems: [],
    activities: [],
    chatMessages: [],
    simulationRunning: false,
    updatedAt: '',
    nodes: [
      { id: `${id}-goal`, shortId: `${marker}g1`, type: 'goal', title: `${marker} goal`, status: 'active' },
      { id: `${id}-task`, shortId: `${marker}t1`, type: 'agent', title: `${marker} task`, persona: 'Ada', status: 'running' },
      { id: `${id}-sticky`, shortId: `${marker}n1`, type: 'sticky', text: `${marker} sticky\nsecond line`, author: 'Op' },
      { id: `${id}-mem`, shortId: `${marker}m1`, type: 'memory', title: 'Memory',
        entries: [{ id: `${id}-e1`, shortId: `${marker}e1`, text: `${marker} fact`, category: 'fact', source: 'op' }] },
      { id: `${id}-diff`, shortId: `${marker}o1`, type: 'diff', filePath: `${marker}.md`, authorAgent: 'Ada', reviewStatus: 'pending' },
      { id: `${id}-frame`, type: 'frame', title: 'frame' },
    ],
    attachments: [
      { id: `${id}-att`, shortId: `${marker}a1`, workspaceId: id, source: 'canvas', fileName: `${marker}.txt`,
        mimeType: 'text/plain', sizeBytes: 10, downloadUrl: '', createdAt: '' },
    ],
    ...extra,
  } as unknown as Board;
}

const device = { id: 'dev-1', name: 'mac', hostname: 'mac.local', os: 'macos', status: 'online',
  location: '', installedClis: [], directories: [], lastSeen: '' } as unknown as ClientDevice;

function mention(text: string) {
  const m = parseActiveChatMention(text, text.length);
  assert.ok(m && m.stage === 'mention', `expected mention stage for ${text}`);
  return m;
}

function tags(items: ReturnType<typeof buildMentionSuggestions>): string[] {
  return items.flatMap((i) => (i.kind === 'entity' ? [i.entity.tag] : [`device:${i.handle}`]));
}

describe('short ID helpers', () => {
  it('prefers server short ID, lowercased', () => {
    assert.equal(getShortId({ id: 'x', shortId: ' AB12 ' }), 'ab12');
  });
  it('fallback is deterministic 4-char base36 and kind-seeded', () => {
    const a = getShortId({ id: 'n1' }, 'goal');
    assert.match(a, /^[0-9a-z]{4}$/);
    assert.equal(a, getShortId({ id: 'n1' }, 'goal'));
    assert.equal(a, deriveFallbackShortId('goal:n1'));
    assert.notEqual(a, getShortId({ id: 'n1' }, 'agent'));
  });
  it('formats tags as @prefix:id', () => {
    assert.equal(formatMentionTag('t', 'AB12'), '@t:ab12');
  });
});

describe('collectWorkspaceMentionEntities', () => {
  it('lists every mentionable kind with matching prefix and skips frames', () => {
    const got = collectWorkspaceMentionEntities(board('ws-a', 'a'));
    assert.deepEqual(
      got.map((e) => e.tag),
      ['@g:ag1', '@t:at1', '@n:an1', '@n:am1', '@n:ae1', '@o:ao1', '@a:aa1']
    );
    assert.equal(got.find((e) => e.tag === '@n:an1')?.title, 'a sticky');
  });

  it('never includes entities from another workspace board', () => {
    const a = board('ws-a', 'a');
    const all = collectWorkspaceMentionEntities(a).map((e) => e.entityId);
    assert.ok(all.every((id) => id.startsWith('ws-a')), all.join(','));
  });

  it('marks archived entities and sorts them after live ones', () => {
    const b = board('ws-a', 'a', {
      archivedGoals: [{ id: 'ar', goal: { id: 'old-goal', shortId: 'zzg1', type: 'goal', title: 'Old' },
        tasks: [], outputs: [], edges: [], frames: [], activities: [] }],
    } as Partial<Board>);
    const items = buildMentionSuggestions(mention('@g:'), b, []);
    assert.deepEqual(tags(items), ['@g:ag1', '@g:zzg1']);
    assert.equal(items[1].kind === 'entity' && items[1].entity.archived, true);
  });

  it('attachment node shares its attachment entry and is not duplicated', () => {
    const b = board('ws-a', 'a');
    b.nodes.push({ id: 'an', shortId: 'aa1', type: 'attachment', attachmentId: 'ws-a-att', title: 'a.txt' } as never);
    const atts = collectWorkspaceMentionEntities(b).filter((e) => e.prefix === 'a');
    assert.equal(atts.length, 1);
    assert.equal(atts[0].nodeId, 'an');
  });
});

describe('parseActiveChatMention', () => {
  it('detects prefix filter and id query', () => {
    const m = mention('hello @T:ab');
    assert.equal(m.prefixFilter, 't');
    assert.equal(m.idQuery, 'ab');
    assert.equal(m.start, 6);
  });
  it('bare @ is an unfiltered mention', () => {
    const m = mention('@');
    assert.equal(m.prefixFilter, undefined);
    assert.equal(m.query, '');
  });
  it('ignores words without @ and handles device paths', () => {
    assert.equal(parseActiveChatMention('email a@', 1), null);
    const p = parseActiveChatMention('@mac>/src', 9);
    assert.equal(p?.stage, 'path');
  });
  it('cursor mid-text only sees the token before the cursor', () => {
    const text = '@g:ag1 then more';
    assert.equal(parseActiveChatMention(text, text.length), null);
    assert.equal(mention('@g:ag1').idQuery, 'ag1');
  });
});

describe('buildMentionSuggestions scoping', () => {
  const a = board('ws-a', 'a');

  it('prefix filters narrow to one kind', () => {
    assert.deepEqual(tags(buildMentionSuggestions(mention('@t:'), a, [device])), ['@t:at1']);
    assert.deepEqual(tags(buildMentionSuggestions(mention('@n:'), a, [device])), ['@n:an1', '@n:am1', '@n:ae1']);
    assert.deepEqual(tags(buildMentionSuggestions(mention('@o:'), a, [device])), ['@o:ao1']);
    assert.deepEqual(tags(buildMentionSuggestions(mention('@a:'), a, [device])), ['@a:aa1']);
  });

  it('prefix filter hides devices', () => {
    assert.ok(!tags(buildMentionSuggestions(mention('@g:'), a, [device])).some((t) => t.startsWith('device:')));
  });

  it('bare @ lists entities then devices', () => {
    const got = tags(buildMentionSuggestions(mention('@'), a, [device]));
    assert.equal(got.at(-1), 'device:mac');
    assert.equal(got.length, 8);
  });

  it('text query matches short ID or title', () => {
    assert.deepEqual(tags(buildMentionSuggestions(mention('@ao1'), a, [])), ['@o:ao1']);
    assert.deepEqual(tags(buildMentionSuggestions(mention('@t:task'), a, [])), ['@t:at1']);
  });

  it('a short ID from another workspace yields no suggestions', () => {
    // b's IDs use the "b" marker; searching them on board a must find nothing.
    assert.deepEqual(tags(buildMentionSuggestions(mention('@t:bt1'), a, [])), []);
    assert.deepEqual(tags(buildMentionSuggestions(mention('@bg1'), a, [])), []);
  });

  it('switching boards switches the suggestion source', () => {
    const b = board('ws-b', 'b');
    assert.deepEqual(tags(buildMentionSuggestions(mention('@g:'), a, [])), ['@g:ag1']);
    assert.deepEqual(tags(buildMentionSuggestions(mention('@g:'), b, [])), ['@g:bg1']);
  });

  // Mirrors the backend (mentions.go attachmentInWorkspace): attachments stamped with another
  // workspaceId, their canvas nodes and archived copies are never suggested.
  it('excludes attachments stamped with another workspace', () => {
    const b = board('ws-a', 'a');
    const foreign = { ...b.attachments![0], id: 'foreign', shortId: 'xx01', workspaceId: 'ws-b' };
    b.attachments!.push(foreign);
    b.nodes.push({ id: 'foreign-node', shortId: 'xx01', type: 'attachment', attachmentId: 'foreign', title: 'x' } as unknown as Board['nodes'][number]);
    b.archivedGoals = [{ attachments: [{ ...foreign, id: 'foreign-arch', shortId: 'xx02' }] } as unknown as NonNullable<Board['archivedGoals']>[number]];
    const got = tags(buildMentionSuggestions(mention('@a:'), b, []));
    assert.ok(!got.includes('@a:xx01'));
    assert.ok(!got.includes('@a:xx02'));
    assert.ok(got.includes('@a:aa1'));
  });
});
