import {
  AgentTeam,
  ClientDevice,
  DomainTag,
  EffortLevel,
  PersonaProfile,
  RuntimeEngine,
  Skill,
} from '../types/board';

export const ALL_CLIS: RuntimeEngine[] = [
  'Claude Code',
  'Antigravity CLI',
  'Gemini CLI',
  'Codex CLI',
  'OpenCode',
  'QA Runner',
];

export const EFFORT_LEVELS: { value: EffortLevel; label: string; hint: string }[] = [
  { value: 'low', label: 'Low', hint: 'Fast triage & quick drafts' },
  { value: 'medium', label: 'Medium', hint: 'Balanced depth & speed' },
  { value: 'high', label: 'High', hint: 'Deep multi-step reasoning' },
  { value: 'max', label: 'Max', hint: 'Exhaustive verification & synthesis' },
];

export const DOMAIN_TAGS: DomainTag[] = [
  'Legal',
  'Film & Media',
  'Research',
  'Product',
  'Engineering',
  'General',
];

export const INITIAL_DEVICES: ClientDevice[] = [
  {
    id: 'dev-macbook',
    name: 'MacBook Pro M4',
    hostname: 'studio-mbp.local',
    os: 'macOS',
    status: 'online',
    location: 'Primary Laptop',
    installedClis: ['Claude Code', 'Antigravity CLI', 'Gemini CLI'],
    lastSeen: 'Connected now',
    directories: [
      {
        id: 'dir-moot-court',
        path: '~/law-school/constitutional-moot',
        repoName: 'constitutional-moot',
        branch: 'draft/appellee-brief-v3',
        stack: 'Legal Briefs · Markdown · Bluebook',
      },
      {
        id: 'dir-neon-rain',
        path: '~/films/neon-rain-short',
        repoName: 'neon-rain-short',
        branch: 'shooting-draft-rev2',
        stack: 'Fountain Script · Shot Lists · Storyboards',
      },
      {
        id: 'dir-checkout-web',
        path: '~/dev/checkout-web',
        repoName: 'checkout-web',
        branch: 'feat/checkout-v2-ledger',
        stack: 'React · TypeScript · Tailwind',
      },
    ],
  },
  {
    id: 'dev-workstation',
    name: 'Studio Workstation',
    hostname: 'workstation-01.tailnet',
    os: 'Linux',
    status: 'online',
    location: 'Home Desk · Tailscale',
    installedClis: ['Claude Code', 'Codex CLI', 'Gemini CLI', 'OpenCode'],
    lastSeen: 'Connected now',
    directories: [
      {
        id: 'dir-scotus-archive',
        path: '/srv/archives/scotus-precedents',
        repoName: 'scotus-precedents',
        branch: '2025-term-corpus',
        stack: 'Case Law PDFs · Westlaw Exports · Notes',
      },
      {
        id: 'dir-lookbook-assets',
        path: '/srv/studio/neon-rain-lookbook',
        repoName: 'neon-rain-lookbook',
        branch: 'color-script-v1',
        stack: 'Lighting Refs · Call Sheets · Budget CSV',
      },
      {
        id: 'dir-commerce-api',
        path: '/srv/repos/commerce-api',
        repoName: 'commerce-api',
        branch: 'feat/checkout-v2-ledger',
        stack: 'Node · Express · PostgreSQL',
      },
    ],
  },
  {
    id: 'dev-mac-mini',
    name: 'Mac Mini Runner',
    hostname: 'mini-node.home.lan',
    os: 'macOS',
    status: 'online',
    location: 'Always-On Background Node',
    installedClis: ['Antigravity CLI', 'Gemini CLI', 'QA Runner'],
    lastSeen: 'Connected now',
    directories: [
      {
        id: 'dir-citation-check',
        path: '~/runners/citation-verifier',
        repoName: 'citation-verifier',
        branch: 'bluebook-21st',
        stack: 'Citation Checks · Exhibit Index',
      },
      {
        id: 'dir-e2e-suite',
        path: '~/runners/e2e-playwright',
        repoName: 'e2e-playwright',
        branch: 'main',
        stack: 'Playwright · Safari · Chrome',
      },
    ],
  },
];

