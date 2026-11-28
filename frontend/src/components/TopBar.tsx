import React, { useRef, useState } from 'react';
import {
  Activity,
  Archive,
  ArchiveRestore,
  ChevronDown,
  Download,
  FileCode2,
  History,
  Inbox,
  Laptop,
  LayoutGrid,
  MessageSquareText,
  Moon,
  Pause,
  Play,
  Plus,
  RotateCcw,
  Settings2,
  Shield,
  ShieldCheck,
  Sun,
  Upload,
  Users,
} from 'lucide-react';
import { isTeamAllowed } from '../lib/teamScope';
import { AgentTeam, Board } from '../types/board';
import { StudioTab } from './StudioModal';
import { ExplorerTab } from './FilesExplorerModal';
import { TeefLogo } from './TeefLogo';

interface TopBarProps {
  boards: Board[];
  activeBoard: Board;
  teams: AgentTeam[];
  onlineDeviceCount: number;
  mountedDirCount: number;
  diffCount: number;
  archivedGoalCount: number;
  theme: 'light' | 'dark';
  openInboxCount: number;
  drawerOpen: boolean;
  drawerTab: 'orchestrator' | 'inbox' | 'feed';
  totpEnabled?: boolean;
  userEmail?: string;
  instanceTitle?: string;
  simMode?: boolean;
  onSelectBoard: (id: string) => void;
  onCreateBoard: (name: string) => void;
  onOpenWorkspaceSettings: () => void;
  onUnarchiveBoard: (id: string) => void;
  onResetPresets: () => void;
  onToggleSimulation: () => void;
  onTidyLayout: () => void;
  onExportJson: () => void;
  onImportJson: (file: File) => void;
  onToggleTheme: () => void;
  onOpenSecurity: () => void;
  onOpenStudioTab: (tab: StudioTab) => void;
  onOpenExplorer: (tab: ExplorerTab) => void;
  onOpenInbox: () => void;
  onOpenOrchestrator: () => void;
}

