import React, { useEffect, useState } from 'react';
import {
  BookOpen,
  Bot,
  Check,
  Copy,
  FolderOpen,
  FolderPlus,
  Gauge,
  Laptop,
  Plus,
  Power,
  Search,
  Sparkles,
  Terminal,
  Trash2,
  UserPlus,
  Users,
  Wrench,
  X,
} from 'lucide-react';
import { ALL_CLIS, CLI_MODEL_PRESETS, DOMAIN_TAGS, EFFORT_LEVELS } from '../data/ideCatalog';
import { hubApi } from '../lib/api';
import { personaRuntimeDefaults } from '../lib/personaDefaults';
import { MemberAvatar } from './MemberAvatar';
import {
  AgentTeam,
  AutonomyLevel,
  AutonomyPolicy,
  ClientDevice,
  DeviceDirectory,
  DeviceOS,
  DomainTag,
  EffortLevel,
  MountedDirectory,
  PersonaProfile,
  RuntimeEngine,
  Skill,
  SkillCategory,
  TeamInput,
  TeamMember,
} from '../types/board';

export type StudioTab = 'teams' | 'library' | 'devices';

interface StudioModalProps {
  open: boolean;
  initialTab: StudioTab;
  workspaceId: string;
  workspaceName: string;
  workspaces: { id: string; name: string }[];
  activeTeamId: string;
  mountedDirectories: MountedDirectory[];
  devices: ClientDevice[];
  teams: AgentTeam[];
  personas: PersonaProfile[];
  skills: Skill[];
  simMode?: boolean;
  onClose: () => void;
  onPairDevice: (device: Omit<ClientDevice, 'id' | 'lastSeen'>) => void;
  onToggleDeviceStatus: (deviceId: string) => void;
  onAddDeviceDirectory: (deviceId: string, dir: Omit<DeviceDirectory, 'id'>) => void;
  onRemoveDevice: (deviceId: string) => void;
  onToggleMountDir: (deviceId: string, directoryId: string) => void;
  onSaveTeam: (team: TeamInput, activate?: boolean) => void;
  onActivateTeam: (teamId: string) => void;
  onDeleteTeam: (teamId: string) => void;
  onSavePersona: (persona: Omit<PersonaProfile, 'id'> & { id?: string }) => void;
  onDeletePersona: (personaId: string) => void;
  onSaveSkill: (skill: Omit<Skill, 'id'> & { id?: string }) => void;
  onToggleSkill: (skillId: string) => void;
  onDeleteSkill: (skillId: string) => void;
}

const ACCENT_SWATCHES = ['#E05A47', '#2563EB', '#0D9488', '#7C3AED', '#16A34A', '#D97706'];

const SKILL_CATEGORIES: SkillCategory[] = [
  'Legal',
  'Film & Media',
  'Research',
  'Writing',
  'Engineering',
  'Design',
  'Security',
  'Operations',
  'Content & Marketing',
];

function uid(prefix: string) {
  return `${prefix}-${Math.random().toString(36).slice(2, 7)}-${Date.now().toString(36).slice(-3)}`;
}