// Preset Skills Library — spanning Legal, Film & Media, Research, Writing, and Engineering
export const INITIAL_SKILLS: Skill[] = [
  {
    id: 'skill-bluebook-precedent',
    name: 'Bluebook Citation & Precedent Audit',
    category: 'Legal',
    description:
      'Extracts binding holdings, distinguishes adverse circuit splits, and formats citations to 21st Edition Bluebook rules.',
    triggers: ['case', 'precedent', 'brief', 'amendment', 'citation', 'bluebook', 'court', 'statute', 'holding'],
    checklistSteps: [
      'Cross-check binding Supreme Court & circuit holdings in mounted corpus',
      'Flag overruled or distinguished citations before drafting',
      'Verify pin cites and 21st Edition Bluebook formatting',
    ],
    allowedTools: ['read_files', 'search_corpus', 'edit_drafts'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-brief-redline',
    name: 'Appellate Brief & Counterargument Redlining',
    category: 'Legal',
    description:
      'Structures IRAC/CREAC arguments, sharpens topic sentences, and stress-tests weaknesses against opposing counsel.',
    triggers: ['redline', 'argument', 'counterargument', 'oral', 'appellee', 'motion', 'clause', 'contract'],
    checklistSteps: [
      'Map CREAC structure and standard of review for each issue',
      'Draft targeted rebuttal to opposing counsel strongest precedent',
      'Produce tracked redline revisions for Operator review',
    ],
    allowedTools: ['read_files', 'edit_drafts'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-fountain-script',
    name: 'Fountain Screenplay & Beat Sheet',
    category: 'Film & Media',
    description:
      'Edits Fountain screenplays, tightens dialogue pacing, and aligns scene turns with three-act emotional beats.',
    triggers: ['script', 'scene', 'dialogue', 'act', 'beat', 'screenplay', 'character', 'fountain', 'monologue'],
    checklistSteps: [
      'Audit scene objective, subtext, and page-to-minute pacing',
      'Tighten visual action lines for single-glance readability',
      'Stage revised Fountain scene pages for Director approval',
    ],
    allowedTools: ['read_files', 'edit_drafts'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-shotlist-lighting',
    name: 'Shot List, Lens & Lighting Breakdown',
    category: 'Film & Media',
    description:
      'Converts screenplay scenes into camera setups, focal length choices, blocking diagrams, and lighting mood notes.',
    triggers: ['shot', 'camera', 'lens', 'lighting', 'storyboard', 'blocking', 'rain', 'neon', 'cinematography'],
    checklistSteps: [
      'Break scene beats into master, coverage, and insert setups',
      'Specify lens focal lengths, camera movement, and key/fill ratios',
      'Verify continuity across adjacent night exterior setups',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'preview_assets'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-prod-schedule',
    name: 'Call Sheet, Budget & Stripboard Schedule',
    category: 'Film & Media',
    description:
      'Builds shooting day stripboards, calculates crew turnaround windows, and flags overtime or permit constraints.',
    triggers: ['budget', 'schedule', 'call sheet', 'permit', 'crew', 'location', 'shoot', 'overtime'],
    checklistSteps: [
      'Group setups by location and lighting state to minimize company moves',
      'Check night-shoot permit curfew and crew turnaround rules',
      'Update contingency budget line items for weather or gear rentals',
    ],
    allowedTools: ['read_files', 'edit_drafts'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-lit-synthesis',
    name: 'Primary Source & Literature Synthesis',
    category: 'Research',
    description:
      'Synthesizes papers, interviews, or archival records into structured evidence matrices with traceable provenance.',
    triggers: ['research', 'paper', 'literature', 'source', 'study', 'evidence', 'thesis', 'archive', 'matrix'],
    checklistSteps: [
      'Catalog primary sources and extract verbatim key passages',
      'Compare conflicting methodologies across sources',
      'Publish annotated evidence matrix with file references',
    ],
    allowedTools: ['read_files', 'search_corpus', 'edit_drafts'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-fact-check',
    name: 'Fact-Checking & Devil’s Advocate Audit',
    category: 'Writing',
    description:
      'Stress-tests every factual claim, timeline date, and logical leap before publication or oral defense.',
    triggers: ['verify', 'fact', 'check', 'audit', 'timeline', 'bench', 'question', 'continuity'],
    checklistSteps: [
      'Verify every date, quote, and statistic against source files',
      'Generate tough follow-up questions to expose weak assumptions',
      'Mark unverified claims for explicit Operator confirmation',
    ],
    allowedTools: ['read_files', 'search_corpus'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-payment-safety',
    name: 'API Contract & Payment Safety',
    category: 'Engineering',
    description:
      'Enforces integer minor-unit math, idempotency keys, typed API boundaries, and backwards-compatible migrations.',
    triggers: ['payment', 'stripe', 'checkout', 'api', 'webhook', 'retry', 'ledger', 'sql', 'migration'],
    checklistSteps: [
      'Validate minor-unit integer totals and typed request contracts',
      'Reserve idempotency key and retry-safe timeout fallback',
      'Confirm zero-downtime migration safety with Operator gate',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-e2e-harness',
    name: 'Automated Regression & QA Verification',
    category: 'Engineering',
    description:
      'Runs deterministic unit, integration, and browser E2E test suites and reports release readiness.',
    triggers: ['test', 'qa', 'e2e', 'playwright', 'regression', 'safari', 'coverage', 'release'],
    checklistSteps: [
      'Execute unit and integration verification matrix',
      'Run replay and edge-case browser scenarios',
      'Publish release readiness summary to Team Feed',
    ],
    allowedTools: ['read_files', 'run_shell', 'preview_assets'],
    enabled: true,
    isPreset: true,
  },
];

// Preset Personas Library — Behavioral Archetypes (CLI & Effort are configured per Team Member!)
export const INITIAL_PERSONAS: PersonaProfile[] = [
  {
    id: 'persona-socratic-legal',
    name: 'Socratic Legal Analyst',
    domain: 'Legal',
    archetype: 'Rigorous Case Law & Statutory Researcher',
    tone: 'Methodical, citation-first, adversarial-aware',
    instructions:
      'Never invent citations or stretch holdings beyond their procedural posture. Always surface adverse precedent alongside supportive authority and cite exact page numbers.',
    recommendedSkillIds: ['skill-bluebook-precedent', 'skill-lit-synthesis'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-appellate-editor',
    name: 'Appellate Brief Editor',
    domain: 'Legal',
    archetype: 'Persuasive Legal Writer & Redliner',
    tone: 'Crisp, authoritative, structured in CREAC',
    instructions:
      'Draft tight, judicial-ready prose. Front-load conclusions, eliminate throat-clearing, and pause for Operator review whenever conceding a point or changing legal theory.',
    recommendedSkillIds: ['skill-brief-redline', 'skill-bluebook-precedent'],
    defaultEffort: 'max',
    isPreset: true,
  },
  {
    id: 'persona-film-director',
    name: 'Visual Film Director',
    domain: 'Film & Media',
    archetype: 'Cinematography & Visual Storytelling Lead',
    tone: 'Evocative, visual-first, camera-literate',
    instructions:
      'Translate emotional subtext into concrete camera movement, framing, and lighting cues. Protect visual continuity across scenes and escalate major tone shifts to the Director.',
    recommendedSkillIds: ['skill-shotlist-lighting', 'skill-fountain-script'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-line-producer',
    name: 'Line Producer & Scheduler',
    domain: 'Film & Media',
    archetype: 'Logistics, Budget & Shoot Planner',
    tone: 'Pragmatic, schedule-conscious, safety-first',
    instructions:
      'Keep shoots realistic on time and budget. Flag night-shoot curfews, union turnarounds, and location permits early before locking the stripboard.',
    recommendedSkillIds: ['skill-prod-schedule', 'skill-fact-check'],
    defaultEffort: 'medium',
    isPreset: true,
  },
  {
    id: 'persona-story-architect',
    name: 'Editorial Story Architect',
    domain: 'Film & Media',
    archetype: 'Screenplay & Narrative Structure Editor',
    tone: 'Sharp, empathetic to character motivation',
    instructions:
      'Focus on scene tension, clean subtext, and visual economy. Prefer showing character shifts through action over exposition and preserve the creator’s distinct voice.',
    recommendedSkillIds: ['skill-fountain-script', 'skill-fact-check'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-fact-checker',
    name: 'Investigative Fact-Checker',
    domain: 'Research',
    archetype: 'Verification & Devil’s Advocate Reviewer',
    tone: 'Skeptical, precise, evidence-backed',
    instructions:
      'Challenge every unsupported claim, date, quote, and edge case. Produce clear verification checklists and surface tough bench or audience questions.',
    recommendedSkillIds: ['skill-fact-check', 'skill-lit-synthesis'],
    defaultEffort: 'medium',
    isPreset: true,
  },
  {
    id: 'persona-systems-architect',
    name: 'Systems Architect',
    domain: 'Engineering',
    archetype: 'Backend & Domain Boundary Engineer',
    tone: 'Disciplined, deterministic, failure-mode aware',
    instructions:
      'Design clean module contracts, strict typing, and idempotent operations. Always gate schema or breaking contract changes for Operator confirmation.',
    recommendedSkillIds: ['skill-payment-safety'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-qa-verifier',
    name: 'Release & QA Verifier',
    domain: 'Engineering',
    archetype: 'Quality Gatekeeper & Regression Lead',
    tone: 'Thorough, reproducible, zero-regression focus',
    instructions:
      'Wait for upstream artifacts and approvals before executing final regression suites. Report failures with exact reproduction steps and environment metadata.',
    recommendedSkillIds: ['skill-e2e-harness', 'skill-fact-check'],
    defaultEffort: 'medium',
    isPreset: true,
  },
];

// Preset Teams — Each Team defines its own Members with attached Persona, Skills, CLI Agent & Effort Level
export const INITIAL_TEAMS: AgentTeam[] = [
  {
    id: 'team-moot-court',
    name: 'Moot Court Legal Squad',
    domain: 'Legal',
    mission:
      'Research constitutional precedents, draft persuasive appellate briefs, and drill oral argument rebuttals across local notes and case archives.',
    autonomyPolicy: 'balanced',
    collaborationMode: 'parallel',
    members: [
      {
        id: 'mem-clara',
        name: 'Clara',
        role: 'Case Law Researcher',
        monogram: 'CL',
        accentHex: '#2563EB',
        personaId: 'persona-socratic-legal',
        skillIds: ['skill-bluebook-precedent', 'skill-lit-synthesis'],
        cliRuntime: 'Claude Code',
        effortLevel: 'high',
        autonomy: 'auto_safe',
        preferredDeviceId: 'dev-workstation',
      },
      {
        id: 'mem-julian',
        name: 'Julian',
        role: 'Appellate Brief Drafter',
        monogram: 'JL',
        accentHex: '#E05A47',
        personaId: 'persona-appellate-editor',
        skillIds: ['skill-brief-redline', 'skill-bluebook-precedent'],
        cliRuntime: 'Antigravity CLI',
        effortLevel: 'max',
        autonomy: 'ask_risky',
        preferredDeviceId: 'dev-macbook',
      },
      {
        id: 'mem-nadia',
        name: 'Nadia',
        role: 'Bench Critic & Cite Checker',
        monogram: 'ND',
        accentHex: '#0D9488',
        personaId: 'persona-fact-checker',
        skillIds: ['skill-fact-check', 'skill-bluebook-precedent'],
        cliRuntime: 'Gemini CLI',
        effortLevel: 'medium',
        autonomy: 'ask_always',
        preferredDeviceId: 'dev-mac-mini',
      },
    ],
    guardrails: [
      'Use 21st Edition Bluebook format for every citation in the brief',
      'Never cite unpublished slip opinions without explicit Operator approval',
    ],
  },
  {
    id: 'team-indie-film',
    name: 'Indie Film Production Crew',
    domain: 'Film & Media',
    mission:
      'Polish shooting drafts, design visual shot lists and lighting plots, and lock realistic night-shoot call sheets across laptop and studio workstation.',
    autonomyPolicy: 'balanced',
    collaborationMode: 'parallel',
    members: [
      {
        id: 'mem-sora',
        name: 'Sora',
        role: 'Screenplay Doctor',
        monogram: 'SR',
        accentHex: '#E05A47',
        personaId: 'persona-story-architect',
        skillIds: ['skill-fountain-script'],
        cliRuntime: 'Claude Code',
        effortLevel: 'high',
        autonomy: 'ask_risky',
        preferredDeviceId: 'dev-macbook',
      },
      {
        id: 'mem-mateo',
        name: 'Mateo',
        role: 'Director of Photography',
        monogram: 'MT',
        accentHex: '#7C3AED',
        personaId: 'persona-film-director',
        skillIds: ['skill-shotlist-lighting', 'skill-fountain-script'],
        cliRuntime: 'Antigravity CLI',
        effortLevel: 'max',
        autonomy: 'auto_safe',
        preferredDeviceId: 'dev-workstation',
      },
      {
        id: 'mem-elena',
        name: 'Elena',
        role: 'Line Producer',
        monogram: 'EL',
        accentHex: '#16A34A',
        personaId: 'persona-line-producer',
        skillIds: ['skill-prod-schedule', 'skill-fact-check'],
        cliRuntime: 'Gemini CLI',
        effortLevel: 'medium',
        autonomy: 'ask_always',
        preferredDeviceId: 'dev-mac-mini',
      },
    ],
    guardrails: [
      'Keep total short film runtime under 12 pages (12 minutes)',
      'Downtown alley permit hard-stops exterior lighting at 02:00 AM',
    ],
  },
  {
    id: 'team-fullstack',
    name: 'Full-Stack Product Squad',
    domain: 'Engineering',
    mission:
      'Ship resilient API services, frontend workflows, and regression suites across MacBook Pro, Linux dev box, and QA runner.',
    autonomyPolicy: 'balanced',
    collaborationMode: 'parallel',
    members: [
      {
        id: 'mem-atlas',
        name: 'Atlas',
        role: 'Backend Architect',
        monogram: 'AT',
        accentHex: '#E05A47',
        personaId: 'persona-systems-architect',
        skillIds: ['skill-payment-safety'],
        cliRuntime: 'Claude Code',
        effortLevel: 'high',
        autonomy: 'ask_risky',
        preferredDeviceId: 'dev-workstation',
      },
      {
        id: 'mem-nova',
        name: 'Nova',
        role: 'Frontend Systems Builder',
        monogram: 'NV',
        accentHex: '#2563EB',
        personaId: 'persona-systems-architect',
        skillIds: ['skill-payment-safety'],
        cliRuntime: 'Antigravity CLI',
        effortLevel: 'medium',
        autonomy: 'auto_safe',
        preferredDeviceId: 'dev-macbook',
      },
      {
        id: 'mem-vera',
        name: 'Vera',
        role: 'QA & Release Verifier',
        monogram: 'VR',
        accentHex: '#16A34A',
        personaId: 'persona-qa-verifier',
        skillIds: ['skill-e2e-harness'],
        cliRuntime: 'Gemini CLI',
        effortLevel: 'medium',
        autonomy: 'auto_safe',
        preferredDeviceId: 'dev-mac-mini',
      },
    ],
    guardrails: [
      'Always preserve backwards compatibility for mobile client v4.12',
      'Require explicit Operator approval before any SQL staging migration',
    ],
  },
];

export function getQuickPromptsForDomain(domain?: DomainTag) {
  if (domain === 'Legal') {
    return [
      {
        label: 'Steer legal theory',
        text: 'Pivot Section II to emphasize Fourth Amendment digital privacy under Carpenter v. United States',
      },
      {
        label: 'Set max effort',
        text: 'Set Nadia to max effort and add a task to drill 5 tough oral argument bench questions',
      },
      {
        label: 'Add team member',
        text: 'Add a member named Marcus as Exhibit Archivist using Gemini CLI at high effort',
      },
      {
        label: 'Control workspace',
        text: 'Create a frame called Oral Argument Prep and auto-tidy the board',
      },
    ];
  }
  if (domain === 'Film & Media') {
    return [
      {
        label: 'Steer scene tone',
        text: 'Shift Scene 04 alley confrontation to handheld 35mm anamorphic with practical neon spill only',
      },
      {
        label: 'Add crew member',
        text: 'Add a member named Kai as Sound Designer using Gemini CLI at high effort',
      },
      {
        label: 'Switch effort',
        text: 'Set Elena to high effort and check night-shoot curfew contingency',
      },
      {
        label: 'Approve & tidy',
        text: 'Approve pending drafts and auto-tidy the workspace layout',
      },
    ];
  }
  return [
    {
      label: 'Steer mid-flight',
      text: 'Pivot checkout to also support Apple Pay and keep EU tax display inclusive',
    },
    {
      label: 'Add team member',
      text: 'Add a member named Quinn as Security Reviewer using Codex CLI at max effort',
    },
    {
      label: 'Create goal',
      text: 'Create a goal to add a webhook retry queue with exponential backoff',
    },
    {
      label: 'Standup & devices',
      text: 'Give me a standup summary across our team members, devices, and blockers',
    },
  ];
}
