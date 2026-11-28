import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ImagePlus, Loader2, Search, X } from 'lucide-react';
import { ClientDevice } from '../types/board';
import { DeviceFileEntry, hubApi } from '../lib/api';
import { imageBaseName, isImagePath } from '../lib/imageNode';

interface ImagePickerModalProps {
  open: boolean;
  devices: ClientDevice[];
  onClose: () => void;
  onPick: (deviceId: string, filePath: string) => void;
}

const FIELD =
  'w-full text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/40 focus:border-[#E05A47]';

function looksAbsolute(p: string): boolean {
  return p.startsWith('/') || /^[A-Za-z]:[\\/]/.test(p);
}

export const ImagePickerModal: React.FC<ImagePickerModalProps> = ({
  open,
  devices,
  onClose,
  onPick,
}) => {
  const usable = useMemo(
    () => devices.filter((d) => d.status !== 'offline' && d.directories.length > 0),
    [devices]
  );
  const [deviceId, setDeviceId] = useState('');
  const [query, setQuery] = useState('');
  const [files, setFiles] = useState<DeviceFileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const seqRef = useRef(0);
  const inputRef = useRef<HTMLInputElement>(null);

  // Keep the selection valid as devices come and go.
  useEffect(() => {
    if (!open) return;
    if (!usable.some((d) => d.id === deviceId)) setDeviceId(usable[0]?.id ?? '');
  }, [open, usable, deviceId]);

  useEffect(() => {
    if (!open) {
      setQuery('');
      setFiles([]);
      setError('');
      return;
    }
    inputRef.current?.focus();
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
      // Keep canvas shortcuts (Delete, N, F…) from firing behind the dialog, but
      // let text fields receive their own keys (capture-phase stop would starve them).
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (e.key !== 'Tab' && tag !== 'INPUT' && tag !== 'SELECT') e.stopPropagation();
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [open, onClose]);

  useEffect(() => {
    if (!open || !deviceId) {
      setFiles([]);
      return;
    }
    const seq = ++seqRef.current;
    setLoading(true);
    setError('');
    const timer = window.setTimeout(() => {
      hubApi
        .listDeviceFiles(deviceId, query.trim(), 200)
        .then((res) => {
          if (seq !== seqRef.current) return;
          setFiles((res.entries ?? []).filter((f) => !f.isDir && isImagePath(f.path)));
          setError(res.error ?? '');
          setLoading(false);
        })
        .catch((err) => {
          if (seq !== seqRef.current) return;
          setFiles([]);
          setError(err instanceof Error ? err.message : 'Could not list files');
          setLoading(false);
        });
    }, 180);
    return () => window.clearTimeout(timer);
  }, [open, deviceId, query]);

  if (!open) return null;

  const typed = query.trim();
  const manualPath = looksAbsolute(typed) && isImagePath(typed) ? typed : '';
  const pick = (path: string) => {
    if (!deviceId) return;
    onPick(deviceId, path);
    onClose();
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Add image"
        onClick={(e) => e.stopPropagation()}
        onPointerDown={(e) => e.stopPropagation()}
        className="w-full max-w-lg rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl overflow-hidden"
      >
        <div className="px-5 py-3.5 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <ImagePlus className="w-4 h-4 text-[#E05A47]" />
            <h2 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
              Add image
            </h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="p-1.5 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {usable.length === 0 ? (
          <p className="px-5 py-10 text-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
            No online device with a shared folder. Pair a device and share a folder first.
          </p>
        ) : (
          <div className="p-5 space-y-3">
            <label className="block space-y-1">
              <span className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">Device</span>
              <select
                value={deviceId}
                onChange={(e) => setDeviceId(e.target.value)}
                className={FIELD}
              >
                {usable.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.name}
                  </option>
                ))}
              </select>
            </label>

            <label className="block space-y-1">
              <span className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                Image in a shared folder
              </span>
              <div className="relative">
                <Search className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[#8A91A0]" />
                <input
                  ref={inputRef}
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key !== 'Enter') return;
                    const first = manualPath || files[0]?.path;
                    if (first) pick(first);
                  }}
                  placeholder="Search by name, or paste an absolute path"
                  spellCheck={false}
                  className={`${FIELD} pl-8 font-mono`}
                />
              </div>
            </label>

            <ul
              aria-label="Matching images"
              aria-busy={loading}
              className="max-h-64 overflow-y-auto rounded-lg border border-[#ECEAE3] dark:border-[#232A38] divide-y divide-[#ECEAE3] dark:divide-[#232A38]"
            >
              {manualPath && (
                <li>
                  <button
                    type="button"
                    onClick={() => pick(manualPath)}
                    className="w-full text-left px-3 py-2 hover:bg-[#F7F6F3] dark:hover:bg-[#1B2130] focus-visible:outline-none focus-visible:bg-[#F7F6F3] dark:focus-visible:bg-[#1B2130] cursor-pointer"
                  >
                    <span className="block text-xs font-medium text-[#E05A47]">Use this path</span>
                    <span className="block font-mono text-[11px] text-[#5B6270] dark:text-[#94A0B8] truncate">
                      {manualPath}
                    </span>
                  </button>
                </li>
              )}
              {files.map((f) => (
                <li key={f.path}>
                  <button
                    type="button"
                    onClick={() => pick(f.path)}
                    title={f.path}
                    className="w-full text-left px-3 py-2 hover:bg-[#F7F6F3] dark:hover:bg-[#1B2130] focus-visible:outline-none focus-visible:bg-[#F7F6F3] dark:focus-visible:bg-[#1B2130] cursor-pointer"
                  >
                    <span className="block text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">
                      {f.name || imageBaseName(f.path)}
                    </span>
                    <span className="block font-mono text-[11px] text-[#5B6270] dark:text-[#94A0B8] truncate">
                      {f.relPath}
                    </span>
                  </button>
                </li>
              ))}
              {!manualPath && files.length === 0 && (
                <li className="px-3 py-6 text-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
                  {loading ? (
                    <span className="inline-flex items-center gap-1.5">
                      <Loader2 className="w-3.5 h-3.5 motion-safe:animate-spin" /> Searching…
                    </span>
                  ) : error ? (
                    <span role="alert" className="text-[#DC2626] dark:text-[#F87171]">
                      {error}
                    </span>
                  ) : typed ? (
                    'No matching images (PNG, JPEG, GIF, WebP)'
                  ) : (
                    'No images found. Type to search.'
                  )}
                </li>
              )}
            </ul>
          </div>
        )}
      </div>
    </div>
  );
};
