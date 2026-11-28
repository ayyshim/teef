import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useBoardStore } from './store/useBoardStore';
import { TopBar } from './components/TopBar';
import { ToolRail } from './components/ToolRail';
import { ImagePickerModal } from './components/ImagePickerModal';
import { IMAGE_DEFAULT_SIZE, cascadePosition, isOperatorEditableType } from './lib/imageNode';
import { CanvasViewport } from './components/CanvasViewport';
import { DrawerTab, WorkspaceDrawer } from './components/WorkspaceDrawer';
import { MinimapControls } from './components/MinimapControls';
import { DiffModal } from './components/DiffModal';
import { StudioModal, StudioTab } from './components/StudioModal';
import { AgentInspectorModal } from './components/AgentInspectorModal';
import { ExplorerTab, FilesExplorerModal } from './components/FilesExplorerModal';
import { ToastStack } from './components/ToastStack';
import { AuthGate } from './components/AuthGate';
import { SecurityModal } from './components/SecurityModal';
import { SetupWizard } from './components/SetupWizard';
import { WorkspaceSettingsModal } from './components/WorkspaceSettingsModal';
import { AgentNode, DiffNode, GoalNode, ToolMode } from './types/board';

export default function App() {
  const store = useBoardStore();
  const { activeBoard } = store;

  const [activeTool, setActiveTool] = useState<ToolMode>('select');
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [drawerOpen, setDrawerOpen] = useState(true);
  const [drawerTab, setDrawerTab] = useState<DrawerTab>('orchestrator');
  const [chatSeedText, setChatSeedText] = useState('');
  const [snapToGrid, setSnapToGrid] = useState(true);
  const [focusedNodeId, setFocusedNodeId] = useState<string | null>(null);
  const [inspectedDiffId, setInspectedDiffId] = useState<string | null>(null);
  const [inspectedAgentId, setInspectedAgentId] = useState<string | null>(null);
  const [studioOpen, setStudioOpen] = useState(false);
  const [studioTab, setStudioTab] = useState<StudioTab>('devices');
  const [explorerOpen, setExplorerOpen] = useState(false);
  const [explorerTab, setExplorerTab] = useState<ExplorerTab>('outputs');
  const [showHeatmap, setShowHeatmap] = useState(true);
  const [securityOpen, setSecurityOpen] = useState(false);
  const [workspaceSettingsOpen, setWorkspaceSettingsOpen] = useState(false);
  const [canvasSize, setCanvasSize] = useState({ width: 1080, height: 800 });
  const [imagePickerOpen, setImagePickerOpen] = useState(false);
  const focusTimerRef = useRef<number | null>(null);

  // Reset all workspace-scoped UI selections, modals, and drafts when switching workspaces
  useEffect(() => {
    setActiveTool('select');
    setSelectedIds([]);
    setFocusedNodeId(null);
    setInspectedDiffId(null);
    setInspectedAgentId(null);
    setChatSeedText('');
    setWorkspaceSettingsOpen(false);
    setExplorerOpen(false);
    if (focusTimerRef.current !== null) {
      window.clearTimeout(focusTimerRef.current);
      focusTimerRef.current = null;
    }
  }, [activeBoard.id]);

  const openInboxCount = useMemo(
    () => (activeBoard.inboxItems ?? []).filter((i) => i.status === 'open').length,
    [activeBoard.inboxItems]
  );

  const allDiffs = useMemo(
    () => (activeBoard.nodes ?? []).filter((n): n is DiffNode => n.type === 'diff'),
    [activeBoard.nodes]
  );

  const archivedGoalCount = (activeBoard.archivedGoals ?? []).length;

  const drawerGoals = useMemo(() => {
    const active = (activeBoard.nodes ?? [])
      .filter((n): n is GoalNode => n.type === 'goal')
      .map((g) => ({ id: g.id, title: g.title, closed: false }));
    const closed = (activeBoard.archivedGoals ?? []).map((a) => ({
      id: a.goal.id,
      title: a.goal.title,
      closed: true,
    }));
    return [...active, ...closed];
  }, [activeBoard.nodes, activeBoard.archivedGoals]);

  const onlineDeviceCount = useMemo(
    () => (store.devices ?? []).filter((d) => d.status !== 'offline').length,
    [store.devices]
  );

  const mountedRepoLabels = useMemo(() => {
    const labels: string[] = [];
    for (const mount of activeBoard.mountedDirectories ?? []) {
      const dev = store.devices.find((d) => d.id === mount.deviceId);
      const dir = dev?.directories.find((d) => d.id === mount.directoryId);
      if (dev && dir) {
        labels.push(`${dev.name} · ${dir.repoName}`);
      }
    }
    return labels;
  }, [activeBoard.mountedDirectories, store.devices]);

  const inspectedDiff = useMemo(() => {
    if (!inspectedDiffId) return null;
    const found = activeBoard.nodes.find(
      (n): n is DiffNode => n.id === inspectedDiffId && n.type === 'diff'
    );
    return found ?? null;
  }, [activeBoard.nodes, inspectedDiffId]);

  const inspectedAgent = useMemo(() => {
    if (!inspectedAgentId) return null;
    const found = activeBoard.nodes.find(
      (n): n is AgentNode => n.id === inspectedAgentId && n.type === 'agent'
    );
    return found ?? null;
  }, [activeBoard.nodes, inspectedAgentId]);

  const handleCanvasSizeChange = useCallback((width: number, height: number) => {
    setCanvasSize((prev) =>
      prev.width === width && prev.height === height ? prev : { width, height }
    );
  }, []);

  const openStudioTo = useCallback((tab: StudioTab) => {
    setStudioTab(tab);
    setStudioOpen(true);
  }, []);

  const openExplorerTo = useCallback((tab: ExplorerTab) => {
    setExplorerTab(tab);
    setExplorerOpen(true);
  }, []);

  const openOrchestratorChat = useCallback((seed?: string) => {
    setDrawerOpen(true);
    setDrawerTab('orchestrator');
    if (seed) setChatSeedText(seed);
  }, []);

  // Smooth camera focus on any node
  const focusNode = useCallback(
    (nodeId: string) => {
      const target = activeBoard.nodes.find((n) => n.id === nodeId);
      if (!target) return;
      const targetZoom = Math.max(0.82, Math.min(1.02, activeBoard.viewport.zoom));
      const cx = target.x + target.width / 2;
      const cy = target.y + target.height / 2;
      store.setViewport({
        zoom: targetZoom,
        x: canvasSize.width / 2 - cx * targetZoom,
        y: canvasSize.height / 2 - cy * targetZoom,
      });
      setSelectedIds([nodeId]);
      setFocusedNodeId(nodeId);
      if (focusTimerRef.current !== null) {
        window.clearTimeout(focusTimerRef.current);
      }
      focusTimerRef.current = window.setTimeout(() => {
        setFocusedNodeId((cur) => (cur === nodeId ? null : cur));
        focusTimerRef.current = null;
      }, 2200);
    },
    [activeBoard.nodes, activeBoard.viewport.zoom, canvasSize, store]
  );

  // Fit all nodes comfortably inside viewport
  const fitView = useCallback(() => {
    if (activeBoard.nodes.length === 0) {
      store.setViewport({ x: 80, y: 80, zoom: 0.9 });
      return;
    }
    const minX = Math.min(...activeBoard.nodes.map((n) => n.x));
    const minY = Math.min(...activeBoard.nodes.map((n) => n.y));
    const maxX = Math.max(...activeBoard.nodes.map((n) => n.x + n.width));
    const maxY = Math.max(...activeBoard.nodes.map((n) => n.y + n.height));
    const contentW = Math.max(400, maxX - minX);
    const contentH = Math.max(300, maxY - minY);
    const padX = 110;
    const padY = 90;
    const zoom = Math.min(
      1.1,
      Math.max(
        0.38,
        Math.min(
          (canvasSize.width - padX) / contentW,
          (canvasSize.height - padY) / contentH
        )
      )
    );
    const centerX = (minX + maxX) / 2;
    const centerY = (minY + maxY) / 2;
    store.setViewport({
      zoom,
      x: canvasSize.width / 2 - centerX * zoom,
      y: canvasSize.height / 2 - centerY * zoom,
    });
  }, [activeBoard.nodes, canvasSize, store]);

  const zoomStep = useCallback(
    (delta: number) => {
      store.setViewport((vp) => {
        const nextZoom = Math.min(1.85, Math.max(0.32, vp.zoom + delta));
        const cx = canvasSize.width / 2;
        const cy = canvasSize.height / 2;
        const worldX = (cx - vp.x) / vp.zoom;
        const worldY = (cy - vp.y) / vp.zoom;
        return {
          zoom: nextZoom,
          x: cx - worldX * nextZoom,
          y: cy - worldY * nextZoom,
        };
      });
    },
    [canvasSize, store]
  );

  const panToWorldPoint = useCallback(
    (worldX: number, worldY: number) => {
      store.setViewport((vp) => ({
        ...vp,
        x: canvasSize.width / 2 - worldX * vp.zoom,
        y: canvasSize.height / 2 - worldY * vp.zoom,
      }));
    },
    [canvasSize, store]
  );

  // Global keyboard shortcuts (Operator annotations + Orchestrator Chat)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.tagName === 'VIDEO' ||
          target.tagName === 'AUDIO' ||
          target.isContentEditable)
      ) {
        return;
      }

      const mod = e.metaKey || e.ctrlKey;
      if (mod && e.key.toLowerCase() === 'z') {
        e.preventDefault();
        if (e.shiftKey) store.redo();
        else store.undo();
        return;
      }

      if (e.key === 'Backspace' || e.key === 'Delete') {
        if (selectedIds.length > 0) {
          // Only allow deleting Operator-owned spatial items (sticky, frame, memory)
          const deletableIds = selectedIds.filter((id) => {
            const node = activeBoard.nodes.find((n) => n.id === id);
            return node && isOperatorEditableType(node.type);
          });
          if (deletableIds.length > 0) {
            e.preventDefault();
            store.deleteNodes(deletableIds);
            setSelectedIds((prev) => prev.filter((id) => !deletableIds.includes(id)));
          }
        }
        return;
      }

      if (mod || e.altKey) return;

      switch (e.key.toLowerCase()) {
        case 'v':
          setActiveTool('select');
          break;
        case 'h':
          setActiveTool('hand');
          break;
        case 'n':
          setActiveTool('sticky');
          break;
        case 'f':
          setActiveTool('frame');
          break;
        case 'm':
          setActiveTool('memory');
          break;
        case 'o':
          openOrchestratorChat();
          break;
        case '0':
          fitView();
          break;
        case 'escape':
          setActiveTool('select');
          setSelectedIds([]);
          break;
      }
    };

    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [activeBoard.nodes, fitView, openOrchestratorChat, selectedIds, store]);

  const instanceTitle = store.authStatus.instanceTitle || 'Teef';

  useEffect(() => {
    document.title = `${instanceTitle} — Spatial Multi-Agent Hub`;
  }, [instanceTitle]);

  if (store.authLoading) {
    return (
      <div className="h-screen w-screen flex items-center justify-center bg-[#F7F6F3] dark:bg-[#0F1218] text-xs text-[#5B6270] dark:text-[#94A0B8]">
        Connecting to Teef Hub…
      </div>
    );
  }

  if (store.hubConnected && store.authStatus.initialized === false) {
    return (
      <SetupWizard
        defaultPublicUrl={store.authStatus.publicUrl}
        onCompleted={() => void store.refreshAuthAndState()}
      />
    );
  }

  if (store.authStatus.authRequired && !store.authStatus.authenticated) {
    return (
      <AuthGate
        authStatus={store.authStatus}
        instanceTitle={instanceTitle}
        onAuthenticated={() => void store.refreshAuthAndState()}
      />
    );
  }

  return (
    <div className="h-screen w-screen flex flex-col overflow-hidden bg-[#F7F6F3] dark:bg-[#0F1218] text-[#14171F] dark:text-[#F1F4F9]">
      {/* Top Hub Header */}
      <TopBar
        boards={store.boards}
        activeBoard={activeBoard}
        teams={store.teams}
        onlineDeviceCount={onlineDeviceCount}
        mountedDirCount={mountedRepoLabels.length}
        diffCount={allDiffs.length}
        archivedGoalCount={archivedGoalCount}
        theme={store.theme}
        openInboxCount={openInboxCount}
        drawerOpen={drawerOpen}
        drawerTab={drawerTab}
        totpEnabled={store.authStatus.user?.totpEnabled}
        userEmail={store.authStatus.user?.email}
        instanceTitle={instanceTitle}
        simMode={store.simMode}
        onSelectBoard={(id) => {
          store.selectBoard(id);
          setSelectedIds([]);
        }}
        onCreateBoard={store.createNewBoard}
        onOpenWorkspaceSettings={() => setWorkspaceSettingsOpen(true)}
        onUnarchiveBoard={(id) => store.updateWorkspaceSettings(id, { archived: false })}
        onResetPresets={store.resetPresets}
        onToggleSimulation={store.toggleSimulation}
        onTidyLayout={() => {
          store.tidyLayout(canvasSize);
        }}
        onExportJson={store.exportBoardJson}
        onImportJson={store.importBoardJson}
        onToggleTheme={store.toggleTheme}
        onOpenSecurity={() => setSecurityOpen(true)}
        onOpenStudioTab={openStudioTo}
        onOpenExplorer={openExplorerTo}
        onOpenInbox={() => {
          if (drawerOpen && drawerTab === 'inbox') {
            setDrawerOpen(false);
          } else {
            setDrawerOpen(true);
            setDrawerTab('inbox');
          }
        }}
        onOpenOrchestrator={() => openOrchestratorChat()}
      />

      {/* Main Spatial Workspace Area */}
      <div className="relative flex-1 flex min-h-0 overflow-hidden">
        {/* Left Operator Spatial Tool Rail */}
        <ToolRail
          activeTool={activeTool}
          canUndo={store.canUndo}
          canRedo={store.canRedo}
          addImageEnabled={store.hubConnected}
          onSelectTool={setActiveTool}
          onAddImage={() => setImagePickerOpen(true)}
          onOpenOrchestrator={() => openOrchestratorChat()}
          onUndo={store.undo}
          onRedo={store.redo}
        />

        {/* Infinite Canvas Viewport */}
        <CanvasViewport
          key={`canvas-${activeBoard.id}`}
          board={activeBoard}
          activeTeam={store.activeTeam}
          personas={store.personas}
          skills={store.skills}
          devices={store.devices}
          activeTool={activeTool}
          selectedIds={selectedIds}
          focusedNodeId={focusedNodeId}
          snapToGrid={snapToGrid}
          showHeatmap={showHeatmap}
          onToggleHeatmap={() => setShowHeatmap((v) => !v)}
          onSelectIds={setSelectedIds}
          onSetTool={setActiveTool}
          onSetViewport={store.setViewport}
          onAddOperatorNodeAt={store.addOperatorNodeAt}
          onBeginDrag={store.beginNodeDrag}
          onMoveNodesBy={store.moveNodesBy}
          onCommitDrag={store.commitNodeDrag}
          onResizeFrame={store.resizeFrame}
          onUpdateNode={store.updateNode}
          onDeleteNodes={store.deleteNodes}
          onDuplicateNodes={store.duplicateNodes}
          onBringToFront={store.bringToFront}
          onSetStickyColor={store.setStickyColor}
          onSteerGoalInChat={(seedText) => openOrchestratorChat(seedText)}
          onCloseGoal={store.closeGoal}
          onFocusNode={focusNode}
          onOpenGateForNode={(nodeId) => {
            setDrawerOpen(true);
            setDrawerTab('inbox');
            focusNode(nodeId);
          }}
          onInspectAgent={(agentId) => setInspectedAgentId(agentId)}
          onApproveDiff={store.approveDiff}
          onRequestDiffChanges={store.requestDiffChanges}
          onAddDiffComment={store.addDiffComment}
          onResolveDiffComment={store.resolveDiffComment}
          onInspectDiff={(id) => setInspectedDiffId(id)}
          onAddMemoryEntry={store.addMemoryEntry}
          onRemoveMemoryEntry={store.removeMemoryEntry}
          onOpenStudioTab={openStudioTo}
          onCanvasSizeChange={handleCanvasSizeChange}
        />

        {/* Bottom-Right Minimap, Spatial Flow Legend & Zoom Controls */}
        <MinimapControls
          nodes={activeBoard.nodes}
          viewport={activeBoard.viewport}
          canvasWidth={canvasSize.width}
          canvasHeight={canvasSize.height}
          snapToGrid={snapToGrid}
          showHeatmap={showHeatmap}
          drawerOpen={drawerOpen}
          onToggleSnap={() => setSnapToGrid((s) => !s)}
          onToggleHeatmap={() => setShowHeatmap((v) => !v)}
          onFocusNode={focusNode}
          onZoomIn={() => zoomStep(0.15)}
          onZoomOut={() => zoomStep(-0.15)}
          onResetZoom={() => store.setViewport((vp) => ({ ...vp, zoom: 1 }))}
          onFitView={fitView}
          onPanToWorldPoint={panToWorldPoint}
        />

        {/* Right Collapsible Orchestrator Chat, Needs You Inbox & Feed Drawer */}
        <WorkspaceDrawer
          key={`drawer-${activeBoard.id}`}
          open={drawerOpen}
          activeTab={drawerTab}
          board={activeBoard}
          activeTeam={store.activeTeam}
          personas={store.personas}
          skills={store.skills}
          devices={store.devices}
          simMode={store.simMode}
          mountedRepoLabels={mountedRepoLabels}
          goals={drawerGoals}
          chatMessages={activeBoard.chatMessages ?? []}
          chatSeedText={chatSeedText}
          attachmentsEnabled={store.hubConnected}
          orchestratorThinking={store.orchestratorThinking}
          orchestratorThinkingSteps={store.orchestratorThinkingSteps}
          inboxItems={activeBoard.inboxItems}
          activities={activeBoard.activities}
          onTabChange={setDrawerTab}
          onClose={() => setDrawerOpen(false)}
          onClearChatSeed={() => setChatSeedText('')}
          onSendOrchestrator={(text, options) =>
            store.sendOrchestratorMessage(text, focusNode, options)
          }
          onOpenStudioTab={openStudioTo}
          onFocusNode={focusNode}
          onInspectDiff={(id) => setInspectedDiffId(id)}
          onResolveInbox={store.resolveInboxItem}
          onPinMemory={(text, cat) => store.addMemoryEntry(null, text, cat)}
        />
      </div>

      {/* Hub Studio Modal: Client Devices & Dirs, Teams, Personas, Skills */}
      <StudioModal
        key={`studio-${activeBoard.id}`}
        open={studioOpen}
        initialTab={studioTab}
        workspaceId={activeBoard.id}
        workspaceName={activeBoard.name}
        workspaces={store.boards.filter((b) => !b.archived).map((b) => ({ id: b.id, name: b.name }))}
        activeTeamId={activeBoard.activeTeamId}
        mountedDirectories={activeBoard.mountedDirectories ?? []}
        devices={store.devices}
        teams={store.workspaceTeams}
        personas={store.personas}
        skills={store.skills}
        simMode={store.simMode}
        onClose={() => setStudioOpen(false)}
        onPairDevice={store.pairDevice}
        onToggleDeviceStatus={store.toggleDeviceStatus}
        onAddDeviceDirectory={store.addDeviceDirectory}
        onRemoveDevice={store.removeDevice}
        onToggleMountDir={store.toggleMountDirectoryOnBoard}
        onSaveTeam={store.saveTeam}
        onActivateTeam={store.activateTeamOnBoard}
        onDeleteTeam={store.deleteTeam}
        onSavePersona={store.savePersona}
        onDeletePersona={store.deletePersona}
        onSaveSkill={store.saveSkill}
        onToggleSkill={store.toggleSkillEnabled}
        onDeleteSkill={store.deleteSkill}
      />

      {/* Remote Agent Pod CLI Session Inspector */}
      <AgentInspectorModal
        key={`inspector-${activeBoard.id}`}
        agent={inspectedAgent}
        skills={store.skills}
        workspaceId={activeBoard.id}
        attachmentsEnabled={store.hubConnected}
        onSendToAgent={store.sendAgentMessage}
        onClose={() => setInspectedAgentId(null)}
        onSteerViaOrchestrator={(msg) => {
          setDrawerOpen(true);
          setDrawerTab('orchestrator');
          store.sendOrchestratorMessage(msg, focusNode);
        }}
      />

      <ImagePickerModal
        open={imagePickerOpen}
        devices={store.devices}
        onClose={() => setImagePickerOpen(false)}
        onPick={(deviceId, filePath) => {
          const vp = activeBoard.viewport;
          const { x, y } = cascadePosition(
            activeBoard.nodes,
            Math.round((canvasSize.width / 2 - vp.x) / vp.zoom - IMAGE_DEFAULT_SIZE.width / 2),
            Math.round((canvasSize.height / 2 - vp.y) / vp.zoom - IMAGE_DEFAULT_SIZE.height / 2)
          );
          store.addMediaNode(deviceId, filePath, x, y);
        }}
      />

      {/* Unified Workspace Explorer, History & Agent Activity Timeline */}
      <FilesExplorerModal
        key={`files-${activeBoard.id}`}
        open={explorerOpen}
        initialTab={explorerTab}
        board={activeBoard}
        activeTeamName={store.activeTeam?.name ?? 'Workspace'}
        onClose={() => setExplorerOpen(false)}
        onFocusNode={focusNode}
        onInspectDiff={(id) => setInspectedDiffId(id)}
        onInspectAgent={(id) => setInspectedAgentId(id)}
        onApproveDiff={store.approveDiff}
        onRequestChanges={store.requestDiffChanges}
        onCloseGoal={store.closeGoal}
        onReopenGoal={store.reopenArchivedGoal}
      />

      {/* Expanded Code Diff Review Modal */}
      <DiffModal
        key={`diff-${activeBoard.id}`}
        diff={inspectedDiff}
        nodes={activeBoard.nodes}
        onClose={() => setInspectedDiffId(null)}
        onApprove={store.approveDiff}
        onRequestChanges={store.requestDiffChanges}
        onAddComment={store.addDiffComment}
        onResolveComment={store.resolveDiffComment}
      />

      {/* Workspace Settings Modal (Name, Logo, Archive, Delete) */}
      <WorkspaceSettingsModal
        open={workspaceSettingsOpen}
        board={activeBoard}
        canDelete={store.boards.length > 1}
        onClose={() => setWorkspaceSettingsOpen(false)}
        onSave={(patch) => store.updateWorkspaceSettings(activeBoard.id, patch)}
        onDelete={() => store.deleteWorkspace(activeBoard.id)}
      />

      {/* Account & Optional 2FA TOTP Security Modal */}
      <SecurityModal
        open={securityOpen}
        authStatus={store.authStatus}
        onClose={() => setSecurityOpen(false)}
        onAuthChanged={() => void store.refreshAuthAndState()}
      />

      {/* Crisp Action Toasts */}
      <ToastStack toasts={store.toasts} onDismiss={store.dismissToast} />
    </div>
  );
}