export const StudioModal: React.FC<StudioModalProps> = ({
  open,
  initialTab,
  workspaceId,
  workspaceName,
  workspaces,
  activeTeamId,
  mountedDirectories,
  devices,
  teams,
  personas,
  skills,
  simMode,
  onClose,
  onPairDevice,
  onToggleDeviceStatus,
  onAddDeviceDirectory,
  onRemoveDevice,
  onToggleMountDir,
  onSaveTeam,
  onActivateTeam,
  onDeleteTeam,
  onSavePersona,
  onDeletePersona,
  onSaveSkill,
  onToggleSkill,
  onDeleteSkill,
}) => {
  const [tab, setTab] = useState<StudioTab>(initialTab);
  const [librarySubTab, setLibrarySubTab] = useState<'personas' | 'skills'>('personas');
  const [libraryDomainFilter, setLibraryDomainFilter] = useState<string>('All');
  const [librarySearch, setLibrarySearch] = useState('');
  const [personaAttachSearch, setPersonaAttachSearch] = useState('');
  const [skillAttachSearch, setSkillAttachSearch] = useState('');
  const [customModelMode, setCustomModelMode] = useState(false);

  useEffect(() => {
    if (open) setTab(initialTab);
  }, [open, initialTab]);

  useEffect(() => {
    setEditingTeamId(null);
    setEditingMemberId(null);
  }, [workspaceId]);

  // --- TEAMS & MEMBERS STATE ---
  const [editingTeamId, setEditingTeamId] = useState<string | 'new' | null>(null);
  const [teamName, setTeamName] = useState('');
  const [teamDomain, setTeamDomain] = useState<DomainTag>('Legal');
  const [teamMission, setTeamMission] = useState('');
  const [teamPolicy, setTeamPolicy] = useState<AutonomyPolicy>('balanced');
  const [teamCollab, setTeamCollab] = useState<'parallel' | 'sequential'>('parallel');
  const [teamGuardrails, setTeamGuardrails] = useState('');
  const [teamMembers, setTeamMembers] = useState<TeamMember[]>([]);
  const [teamAllowedIds, setTeamAllowedIds] = useState<string[]>([]);

  // Inline Member Editor (inside Team Builder)
  const [editingMemberId, setEditingMemberId] = useState<string | 'new' | null>(null);
  const [memName, setMemName] = useState('');
  const [memRole, setMemRole] = useState('');
  const [memMonogram, setMemMonogram] = useState('AG');
  const [memAccent, setMemAccent] = useState('#E05A47');
  const [memPersonaId, setMemPersonaId] = useState<string>('');
  const [memCustomNote, setMemCustomNote] = useState('');
  const [memSkillIds, setMemSkillIds] = useState<string[]>([]);
  const [memCli, setMemCli] = useState<RuntimeEngine>('Claude Code');
  const [memModel, setMemModel] = useState<string>(CLI_MODEL_PRESETS['Claude Code'][0] ?? '');
  const [memEffort, setMemEffort] = useState<EffortLevel>('high');
  const [memAutonomy, setMemAutonomy] = useState<AutonomyLevel>('ask_risky');
  const [memDeviceId, setMemDeviceId] = useState<string>('');

  // --- LIBRARY PERSONA STATE ---
  const [editingPersonaId, setEditingPersonaId] = useState<string | 'new' | null>(null);
  const [perName, setPerName] = useState('');
  const [perDomain, setPerDomain] = useState<DomainTag>('Legal');
  const [perArchetype, setPerArchetype] = useState('');
  const [perTone, setPerTone] = useState('');
  const [perInstructions, setPerInstructions] = useState('');
  const [perDefaultEffort, setPerDefaultEffort] = useState<EffortLevel>('high');
  const [perRecSkills, setPerRecSkills] = useState<string[]>([]);
  const [perDefaultCli, setPerDefaultCli] = useState<RuntimeEngine | ''>('');
  const [perDefaultModel, setPerDefaultModel] = useState('');

  // --- LIBRARY SKILL STATE ---
  const [editingSkillId, setEditingSkillId] = useState<string | 'new' | null>(null);
  const [skName, setSkName] = useState('');
  const [skCategory, setSkCategory] = useState<SkillCategory>('Legal');
  const [skDesc, setSkDesc] = useState('');
  const [skTriggers, setSkTriggers] = useState('');
  const [skSteps, setSkSteps] = useState('');
  const [skTools, setSkTools] = useState('read_files, edit_drafts');

  // --- DEVICES STATE ---
  const [pairingOpen, setPairingOpen] = useState(false);
  const [devName, setDevName] = useState('');
  const [devHost, setDevHost] = useState('');
  const [devOs, setDevOs] = useState<DeviceOS>('macOS');
  const [devLoc, setDevLoc] = useState('Personal Laptop');
  const [devClis, setDevClis] = useState<RuntimeEngine[]>(['Claude Code', 'Antigravity CLI', 'Gemini CLI']);
  const [devInitialPath, setDevInitialPath] = useState('~/projects/my-workspace');
  const [devInitialStack, setDevInitialStack] = useState('Documents · Markdown · PDFs');
  const [copiedToken, setCopiedToken] = useState(false);
  const [livePairCmd, setLivePairCmd] = useState<string>('');
  const [livePairCode, setLivePairCode] = useState<string>('');
  const [addingDirFor, setAddingDirFor] = useState<string | null>(null);
  const [newDirPath, setNewDirPath] = useState('');
  const [newDirStack, setNewDirStack] = useState('Briefs · Notes · Drafts');
  const [copiedShareCmdFor, setCopiedShareCmdFor] = useState<string | null>(null);

  if (!open) return null;

  const isMounted = (deviceId: string, dirId: string) =>
    mountedDirectories.some((m) => m.deviceId === deviceId && m.directoryId === dirId);

  // Team Form Helpers
  const startEditTeam = (team?: AgentTeam) => {
    setEditingMemberId(null);
    if (!team) {
      setEditingTeamId('new');
      setTeamName('');
      setTeamDomain('General');
      setTeamMission('');
      setTeamPolicy('balanced');
      setTeamCollab('parallel');
      setTeamGuardrails('');
      setTeamMembers([]);
      setTeamAllowedIds([workspaceId]);
      return;
    }
    setEditingTeamId(team.id);
    setTeamName(team.name);
    setTeamDomain(team.domain);
    setTeamMission(team.mission);
    setTeamPolicy(team.autonomyPolicy);
    setTeamCollab(team.collaborationMode);
    setTeamGuardrails(team.guardrails.join('\n'));
    setTeamMembers(team.members);
    setTeamAllowedIds(team.allowedWorkspaceIds ?? []);
  };

  const getAvailableModels = (cli: RuntimeEngine): { models: string[]; fromDevice: boolean } => {
    const live = Array.from(
      new Set(devices.flatMap((d) => d.installedModels?.[cli] ?? []))
    );
    if (live.length > 0) {
      return { models: live, fromDevice: true };
    }
    return { models: CLI_MODEL_PRESETS[cli] ?? [], fromDevice: false };
  };

  const startEditMember = (member?: TeamMember) => {
    setPersonaAttachSearch('');
    setSkillAttachSearch('');
    if (!member) {
      const domainPersona = personas.find((p) => p.domain === teamDomain) ?? personas[0];
      const defaults = personaRuntimeDefaults(domainPersona, devices, 'Claude Code');
      const defaultCli = defaults.cliRuntime;
      const { models } = getAvailableModels(defaultCli);
      setEditingMemberId('new');
      setMemName('');
      setMemRole('');
      setMemMonogram('TM');
      setMemAccent(ACCENT_SWATCHES[teamMembers.length % ACCENT_SWATCHES.length]);
      setMemPersonaId(domainPersona?.id ?? '');
      setMemCustomNote('');
      setMemSkillIds(domainPersona?.recommendedSkillIds ?? []);
      setMemCli(defaultCli);
      setMemModel(defaults.model ?? models[0] ?? '');
      setCustomModelMode(false);
      setMemEffort(defaults.effortLevel ?? 'high');
      setMemAutonomy('ask_risky');
      setMemDeviceId('');
      return;
    }
    const { models } = getAvailableModels(member.cliRuntime);
    setEditingMemberId(member.id);
    setMemName(member.name);
    setMemRole(member.role);
    setMemMonogram(member.monogram);
    setMemAccent(member.accentHex);
    setMemPersonaId(member.personaId ?? '');
    setMemCustomNote(member.customInstructions ?? '');
    setMemSkillIds(member.skillIds);
    setMemCli(member.cliRuntime);
    setMemModel(member.model ?? '');
    setCustomModelMode(Boolean(member.model && !models.includes(member.model)));
    setMemEffort(member.effortLevel);
    setMemAutonomy(member.autonomy);
    setMemDeviceId(member.preferredDeviceId ?? '');
  };

  const handleSaveMemberIntoTeam = (e: React.FormEvent) => {
    e.preventDefault();
    if (!memName.trim() || !memRole.trim()) return;
    const existing = teamMembers.find((m) => m.id === editingMemberId);
    const memberObj: TeamMember = {
      id: editingMemberId && editingMemberId !== 'new' ? editingMemberId : uid('mem'),
      name: memName.trim(),
      role: memRole.trim(),
      monogram: (memMonogram.trim() || memName.trim().slice(0, 2)).toUpperCase().slice(0, 2),
      accentHex: memAccent,
      avatarUrl: existing?.name === memName.trim() ? existing.avatarUrl : undefined,
      personaId: memPersonaId || undefined,
      customInstructions: memCustomNote.trim() || undefined,
      skillIds: memSkillIds,
      cliRuntime: memCli,
      model: memModel.trim() || undefined,
      effortLevel: memEffort,
      autonomy: memAutonomy,
      preferredDeviceId: memDeviceId || undefined,
    };

    setTeamMembers((prev) =>
      editingMemberId && editingMemberId !== 'new'
        ? prev.map((m) => (m.id === editingMemberId ? memberObj : m))
        : [...prev, memberObj]
    );
    setEditingMemberId(null);
  };

  const handleTeamSubmit = (activateImmediately: boolean) => {
    if (!teamName.trim()) return;
    onSaveTeam(
      {
        id: editingTeamId && editingTeamId !== 'new' ? editingTeamId : undefined,
        name: teamName.trim(),
        domain: teamDomain,
        mission: teamMission.trim() || 'Cross-device multi-agent collaboration team.',
        autonomyPolicy: teamPolicy,
        collaborationMode: teamCollab,
        members: teamMembers,
        guardrails: teamGuardrails
          .split('\n')
          .map((s) => s.trim())
          .filter(Boolean),
        allowedWorkspaceIds: teamAllowedIds,
      },
      activateImmediately
    );
    setEditingTeamId(null);
    setEditingMemberId(null);
  };

  // Persona Library Helpers
  const startEditPersona = (p?: PersonaProfile) => {
    if (!p) {
      setEditingPersonaId('new');
      setPerName('');
      setPerDomain('General');
      setPerArchetype('');
      setPerTone('');
      setPerInstructions('');
      setPerDefaultEffort('high');
      setPerRecSkills([]);
      setPerDefaultCli('');
      setPerDefaultModel('');
      return;
    }
    setEditingPersonaId(p.id);
    setPerName(p.name);
    setPerDomain(p.domain);
    setPerArchetype(p.archetype);
    setPerTone(p.tone);
    setPerInstructions(p.instructions);
    setPerDefaultEffort(p.defaultEffort);
    setPerRecSkills(p.recommendedSkillIds);
    setPerDefaultCli(p.defaultCliRuntime ?? '');
    setPerDefaultModel(p.defaultModel ?? '');
  };

  const handlePersonaSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!perName.trim()) return;
    onSavePersona({
      id: editingPersonaId && editingPersonaId !== 'new' ? editingPersonaId : undefined,
      name: perName.trim(),
      domain: perDomain,
      archetype: perArchetype.trim() || 'Specialist Persona',
      tone: perTone.trim() || 'Clear, structured, thorough',
      instructions: perInstructions.trim() || 'Honor Shared Team Memory and ask when uncertain.',
      defaultEffort: perDefaultEffort,
      recommendedSkillIds: perRecSkills,
      defaultCliRuntime: perDefaultCli || undefined,
      defaultModel: perDefaultCli ? perDefaultModel || undefined : undefined,
      isPreset: false,
    });
    setEditingPersonaId(null);
  };

  // Skill Library Helpers
  const startEditSkill = (s?: Skill) => {
    if (!s) {
      setEditingSkillId('new');
      setSkName('');
      setSkCategory('Legal');
      setSkDesc('');
      setSkTriggers('');
      setSkSteps('');
      setSkTools('read_files, edit_drafts');
      return;
    }
    setEditingSkillId(s.id);
    setSkName(s.name);
    setSkCategory(s.category);
    setSkDesc(s.description);
    setSkTriggers(s.triggers.join(', '));
    setSkSteps(s.checklistSteps.join('\n'));
    setSkTools(s.allowedTools.join(', '));
  };

  const handleSkillSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!skName.trim()) return;
    onSaveSkill({
      id: editingSkillId && editingSkillId !== 'new' ? editingSkillId : undefined,
      name: skName.trim(),
      category: skCategory,
      description: skDesc.trim() || 'Reusable skill attached to any team member.',
      triggers: skTriggers
        .split(',')
        .map((t) => t.trim())
        .filter(Boolean),
      checklistSteps: skSteps
        .split('\n')
        .map((st) => st.trim())
        .filter(Boolean),
      allowedTools: skTools
        .split(',')
        .map((t) => t.trim())
        .filter(Boolean),
      enabled: true,
      isPreset: false,
    });
    setEditingSkillId(null);
  };

  // Device Pairing Helpers
  const handlePairSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!devName.trim()) return;
    const cleanPath = devInitialPath.trim() || '~/workspace/project';
    const folderName = cleanPath.split('/').filter(Boolean).pop() || 'project';
    onPairDevice({
      name: devName.trim(),
      hostname:
        devHost.trim() || `${devName.trim().toLowerCase().replace(/[^a-z0-9]+/g, '-')}.local`,
      os: devOs,
      status: 'online',
      location: devLoc.trim() || 'Connected Client',
      installedClis: devClis.length > 0 ? devClis : ['Claude Code'],
      directories: [
        {
          id: uid('dir'),
          path: cleanPath,
          repoName: folderName,
          branch: 'active-draft',
          stack: devInitialStack.trim() || 'Documents & Notes',
        },
      ],
    });
    setDevName('');
    setDevHost('');
    setPairingOpen(false);
  };

  const skillNames = (p: PersonaProfile) =>
    p.recommendedSkillIds.flatMap((id) => skills.find((s) => s.id === id)?.name ?? []);
  const usedBy = (sk: Skill) =>
    personas.filter((p) => p.recommendedSkillIds.includes(sk.id)).map((p) => p.name);

  const libQuery = librarySearch.trim().toLowerCase();
  const visiblePersonas = personas.filter((p) => {
    if (libraryDomainFilter !== 'All' && p.domain !== libraryDomainFilter) return false;
    if (!libQuery) return true;
    return `${p.name} ${p.domain} ${p.archetype} ${p.tone} ${p.instructions}`
      .toLowerCase()
      .includes(libQuery);
  });

  const visibleSkills = skills.filter((s) => {
    if (libraryDomainFilter !== 'All' && s.category !== libraryDomainFilter) return false;
    if (!libQuery) return true;
    return `${s.name} ${s.category} ${s.description} ${s.triggers.join(' ')}`
      .toLowerCase()
      .includes(libQuery);
  });

  const personaQuery = personaAttachSearch.trim().toLowerCase();
  const filteredAttachPersonas = personas.filter((p) => {
    if (!personaQuery) return true;
    return `${p.name} ${p.domain} ${p.archetype} ${p.tone} ${p.instructions}`
      .toLowerCase()
      .includes(personaQuery);
  });

  const skillQuery = skillAttachSearch.trim().toLowerCase();
  const enabledSkills = skills.filter((s) => s.enabled);
  const filteredAttachSkills = enabledSkills.filter((sk) => {
    if (!skillQuery) return true;
    return `${sk.name} ${sk.category} ${sk.description} ${sk.triggers.join(' ')}`
      .toLowerCase()
      .includes(skillQuery);
  });

  const activeModelInfo = getAvailableModels(memCli);

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-6xl h-[86vh] rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl flex flex-col overflow-hidden"
      >
        {/* Modal Header */}
        <div className="px-6 py-4 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-4 shrink-0">
          <div>
            <h2 className="font-display text-lg font-semibold text-[#14171F] dark:text-[#F1F4F9]">
              Hub Studio
            </h2>
            <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
              Build custom teams with any members, attach Library personas &amp; skills, set CLI + effort per member, and mount folders from your devices.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close Hub Studio"
            className="p-2 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* 3 Clean Primary Tabs */}
        <div className="px-6 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center gap-6 text-xs font-medium shrink-0">
          {(
            [
              { id: 'teams', label: 'Teams & Members', count: teams.length, icon: <Users className="w-3.5 h-3.5" /> },
              { id: 'library', label: 'Library (Personas & Skills)', count: personas.length + skills.length, icon: <BookOpen className="w-3.5 h-3.5" /> },
              { id: 'devices', label: 'Devices & Folders', count: devices.length, icon: <Laptop className="w-3.5 h-3.5" /> },
            ] as const
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => setTab(t.id)}
              className={`inline-flex items-center gap-1.5 py-3 border-b-2 transition-colors whitespace-nowrap cursor-pointer ${
                tab === t.id
                  ? 'border-[#E05A47] text-[#14171F] dark:text-[#F1F4F9]'
                  : 'border-transparent text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
              }`}
            >
              {t.icon}
              <span>{t.label}</span>
              <span className="font-mono-tabular text-[11px] text-[#8D93A0]">({t.count})</span>
            </button>
          ))}
        </div>

        {/* Body */}
        <div className="flex-1 min-h-0 overflow-y-auto overflow-x-hidden p-6">
          {/* ================= TAB 1: TEAMS & CUSTOM MEMBERS ================= */}
          {tab === 'teams' && (
            <div className="grid grid-cols-1 lg:grid-cols-[310px_minmax(0,1fr)] gap-6">
              {/* Left: Teams List */}
              <div className="space-y-3 min-w-0">
                <div className="flex items-center justify-between gap-2">
                  <h3
                    title={`Teams in ${workspaceName}`}
                    className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate min-w-0"
                  >
                    Teams in {workspaceName}
                  </h3>
                  <button
                    type="button"
                    onClick={() => startEditTeam()}
                    className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer shrink-0"
                  >
                    <Plus className="w-3.5 h-3.5" />
                    New Team
                  </button>
                </div>

                <div className="space-y-2.5">
                  {teams.length === 0 && (
                    <div className="p-4 rounded-xl border border-dashed border-[#D8D4C9] dark:border-[#2D3648] text-xs text-[#5B6270] dark:text-[#94A0B8] text-center space-y-2.5">
                      <p>
                        No teams in{' '}
                        <span className="font-medium text-[#14171F] dark:text-[#F1F4F9]">
                          {workspaceName}
                        </span>{' '}
                        yet. Create a team to assign agents to this workspace.
                      </p>
                      <button
                        type="button"
                        onClick={() => startEditTeam()}
                        className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                      >
                        <Plus className="w-3.5 h-3.5" />
                        Create First Team
                      </button>
                    </div>
                  )}
                  {teams.map((team) => {
                    const isActive = team.id === activeTeamId;
                    const isEditing = editingTeamId === team.id;
                    return (
                      <div
                        key={team.id}
                        className={`p-3.5 rounded-xl border transition-colors ${
                          isEditing
                            ? 'bg-[#FAF9F6] dark:bg-[#191F2C] border-[#E05A47]'
                            : isActive
                              ? 'bg-[#FAF9F6] dark:bg-[#171C27] border-[#16A34A]/50'
                              : 'bg-white dark:bg-[#141821] border-[#E5E2D9] dark:border-[#283040]'
                        }`}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <div className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
                              {team.name}
                            </div>
                            <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
                              {team.domain} · {team.members.length} member{team.members.length === 1 ? '' : 's'}
                              {isActive && (
                                <span className="text-[#16A34A] dark:text-[#4ADE80] font-medium"> · Active</span>
                              )}
                            </div>
                          </div>
                        </div>

                        <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-2 line-clamp-2">
                          {team.mission}
                        </p>

                        {/* Compact member preview */}
                        <div className="mt-2.5 space-y-1.5">
                          {team.members.slice(0, 4).map((m) => (
                            <div key={m.id} className="flex items-center justify-between text-[11px] gap-2 min-w-0">
                              <div className="flex items-center gap-1.5 min-w-0 flex-1 text-[#2D3340] dark:text-[#CBD5E1]">
                                <MemberAvatar
                                  name={m.name}
                                  avatarUrl={m.avatarUrl}
                                  monogram={m.monogram}
                                  accentHex={m.accentHex}
                                  className="w-4 h-4 rounded-full shrink-0"
                                />
                                <span className="truncate">
                                  <span className="font-medium">{m.name}</span> · {m.role}
                                </span>
                              </div>
                              <span
                                title={`${m.model || m.cliRuntime} · ${m.effortLevel}`}
                                className="font-mono text-[10px] text-[#8D93A0] shrink-0 max-w-[115px] truncate"
                              >
                                {m.model || m.cliRuntime.split(' ')[0]} · {m.effortLevel}
                              </span>
                            </div>
                          ))}
                        </div>

                        <div className="mt-3 pt-2.5 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2">
                          {!isActive ? (
                            <button
                              type="button"
                              onClick={() => onActivateTeam(team.id)}
                              className="text-xs font-medium text-[#16A34A] dark:text-[#4ADE80] hover:underline cursor-pointer"
                            >
                              Activate on Board
                            </button>
                          ) : (
                            <span className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                              Running on workspace
                            </span>
                          )}

                          <div className="flex items-center gap-2">
                            <button
                              type="button"
                              onClick={() => startEditTeam(team)}
                              className="text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:text-[#E05A47] cursor-pointer"
                            >
                              Edit Team
                            </button>
                            <button
                              type="button"
                              onClick={() => onDeleteTeam(team.id)}
                              disabled={teams.length <= 1}
                              title={teams.length <= 1 ? 'A workspace must keep at least one team' : 'Delete team'}
                              aria-label="Delete team"
                              className="p-1 rounded text-[#8D93A0] hover:text-[#DC2626] disabled:opacity-35 disabled:hover:text-[#8D93A0] disabled:cursor-not-allowed cursor-pointer"
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>

              {/* Right: Team Builder & Inline Member Composer */}
              <div className="min-w-0 rounded-xl border border-[#E5E2D9] dark:border-[#283040] bg-[#FAF9F6] dark:bg-[#10141D] p-5">
                {editingTeamId === null ? (
                  <div className="h-full min-h-[420px] flex flex-col items-center justify-center text-center px-6 space-y-3">
                    <Users className="w-8 h-8 text-[#8D93A0]" />
                    <div className="font-display text-base font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                      Build a Team for Any Field
                    </div>
                    <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] max-w-md leading-relaxed">
                      Select an existing team to customize its roster or create a brand-new team—whether for moot court legal research, film pre-production, thesis synthesis, or software delivery. Inside each team, add custom members and attach a Library Persona, Library Skills, CLI Agent, and Reasoning Effort Level.
                    </p>
                    <button
                      type="button"
                      onClick={() => startEditTeam()}
                      className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                    >
                      <Plus className="w-3.5 h-3.5" />
                      Create Custom Team
                    </button>
                  </div>
                ) : (
                  <div className="space-y-5">
                    <div className="flex items-center justify-between gap-3">
                      <h3 className="font-display text-base font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                        {editingTeamId === 'new' ? 'Create New Team' : `Editing "${teamName || 'Team'}"`}
                      </h3>
                      <button
                        type="button"
                        onClick={() => {
                          setEditingTeamId(null);
                          setEditingMemberId(null);
                        }}
                        className="text-xs text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                      >
                        Cancel
                      </button>
                    </div>

                    {/* Team Metadata */}
                    <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                      <div className="md:col-span-2">
                        <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                          Team Name
                        </label>
                        <input
                          value={teamName}
                          onChange={(e) => setTeamName(e.target.value)}
                          placeholder="e.g. Appellate Moot Court Squad, Documentary Crew, Thesis Lab..."
                          className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                        />
                      </div>
                      <div>
                        <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                          Discipline / Field
                        </label>
                        <select
                          value={teamDomain}
                          onChange={(e) => setTeamDomain(e.target.value as DomainTag)}
                          className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none"
                        >
                          {DOMAIN_TAGS.map((d) => (
                            <option key={d} value={d}>
                              {d}
                            </option>
                          ))}
                        </select>
                      </div>
                    </div>

                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        Mission &amp; Objective
                      </label>
                      <input
                        value={teamMission}
                        onChange={(e) => setTeamMission(e.target.value)}
                        placeholder="What does this team collaborate on?"
                        className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                      />
                    </div>

                    <fieldset>
                      <legend className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        Allowed workspaces
                      </legend>
                      <div className="flex flex-wrap gap-1.5">
                        {workspaces.map((w) => {
                          const checked = teamAllowedIds.includes(w.id);
                          return (
                            <label
                              key={w.id}
                              className={`flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-lg border cursor-pointer focus-within:ring-2 focus-within:ring-[#E05A47] ${
                                checked
                                  ? 'bg-[#E05A47]/10 border-[#E05A47] text-[#14171F] dark:text-[#F1F4F9]'
                                  : 'bg-white dark:bg-[#171B24] border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8]'
                              }`}
                            >
                              <input
                                type="checkbox"
                                className="sr-only"
                                checked={checked}
                                onChange={() =>
                                  setTeamAllowedIds((prev) =>
                                    checked ? prev.filter((id) => id !== w.id) : [...prev, w.id]
                                  )
                                }
                              />
                              {w.name}
                            </label>
                          );
                        })}
                      </div>
                      <p className="mt-1 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                        {teamAllowedIds.length === 0
                          ? 'All workspaces — leave empty to make this team available everywhere.'
                          : `Only available in ${teamAllowedIds.length} selected workspace${teamAllowedIds.length === 1 ? '' : 's'}.`}
                      </p>
                    </fieldset>

                    {/* TEAM MEMBERS ROSTER (THE CORE MODEL) */}
                    <div className="pt-2 border-t border-[#E5E2D9] dark:border-[#232A38] space-y-3">
                      <div className="flex items-center justify-between">
                        <div>
                          <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                            Team Members ({teamMembers.length})
                          </h4>
                          <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                            Create any role for this team, attach a Library Persona &amp; Skills, and choose each member’s CLI agent and effort level.
                          </p>
                        </div>
                        <button
                          type="button"
                          onClick={() => startEditMember()}
                          className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#14171F] text-xs font-medium cursor-pointer shrink-0"
                        >
                          <UserPlus className="w-3.5 h-3.5" />
                          Add Member
                        </button>
                      </div>

                      {/* Context-Aware Recommended Agents for this Team's Domain */}
                      {(() => {
                        const existingPersonaIds = new Set(
                          teamMembers.map((m) => m.personaId).filter(Boolean)
                        );
                        const suggested = personas
                          .filter((p) => !existingPersonaIds.has(p.id))
                          .sort((a, b) => {
                            const aMatch = a.domain === teamDomain ? 1 : 0;
                            const bMatch = b.domain === teamDomain ? 1 : 0;
                            return bMatch - aMatch;
                          })
                          .slice(0, 3);
                        if (suggested.length === 0) return null;
                        const names = ['Nora', 'Devon', 'Sienna', 'Rafael', 'Tessa', 'Liam'];
                        const palette = ['#E05A47', '#2563EB', '#0D9488', '#7C3AED', '#16A34A', '#D97706'];
                        return (
                          <div className="p-3 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#ECEAE3] dark:border-[#232A38] space-y-2">
                            <div className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                              Suggested specialists for <span className="text-[#14171F] dark:text-[#F1F4F9]">{teamDomain}</span> (1-click attach Library Persona &amp; Skills):
                            </div>
                            <div className="flex flex-wrap gap-2">
                              {suggested.map((p, idx) => {
                                const suggestedName = names[(teamMembers.length + idx) % names.length];
                                const defaults = personaRuntimeDefaults(
                                  p,
                                  devices,
                                  p.defaultEffort === 'max' ? 'Claude Code' : 'Gemini CLI'
                                );
                                const preferredCli = defaults.cliRuntime;
                                return (
                                  <button
                                    key={p.id}
                                    type="button"
                                    onClick={() => {
                                      setTeamMembers((prev) => [
                                        ...prev,
                                        {
                                          id: uid('mem'),
                                          name: suggestedName,
                                          role: p.archetype || p.name,
                                          monogram: suggestedName.slice(0, 2).toUpperCase(),
                                          accentHex: palette[(prev.length + idx) % palette.length],
                                          personaId: p.id,
                                          skillIds: p.recommendedSkillIds,
                                          cliRuntime: preferredCli,
                                          model: defaults.model ?? (CLI_MODEL_PRESETS[preferredCli][0] || undefined),
                                          effortLevel: p.defaultEffort,
                                          autonomy: 'ask_risky',
                                        },
                                      ]);
                                    }}
                                    className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] hover:border-[#E05A47] text-xs transition-colors cursor-pointer"
                                  >
                                    <Plus className="w-3 h-3 text-[#E05A47]" />
                                    <span className="font-medium text-[#14171F] dark:text-[#F1F4F9]">
                                      {p.name}
                                    </span>
                                    <span className="text-[10.5px] font-mono text-[#8D93A0]">
                                      · {preferredCli} ({p.defaultEffort})
                                    </span>
                                  </button>
                                );
                              })}
                            </div>
                          </div>
                        );
                      })()}

                      {/* Inline Member Composer Form */}
                      {editingMemberId !== null && (
                        <form
                          onSubmit={handleSaveMemberIntoTeam}
                          className="p-4 rounded-xl bg-white dark:bg-[#171B24] border-2 border-[#E05A47]/60 space-y-4 min-w-0"
                        >
                          <div className="flex items-center justify-between">
                            <span className="font-display text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                              {editingMemberId === 'new' ? 'New Team Member' : `Edit Member: ${memName}`}
                            </span>
                            <button
                              type="button"
                              onClick={() => setEditingMemberId(null)}
                              className="text-xs text-[#5B6270] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                            >
                              Close
                            </button>
                          </div>

                          <div className="flex items-center gap-3 min-w-0">
                            <MemberAvatar
                              name={memName || 'New Member'}
                              monogram={memMonogram}
                              accentHex={memAccent}
                              className="w-11 h-11 rounded-xl border border-[#E5E2D9] dark:border-[#283040] shrink-0"
                              title="Generated by dicebear-go (rings)"
                            />
                            <div className="flex-1 min-w-0 grid grid-cols-1 sm:grid-cols-3 gap-3">
                              <div className="min-w-0">
                                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                                  Member Name
                                </label>
                                <input
                                  required
                                  value={memName}
                                  onChange={(e) => {
                                    setMemName(e.target.value);
                                    if (editingMemberId === 'new') {
                                      setMemMonogram(e.target.value.slice(0, 2).toUpperCase());
                                    }
                                  }}
                                  placeholder="e.g. Clara, Mateo, Ada"
                                  className="w-full text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                                />
                              </div>
                              <div className="sm:col-span-2 min-w-0">
                                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                                  Custom Role in Team (can be anything)
                                </label>
                                <input
                                  required
                                  value={memRole}
                                  onChange={(e) => setMemRole(e.target.value)}
                                  placeholder="e.g. Go Backend Engineer, Frontend Dev, QA Lead..."
                                  className="w-full text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                                />
                              </div>
                            </div>
                          </div>

                          {/* CLI Agent, AI Model & Effort Level */}
                          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                            <div className="min-w-0">
                              <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                                Agentic CLI Runtime
                              </label>
                              <select
                                value={memCli}
                                onChange={(e) => {
                                  const nextCli = e.target.value as RuntimeEngine;
                                  setMemCli(nextCli);
                                  const { models } = getAvailableModels(nextCli);
                                  if (!models.includes(memModel)) {
                                    setMemModel(models[0] ?? '');
                                    setCustomModelMode(false);
                                  }
                                }}
                                className="w-full text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                              >
                                {ALL_CLIS.map((cli) => (
                                  <option key={cli} value={cli}>
                                    {cli}
                                  </option>
                                ))}
                              </select>
                            </div>

                            <div className="min-w-0">
                              <div className="flex items-center justify-between gap-2 mb-1">
                                <label className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] truncate">
                                  AI Agent Model
                                </label>
                                {activeModelInfo.fromDevice && (
                                  <span className="text-[10px] font-mono text-[#16A34A] dark:text-[#4ADE80] shrink-0">
                                    live from device
                                  </span>
                                )}
                              </div>
                              {!customModelMode && activeModelInfo.models.length > 0 ? (
                                <select
                                  value={memModel}
                                  onChange={(e) => {
                                    if (e.target.value === '__custom__') {
                                      setCustomModelMode(true);
                                      return;
                                    }
                                    setMemModel(e.target.value);
                                  }}
                                  className="w-full font-mono text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                                >
                                  <option value="">CLI default</option>
                                  {activeModelInfo.models.map((modelId) => (
                                    <option key={modelId} value={modelId}>
                                      {modelId}
                                    </option>
                                  ))}
                                  <option value="__custom__">Custom model ID…</option>
                                </select>
                              ) : (
                                <div className="flex items-center gap-1.5">
                                  <input
                                    value={memModel}
                                    onChange={(e) => setMemModel(e.target.value)}
                                    placeholder={activeModelInfo.models[0] || 'CLI default model'}
                                    className="w-full font-mono text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                                  />
                                  {activeModelInfo.models.length > 0 && (
                                    <button
                                      type="button"
                                      onClick={() => {
                                        setCustomModelMode(false);
                                        if (!activeModelInfo.models.includes(memModel)) {
                                          setMemModel(activeModelInfo.models[0] ?? '');
                                        }
                                      }}
                                      className="px-2 py-2 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-[11px] text-[#5B6270] hover:text-[#14171F] dark:hover:text-[#F1F4F9] shrink-0 cursor-pointer"
                                    >
                                      List
                                    </button>
                                  )}
                                </div>
                              )}
                            </div>

                            <div className="min-w-0">
                              <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                                Effort Level
                              </label>
                              <div className="grid grid-cols-4 gap-1 p-0.5 rounded-lg bg-[#ECEAE3] dark:bg-[#0F1218]">
                                {EFFORT_LEVELS.map((ef) => (
                                  <button
                                    key={ef.value}
                                    type="button"
                                    title={ef.hint}
                                    onClick={() => setMemEffort(ef.value)}
                                    className={`py-1.5 rounded-md text-xs font-medium transition-colors cursor-pointer ${
                                      memEffort === ef.value
                                        ? 'bg-white dark:bg-[#232A38] text-[#14171F] dark:text-[#F1F4F9] shadow-xs'
                                        : 'text-[#5B6270] dark:text-[#94A0B8]'
                                    }`}
                                  >
                                    {ef.label}
                                  </button>
                                ))}
                              </div>
                            </div>
                          </div>

                          {/* Attach Persona from Library */}
                          <div className="space-y-2">
                            <div className="flex items-center justify-between gap-2">
                              <label className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                                Attach Persona from Library
                              </label>
                              <div className="flex items-center gap-2.5">
                                {memPersonaId && (
                                  <>
                                    <button
                                      type="button"
                                      onClick={() => {
                                        const p = personas.find((x) => x.id === memPersonaId);
                                        if (p) {
                                          const d = personaRuntimeDefaults(p, devices, memCli);
                                          setMemSkillIds(Array.from(new Set([...memSkillIds, ...p.recommendedSkillIds])));
                                          setMemEffort(p.defaultEffort);
                                          if (d.cliRuntime !== memCli) {
                                            setMemModel(d.model ?? getAvailableModels(d.cliRuntime).models[0] ?? '');
                                            setCustomModelMode(false);
                                          } else if (d.model) {
                                            setMemModel(d.model);
                                            setCustomModelMode(false);
                                          }
                                          setMemCli(d.cliRuntime);
                                        }
                                      }}
                                      className="text-[11px] text-[#E05A47] hover:underline cursor-pointer"
                                    >
                                      Apply persona defaults
                                    </button>
                                    <button
                                      type="button"
                                      onClick={() => setMemPersonaId('')}
                                      className="text-[11px] text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                                    >
                                      Clear
                                    </button>
                                  </>
                                )}
                              </div>
                            </div>
                            <div className="relative">
                              <Search className="w-3.5 h-3.5 text-[#8D93A0] absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                              <input
                                value={personaAttachSearch}
                                onChange={(e) => setPersonaAttachSearch(e.target.value)}
                                placeholder="Search personas by role, stack, or domain (e.g. Go, React, QA, Designer)…"
                                className="w-full text-xs pl-8 pr-7 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                              />
                              {personaAttachSearch && (
                                <button
                                  type="button"
                                  onClick={() => setPersonaAttachSearch('')}
                                  aria-label="Clear persona search"
                                  className="absolute right-2 top-1/2 -translate-y-1/2 text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                                >
                                  <X className="w-3 h-3" />
                                </button>
                              )}
                            </div>
                            <div className="grid grid-cols-1 sm:grid-cols-2 gap-1.5 max-h-40 overflow-y-auto pr-1">
                              {filteredAttachPersonas.length === 0 ? (
                                <div className="sm:col-span-2 py-3 text-center text-[11px] text-[#8D93A0]">
                                  No personas match &ldquo;{personaAttachSearch}&rdquo;.
                                </div>
                              ) : (
                                filteredAttachPersonas.map((p) => {
                                  const selected = memPersonaId === p.id;
                                  return (
                                    <button
                                      key={p.id}
                                      type="button"
                                      onClick={() => setMemPersonaId(selected ? '' : p.id)}
                                      className={`min-w-0 text-left px-2.5 py-2 rounded-lg border text-xs transition-colors cursor-pointer ${
                                        selected
                                          ? 'bg-[#E05A47]/10 border-[#E05A47] text-[#14171F] dark:text-[#F1F4F9]'
                                          : 'bg-[#F7F6F3] dark:bg-[#0F1218] border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8]'
                                      }`}
                                    >
                                      <div className="flex items-center justify-between gap-1">
                                        <span className="font-medium truncate">{p.name}</span>
                                        {selected && <Check className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />}
                                      </div>
                                      <div className="text-[10px] opacity-75 truncate">
                                        {p.domain} · {p.archetype}
                                      </div>
                                    </button>
                                  );
                                })
                              )}
                            </div>
                            {memPersonaId && (
                              <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] bg-[#FAF9F6] dark:bg-[#11151E] px-2.5 py-1.5 rounded-lg">
                                {personas.find((p) => p.id === memPersonaId)?.instructions}
                              </p>
                            )}
                          </div>

                          {/* Attach Skills from Library */}
                          <div className="space-y-2">
                            <div className="flex items-center justify-between">
                              <label className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                                Attach Skills from Library ({memSkillIds.length} selected)
                              </label>
                              {skillAttachSearch && (
                                <span className="text-[10.5px] text-[#8D93A0]">
                                  {filteredAttachSkills.length} of {enabledSkills.length}
                                </span>
                              )}
                            </div>
                            <div className="relative">
                              <Search className="w-3.5 h-3.5 text-[#8D93A0] absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                              <input
                                value={skillAttachSearch}
                                onChange={(e) => setSkillAttachSearch(e.target.value)}
                                placeholder="Search skills by name, category, or trigger (e.g. React, Go, TDD, OWASP, Playwright)…"
                                className="w-full text-xs pl-8 pr-7 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                              />
                              {skillAttachSearch && (
                                <button
                                  type="button"
                                  onClick={() => setSkillAttachSearch('')}
                                  aria-label="Clear skill search"
                                  className="absolute right-2 top-1/2 -translate-y-1/2 text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                                >
                                  <X className="w-3 h-3" />
                                </button>
                              )}
                            </div>
                            <div className="grid grid-cols-1 sm:grid-cols-2 gap-1.5 max-h-44 overflow-y-auto pr-1">
                              {filteredAttachSkills.length === 0 ? (
                                <div className="sm:col-span-2 py-3 text-center text-[11px] text-[#8D93A0]">
                                  No skills match &ldquo;{skillAttachSearch}&rdquo;.
                                </div>
                              ) : (
                                filteredAttachSkills.map((sk) => {
                                  const checked = memSkillIds.includes(sk.id);
                                  return (
                                    <button
                                      key={sk.id}
                                      type="button"
                                      onClick={() =>
                                        setMemSkillIds((prev) =>
                                          checked
                                            ? prev.filter((id) => id !== sk.id)
                                            : [...prev, sk.id]
                                        )
                                      }
                                      className={`min-w-0 text-left px-2.5 py-2 rounded-lg border text-xs transition-colors cursor-pointer ${
                                        checked
                                          ? 'bg-[#E05A47]/10 border-[#E05A47] text-[#14171F] dark:text-[#F1F4F9]'
                                          : 'bg-[#F7F6F3] dark:bg-[#0F1218] border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8]'
                                      }`}
                                    >
                                      <div className="flex items-center justify-between gap-1">
                                        <span className="font-medium truncate">{sk.name}</span>
                                        {checked && <Check className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />}
                                      </div>
                                      <div className="text-[10px] opacity-75">{sk.category}</div>
                                    </button>
                                  );
                                })
                              )}
                            </div>
                          </div>

                          {/* Device, Autonomy & Accent */}
                          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                            <div className="min-w-0">
                              <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                                Preferred Client Device
                              </label>
                              <select
                                value={memDeviceId}
                                onChange={(e) => setMemDeviceId(e.target.value)}
                                className="w-full text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                              >
                                <option value="">Auto-route by installed CLI</option>
                                {devices.map((d) => (
                                  <option key={d.id} value={d.id}>
                                    {d.name} ({d.os})
                                  </option>
                                ))}
                              </select>
                            </div>

                            <div className="min-w-0">
                              <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                                Approval Gate Policy
                              </label>
                              <select
                                value={memAutonomy}
                                onChange={(e) => setMemAutonomy(e.target.value as AutonomyLevel)}
                                className="w-full text-xs px-2.5 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                              >
                                <option value="ask_always">Ask before every action</option>
                                <option value="ask_risky">Ask on key decisions</option>
                                <option value="auto_safe">Autonomous safe execution</option>
                              </select>
                            </div>

                            <div className="min-w-0">
                              <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                                Accent &amp; Monogram
                              </label>
                              <div className="flex flex-wrap items-center gap-1.5 pt-1">
                                <input
                                  value={memMonogram}
                                  maxLength={2}
                                  onChange={(e) => setMemMonogram(e.target.value.toUpperCase())}
                                  className="w-10 text-center font-mono text-xs py-1 rounded-md bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040]"
                                />
                                {ACCENT_SWATCHES.map((hex) => (
                                  <button
                                    key={hex}
                                    type="button"
                                    onClick={() => setMemAccent(hex)}
                                    style={{ backgroundColor: hex }}
                                    className={`w-5 h-5 rounded-full cursor-pointer ${
                                      memAccent === hex ? 'ring-2 ring-offset-2 ring-[#14171F] dark:ring-white' : ''
                                    }`}
                                  />
                                ))}
                              </div>
                            </div>
                          </div>

                          <div className="flex justify-end gap-2 pt-2 border-t border-[#ECEAE3] dark:border-[#232A38]">
                            <button
                              type="button"
                              onClick={() => setEditingMemberId(null)}
                              className="px-3 py-1.5 rounded-lg text-xs text-[#5B6270] cursor-pointer"
                            >
                              Cancel
                            </button>
                            <button
                              type="submit"
                              className="px-3.5 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                            >
                              {editingMemberId === 'new' ? 'Add Member to Team' : 'Update Member'}
                            </button>
                          </div>
                        </form>
                      )}

                      {/* Current Team Members List */}
                      {teamMembers.length === 0 ? (
                        <div className="p-4 rounded-xl border border-dashed border-[#D8D4C9] dark:border-[#2E374A] text-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
                          No members in this team yet. Click <strong>Add Member</strong> to add your first specialist.
                        </div>
                      ) : (
                        <div className="space-y-2">
                          {teamMembers.map((member) => {
                            const attachedPersona = personas.find((p) => p.id === member.personaId);
                            const attachedSkills = member.skillIds
                              .map((id) => skills.find((s) => s.id === id)?.name)
                              .filter(Boolean);
                            return (
                              <div
                                key={member.id}
                                className="p-3 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] flex items-start justify-between gap-3 min-w-0"
                              >
                                <div className="flex items-start gap-3 min-w-0 flex-1">
                                  <MemberAvatar
                                    name={member.name}
                                    avatarUrl={member.avatarUrl}
                                    monogram={member.monogram}
                                    accentHex={member.accentHex}
                                    className="w-8 h-8 rounded-lg mt-0.5 shrink-0"
                                  />
                                  <div className="min-w-0 flex-1">
                                    <div className="flex flex-wrap items-center gap-1.5 text-xs">
                                      <span className="font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                                        {member.name}
                                      </span>
                                      <span className="text-[#8D93A0]">·</span>
                                      <span className="text-[#5B6270] dark:text-[#94A0B8] break-words">
                                        {member.role}
                                      </span>
                                    </div>
                                    <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] font-mono text-[#5B6270] dark:text-[#94A0B8] mt-1">
                                      <span className="inline-flex items-center gap-1 text-[#14171F] dark:text-[#E2E8F0]">
                                        <Terminal className="w-3 h-3 text-[#E05A47]" />
                                        {member.cliRuntime}
                                      </span>
                                      {member.model && (
                                        <>
                                          <span>·</span>
                                          <span className="text-[#2563EB] dark:text-[#60A5FA] break-all">
                                            {member.model}
                                          </span>
                                        </>
                                      )}
                                      <span>·</span>
                                      <span className="inline-flex items-center gap-1">
                                        <Gauge className="w-3 h-3" />
                                        Effort: <strong className="uppercase">{member.effortLevel}</strong>
                                      </span>
                                      {attachedPersona && (
                                        <>
                                          <span>·</span>
                                          <span>Persona: {attachedPersona.name}</span>
                                        </>
                                      )}
                                    </div>
                                    {attachedSkills.length > 0 && (
                                      <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-1 leading-relaxed break-words">
                                        Skills: {attachedSkills.join(' · ')}
                                      </div>
                                    )}
                                  </div>
                                </div>

                                <div className="flex items-center gap-2 shrink-0">
                                  <button
                                    type="button"
                                    onClick={() => startEditMember(member)}
                                    className="text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:text-[#E05A47] cursor-pointer"
                                  >
                                    Edit
                                  </button>
                                  <button
                                    type="button"
                                    onClick={() =>
                                      setTeamMembers((prev) => prev.filter((m) => m.id !== member.id))
                                    }
                                    aria-label="Remove member"
                                    className="p-1 text-[#8D93A0] hover:text-[#DC2626] cursor-pointer"
                                  >
                                    <Trash2 className="w-3.5 h-3.5" />
                                  </button>
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      )}
                    </div>

                    {/* Team Policy & Guardrails */}
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-2 border-t border-[#E5E2D9] dark:border-[#232A38]">
                      <div>
                        <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                          Orchestration Gate Policy
                        </label>
                        <select
                          value={teamPolicy}
                          onChange={(e) => setTeamPolicy(e.target.value as AutonomyPolicy)}
                          className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        >
                          <option value="strict_gates">Strict Human-in-the-Loop Gates</option>
                          <option value="balanced">Balanced (Key decisions &amp; redlines)</option>
                          <option value="autonomous_diff">Autonomous Drafts (Review at end)</option>
                        </select>
                      </div>
                      <div>
                        <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                          Collaboration Style
                        </label>
                        <select
                          value={teamCollab}
                          onChange={(e) =>
                            setTeamCollab(e.target.value as 'parallel' | 'sequential')
                          }
                          className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        >
                          <option value="parallel">Parallel tracks with Orchestrator sync</option>
                          <option value="sequential">Sequential handoff chain</option>
                        </select>
                      </div>
                    </div>

                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        Shared Team Guardrails (one per line — synced to Shared Memory on activation)
                      </label>
                      <textarea
                        rows={2}
                        value={teamGuardrails}
                        onChange={(e) => setTeamGuardrails(e.target.value)}
                        placeholder="e.g. Always cite 21st Edition Bluebook&#10;Never exceed 12-page runtime budget"
                        className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                      />
                    </div>

                    <div className="flex items-center justify-end gap-2 pt-2">
                      <button
                        type="button"
                        onClick={() => handleTeamSubmit(false)}
                        disabled={!teamName.trim()}
                        className="px-3.5 py-2 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-white dark:hover:bg-[#1E2430] disabled:opacity-40 cursor-pointer"
                      >
                        Save Team
                      </button>
                      <button
                        type="button"
                        onClick={() => handleTeamSubmit(true)}
                        disabled={!teamName.trim()}
                        className="px-4 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium disabled:opacity-40 cursor-pointer"
                      >
                        Save &amp; Activate on Board
                      </button>
                    </div>
                  </div>
                )}
              </div>
            </div>
          )}

          {/* ================= TAB 2: PRESET & CUSTOM LIBRARY (PERSONAS + SKILLS) ================= */}
          {tab === 'library' && (
            <div className="space-y-5">
              {/* Library Sub-Navigation & Domain Filter */}
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex flex-wrap items-center gap-3">
                  <div className="inline-flex rounded-xl p-1 bg-[#F2F0EB] dark:bg-[#1B212E]">
                    <button
                      type="button"
                      onClick={() => {
                        setLibrarySubTab('personas');
                        setLibraryDomainFilter('All');
                      }}
                      className={`inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium transition-colors cursor-pointer ${
                        librarySubTab === 'personas'
                          ? 'bg-white dark:bg-[#141821] text-[#14171F] dark:text-[#F1F4F9] shadow-xs'
                          : 'text-[#5B6270] dark:text-[#94A0B8]'
                      }`}
                    >
                      <Bot className="w-3.5 h-3.5" />
                      Personas Library ({personas.length})
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setLibrarySubTab('skills');
                        setLibraryDomainFilter('All');
                      }}
                      className={`inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium transition-colors cursor-pointer ${
                        librarySubTab === 'skills'
                          ? 'bg-white dark:bg-[#141821] text-[#14171F] dark:text-[#F1F4F9] shadow-xs'
                          : 'text-[#5B6270] dark:text-[#94A0B8]'
                      }`}
                    >
                      <Wrench className="w-3.5 h-3.5" />
                      Skills Library ({skills.length})
                    </button>
                  </div>
                  <span className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                    Shared across all workspaces
                  </span>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <div className="relative">
                    <Search className="w-3.5 h-3.5 text-[#8D93A0] absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                    <input
                      value={librarySearch}
                      onChange={(e) => setLibrarySearch(e.target.value)}
                      placeholder={
                        librarySubTab === 'personas'
                          ? 'Search personas…'
                          : 'Search skills & triggers…'
                      }
                      className="w-52 text-xs pl-8 pr-7 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                    />
                    {librarySearch && (
                      <button
                        type="button"
                        onClick={() => setLibrarySearch('')}
                        aria-label="Clear library search"
                        className="absolute right-2 top-1/2 -translate-y-1/2 text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                      >
                        <X className="w-3 h-3" />
                      </button>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1 text-xs">
                    {(librarySubTab === 'personas'
                      ? ['All', ...DOMAIN_TAGS]
                      : ['All', ...SKILL_CATEGORIES]
                    ).map((cat) => (
                      <button
                        key={cat}
                        type="button"
                        onClick={() => setLibraryDomainFilter(cat)}
                        className={`px-2.5 py-1 rounded-md text-xs font-medium cursor-pointer ${
                          libraryDomainFilter === cat
                            ? 'bg-[#E05A47]/15 text-[#E05A47]'
                            : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                        }`}
                      >
                        {cat}
                      </button>
                    ))}
                  </div>

                  {librarySubTab === 'personas' ? (
                    <button
                      type="button"
                      onClick={() => startEditPersona()}
                      className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                    >
                      <Plus className="w-3.5 h-3.5" />
                      New Persona
                    </button>
                  ) : (
                    <button
                      type="button"
                      onClick={() => startEditSkill()}
                      className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                    >
                      <Plus className="w-3.5 h-3.5" />
                      New Skill
                    </button>
                  )}
                </div>
              </div>

              {/* PERSONAS LIBRARY SUB-VIEW */}
              {librarySubTab === 'personas' && (
                <div className="space-y-4">
                  {editingPersonaId !== null && (
                    <form
                      onSubmit={handlePersonaSubmit}
                      className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E05A47]/60 space-y-3"
                    >
                      <div className="flex items-center justify-between">
                        <span className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                          {editingPersonaId === 'new' ? 'Create Library Persona' : `Edit Persona: ${perName}`}
                        </span>
                        <button
                          type="button"
                          onClick={() => setEditingPersonaId(null)}
                          className="text-xs text-[#5B6270] cursor-pointer"
                        >
                          Cancel
                        </button>
                      </div>
                      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                        <input
                          required
                          value={perName}
                          onChange={(e) => setPerName(e.target.value)}
                          placeholder="Persona Name (e.g. Appellate Brief Editor)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                        <input
                          value={perArchetype}
                          onChange={(e) => setPerArchetype(e.target.value)}
                          placeholder="Archetype (e.g. Persuasive Legal Writer)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                        <select
                          value={perDomain}
                          onChange={(e) => setPerDomain(e.target.value as DomainTag)}
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        >
                          {DOMAIN_TAGS.map((d) => (
                            <option key={d} value={d}>
                              {d}
                            </option>
                          ))}
                        </select>
                      </div>
                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                        <input
                          value={perTone}
                          onChange={(e) => setPerTone(e.target.value)}
                          placeholder="Tone & Style (e.g. Citation-first, methodical)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                        <select
                          value={perDefaultEffort}
                          onChange={(e) => setPerDefaultEffort(e.target.value as EffortLevel)}
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        >
                          {EFFORT_LEVELS.map((ef) => (
                            <option key={ef.value} value={ef.value}>
                              Recommended Effort: {ef.label} ({ef.hint})
                            </option>
                          ))}
                        </select>
                      </div>
                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                        <select
                          value={perDefaultCli}
                          onChange={(e) => {
                            setPerDefaultCli(e.target.value as RuntimeEngine | '');
                            setPerDefaultModel('');
                          }}
                          aria-label="Default CLI"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        >
                          <option value="">Default CLI: No default</option>
                          {ALL_CLIS.map((c) => (
                            <option key={c} value={c}>
                              Default CLI: {c}
                            </option>
                          ))}
                        </select>
                        <select
                          value={perDefaultModel}
                          onChange={(e) => setPerDefaultModel(e.target.value)}
                          disabled={!perDefaultCli}
                          aria-label="Default model"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none disabled:opacity-50"
                        >
                          <option value="">Default model: No default</option>
                          {(perDefaultCli ? CLI_MODEL_PRESETS[perDefaultCli] : []).map((m) => (
                            <option key={m} value={m}>
                              Default model: {m}
                            </option>
                          ))}
                        </select>
                      </div>
                      <textarea
                        rows={2}
                        value={perInstructions}
                        onChange={(e) => setPerInstructions(e.target.value)}
                        placeholder="Behavioral instructions attached when this Persona is assigned to a Team Member..."
                        className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                      />
                      <div className="flex justify-end">
                        <button
                          type="submit"
                          className="px-4 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                        >
                          Save to Library
                        </button>
                      </div>
                    </form>
                  )}

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                    {visiblePersonas.map((p) => (
                      <div
                        key={p.id}
                        className="min-w-0 p-4 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] flex flex-col justify-between gap-3"
                      >
                        <div>
                          <div className="flex items-start justify-between gap-2">
                            <div>
                              <div className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                                {p.name}
                              </div>
                              <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
                                {p.domain} · {p.archetype}
                                {p.isPreset && ' · Preset'}
                              </div>
                            </div>
                            <span className="font-mono text-[11px] text-[#5B6270] dark:text-[#94A0B8] uppercase">
                              {p.defaultCliRuntime && (
                                <>
                                  {p.defaultCliRuntime}
                                  {p.defaultModel && ` · ${p.defaultModel}`}
                                  {' · '}
                                </>
                              )}
                              {p.defaultEffort} effort
                            </span>
                          </div>
                          <p className="text-xs text-[#2D3340] dark:text-[#CBD5E1] mt-2 leading-relaxed">
                            {p.instructions}
                          </p>
                          <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-2">
                            Tone: {p.tone}
                          </div>
                          {skillNames(p).length > 0 && (
                            <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-1">
                              Skills: {skillNames(p).join(', ')}
                            </div>
                          )}
                        </div>

                        <div className="pt-2.5 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between text-xs">
                          <span className="text-[11px] text-[#8D93A0]">
                            Attachable to any team member
                          </span>
                          <div className="flex items-center gap-2">
                            <button
                              type="button"
                              onClick={() => startEditPersona(p)}
                              className="font-medium text-[#14171F] dark:text-[#F1F4F9] hover:text-[#E05A47] cursor-pointer"
                            >
                              Edit
                            </button>
                            <button
                              type="button"
                              onClick={() => onDeletePersona(p.id)}
                              aria-label="Delete persona"
                              className="p-1 text-[#8D93A0] hover:text-[#DC2626] cursor-pointer"
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* SKILLS LIBRARY SUB-VIEW */}
              {librarySubTab === 'skills' && (
                <div className="space-y-4">
                  {editingSkillId !== null && (
                    <form
                      onSubmit={handleSkillSubmit}
                      className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E05A47]/60 space-y-3"
                    >
                      <div className="flex items-center justify-between">
                        <span className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                          {editingSkillId === 'new' ? 'Create Library Skill' : `Edit Skill: ${skName}`}
                        </span>
                        <button
                          type="button"
                          onClick={() => setEditingSkillId(null)}
                          className="text-xs text-[#5B6270] cursor-pointer"
                        >
                          Cancel
                        </button>
                      </div>
                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                        <input
                          required
                          value={skName}
                          onChange={(e) => setSkName(e.target.value)}
                          placeholder="Skill Name (e.g. Bluebook Citation Audit)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                        <select
                          value={skCategory}
                          onChange={(e) => setSkCategory(e.target.value as SkillCategory)}
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        >
                          {SKILL_CATEGORIES.map((c) => (
                            <option key={c} value={c}>
                              {c}
                            </option>
                          ))}
                        </select>
                      </div>
                      <input
                        value={skDesc}
                        onChange={(e) => setSkDesc(e.target.value)}
                        placeholder="What capability does this skill give a team member?"
                        className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                      />
                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                        <input
                          value={skTriggers}
                          onChange={(e) => setSkTriggers(e.target.value)}
                          placeholder="Trigger keywords (comma-separated: brief, citation, precedent)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                        <input
                          value={skTools}
                          onChange={(e) => setSkTools(e.target.value)}
                          placeholder="Tools (read_files, edit_drafts, search_corpus)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                      </div>
                      <textarea
                        rows={3}
                        value={skSteps}
                        onChange={(e) => setSkSteps(e.target.value)}
                        placeholder="Procedural checklist steps (one per line)..."
                        className="w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                      />
                      <div className="flex justify-end">
                        <button
                          type="submit"
                          className="px-4 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                        >
                          Save Skill to Library
                        </button>
                      </div>
                    </form>
                  )}

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                    {visibleSkills.map((sk) => (
                      <div
                        key={sk.id}
                        className={`min-w-0 p-4 rounded-xl border flex flex-col justify-between gap-3 ${
                          sk.enabled
                            ? 'bg-white dark:bg-[#171B24] border-[#E5E2D9] dark:border-[#283040]'
                            : 'bg-[#FAF9F6] dark:bg-[#11151E] border-[#ECEAE3] dark:border-[#1E2430] opacity-65'
                        }`}
                      >
                        <div>
                          <div className="flex items-start justify-between gap-2">
                            <div>
                              <div className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                                {sk.name}
                              </div>
                              <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
                                {sk.category}
                                {sk.isPreset && ' · Preset'}
                              </div>
                            </div>
                            <button
                              type="button"
                              onClick={() => onToggleSkill(sk.id)}
                              className={`text-[11px] font-medium cursor-pointer ${
                                sk.enabled ? 'text-[#16A34A] dark:text-[#4ADE80]' : 'text-[#8D93A0]'
                              }`}
                            >
                              {sk.enabled ? 'Enabled' : 'Disabled'}
                            </button>
                          </div>
                          <p className="text-xs text-[#2D3340] dark:text-[#CBD5E1] mt-2">
                            {sk.description}
                          </p>
                          {usedBy(sk).length > 0 && (
                            <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-2">
                              Used by: {usedBy(sk).join(', ')}
                            </div>
                          )}
                          <ul className="mt-2 space-y-0.5 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                            {sk.checklistSteps.slice(0, 3).map((step, idx) => (
                              <li key={idx} className="truncate">
                                {idx + 1}. {step}
                              </li>
                            ))}
                          </ul>
                        </div>

                        <div className="pt-2.5 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between text-xs">
                          <span className="font-mono text-[10px] text-[#8D93A0] truncate max-w-[200px]">
                            Triggers: {sk.triggers.slice(0, 4).join(', ')}
                          </span>
                          <div className="flex items-center gap-2 shrink-0">
                            <button
                              type="button"
                              onClick={() => startEditSkill(sk)}
                              className="font-medium text-[#14171F] dark:text-[#F1F4F9] hover:text-[#E05A47] cursor-pointer"
                            >
                              Edit
                            </button>
                            <button
                              type="button"
                              onClick={() => onDeleteSkill(sk.id)}
                              aria-label="Delete skill"
                              className="p-1 text-[#8D93A0] hover:text-[#DC2626] cursor-pointer"
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}

          {/* ================= TAB 3: CLIENT DEVICES & MOUNTED FOLDERS ================= */}
          {tab === 'devices' && (
            <div className="space-y-5">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <h3 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                    Paired Client Machines &amp; Workspace Folders
                  </h3>
                  <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
                    Pick any folder (legal briefs, film projects, research archives, or code repos) from your connected machines to mount into this workspace.
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => setPairingOpen((v) => !v)}
                  className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                >
                  <Plus className="w-3.5 h-3.5" />
                  Pair New Device
                </button>
              </div>

              {pairingOpen && (
                <form
                  onSubmit={handlePairSubmit}
                  className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E05A47]/50 space-y-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-display text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                      {simMode
                        ? 'Pair Real Client Device (`teefd`) or Add Virtual Device'
                        : 'Pair Client Device (`teefd`)'}
                    </span>
                    <button
                      type="button"
                      onClick={() => {
                        void hubApi
                          .createPairToken()
                          .then((res) => {
                            setLivePairCode(res.code);
                            setLivePairCmd(res.command);
                            navigator.clipboard?.writeText(res.command);
                            setCopiedToken(true);
                            window.setTimeout(() => setCopiedToken(false), 2200);
                          })
                          .catch(() => {
                            const fallback = 'teefd pair --hub http://localhost:8080 --token TEEF-LOCAL';
                            setLivePairCmd(fallback);
                            navigator.clipboard?.writeText(fallback);
                            setCopiedToken(true);
                            window.setTimeout(() => setCopiedToken(false), 2200);
                          });
                      }}
                      className="inline-flex items-center gap-1 text-[11px] font-mono text-[#E05A47] hover:underline cursor-pointer"
                    >
                      <Copy className="w-3 h-3" />
                      {copiedToken ? 'Copied pairing command!' : 'Generate live `teefd pair` code'}
                    </button>
                  </div>

                  {livePairCmd ? (
                    <div className="px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#16A34A]/40 font-mono text-[11px] flex items-center justify-between gap-2">
                      <code className="truncate text-[#14171F] dark:text-[#F1F4F9]">{livePairCmd}</code>
                      {livePairCode && (
                        <span className="text-[#16A34A] dark:text-[#4ADE80] shrink-0 font-semibold">
                          {livePairCode}
                        </span>
                      )}
                    </div>
                  ) : (
                    !simMode && (
                      <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
                        Click <span className="font-mono text-[#E05A47]">Generate live `teefd pair` code</span> above and run it on your machine — <code className="font-mono">teefd pair</code> automatically starts the background daemon and brings this device online. Use <code className="font-mono">teefd share &lt;path&gt;</code> anytime to sync folders live.
                      </p>
                    )
                  )}

                  {simMode && (
                    <>
                      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                        <input
                          required
                          value={devName}
                          onChange={(e) => setDevName(e.target.value)}
                          placeholder="Device Name (e.g. Editing iMac, Law Library Laptop)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                        <select
                          value={devOs}
                          onChange={(e) => setDevOs(e.target.value as DeviceOS)}
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        >
                          <option value="macOS">macOS</option>
                          <option value="Linux">Linux</option>
                          <option value="Windows">Windows</option>
                        </select>
                        <input
                          value={devLoc}
                          onChange={(e) => setDevLoc(e.target.value)}
                          placeholder="Location (e.g. Studio Desk, Library)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                      </div>

                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                        <input
                          value={devInitialPath}
                          onChange={(e) => setDevInitialPath(e.target.value)}
                          placeholder="Initial Folder Path (e.g. ~/films/doc-project)"
                          className="text-xs font-mono px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                        <input
                          value={devInitialStack}
                          onChange={(e) => setDevInitialStack(e.target.value)}
                          placeholder="Folder Contents (e.g. Scripts · Research PDFs)"
                          className="text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                        />
                      </div>

                      <div className="space-y-1.5">
                        <div className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                          Installed Agentic CLIs on this machine
                        </div>
                        <div className="flex flex-wrap gap-2">
                          {ALL_CLIS.map((cli) => {
                            const on = devClis.includes(cli);
                            return (
                              <button
                                key={cli}
                                type="button"
                                onClick={() =>
                                  setDevClis((prev) =>
                                    on ? prev.filter((c) => c !== cli) : [...prev, cli]
                                  )
                                }
                                className={`px-2.5 py-1 rounded-md border text-xs cursor-pointer ${
                                  on
                                    ? 'bg-[#E05A47]/15 border-[#E05A47] text-[#E05A47] font-medium'
                                    : 'border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8]'
                                }`}
                              >
                                {cli}
                              </button>
                            );
                          })}
                        </div>
                      </div>

                      <div className="flex justify-end gap-2">
                        <button
                          type="button"
                          onClick={() => setPairingOpen(false)}
                          className="px-3 py-1.5 rounded-lg text-xs text-[#5B6270] cursor-pointer"
                        >
                          Cancel
                        </button>
                        <button
                          type="submit"
                          className="px-4 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
                        >
                          Simulate Handshake &amp; Pair
                        </button>
                      </div>
                    </>
                  )}
                </form>
              )}

              <div className="space-y-4">
                {devices.length === 0 && (
                  <div className="p-6 rounded-xl border border-dashed border-[#D8D4C9] dark:border-[#2D3648] text-xs text-[#5B6270] dark:text-[#94A0B8] text-center">
                    No paired devices yet. Click <span className="font-medium text-[#14171F] dark:text-[#F1F4F9]">Pair New Device</span> to generate a <code className="font-mono">teefd pair</code> command.
                  </div>
                )}
                {devices.map((dev) => (
                  <div
                    key={dev.id}
                    className="p-4 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] space-y-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div>
                        <div className="flex items-center gap-2">
                          <Laptop className="w-4 h-4 text-[#E05A47]" />
                          <span className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                            {dev.name}
                          </span>
                          <span className="font-mono text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                            {dev.os} · {dev.hostname}
                          </span>
                          <span
                            className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium ${
                              dev.status === 'offline'
                                ? 'bg-[#FEF2F2] dark:bg-[#2A161A] text-[#DC2626] dark:text-[#FCA5A5]'
                                : 'bg-[#F0FDF4] dark:bg-[#12261C] text-[#15803D] dark:text-[#4ADE80]'
                            }`}
                          >
                            <span
                              className={`w-1.5 h-1.5 rounded-full ${
                                dev.status === 'offline' ? 'bg-[#DC2626]' : 'bg-[#16A34A]'
                              }`}
                            />
                            {dev.status === 'offline' ? 'Offline' : 'Online'}
                          </span>
                          {dev.lastSeen && (
                            <span className="text-[11px] text-[#8D93A0]">{dev.lastSeen}</span>
                          )}
                        </div>
                        <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-1 font-mono">
                          Installed CLIs: {dev.installedClis.join(' · ') || 'None detected'}
                        </div>
                      </div>

                      <div className="flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() =>
                            setAddingDirFor((cur) => (cur === dev.id ? null : dev.id))
                          }
                          className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
                        >
                          <FolderPlus className="w-3.5 h-3.5" />
                          {simMode ? 'Add Folder' : 'Share Folder'}
                        </button>
                        {simMode && (
                          <button
                            type="button"
                            onClick={() => onToggleDeviceStatus(dev.id)}
                            title={dev.status === 'offline' ? 'Bring device online' : 'Take device offline'}
                            className="p-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                          >
                            <Power className="w-3.5 h-3.5" />
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => onRemoveDevice(dev.id)}
                          title="Unpair device"
                          className="p-1.5 rounded-lg text-[#8D93A0] hover:text-[#DC2626] cursor-pointer"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    </div>

                    {addingDirFor === dev.id && (
                      simMode ? (
                        <form
                          onSubmit={(e) => {
                            e.preventDefault();
                            if (!newDirPath.trim()) return;
                            const folderName =
                              newDirPath.trim().split('/').filter(Boolean).pop() || 'folder';
                            onAddDeviceDirectory(dev.id, {
                              path: newDirPath.trim(),
                              repoName: folderName,
                              branch: 'active',
                              stack: newDirStack.trim() || 'Workspace Files',
                            });
                            setNewDirPath('');
                            setAddingDirFor(null);
                          }}
                          className="flex flex-wrap items-center gap-2 p-2.5 rounded-lg bg-[#FAF9F6] dark:bg-[#10141D]"
                        >
                          <input
                            required
                            value={newDirPath}
                            onChange={(e) => setNewDirPath(e.target.value)}
                            placeholder="Folder path (e.g. ~/research/thesis-drafts)"
                            className="flex-1 min-w-[180px] text-xs font-mono px-2.5 py-1.5 rounded-md bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                          />
                          <input
                            value={newDirStack}
                            onChange={(e) => setNewDirStack(e.target.value)}
                            placeholder="Contents summary"
                            className="w-48 text-xs px-2.5 py-1.5 rounded-md bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
                          />
                          <button
                            type="submit"
                            className="px-3 py-1.5 rounded-md bg-[#E05A47] text-white text-xs font-medium cursor-pointer"
                          >
                            Index Folder
                          </button>
                        </form>
                      ) : (
                        <div className="p-3 rounded-lg bg-[#FAF9F6] dark:bg-[#10141D] border border-[#ECEAE3] dark:border-[#232A38] space-y-2">
                          <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                            For sandbox security, folders must be authorized locally on <span className="font-mono text-[#14171F] dark:text-[#F1F4F9]">{dev.name}</span>. Run this command on that machine and it will sync here live:
                          </div>
                          <div className="flex flex-wrap items-center gap-2">
                            <input
                              value={newDirPath}
                              onChange={(e) => setNewDirPath(e.target.value)}
                              placeholder="/path/to/your/project (or .)"
                              className="flex-1 min-w-[180px] text-xs font-mono px-2.5 py-1.5 rounded-md bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                            />
                            <button
                              type="button"
                              onClick={() => {
                                const target = newDirPath.trim() || '.';
                                const cmd = `teefd share ${target.includes(' ') ? `"${target}"` : target}`;
                                navigator.clipboard?.writeText(cmd);
                                setCopiedShareCmdFor(dev.id);
                                window.setTimeout(() => setCopiedShareCmdFor(null), 2000);
                              }}
                              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer shrink-0"
                            >
                              <Copy className="w-3 h-3" />
                              {copiedShareCmdFor === dev.id ? 'Copied command!' : 'Copy `teefd share`'}
                            </button>
                          </div>
                          <div className="px-2.5 py-1.5 rounded-md bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] font-mono text-[11px] text-[#14171F] dark:text-[#F1F4F9] truncate">
                            teefd share {(newDirPath.trim() || '/path/to/folder').includes(' ') ? `"${newDirPath.trim()}"` : newDirPath.trim() || '/path/to/folder'}
                          </div>
                        </div>
                      )
                    )}

                    {/* Folders List */}
                    {dev.directories.length === 0 ? (
                      <div className="px-3 py-2.5 rounded-lg border border-dashed border-[#D8D4C9] dark:border-[#283040] text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                        No shared folders yet. Run <code className="font-mono text-[#14171F] dark:text-[#F1F4F9]">teefd share &lt;path&gt;</code> on {dev.name} to authorize a folder in its local sandbox — it will appear here automatically.
                      </div>
                    ) : (
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                      {dev.directories.map((dir) => {
                        const mounted = isMounted(dev.id, dir.id);
                        return (
                          <div
                            key={dir.id}
                            className={`min-w-0 px-3 py-2.5 rounded-lg border flex items-center justify-between gap-3 ${
                              mounted
                                ? 'bg-[#16A34A]/6 border-[#16A34A]/45'
                                : 'bg-[#FAF9F6] dark:bg-[#10141D] border-[#ECEAE3] dark:border-[#232A38]'
                            }`}
                          >
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5 text-xs font-mono font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">
                                <FolderOpen className="w-3.5 h-3.5 text-[#5B6270] shrink-0" />
                                <span className="truncate">{dir.path}</span>
                              </div>
                              <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] truncate mt-0.5">
                                {dir.stack}
                              </div>
                            </div>
                            <button
                              type="button"
                              onClick={() => onToggleMountDir(dev.id, dir.id)}
                              className={`px-2.5 py-1 rounded-md text-xs font-medium whitespace-nowrap shrink-0 cursor-pointer ${
                                mounted
                                  ? 'bg-[#16A34A] text-white'
                                  : 'border border-[#D8D4C9] dark:border-[#323C50] text-[#14171F] dark:text-[#F1F4F9] hover:border-[#E05A47]'
                              }`}
                            >
                              {mounted ? 'Mounted' : 'Mount'}
                            </button>
                          </div>
                        );
                      })}
                    </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
