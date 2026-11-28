import React from 'react';
import {
  BookOpen,
  Frame,
  Hand,
  ImagePlus,
  MessageSquareText,
  MousePointer2,
  Redo2,
  StickyNote,
  Undo2,
} from 'lucide-react';
import { ToolMode } from '../types/board';

interface ToolRailProps {
  activeTool: ToolMode;
  canUndo: boolean;
  canRedo: boolean;
  /** Opening the image picker needs a connected hub to serve the file. */
  addImageEnabled: boolean;
  onSelectTool: (tool: ToolMode) => void;
  onAddImage: () => void;
  onOpenOrchestrator: () => void;
  onUndo: () => void;
  onRedo: () => void;
}

interface ToolDef {
  id: ToolMode;
  label: string;
  shortcut: string;
  icon: React.ReactNode;
}

const NAV_TOOLS: ToolDef[] = [
  { id: 'select', label: 'Select & Marquee', shortcut: 'V', icon: <MousePointer2 className="w-4 h-4" /> },
  { id: 'hand', label: 'Pan Canvas', shortcut: 'H', icon: <Hand className="w-4 h-4" /> },
];

const OPERATOR_BOARD_TOOLS: ToolDef[] = [
  { id: 'sticky', label: 'Sticky Note', shortcut: 'N', icon: <StickyNote className="w-4 h-4" /> },
  { id: 'frame', label: 'Spatial Frame', shortcut: 'F', icon: <Frame className="w-4 h-4" /> },
  { id: 'memory', label: 'Shared Memory Card', shortcut: 'M', icon: <BookOpen className="w-4 h-4" /> },
];

export const ToolRail: React.FC<ToolRailProps> = ({
  activeTool,
  canUndo,
  canRedo,
  addImageEnabled,
  onSelectTool,
  onAddImage,
  onOpenOrchestrator,
  onUndo,
  onRedo,
}) => {
  const renderToolButton = (tool: ToolDef) => {
    const active = activeTool === tool.id;
    return (
      <button
        key={tool.id}
        type="button"
        onClick={() => onSelectTool(tool.id)}
        title={`${tool.label} (${tool.shortcut})`}
        aria-label={tool.label}
        className={`group relative w-10 h-10 rounded-lg inline-flex items-center justify-center transition-colors duration-150 cursor-pointer ${
          active
            ? 'bg-[#E05A47] text-white shadow-sm'
            : 'text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
        }`}
      >
        {tool.icon}
        <span className="pointer-events-none absolute left-12 px-2.5 py-1 rounded-md bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-xs font-medium whitespace-nowrap opacity-0 translate-x-[-4px] group-hover:opacity-100 group-hover:translate-x-0 transition-all duration-150 shadow-md z-50">
          {tool.label}{' '}
          <span className="font-mono-tabular opacity-65 ml-1">{tool.shortcut}</span>
        </span>
      </button>
    );
  };

  return (
    <aside
      aria-label="Operator canvas tools"
      className="fixed left-4 top-20 z-30 flex flex-col gap-2 select-none"
    >
      <div className="p-1.5 rounded-xl bg-white/95 dark:bg-[#171B24]/95 backdrop-blur-sm border border-[#E5E2D9] dark:border-[#283040] shadow-[0_4px_16px_rgba(15,18,24,0.08)] dark:shadow-[0_6px_22px_rgba(0,0,0,0.4)] flex flex-col gap-1">
        {NAV_TOOLS.map(renderToolButton)}
        <div className="h-px bg-[#ECEAE3] dark:bg-[#242C3B] my-1" />
        {OPERATOR_BOARD_TOOLS.map(renderToolButton)}
        <button
          type="button"
          onClick={onAddImage}
          disabled={!addImageEnabled}
          title={addImageEnabled ? 'Add image from a shared folder' : 'Connect to the hub to add images'}
          aria-label="Add image"
          className="group relative w-10 h-10 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 disabled:opacity-35 disabled:pointer-events-none transition-colors cursor-pointer"
        >
          <ImagePlus className="w-4 h-4" />
          <span className="pointer-events-none absolute left-12 px-2.5 py-1 rounded-md bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-xs font-medium whitespace-nowrap opacity-0 translate-x-[-4px] group-hover:opacity-100 group-hover:translate-x-0 transition-all duration-150 shadow-md z-50">
            Add image
          </span>
        </button>
        <div className="h-px bg-[#ECEAE3] dark:bg-[#242C3B] my-1" />
        {/* Direct shortcut to Chat with Orchestrator (replaces manual wiring/task creation) */}
        <button
          type="button"
          onClick={onOpenOrchestrator}
          title="Ask Orchestrator to create goals, tasks, or steer team (O)"
          aria-label="Ask Orchestrator"
          className="group relative w-10 h-10 rounded-lg inline-flex items-center justify-center text-[#E05A47] hover:bg-[#E05A47]/10 transition-colors cursor-pointer"
        >
          <MessageSquareText className="w-4 h-4" />
          <span className="pointer-events-none absolute left-12 px-2.5 py-1 rounded-md bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-xs font-medium whitespace-nowrap opacity-0 translate-x-[-4px] group-hover:opacity-100 group-hover:translate-x-0 transition-all duration-150 shadow-md z-50">
            Ask Orchestrator <span className="font-mono-tabular opacity-65 ml-1">O</span>
          </span>
        </button>
      </div>

      {/* Undo / Redo */}
      <div className="p-1.5 rounded-xl bg-white/95 dark:bg-[#171B24]/95 backdrop-blur-sm border border-[#E5E2D9] dark:border-[#283040] shadow-[0_4px_16px_rgba(15,18,24,0.08)] dark:shadow-[0_6px_22px_rgba(0,0,0,0.4)] flex flex-col gap-1">
        <button
          type="button"
          onClick={onUndo}
          disabled={!canUndo}
          title="Undo (Cmd/Ctrl+Z)"
          aria-label="Undo"
          className="w-10 h-10 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] disabled:opacity-35 disabled:pointer-events-none transition-colors cursor-pointer"
        >
          <Undo2 className="w-4 h-4" />
        </button>
        <button
          type="button"
          onClick={onRedo}
          disabled={!canRedo}
          title="Redo (Cmd/Ctrl+Shift+Z)"
          aria-label="Redo"
          className="w-10 h-10 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] disabled:opacity-35 disabled:pointer-events-none transition-colors cursor-pointer"
        >
          <Redo2 className="w-4 h-4" />
        </button>
      </div>
    </aside>
  );
};
