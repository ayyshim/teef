import {
  Attachment,
  Board,
  CanvasNode,
  MemoryEntry,
} from '../types/board';

export type MentionPrefix = 'g' | 't' | 'n' | 'o' | 'a';

export type MentionEntityKind = 'goal' | 'task' | 'note' | 'output' | 'attachment';

export interface WorkspaceMentionEntity {
  key: string;
  prefix: MentionPrefix;
  kind: MentionEntityKind;
  shortId: string;
  tag: string;
  entityId: string;
  nodeId?: string;
  title: string;
  subtitle: string;
  archived?: boolean;
}

const BASE36 = '0123456789abcdefghijklmnopqrstuvwxyz';

/**
 * Deterministic 4-char lowercase base36 fallback ID for local/offline entities
 * that have not yet received a server-assigned shortId.
 */
export function deriveFallbackShortId(seed: string): string {
  const input = seed.trim() || 'entity';
  let hash = 2166136261;
  for (let i = 0; i < input.length; i++) {
    hash ^= input.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  let v = hash >>> 0;
  let out = '';
  for (let i = 0; i < 4; i++) {
    out = BASE36[v % 36] + out;
    v = Math.floor(v / 36);
  }
  return out;
}

export function getShortId(
  entity: { id: string; shortId?: string },
  kindSeed?: string
): string {
  const existing = entity.shortId?.trim().toLowerCase();
  if (existing) return existing;
  return deriveFallbackShortId(kindSeed ? `${kindSeed}:${entity.id}` : entity.id);
}

export function nodeMentionPrefix(type: CanvasNode['type']): MentionPrefix | null {
  switch (type) {
    case 'goal':
      return 'g';
    case 'agent':
      return 't';
    case 'sticky':
    case 'memory':
      return 'n';
    case 'diff':
      return 'o';
    case 'attachment':
      return 'a';
    default:
      return null;
  }
}

export function formatMentionTag(prefix: MentionPrefix, shortId: string): string {
  return `@${prefix}:${shortId.toLowerCase()}`;
}

export function getNodeMentionTag(node: CanvasNode): string | null {
  const prefix = nodeMentionPrefix(node.type);
  if (!prefix) return null;
  return formatMentionTag(prefix, getShortId(node, node.type));
}

export function getMemoryEntryMentionTag(entry: MemoryEntry): string {
  return formatMentionTag('n', getShortId(entry, 'note'));
}

export function getAttachmentMentionTag(att: Pick<Attachment, 'id' | 'shortId'>): string {
  return formatMentionTag('a', getShortId(att, 'att'));
}

export function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function firstLine(text: string, maxLen = 72): string {
  const clean = text.trim().split(/\r?\n/)[0]?.trim() ?? '';
  if (clean.length <= maxLen) return clean;
  return `${clean.slice(0, maxLen - 1)}…`;
}

/**
 * Collects all mentionable entities strictly from the provided active workspace board.
 */
export function collectWorkspaceMentionEntities(board: Board): WorkspaceMentionEntity[] {
  const items: WorkspaceMentionEntity[] = [];
  const seenTags = new Set<string>();
  const seenAttachmentIds = new Set<string>();
  const isForeign = (att: Attachment) => Boolean(att.workspaceId) && att.workspaceId !== board.id;

  const push = (item: WorkspaceMentionEntity) => {
    const dedupeKey = item.tag.toLowerCase();
    if (seenTags.has(dedupeKey)) return;
    seenTags.add(dedupeKey);
    items.push(item);
  };

  for (const node of board.nodes ?? []) {
    if (node.type === 'goal') {
      const shortId = getShortId(node, 'goal');
      push({
        key: `goal:${node.id}`,
        prefix: 'g',
        kind: 'goal',
        shortId,
        tag: formatMentionTag('g', shortId),
        entityId: node.id,
        nodeId: node.id,
        title: node.title || 'Untitled goal',
        subtitle: `Goal · ${node.status}`,
      });
    } else if (node.type === 'agent') {
      const shortId = getShortId(node, 'agent');
      push({
        key: `task:${node.id}`,
        prefix: 't',
        kind: 'task',
        shortId,
        tag: formatMentionTag('t', shortId),
        entityId: node.id,
        nodeId: node.id,
        title: node.title || node.persona,
        subtitle: `${node.persona}${node.roleLabel ? ` · ${node.roleLabel}` : ''} · ${node.status}`,
      });
    } else if (node.type === 'sticky') {
      const shortId = getShortId(node, 'sticky');
      push({
        key: `sticky:${node.id}`,
        prefix: 'n',
        kind: 'note',
        shortId,
        tag: formatMentionTag('n', shortId),
        entityId: node.id,
        nodeId: node.id,
        title: firstLine(node.text) || 'Sticky note',
        subtitle: `Sticky · ${node.author || 'Operator'}`,
      });
    } else if (node.type === 'memory') {
      const shortId = getShortId(node, 'memory');
      push({
        key: `memory:${node.id}`,
        prefix: 'n',
        kind: 'note',
        shortId,
        tag: formatMentionTag('n', shortId),
        entityId: node.id,
        nodeId: node.id,
        title: node.title || 'Shared Memory',
        subtitle: `Memory · ${node.entries.length} ${node.entries.length === 1 ? 'entry' : 'entries'}`,
      });
      for (const entry of node.entries ?? []) {
        const entryShort = getShortId(entry, 'note');
        push({
          key: `note:${entry.id}`,
          prefix: 'n',
          kind: 'note',
          shortId: entryShort,
          tag: formatMentionTag('n', entryShort),
          entityId: entry.id,
          nodeId: node.id,
          title: firstLine(entry.text) || entry.category,
          subtitle: `${entry.category} · ${entry.source}`,
        });
      }
    } else if (node.type === 'diff') {
      const shortId = getShortId(node, 'diff');
      push({
        key: `output:${node.id}`,
        prefix: 'o',
        kind: 'output',
        shortId,
        tag: formatMentionTag('o', shortId),
        entityId: node.id,
        nodeId: node.id,
        title: node.filePath || 'Output',
        subtitle: `${node.authorAgent} · ${node.reviewStatus}`,
      });
    }
  }

  // Attachments (board.attachments first, then any attachment canvas nodes not already represented)
  for (const att of board.attachments ?? []) {
    seenAttachmentIds.add(att.id);
    if (isForeign(att)) continue;
    const shortId = getShortId(att, 'att');
    const canvasNode = (board.nodes ?? []).find(
      (n) => n.type === 'attachment' && n.attachmentId === att.id
    );
    push({
      key: `att:${att.id}`,
      prefix: 'a',
      kind: 'attachment',
      shortId,
      tag: formatMentionTag('a', shortId),
      entityId: att.id,
      nodeId: canvasNode?.id,
      title: att.fileName,
      subtitle: `${att.mimeType} · ${formatBytes(att.sizeBytes)}`,
    });
  }

  for (const node of board.nodes ?? []) {
    if (node.type !== 'attachment') continue;
    if (node.attachmentId && seenAttachmentIds.has(node.attachmentId)) continue;
    const shortId = getShortId(node, 'attachment');
    push({
      key: `attnode:${node.id}`,
      prefix: 'a',
      kind: 'attachment',
      shortId,
      tag: formatMentionTag('a', shortId),
      entityId: node.attachmentId || node.id,
      nodeId: node.id,
      title: node.title || node.filePath || 'Attachment',
      subtitle: node.mimeType
        ? `${node.mimeType}${node.sizeBytes ? ` · ${formatBytes(node.sizeBytes)}` : ''}`
        : 'Attachment',
    });
  }

  // Archived entities belonging strictly to this active workspace
  for (const ag of board.archivedGoals ?? []) {
    if (ag.goal?.id) {
      const shortId = getShortId(ag.goal, 'goal');
      push({
        key: `arch-goal:${ag.goal.id}`,
        prefix: 'g',
        kind: 'goal',
        shortId,
        tag: formatMentionTag('g', shortId),
        entityId: ag.goal.id,
        title: ag.goal.title || 'Archived goal',
        subtitle: 'Archived goal',
        archived: true,
      });
    }
    for (const task of ag.tasks ?? []) {
      const shortId = getShortId(task, 'agent');
      push({
        key: `arch-task:${task.id}`,
        prefix: 't',
        kind: 'task',
        shortId,
        tag: formatMentionTag('t', shortId),
        entityId: task.id,
        title: task.title || task.persona,
        subtitle: `${task.persona} · archived`,
        archived: true,
      });
    }
    for (const out of ag.outputs ?? []) {
      const shortId = getShortId(out, 'diff');
      push({
        key: `arch-out:${out.id}`,
        prefix: 'o',
        kind: 'output',
        shortId,
        tag: formatMentionTag('o', shortId),
        entityId: out.id,
        title: out.filePath || 'Archived output',
        subtitle: `${out.authorAgent} · archived`,
        archived: true,
      });
    }
    for (const att of ag.attachments ?? []) {
      if (isForeign(att)) continue;
      const shortId = getShortId(att, 'att');
      push({
        key: `arch-att:${att.id}`,
        prefix: 'a',
        kind: 'attachment',
        shortId,
        tag: formatMentionTag('a', shortId),
        entityId: att.id,
        title: att.fileName,
        subtitle: 'Archived attachment',
        archived: true,
      });
    }
  }

  return items;
}
