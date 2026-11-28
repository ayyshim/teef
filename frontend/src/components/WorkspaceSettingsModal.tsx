import React, { useEffect, useRef, useState } from 'react';
import { Archive, ArchiveRestore, ImagePlus, RotateCcw, Settings2, Trash2, X } from 'lucide-react';
import { Board } from '../types/board';
import { TeefLogo } from './TeefLogo';

interface WorkspaceSettingsModalProps {
  open: boolean;
  board: Board;
  // False for the only workspace, which the hub refuses to delete.
  canDelete: boolean;
  onClose: () => void;
  onSave: (patch: { name?: string; subtitle?: string; logo?: string; archived?: boolean }) => void;
  onDelete: () => void;
}

const MAX_LOGO_BYTES = 512 * 1024;

export const WorkspaceSettingsModal: React.FC<WorkspaceSettingsModalProps> = ({
  open,
  board,
  canDelete,
  onClose,
  onSave,
  onDelete,
}) => {
  const [name, setName] = useState(board.name);
  const [subtitle, setSubtitle] = useState(board.subtitle);
  const [logo, setLogo] = useState(board.logo ?? '');
  const [error, setError] = useState<string | null>(null);
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [confirmText, setConfirmText] = useState('');
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    setName(board.name);
    setSubtitle(board.subtitle);
    setLogo(board.logo ?? '');
    setError(null);
    setConfirmingDelete(false);
    setConfirmText('');
  }, [open, board.id, board.name, board.subtitle, board.logo]);

  const deleteConfirmed = confirmText.trim() === board.name.trim();

  if (!open) return null;

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    if (file.size > MAX_LOGO_BYTES) {
      setError('Logo image must be 512 KB or smaller.');
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        setLogo(reader.result);
        setError(null);
      }
    };
    reader.onerror = () => setError('Could not read the selected image file.');
    reader.readAsDataURL(file);
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError('Workspace name is required.');
      return;
    }
    onSave({
      name: trimmed,
      subtitle: subtitle.trim(),
      logo: logo.trim(),
    });
    onClose();
  };

  const handleToggleArchive = () => {
    onSave({ archived: !board.archived });
    onClose();
  };

  const handleDelete = () => {
    if (!canDelete || !deleteConfirmed) return;
    onDelete();
    onClose();
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-lg rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl overflow-hidden"
      >
        <div className="px-6 py-4 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <Settings2 className="w-4 h-4 text-[#E05A47]" />
            <h2 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
              Workspace Settings
            </h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close workspace settings"
            className="p-1.5 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="p-6 space-y-5">
          {error && (
            <div className="px-3 py-2 rounded-lg bg-[#FEF2F2] dark:bg-[#2A161A] border border-[#FECACA] dark:border-[#7F1D1D] text-xs text-[#B91C1C] dark:text-[#FCA5A5]">
              {error}
            </div>
          )}

          {/* Workspace Logo */}
          <div className="space-y-2.5">
            <label className="block text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
              Workspace Logo
            </label>
            <div className="flex items-center gap-4">
              <div className="w-14 h-14 rounded-xl border border-[#E5E2D9] dark:border-[#283040] bg-[#F7F6F3] dark:bg-[#0F1218] flex items-center justify-center overflow-hidden shrink-0">
                {logo ? (
                  <img
                    src={logo}
                    alt="Workspace logo preview"
                    className="w-full h-full object-cover"
                  />
                ) : (
                  <TeefLogo className="w-10 h-10" />
                )}
              </div>

              <div className="flex-1 space-y-2 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    onClick={() => fileRef.current?.click()}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#14171F] text-xs font-medium hover:opacity-90 cursor-pointer"
                  >
                    <ImagePlus className="w-3.5 h-3.5" />
                    Upload Logo
                  </button>
                  {logo && (
                    <button
                      type="button"
                      onClick={() => setLogo('')}
                      className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                    >
                      <RotateCcw className="w-3 h-3" />
                      Reset
                    </button>
                  )}
                  <input
                    ref={fileRef}
                    type="file"
                    accept="image/png,image/jpeg,image/svg+xml,image/webp"
                    className="hidden"
                    onChange={handleFileChange}
                  />
                </div>
                <input
                  value={logo.startsWith('data:') ? '' : logo}
                  onChange={(e) => setLogo(e.target.value)}
                  placeholder={
                    logo.startsWith('data:')
                      ? 'Uploaded image attached (or paste an image URL to replace)'
                      : 'Or paste an image / SVG URL...'
                  }
                  className="w-full text-xs px-2.5 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                />
              </div>
            </div>
          </div>

          {/* Workspace Identity */}
          <div className="space-y-3">
            <div>
              <label className="block text-xs font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                Workspace Name
              </label>
              <input
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="e.g. Core Platform, Billing Engine"
                className="w-full text-xs px-3 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                Description / Subtitle
              </label>
              <input
                value={subtitle}
                onChange={(e) => setSubtitle(e.target.value)}
                placeholder="e.g. Go services · PostgreSQL · React canvas"
                className="w-full text-xs px-3 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
              />
            </div>
          </div>

          {/* Archive Section */}
          <div className="pt-4 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-4">
            <div className="min-w-0">
              <div className="text-xs font-medium text-[#14171F] dark:text-[#F1F4F9]">
                {board.archived ? 'Restore Archived Workspace' : 'Archive Workspace'}
              </div>
              <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
                {board.archived
                  ? 'Move this workspace back to your active workspace list.'
                  : 'Hide from active workspaces while preserving all nodes, outputs, and history.'}
              </p>
            </div>
            <button
              type="button"
              onClick={handleToggleArchive}
              className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium whitespace-nowrap shrink-0 cursor-pointer ${
                board.archived
                  ? 'bg-[#16A34A]/15 text-[#15803D] dark:text-[#4ADE80] hover:bg-[#16A34A]/25'
                  : 'bg-[#FEF2F2] dark:bg-[#2A161A] text-[#B91C1C] dark:text-[#FCA5A5] hover:bg-[#FEE2E2] dark:hover:bg-[#3A1C22]'
              }`}
            >
              {board.archived ? (
                <>
                  <ArchiveRestore className="w-3.5 h-3.5" />
                  Unarchive
                </>
              ) : (
                <>
                  <Archive className="w-3.5 h-3.5" />
                  Archive
                </>
              )}
            </button>
          </div>

          {/* Delete Section */}
          <div className="pt-4 border-t border-[#ECEAE3] dark:border-[#232A38] space-y-3">
            <div className="flex items-center justify-between gap-4">
              <div className="min-w-0">
                <div className="text-xs font-medium text-[#B91C1C] dark:text-[#FCA5A5]">Delete Workspace</div>
                <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
                  {canDelete
                    ? 'Permanently removes its canvas, goals, chat and history, plus teams, personas and skills used only here. Running pods are stopped. This cannot be undone.'
                    : 'Your only workspace cannot be deleted. Create another workspace first.'}
                </p>
              </div>
              {!confirmingDelete && (
                <button
                  type="button"
                  disabled={!canDelete}
                  onClick={() => {
                    setConfirmText('');
                    setConfirmingDelete(true);
                  }}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium whitespace-nowrap shrink-0 bg-[#DC2626] text-white hover:bg-[#B91C1C] cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed disabled:hover:bg-[#DC2626]"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                  Delete
                </button>
              )}
            </div>

            {confirmingDelete && (
              <div className="rounded-lg border border-[#FECACA] dark:border-[#7F1D1D] bg-[#FEF2F2] dark:bg-[#2A161A] p-3 space-y-2">
                <label
                  htmlFor="confirm-delete-workspace"
                  className="block text-[11px] text-[#B91C1C] dark:text-[#FCA5A5]"
                >
                  Type <span className="font-semibold">{board.name}</span> to confirm.
                </label>
                <input
                  id="confirm-delete-workspace"
                  autoFocus
                  autoComplete="off"
                  value={confirmText}
                  onChange={(e) => setConfirmText(e.target.value)}
                  onKeyDown={(e) => {
                    // Enter must never submit the settings form from here.
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      handleDelete();
                    }
                  }}
                  className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#0F1218] border border-[#FECACA] dark:border-[#7F1D1D] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#DC2626]"
                />
                <div className="flex justify-end gap-2">
                  <button
                    type="button"
                    onClick={() => setConfirmingDelete(false)}
                    className="px-3 py-1.5 rounded-lg text-xs text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                  >
                    Cancel
                  </button>
                  <button
                    type="button"
                    disabled={!deleteConfirmed}
                    onClick={handleDelete}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[#DC2626] text-white hover:bg-[#B91C1C] cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed disabled:hover:bg-[#DC2626]"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                    Delete forever
                  </button>
                </div>
              </div>
            )}
          </div>

          <div className="pt-2 flex justify-end gap-2">
            <button
              type="button"
              onClick={onClose}
              className="px-3.5 py-2 rounded-lg text-xs text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="submit"
              className="px-4 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
            >
              Save Settings
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