export const TopBar: React.FC<TopBarProps> = ({
  boards,
  activeBoard,
  teams,
  onlineDeviceCount,
  mountedDirCount,
  diffCount,
  archivedGoalCount,
  theme,
  openInboxCount,
  drawerOpen,
  drawerTab,
  totpEnabled,
  userEmail,
  instanceTitle,
  simMode,
  onSelectBoard,
  onCreateBoard,
  onOpenWorkspaceSettings,
  onUnarchiveBoard,
  onResetPresets,
  onToggleSimulation,
  onTidyLayout,
  onExportJson,
  onImportJson,
  onToggleTheme,
  onOpenSecurity,
  onOpenStudioTab,
  onOpenExplorer,
  onOpenInbox,
  onOpenOrchestrator,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const [creatingName, setCreatingName] = useState('');
  const [showCreateInput, setShowCreateInput] = useState(false);
  const [showArchived, setShowArchived] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const activeBoards = boards.filter((b) => !b.archived);
  const archivedBoards = boards.filter((b) => b.archived);

  const handleCreateSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!creatingName.trim()) return;
    onCreateBoard(creatingName);
    setCreatingName('');
    setShowCreateInput(false);
    setMenuOpen(false);
  };

  return (
    <header className="h-14 px-4 bg-white/95 dark:bg-[#141821]/95 backdrop-blur-sm border-b border-[#E5E2D9] dark:border-[#242B3A] flex items-center justify-between gap-4 z-40 shrink-0">
      {/* Zone 1: Brand Wordmark + Workspace Switcher */}
      <div className="flex items-center gap-2.5 min-w-0">
        <div className="flex items-center gap-2 shrink-0">
          <TeefLogo className="w-7 h-7" />
          <span className="font-display text-base font-bold tracking-tight text-[#14171F] dark:text-[#F1F4F9] whitespace-nowrap">
            {instanceTitle || 'Teef'}
          </span>
        </div>

        <span className="text-[#CBC7BC] dark:text-[#333C4F] select-none">/</span>

        <div className="relative flex items-center gap-0.5 min-w-0">
          <button
            type="button"
            onClick={() => setMenuOpen((v) => !v)}
            className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] text-sm font-medium text-[#14171F] dark:text-[#F1F4F9] transition-colors max-w-[230px] cursor-pointer"
          >
            {activeBoard.logo && (
              <img
                src={activeBoard.logo}
                alt=""
                className="w-4 h-4 rounded object-cover shrink-0"
              />
            )}
            <span className="truncate">{activeBoard.name}</span>
            {activeBoard.archived && (
              <span className="text-[10px] font-mono px-1.5 py-0.5 rounded bg-[#FEF3C7] dark:bg-[#2E2411] text-[#B45309] dark:text-[#FCD34D] shrink-0">
                Archived
              </span>
            )}
            <ChevronDown className="w-3.5 h-3.5 text-[#5B6270] dark:text-[#94A0B8] shrink-0" />
          </button>

          <button
            type="button"
            onClick={onOpenWorkspaceSettings}
            title="Workspace settings (logo, name, archive, delete)"
            aria-label="Workspace settings"
            className="w-7 h-7 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors shrink-0 cursor-pointer"
          >
            <Settings2 className="w-3.5 h-3.5" />
          </button>

          {menuOpen && (
            <>
              <div
                className="fixed inset-0 z-40"
                onClick={() => {
                  setMenuOpen(false);
                  setShowCreateInput(false);
                }}
              />
              <div className="absolute left-0 top-full mt-1.5 w-80 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] shadow-lg z-50 p-1.5">
                <div className="px-2.5 py-1.5 text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                  Hub Workspaces
                </div>
                <div className="space-y-0.5 max-h-60 overflow-y-auto">
                  {activeBoards.map((board) => {
                    const team = teams.find((t) => t.id === board.activeTeamId && isTeamAllowed(t, board.id));
                    const dirs = board.mountedDirectories?.length ?? 0;
                    return (
                      <button
                        key={board.id}
                        type="button"
                        onClick={() => {
                          onSelectBoard(board.id);
                          setMenuOpen(false);
                        }}
                        className={`w-full text-left px-2.5 py-2 rounded-lg transition-colors flex items-center gap-2.5 cursor-pointer ${
                          board.id === activeBoard.id
                            ? 'bg-[#F2F0EB] dark:bg-[#232A38] text-[#14171F] dark:text-[#F1F4F9]'
                            : 'text-[#374151] dark:text-[#CBD5E1] hover:bg-[#F7F6F3] dark:hover:bg-[#1E2430]'
                        }`}
                      >
                        {board.logo && (
                          <img
                            src={board.logo}
                            alt=""
                            className="w-6 h-6 rounded-md object-cover shrink-0"
                          />
                        )}
                        <div className="min-w-0 flex-1">
                          <div className="text-xs font-semibold truncate">{board.name}</div>
                          <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] truncate">
                            {team ? team.name : board.subtitle} · {dirs} mounted dir{dirs === 1 ? '' : 's'}
                          </div>
                        </div>
                      </button>
                    );
                  })}
                </div>

                {archivedBoards.length > 0 && (
                  <div className="mt-1.5 pt-1.5 border-t border-[#ECEAE3] dark:border-[#232A38]">
                    <button
                      type="button"
                      onClick={() => setShowArchived((v) => !v)}
                      className="w-full flex items-center justify-between px-2.5 py-1 text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                    >
                      <span className="inline-flex items-center gap-1.5">
                        <Archive className="w-3 h-3" />
                        Archived ({archivedBoards.length})
                      </span>
                      <span>{showArchived ? 'Hide' : 'Show'}</span>
                    </button>
                    {showArchived && (
                      <div className="space-y-0.5 mt-1 max-h-40 overflow-y-auto">
                        {archivedBoards.map((board) => (
                          <div
                            key={board.id}
                            className="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg hover:bg-[#F7F6F3] dark:hover:bg-[#1E2430]"
                          >
                            <button
                              type="button"
                              onClick={() => {
                                onSelectBoard(board.id);
                                setMenuOpen(false);
                              }}
                              className="flex items-center gap-2 min-w-0 flex-1 text-left cursor-pointer"
                            >
                              {board.logo && (
                                <img
                                  src={board.logo}
                                  alt=""
                                  className="w-5 h-5 rounded object-cover opacity-70 shrink-0"
                                />
                              )}
                              <span className="text-xs text-[#5B6270] dark:text-[#94A0B8] truncate">
                                {board.name}
                              </span>
                            </button>
                            <button
                              type="button"
                              onClick={() => {
                                onUnarchiveBoard(board.id);
                                setMenuOpen(false);
                              }}
                              title="Unarchive workspace"
                              className="inline-flex items-center gap-1 text-[11px] font-medium text-[#16A34A] dark:text-[#4ADE80] hover:underline shrink-0 cursor-pointer"
                            >
                              <ArchiveRestore className="w-3 h-3" />
                              Restore
                            </button>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}

                <div className="mt-1.5 pt-1.5 border-t border-[#ECEAE3] dark:border-[#232A38] space-y-1">
                  <button
                    type="button"
                    onClick={() => {
                      setMenuOpen(false);
                      onOpenWorkspaceSettings();
                    }}
                    className="w-full flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs text-[#374151] dark:text-[#CBD5E1] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] transition-colors cursor-pointer"
                  >
                    <Settings2 className="w-3.5 h-3.5 text-[#5B6270] dark:text-[#94A0B8]" />
                    Workspace settings…
                  </button>
                  {showCreateInput ? (
                    <form onSubmit={handleCreateSubmit} className="flex items-center gap-1.5 px-1 py-1">
                      <input
                        autoFocus
                        value={creatingName}
                        onChange={(e) => setCreatingName(e.target.value)}
                        placeholder="New workspace name..."
                        className="flex-1 text-xs px-2 py-1.5 rounded-md bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                      />
                      <button
                        type="submit"
                        className="px-2.5 py-1.5 rounded-md bg-[#E05A47] text-white text-xs font-medium cursor-pointer"
                      >
                        Create
                      </button>
                    </form>
                  ) : (
                    <button
                      type="button"
                      onClick={() => setShowCreateInput(true)}
                      className="w-full flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] transition-colors cursor-pointer"
                    >
                      <Plus className="w-3.5 h-3.5 text-[#E05A47]" />
                      New blank workspace
                    </button>
                  )}

                  <button
                    type="button"
                    onClick={() => {
                      onResetPresets();
                      setMenuOpen(false);
                    }}
                    className="w-full flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
                  >
                    <RotateCcw className="w-3.5 h-3.5" />
                    {simMode ? 'Restore starter presets' : 'Reset workspace'}
                  </button>
                </div>
              </div>
            </>
          )}
        </div>
      </div>

      {/* Zone 2: Hub Studio & Workspace Operations */}
      <nav className="hidden md:flex items-center gap-3.5 text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
        <button
          type="button"
          onClick={() => onOpenStudioTab('teams')}
          title="Build custom teams, add members, and configure CLI agents & effort levels"
          className="inline-flex items-center gap-1.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <Users className="w-3.5 h-3.5" />
          <span>Teams</span>
        </button>

        <button
          type="button"
          onClick={() => onOpenStudioTab('library')}
          title="Browse and manage preset Personas and Skills Library"
          className="inline-flex items-center gap-1.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <span>Library</span>
        </button>

        <button
          type="button"
          onClick={() => onOpenStudioTab('devices')}
          title="Manage paired client devices and mounted workspace folders"
          className="inline-flex items-center gap-1.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <Laptop className="w-3.5 h-3.5 text-[#16A34A] dark:text-[#4ADE80]" />
          <span>Devices</span>
          <span className="font-mono-tabular text-[11px] text-[#8D93A0]">
            {onlineDeviceCount}·{mountedDirCount}f
          </span>
        </button>

        <div className="w-px h-4 bg-[#E5E2D9] dark:bg-[#283040] shrink-0" />

        <button
          type="button"
          onClick={() => onOpenExplorer('outputs')}
          title="Browse organized workspace outputs, briefs, scripts, and diffs"
          className="inline-flex items-center gap-1.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <FileCode2 className="w-3.5 h-3.5" />
          <span>Outputs</span>
          <span className="font-mono-tabular text-[11px] text-[#8D93A0]">({diffCount})</span>
        </button>

        <button
          type="button"
          onClick={() => onOpenExplorer('timeline')}
          title="View Agent Activity Timeline swimlanes and chronological events"
          className="inline-flex items-center gap-1.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <Activity className="w-3.5 h-3.5" />
          <span>Timeline</span>
        </button>

        <button
          type="button"
          onClick={() => onOpenExplorer('goals')}
          title="Browse all active & closed goals, tasks, outputs, and message history"
          className="inline-flex items-center gap-1.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <History className="w-3.5 h-3.5" />
          <span>History</span>
          {archivedGoalCount > 0 && (
            <span className="font-mono-tabular text-[11px] text-[#8D93A0]">
              ({archivedGoalCount})
            </span>
          )}
        </button>

        <div className="w-px h-4 bg-[#E5E2D9] dark:bg-[#283040] shrink-0" />

        {simMode && (
          <button
            type="button"
            onClick={onToggleSimulation}
            className={`inline-flex items-center gap-1.5 transition-colors whitespace-nowrap shrink-0 cursor-pointer ${
              activeBoard.simulationRunning
                ? 'text-[#2563EB] dark:text-[#60A5FA]'
                : 'hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
            }`}
          >
            {activeBoard.simulationRunning ? (
              <>
                <Pause className="w-3.5 h-3.5" />
                <span>Pause</span>
              </>
            ) : (
              <>
                <Play className="w-3.5 h-3.5" />
                <span>Run</span>
              </>
            )}
          </button>
        )}

        <button
          type="button"
          onClick={onTidyLayout}
          title="Auto-align frames and agent lanes"
          className="inline-flex items-center gap-1.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <LayoutGrid className="w-3.5 h-3.5" />
          <span className="hidden xl:inline">Tidy</span>
        </button>

        <button
          type="button"
          onClick={onExportJson}
          title="Export workspace snapshot (JSON)"
          aria-label="Export JSON"
          className="inline-flex items-center gap-1 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <Download className="w-3.5 h-3.5" />
          <span className="hidden 2xl:inline">Export</span>
        </button>

        <button
          type="button"
          onClick={() => fileInputRef.current?.click()}
          title="Import workspace snapshot (JSON)"
          aria-label="Import JSON"
          className="inline-flex items-center gap-1 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <Upload className="w-3.5 h-3.5" />
          <span className="hidden 2xl:inline">Import</span>
        </button>
        <input
          ref={fileInputRef}
          type="file"
          accept=".json,application/json"
          className="hidden"
          onChange={(e) => {
            const file = e.target.files?.[0];
            if (file) onImportJson(file);
            e.target.value = '';
          }}
        />
      </nav>

      {/* Zone 3: Theme Toggle, Security/2FA, Inbox Counter, Primary Orchestrator Chat CTA */}
      <div className="flex items-center gap-2 shrink-0">
        <button
          type="button"
          onClick={onOpenSecurity}
          title={
            totpEnabled
              ? `Account & Security (${userEmail || 'Operator'} · 2FA TOTP Enabled)`
              : `Account & Security (${userEmail || 'Operator'} · Optional 2FA)`
          }
          aria-label="Account and 2FA Security"
          className="w-8 h-8 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
        >
          {totpEnabled ? (
            <ShieldCheck className="w-4 h-4 text-[#16A34A] dark:text-[#4ADE80]" />
          ) : (
            <Shield className="w-4 h-4" />
          )}
        </button>

        <button
          type="button"
          onClick={onToggleTheme}
          title={theme === 'light' ? 'Switch to dark studio' : 'Switch to light studio'}
          aria-label="Toggle theme"
          className="w-8 h-8 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
        >
          {theme === 'light' ? <Moon className="w-4 h-4" /> : <Sun className="w-4 h-4" />}
        </button>

        <button
          type="button"
          onClick={onOpenInbox}
          className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors whitespace-nowrap shrink-0 cursor-pointer ${
            drawerOpen && drawerTab === 'inbox'
              ? 'bg-[#F2F0EB] dark:bg-[#1E2430] border-[#D8D4C9] dark:border-[#323C50] text-[#14171F] dark:text-[#F1F4F9]'
              : 'border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
          }`}
        >
          <Inbox className="w-3.5 h-3.5" />
          <span>Needs You</span>
          <span
            className={`font-mono-tabular ${
              openInboxCount > 0
                ? 'text-[#D97706] dark:text-[#FBBF24] font-semibold'
                : 'text-[#8D93A0]'
            }`}
          >
            ({openInboxCount})
          </span>
        </button>

        <button
          type="button"
          onClick={onOpenOrchestrator}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium transition-colors whitespace-nowrap shrink-0 cursor-pointer"
        >
          <MessageSquareText className="w-3.5 h-3.5" />
          <span>Orchestrator</span>
        </button>
      </div>
    </header>
  );
};
