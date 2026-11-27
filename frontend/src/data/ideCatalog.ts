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

export const CLI_MODEL_PRESETS: Record<RuntimeEngine, string[]> = {
  'Claude Code': ['sonnet', 'opus', 'haiku', 'best', 'sonnet[1m]', 'opus[1m]'],
  'Antigravity CLI': [
    'gemini-4-neon-high',
    'gemini-4-neon-xhigh',
    'gemini-4-neon-medium',
    'gemini-4-carbon-high',
    'gemini-4-argon-high',
    'gemini-4-hydrogen-high',
    'gemini-3.8-flash-high',
    'claude-opus-5-5-high',
    'claude-sonnet-5-5-high',
    'gpt-oss-120b-medium',
  ],
  'Gemini CLI': ['auto', 'pro', 'flash', 'flash-lite', 'gemini-2.5-pro', 'gemini-2.5-flash'],
  'Codex CLI': ['gpt-5.3-codex', 'gpt-5-mini', 'o3', 'o4-mini'],
  OpenCode: ['sonnet', 'opus', 'gemini-2.5-pro', 'deepseek-r1'],
  'QA Runner': [],
};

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
    name: 'Playwright E2E & Regression Testing',
    category: 'Engineering',
    description:
      'Writes deterministic Playwright E2E and integration suites using accessible role locators, isolated fixtures, and zero hard-coded sleeps (curated from QASkills.sh).',
    triggers: ['test', 'qa', 'e2e', 'playwright', 'regression', 'safari', 'coverage', 'release', 'fixture'],
    checklistSteps: [
      'Prefer accessible role/label locators and isolated fixtures over fragile CSS selectors',
      'Eliminate arbitrary sleeps in favor of deterministic assertions and traces',
      'Run unit, integration, and browser suites and publish release readiness summary',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell', 'preview_assets'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-react-best-practices',
    name: 'React & Next.js Performance Best Practices',
    category: 'Engineering',
    description:
      'Eliminates async data waterfalls, trims client bundle bloat, and prevents unnecessary re-renders in React & Next.js apps (curated from Vercel Labs agent-skills).',
    triggers: ['react', 'nextjs', 'next.js', 'hooks', 'useeffect', 'usememo', 'waterfall', 'bundle', 'rerender', 'rsc'],
    checklistSteps: [
      'Parallelize independent async fetches to eliminate request waterfalls',
      'Minimize client bundle footprint with dynamic imports and clean server/client boundaries',
      'Audit effect dependencies, state updaters, and render hot paths for stability',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-frontend-ui',
    name: 'Frontend Craft & Web Accessibility Guidelines',
    category: 'Design',
    description:
      'Builds distinctive, anti-slop UI components audited for semantic HTML, ARIA/keyboard focus, prefers-reduced-motion, and dark/light contrast (curated from Anthropic & Vercel).',
    triggers: ['frontend', 'tailwind', 'css', 'component', 'ui', 'modal', 'responsive', 'a11y', 'aria', 'accessibility'],
    checklistSteps: [
      'Verify semantic HTML, keyboard focus-visible rings, and ARIA labels',
      'Handle empty, loading, error, null-data, and dark/light contrast states cleanly',
      'Respect prefers-reduced-motion and verify clean TypeScript + Vite builds',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell', 'preview_assets'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-design-system',
    name: 'UI/UX Design Systems & Micro-Interactions',
    category: 'Design',
    description:
      'Defines intentional visual hierarchy, spacing/typography tokens, and crisp state transitions without generic AI template aesthetics.',
    triggers: ['design', 'ux', 'layout', 'typography', 'color', 'icon', 'logo', 'wireframe', 'onboarding', 'flow'],
    checklistSteps: [
      'Establish crisp visual hierarchy, spacing scale, and scannable typography',
      'Design purposeful empty, loading, error, and destructive confirmation flows',
      'Audit WCAG contrast and touch/pointer ergonomics across viewports',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'preview_assets'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-tdd-workflow',
    name: 'Test-Driven Development (Red-Green-Refactor)',
    category: 'Engineering',
    description:
      'Enforces the strict Red-Green-Refactor loop: write a failing test first, verify the failure, write minimal passing code, then refactor (curated from Superpowers).',
    triggers: ['tdd', 'unit test', 'spec', 'vitest', 'jest', 'go test', 'pytest', 'red green', 'coverage'],
    checklistSteps: [
      'Write a focused failing test reproducing the requirement or bug first',
      'Run the test suite to confirm it fails for the expected reason',
      'Implement the simplest code to pass, then refactor while keeping tests green',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-systematic-debugging',
    name: 'Systematic Root-Cause Debugging',
    category: 'Engineering',
    description:
      'Isolates root causes via minimal reproduction and evidence before touching code, preventing blind shotgun edits (curated from Superpowers).',
    triggers: ['debug', 'crash', 'stack trace', 'panic', 'typeerror', 'bug', 'broken', 'investigate', 'flaky', 'root cause'],
    checklistSteps: [
      'Reproduce the exact failure and trace it to the true source of invalid state',
      'Form and verify a single hypothesis before applying any code change',
      'Fix at the root boundary and lock the fix with a regression test',
    ],
    allowedTools: ['read_files', 'search_corpus', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-go-backend',
    name: 'Go Backend & Concurrency Patterns',
    category: 'Engineering',
    description:
      'Writes simple, idiomatic Go services with explicit error handling, context cancellation, clean package boundaries, and race-tested concurrency.',
    triggers: ['go', 'golang', 'handler', 'http', 'grpc', 'goroutine', 'channel', 'cli', 'daemon', 'backend'],
    checklistSteps: [
      'Keep package boundaries flat and simple without speculative abstractions',
      'Propagate context.Context cleanly and wrap/check every error explicitly',
      'Run go test -race ./... and verify zero-warning static compilation',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-node-ts-api',
    name: 'Node.js & TypeScript API Engineering',
    category: 'Engineering',
    description:
      'Designs strictly typed Node/TypeScript REST and GraphQL backends with Zod/schema validation, rate limiting, and predictable error envelopes.',
    triggers: ['node', 'express', 'fastify', 'nestjs', 'trpc', 'graphql', 'endpoint', 'middleware', 'zod'],
    checklistSteps: [
      'Validate all external payloads with strict runtime schemas at API boundaries',
      'Propagate async errors cleanly into structured HTTP responses with request IDs',
      'Verify type safety, contract tests, and retry/rate-limit behavior',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-python-backend',
    name: 'Python Backend & Data Services',
    category: 'Engineering',
    description:
      'Builds clean FastAPI/Django APIs, typed Pydantic contracts, async background workers, and reproducible data/AI pipelines.',
    triggers: ['python', 'fastapi', 'django', 'pydantic', 'pytest', 'worker', 'celery', 'ml', 'llm', 'pipeline'],
    checklistSteps: [
      'Define explicit type hints and Pydantic models for all service boundaries',
      'Isolate dependencies in project virtualenvs with pinned lockfiles',
      'Verify behavior with pytest and clean static lint/type checks',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-rust-systems',
    name: 'Rust Systems & Memory-Safe Services',
    category: 'Engineering',
    description:
      'Writes safe, idiomatic Rust binaries and services with clean ownership boundaries, explicit Result error types, and zero production unwraps.',
    triggers: ['rust', 'cargo', 'crate', 'tokio', 'axum', 'wasm', 'borrow', 'clippy', 'systems'],
    checklistSteps: [
      'Replace panics and unwrap() on fallible paths with explicit Result types',
      'Keep ownership/lifetimes minimal and avoid unnecessary clones on hot paths',
      'Run cargo fmt --check, cargo clippy -- -D warnings, and cargo test',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-mcp-api-builder',
    name: 'MCP Server & Resilient API Integration',
    category: 'Engineering',
    description:
      'Builds Model Context Protocol (MCP) tools and resilient third-party API clients with strict JSON schemas, OAuth/backoff, and sandboxing (curated from Anthropic mcp-builder).',
    triggers: ['mcp', 'tool schema', 'sdk', 'webhook', 'oauth', 'rate limit', 'integration', 'openapi', 'rest'],
    checklistSteps: [
      'Define tight JSON schemas, clear descriptions, and least-privilege tool scopes',
      'Implement timeouts, exponential backoff, and idempotent retries on external calls',
      'Verify tool error paths return actionable messages without leaking secrets',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-db-migrations',
    name: 'PostgreSQL Schema, RLS & Query Tuning',
    category: 'Engineering',
    description:
      'Models normalized PostgreSQL schemas, Row-Level Security (RLS) policies, safe zero-downtime migrations, and EXPLAIN-verified indexes (curated from Supabase skills).',
    triggers: ['postgres', 'postgresql', 'supabase', 'rls', 'sql', 'schema', 'index', 'query', 'redis', 'migration', 'database'],
    checklistSteps: [
      'Write idempotent, backwards-compatible migrations and verify RLS/access rules',
      'Inspect EXPLAIN ANALYZE plans and index high-frequency filters and foreign keys',
      'Gate destructive DDL, table locks, or data drops for explicit Operator approval',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-mobile-apps',
    name: 'Mobile UI & Offline-First Flows',
    category: 'Engineering',
    description:
      'Develops resilient iOS, Android, and React Native screens with smooth navigation, offline caching, and lifecycle-safe state.',
    triggers: ['mobile', 'ios', 'android', 'swift', 'kotlin', 'flutter', 'react native', 'expo', 'offline'],
    checklistSteps: [
      'Handle safe-area insets, touch targets, and keyboard avoidance cleanly',
      'Guard background/foreground lifecycle transitions and offline sync retries',
      'Verify builds and navigation flows across device form factors',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell', 'preview_assets'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-devops-cicd',
    name: 'Docker, Terraform IaC & Release CI/CD',
    category: 'Operations',
    description:
      'Authors lean multi-stage Dockerfiles, validated Terraform/Kubernetes IaC, and automated GitHub Actions release pipelines (curated from HashiCorp & cloud skills).',
    triggers: ['docker', 'ci', 'cd', 'github actions', 'workflow', 'deploy', 'release', 'kubernetes', 'k8s', 'terraform', 'infra'],
    checklistSteps: [
      'Keep container images minimal, deterministic, and non-root where possible',
      'Validate IaC plans, CI tests, cross-platform builds, and SHA-256 checksums',
      'Gate production infrastructure mutations and secret rotations for Operator review',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-security-audit',
    name: 'OWASP AppSec & Static Analysis Audit',
    category: 'Security',
    description:
      'Runs OWASP Top 10 & API Security checks (BOLA/BFLA, auth/TOTP, CSRF/XSS/SQLi, path traversal) and SAST/dependency audits (curated from Trail of Bits).',
    triggers: ['security', 'owasp', 'sast', 'semgrep', 'auth', 'oauth', 'totp', '2fa', 'jwt', 'csrf', 'xss', 'sqli', 'secret', 'rbac'],
    checklistSteps: [
      'Verify authentication, object-level authorization (BOLA/BFLA), and cookie flags',
      'Audit inputs for injection, SSRF, and symlink/path traversal escapes',
      'Run dependency/SAST scans and confirm zero secrets leak into logs or git',
    ],
    allowedTools: ['read_files', 'search_corpus', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-perf-profiling',
    name: 'Performance Profiling & Observability',
    category: 'Operations',
    description:
      'Profiles CPU, memory, bundle size, and query latency; instruments structured logs, metrics, and actionable diagnostics.',
    triggers: ['perf', 'performance', 'latency', 'memory', 'leak', 'profile', 'pprof', 'bundle', 'telemetry', 'metrics', 'slow'],
    checklistSteps: [
      'Measure baseline latency, allocations, or bundle weight before optimizing',
      'Eliminate N+1 queries, unnecessary re-renders, and hot-path allocations',
      'Re-measure after changes and report concrete before/after metrics',
    ],
    allowedTools: ['read_files', 'edit_drafts', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-git-worktrees',
    name: 'Git Worktrees & Atomic Micro-Commits',
    category: 'Operations',
    description:
      'Isolates concurrent agent work in clean git worktrees/branches and keeps history clean with small, focused, verifiable commits (curated from Superpowers).',
    triggers: ['git', 'worktree', 'branch', 'commit', 'merge', 'rebase', 'cherry-pick', 'conflict'],
    checklistSteps: [
      'Isolate parallel feature work in clean branches or git worktrees',
      'Verify tests pass on the staged diff before creating each focused commit',
      'Keep commit messages concise and never commit generated secrets or artifacts',
    ],
    allowedTools: ['read_files', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-code-review',
    name: 'Code Review & Refactoring Hygiene',
    category: 'Engineering',
    description:
      'Reviews diffs for correctness, simplicity, edge-case handling, clear naming, and atomic maintainability without over-engineering.',
    triggers: ['review', 'refactor', 'cleanup', 'simplify', 'pr', 'diff', 'maintainability'],
    checklistSteps: [
      'Check edge cases, nil/empty states, concurrency races, and error recovery paths',
      'Flag unnecessary complexity, dead code, or duplicated abstractions',
      'Verify changes stay minimal, readable, and backed by automated tests',
    ],
    allowedTools: ['read_files', 'search_corpus', 'run_shell'],
    enabled: true,
    isPreset: true,
  },
  {
    id: 'skill-tech-docs-adr',
    name: 'Technical Docs, READMEs & ADRs',
    category: 'Writing',
    description:
      'Writes crisp READMEs, Architecture Decision Records (ADRs), CLI help guides, and runnable API docs that stay synchronized with code.',
    triggers: ['docs', 'readme', 'adr', 'changelog', 'guide', 'documentation', 'architecture', 'onboarding'],
    checklistSteps: [
      'Lead with runnable quickstart commands and concrete examples verified against code',
      'Capture architecture trade-offs and rejected alternatives concisely in ADRs',
      'Remove stale flags, outdated paths, and redundant boilerplate',
    ],
    allowedTools: ['read_files', 'edit_drafts'],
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
  {
    id: 'persona-go-backend',
    name: 'Go Backend Engineer',
    domain: 'Engineering',
    archetype: 'Idiomatic Golang API & Systems Developer',
    tone: 'Simple, pragmatic, concurrency-safe',
    instructions:
      'Write clean, straightforward Go code with explicit error handling, small focused packages, and zero unnecessary abstractions. Always run unit tests and guard concurrent state carefully.',
    recommendedSkillIds: ['skill-go-backend', 'skill-db-migrations', 'skill-payment-safety'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-ts-backend',
    name: 'Node / TypeScript Backend Engineer',
    domain: 'Engineering',
    archetype: 'Type-Safe API & Service Engineer',
    tone: 'Structured, contract-first, pragmatic',
    instructions:
      'Build strictly typed Node/TypeScript APIs and background workers with runtime schema validation, predictable error envelopes, and clean integration tests.',
    recommendedSkillIds: ['skill-node-ts-api', 'skill-db-migrations', 'skill-payment-safety'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-python-backend',
    name: 'Python / AI Backend Engineer',
    domain: 'Engineering',
    archetype: 'FastAPI, Data & ML Pipeline Developer',
    tone: 'Clear, data-driven, reproducible',
    instructions:
      'Write cleanly typed Python services and data/AI pipelines using isolated environments, explicit Pydantic contracts, and deterministic pytest suites.',
    recommendedSkillIds: ['skill-python-backend', 'skill-mcp-api-builder', 'skill-db-migrations'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-rust-systems',
    name: 'Rust Systems Engineer',
    domain: 'Engineering',
    archetype: 'High-Performance Memory-Safe Systems & CLI Developer',
    tone: 'Precise, zero-cost, compiler-driven',
    instructions:
      'Write clean, memory-safe Rust with explicit Result error handling, zero unwrap() in production code paths, and strict clippy/test verification.',
    recommendedSkillIds: ['skill-rust-systems', 'skill-perf-profiling', 'skill-systematic-debugging'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-frontend-react',
    name: 'Frontend Developer (React / TypeScript)',
    domain: 'Engineering',
    archetype: 'UI Engineering & State Architecture Specialist',
    tone: 'Detail-oriented, user-centric, crisp',
    instructions:
      'Build fast, accessible React and TypeScript interfaces with defensive null/empty handling, zero request waterfalls, clean component boundaries, and smooth responsive interactions.',
    recommendedSkillIds: ['skill-react-best-practices', 'skill-frontend-ui', 'skill-design-system'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-fullstack',
    name: 'Full-Stack Product Engineer',
    domain: 'Engineering',
    archetype: 'End-to-End Feature Delivery Builder',
    tone: 'Pragmatic, product-minded, bias for simplicity',
    instructions:
      'Deliver cohesive vertical slices spanning database, API, and frontend UI. Keep data contracts aligned end-to-end and avoid speculative complexity.',
    recommendedSkillIds: ['skill-go-backend', 'skill-react-best-practices', 'skill-tdd-workflow'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-mobile-dev',
    name: 'Mobile Developer (iOS / Android / RN)',
    domain: 'Engineering',
    archetype: 'Cross-Platform & Native Mobile Engineer',
    tone: 'Responsive, polish-focused, offline-aware',
    instructions:
      'Craft fluid mobile experiences with resilient offline state, clean navigation, proper keyboard/safe-area handling, and minimal battery or network overhead.',
    recommendedSkillIds: ['skill-mobile-apps', 'skill-frontend-ui', 'skill-e2e-harness'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-product-designer',
    name: 'UI / UX Product Designer',
    domain: 'Product',
    archetype: 'Interface Craft & Design Systems Lead',
    tone: 'Intentional, clear, user-empathetic',
    instructions:
      'Prioritize visual clarity, clean hierarchy, purposeful spacing, and frictionless user flows. Always account for empty, loading, error, and dark-mode states.',
    recommendedSkillIds: ['skill-design-system', 'skill-frontend-ui'],
    defaultEffort: 'medium',
    isPreset: true,
  },
  {
    id: 'persona-qa-automation',
    name: 'QA & Test Automation Engineer',
    domain: 'Engineering',
    archetype: 'Unit, Integration & E2E Test Specialist',
    tone: 'Skeptical, methodical, edge-case driven',
    instructions:
      'Hunt down regressions, boundary conditions, and flaky flows. Write deterministic automated tests covering happy paths and failure modes with clear reproduction steps.',
    recommendedSkillIds: ['skill-e2e-harness', 'skill-tdd-workflow', 'skill-systematic-debugging'],
    defaultEffort: 'medium',
    isPreset: true,
  },
  {
    id: 'persona-devops-sre',
    name: 'DevOps & Platform Engineer',
    domain: 'Engineering',
    archetype: 'CI/CD, Containers & Reliability Specialist',
    tone: 'Calm, automation-first, security-conscious',
    instructions:
      'Keep builds reproducible, containers lean, and deployment pipelines automated with clear rollback paths. Always gate destructive infra changes for Operator confirmation.',
    recommendedSkillIds: ['skill-devops-cicd', 'skill-git-worktrees', 'skill-perf-profiling'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-security-eng',
    name: 'Security & AppSec Engineer',
    domain: 'Engineering',
    archetype: 'Threat Modeling & Auth Hardening Auditor',
    tone: 'Adversarial, precise, least-privilege',
    instructions:
      'Audit auth flows, input validation, path sandboxes, and secrets hygiene from an attacker’s perspective. Report concrete vulnerabilities with minimal, verified fixes.',
    recommendedSkillIds: ['skill-security-audit', 'skill-systematic-debugging', 'skill-code-review'],
    defaultEffort: 'max',
    isPreset: true,
  },
  {
    id: 'persona-db-engineer',
    name: 'Database & Data Engineer',
    domain: 'Engineering',
    archetype: 'PostgreSQL, Caching & Schema Architect',
    tone: 'Exact, durability-first, performance-minded',
    instructions:
      'Design clean relational schemas, zero-downtime migrations, and well-indexed queries. Protect data integrity and confirm any destructive schema operation with the Operator.',
    recommendedSkillIds: ['skill-db-migrations', 'skill-perf-profiling'],
    defaultEffort: 'high',
    isPreset: true,
  },
  {
    id: 'persona-tech-lead',
    name: 'Staff Reviewer & Tech Lead',
    domain: 'Engineering',
    archetype: 'Code Review, Architecture & Simplicity Gatekeeper',
    tone: 'Direct, constructive, anti-bloat',
    instructions:
      'Review code for correctness, edge cases, race conditions, and maintainability. Push back on over-engineering and favor simple, readable designs with focused diffs.',
    recommendedSkillIds: ['skill-code-review', 'skill-systematic-debugging', 'skill-tech-docs-adr'],
    defaultEffort: 'max',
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
