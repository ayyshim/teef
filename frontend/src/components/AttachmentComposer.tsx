import React, { useCallback, useEffect, useRef, useState } from 'react';
import { FileText, Loader2, Paperclip, X } from 'lucide-react';
import { hubApi } from '../lib/api';
import { formatBytes } from '../lib/shortId';

export interface PendingAttachment {
  key: string;
  file: File;
  previewUrl?: string;
  status: 'uploading' | 'done' | 'error';
  id?: string;
  error?: string;
}

interface UseAttachmentsOptions {
  workspaceId: string;
  source: 'orchestrator_chat' | 'agent_chat';
  goalId?: string;
  podId?: string;
  enabled: boolean;
}

let keySeq = 0;

// Uploads each file as soon as it is added so the ids are ready when the message is sent.
export function useAttachments({ workspaceId, source, goalId, podId, enabled }: UseAttachmentsOptions) {
  const [items, setItems] = useState<PendingAttachment[]>([]);
  const workspaceRef = useRef(workspaceId);
  workspaceRef.current = workspaceId;

  const patch = useCallback((key: string, next: Partial<PendingAttachment>) => {
    setItems((prev) => prev.map((it) => (it.key === key ? { ...it, ...next } : it)));
  }, []);

  const addFiles = useCallback(
    (files: Iterable<File>) => {
      if (!enabled) return;
      for (const file of files) {
        const key = `att-${++keySeq}`;
        const previewUrl = file.type.startsWith('image/') ? URL.createObjectURL(file) : undefined;
        setItems((prev) => [...prev, { key, file, previewUrl, status: 'uploading' }]);
        const targetWorkspace = workspaceId;
        hubApi
          .uploadAttachment(targetWorkspace, file, { goalId, podId, source })
          .then((att) => patch(key, { status: 'done', id: att.id }))
          .catch((err) =>
            patch(key, { status: 'error', error: err instanceof Error ? err.message : 'Upload failed' })
          );
      }
    },
    [enabled, goalId, patch, podId, source, workspaceId]
  );

  const remove = useCallback((key: string) => {
    setItems((prev) => {
      const gone = prev.find((it) => it.key === key);
      if (gone?.previewUrl) URL.revokeObjectURL(gone.previewUrl);
      return prev.filter((it) => it.key !== key);
    });
  }, []);

  const clear = useCallback(() => {
    setItems((prev) => {
      prev.forEach((it) => it.previewUrl && URL.revokeObjectURL(it.previewUrl));
      return [];
    });
  }, []);

  // Release object URLs when the composer unmounts (e.g. on workspace switch).
  const itemsRef = useRef(items);
  itemsRef.current = items;
  useEffect(
    () => () => itemsRef.current.forEach((it) => it.previewUrl && URL.revokeObjectURL(it.previewUrl)),
    []
  );

  const uploading = items.some((it) => it.status === 'uploading');
  const ids = items.filter((it) => it.status === 'done' && it.id).map((it) => it.id as string);

  const onPaste = useCallback(
    (e: React.ClipboardEvent) => {
      const files = Array.from(e.clipboardData?.files ?? []).filter((f) => f.type.startsWith('image/'));
      if (files.length === 0) return;
      e.preventDefault();
      addFiles(files);
    },
    [addFiles]
  );

  const dropProps = {
    onDragOver: (e: React.DragEvent) => {
      if (enabled && e.dataTransfer.types.includes('Files')) e.preventDefault();
    },
    onDrop: (e: React.DragEvent) => {
      if (!enabled || e.dataTransfer.files.length === 0) return;
      e.preventDefault();
      addFiles(Array.from(e.dataTransfer.files));
    },
  };

  return { items, ids, uploading, addFiles, remove, clear, onPaste, dropProps };
}

export const AttachmentChips: React.FC<{
  items: PendingAttachment[];
  onRemove: (key: string) => void;
}> = ({ items, onRemove }) => {
  if (items.length === 0) return null;
  return (
    <ul className="flex flex-wrap gap-1.5" aria-label="Pending attachments">
      {items.map((it) => (
        <li
          key={it.key}
          className={`relative flex items-center gap-2 max-w-[200px] pl-1.5 pr-6 py-1 rounded-lg border text-[11px] bg-white dark:bg-[#171B24] ${
            it.status === 'error'
              ? 'border-[#DC2626] text-[#DC2626]'
              : 'border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9]'
          }`}
          title={it.error ?? it.file.name}
        >
          {it.previewUrl ? (
            <img src={it.previewUrl} alt="" className="w-7 h-7 rounded object-cover shrink-0" />
          ) : (
            <FileText className="w-4 h-4 shrink-0 text-[#2563EB] dark:text-[#60A5FA]" />
          )}
          <span className="min-w-0">
            <span className="block truncate font-medium">{it.file.name}</span>
            <span className="block text-[10px] text-[#8D93A0]">
              {it.status === 'error' ? 'Upload failed' : formatBytes(it.file.size)}
            </span>
          </span>
          {it.status === 'uploading' && (
            <Loader2 className="w-3 h-3 animate-spin text-[#8D93A0] shrink-0" aria-label="Uploading" />
          )}
          <button
            type="button"
            onClick={() => onRemove(it.key)}
            aria-label={`Remove ${it.file.name}`}
            className="absolute top-1 right-1 p-0.5 rounded hover:bg-black/5 dark:hover:bg-white/10 text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer focus-visible:ring-2 focus-visible:ring-[#E05A47] outline-none"
          >
            <X className="w-3 h-3" />
          </button>
        </li>
      ))}
    </ul>
  );
};

export const AttachButton: React.FC<{
  onFiles: (files: File[]) => void;
  disabled?: boolean;
}> = ({ onFiles, disabled }) => {
  const inputRef = useRef<HTMLInputElement>(null);
  return (
    <>
      <input
        ref={inputRef}
        type="file"
        multiple
        hidden
        onChange={(e) => {
          onFiles(Array.from(e.target.files ?? []));
          e.target.value = '';
        }}
      />
      <button
        type="button"
        disabled={disabled}
        onClick={() => inputRef.current?.click()}
        aria-label="Attach files"
        title="Attach files (or drop / paste an image)"
        className="w-8 h-8 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:text-[#E05A47] hover:bg-black/5 dark:hover:bg-white/5 disabled:opacity-40 inline-flex items-center justify-center shrink-0 transition-colors cursor-pointer focus-visible:ring-2 focus-visible:ring-[#E05A47] outline-none"
      >
        <Paperclip className="w-4 h-4" />
      </button>
    </>
  );
};
