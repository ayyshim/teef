import { Board, ClientDevice } from '../types/board';
import {
  collectWorkspaceMentionEntities,
  MentionPrefix,
  WorkspaceMentionEntity,
} from './shortId';

export type ActiveChatMention =
  | {
      stage: 'mention';
      start: number;
      end: number;
      query: string;
      prefixFilter?: MentionPrefix;
      idQuery: string;
    }
  | {
      stage: 'path';
      start: number;
      end: number;
      deviceHandle: string;
      pathQuery: string;
    };

export type MentionSuggestionItem =
  | { kind: 'entity'; key: string; entity: WorkspaceMentionEntity }
  | { kind: 'device'; key: string; device: ClientDevice; handle: string };

const PREFIX_RE = /^([gtnoa]):(.*)$/i;

export function getDeviceHandle(dev: ClientDevice): string {
  if (dev.name && !/\s/.test(dev.name)) return dev.name;
  if (dev.hostname && !/\s/.test(dev.hostname)) return dev.hostname;
  return (
    (dev.name || dev.id)
      .toLowerCase()
      .replace(/[^a-z0-9._-]+/g, '-')
      .replace(/^-|-$/g, '') || dev.id
  );
}

export function matchDeviceByHandle(
  handle: string,
  devices: ClientDevice[]
): ClientDevice | undefined {
  const h = handle.trim().toLowerCase();
  if (!h) return undefined;
  return devices.find(
    (d) =>
      getDeviceHandle(d).toLowerCase() === h ||
      d.name.toLowerCase() === h ||
      d.hostname.toLowerCase() === h ||
      d.id.toLowerCase() === h
  );
}

export function parseActiveChatMention(
  text: string,
  cursor: number
): ActiveChatMention | null {
  const safeCursor = Math.max(0, Math.min(cursor, text.length));
  let start = safeCursor;
  while (start > 0 && !/\s/.test(text[start - 1])) {
    start--;
  }
  const token = text.slice(start, safeCursor);
  if (!token.startsWith('@')) return null;

  const body = token.slice(1);
  const gtIdx = body.indexOf('>');
  if (gtIdx !== -1) {
    return {
      stage: 'path',
      start,
      end: safeCursor,
      deviceHandle: body.slice(0, gtIdx),
      pathQuery: body.slice(gtIdx + 1),
    };
  }

  const prefixMatch = PREFIX_RE.exec(body);
  if (prefixMatch) {
    return {
      stage: 'mention',
      start,
      end: safeCursor,
      query: body,
      prefixFilter: prefixMatch[1].toLowerCase() as MentionPrefix,
      idQuery: prefixMatch[2],
    };
  }

  return {
    stage: 'mention',
    start,
    end: safeCursor,
    query: body,
    idQuery: body,
  };
}

function matchesEntityQuery(entity: WorkspaceMentionEntity, q: string): boolean {
  if (!q) return true;
  if (entity.prefix === q) return true;
  if (entity.kind === 'task' && 'pod'.startsWith(q)) return true;
  if (entity.kind === 'note' && ('sticky'.startsWith(q) || 'memory'.startsWith(q))) return true;
  return (
    entity.tag.toLowerCase().includes(q) ||
    entity.shortId.toLowerCase().includes(q) ||
    entity.entityId.toLowerCase().includes(q) ||
    entity.kind.includes(q) ||
    entity.title.toLowerCase().includes(q) ||
    entity.subtitle.toLowerCase().includes(q)
  );
}

/**
 * Filters mention autocomplete suggestions strictly from the active workspace board
 * (plus paired devices for @device>/path when no entity prefix like @g: is active).
 */
export function buildMentionSuggestions(
  mention: Extract<ActiveChatMention, { stage: 'mention' }>,
  board: Board,
  devices: ClientDevice[]
): MentionSuggestionItem[] {
  const allEntities = collectWorkspaceMentionEntities(board);

  if (mention.prefixFilter) {
    const q = mention.idQuery.trim().toLowerCase();
    return allEntities
      .filter((e) => {
        if (e.prefix !== mention.prefixFilter) return false;
        if (!q) return true;
        return (
          e.shortId.toLowerCase().includes(q) ||
          e.entityId.toLowerCase().includes(q) ||
          e.title.toLowerCase().includes(q) ||
          e.subtitle.toLowerCase().includes(q)
        );
      })
      .sort((a, b) => Number(Boolean(a.archived)) - Number(Boolean(b.archived)))
      .map((entity) => ({ kind: 'entity' as const, key: entity.key, entity }));
  }

  const q = mention.query.trim().toLowerCase();
  const matchedEntities = allEntities
    .filter((e) => matchesEntityQuery(e, q))
    .sort((a, b) => {
      const aArch = Number(Boolean(a.archived));
      const bArch = Number(Boolean(b.archived));
      if (aArch !== bArch) return aArch - bArch;
      const aExactPrefix = q.length === 1 && a.prefix === q ? 0 : 1;
      const bExactPrefix = q.length === 1 && b.prefix === q ? 0 : 1;
      if (aExactPrefix !== bExactPrefix) return aExactPrefix - bExactPrefix;
      return 0;
    })
    .map((entity) => ({ kind: 'entity' as const, key: entity.key, entity }));

  const matchedDevices = [...devices]
    .filter((d) => {
      if (!q) return true;
      return (
        d.name.toLowerCase().includes(q) ||
        d.hostname.toLowerCase().includes(q) ||
        getDeviceHandle(d).toLowerCase().includes(q) ||
        d.os.toLowerCase().includes(q)
      );
    })
    .sort((a, b) => {
      const aOn = a.status === 'offline' ? 1 : 0;
      const bOn = b.status === 'offline' ? 1 : 0;
      if (aOn !== bOn) return aOn - bOn;
      return a.name.localeCompare(b.name);
    })
    .map((device) => ({
      kind: 'device' as const,
      key: `device:${device.id}`,
      device,
      handle: getDeviceHandle(device),
    }));

  return [...matchedEntities, ...matchedDevices];
}
