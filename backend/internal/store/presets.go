package store

import (
	"fmt"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
)

func DefaultDevices() []domain.ClientDevice {
	return []domain.ClientDevice{
		{
			ID:            "dev-macbook",
			Name:          "MacBook Pro M4",
			Hostname:      "studio-mbp.local",
			OS:            "macOS",
			Status:        "online",
			Location:      "Primary Laptop",
			InstalledClis: []string{"Claude Code", "Antigravity CLI", "Gemini CLI"},
			LastSeen:      "Connected now",
			Directories: []domain.DeviceDirectory{
				{ID: "dir-moot-court", Path: "~/law-school/constitutional-moot", RepoName: "constitutional-moot", Branch: "draft/appellee-brief-v3", Stack: "Legal Briefs · Markdown · Bluebook"},
				{ID: "dir-neon-rain", Path: "~/films/neon-rain-short", RepoName: "neon-rain-short", Branch: "shooting-draft-rev2", Stack: "Fountain Script · Shot Lists · Storyboards"},
				{ID: "dir-checkout-web", Path: "~/dev/checkout-web", RepoName: "checkout-web", Branch: "feat/checkout-v2-ledger", Stack: "React · TypeScript · Tailwind"},
			},
		},
		{
			ID:            "dev-workstation",
			Name:          "Studio Workstation",
			Hostname:      "workstation-01.tailnet",
			OS:            "Linux",
			Status:        "online",
			Location:      "Home Desk · Tailscale",
			InstalledClis: []string{"Claude Code", "Codex CLI", "Gemini CLI", "OpenCode"},
			LastSeen:      "Connected now",
			Directories: []domain.DeviceDirectory{
				{ID: "dir-scotus-archive", Path: "/srv/archives/scotus-precedents", RepoName: "scotus-precedents", Branch: "2025-term-corpus", Stack: "Case Law PDFs · Westlaw Exports · Notes"},
				{ID: "dir-lookbook-assets", Path: "/srv/studio/neon-rain-lookbook", RepoName: "neon-rain-lookbook", Branch: "color-script-v1", Stack: "Lighting Refs · Call Sheets · Budget CSV"},
				{ID: "dir-commerce-api", Path: "/srv/repos/commerce-api", RepoName: "commerce-api", Branch: "feat/checkout-v2-ledger", Stack: "Go · PostgreSQL · REST"},
			},
		},
		{
			ID:            "dev-mac-mini",
			Name:          "Mac Mini Runner",
			Hostname:      "mini-node.home.lan",
			OS:            "macOS",
			Status:        "online",
			Location:      "Always-On Background Node",
			InstalledClis: []string{"Antigravity CLI", "Gemini CLI", "QA Runner"},
			LastSeen:      "Connected now",
			Directories: []domain.DeviceDirectory{
				{ID: "dir-citation-check", Path: "~/runners/citation-verifier", RepoName: "citation-verifier", Branch: "bluebook-21st", Stack: "Citation Checks · Exhibit Index"},
				{ID: "dir-e2e-suite", Path: "~/runners/e2e-playwright", RepoName: "e2e-playwright", Branch: "main", Stack: "Playwright · Safari · Chrome"},
			},
		},
	}
}

func DefaultSkills() []domain.Skill {
	skills := []domain.Skill{
		{
			ID: "skill-bluebook-precedent", Name: "Bluebook Citation & Precedent Audit", Category: "Legal",
			Description:    "Extracts binding holdings, distinguishes adverse circuit splits, and formats citations to 21st Edition Bluebook rules.",
			Triggers:       []string{"case", "precedent", "brief", "amendment", "citation", "bluebook", "court", "statute", "holding"},
			ChecklistSteps: []string{"Cross-check binding Supreme Court & circuit holdings in mounted corpus", "Flag overruled or distinguished citations before drafting", "Verify pin cites and 21st Edition Bluebook formatting"},
			AllowedTools:   []string{"read_files", "search_corpus", "edit_drafts"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-brief-redline", Name: "Appellate Brief & Counterargument Redlining", Category: "Legal",
			Description:    "Structures IRAC/CREAC arguments, sharpens topic sentences, and stress-tests weaknesses against opposing counsel.",
			Triggers:       []string{"redline", "argument", "counterargument", "oral", "appellee", "motion", "clause", "contract"},
			ChecklistSteps: []string{"Map CREAC structure and standard of review for each issue", "Draft targeted rebuttal to opposing counsel strongest precedent", "Produce tracked redline revisions for Operator review"},
			AllowedTools:   []string{"read_files", "edit_drafts"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-fountain-script", Name: "Fountain Screenplay & Beat Sheet", Category: "Film & Media",
			Description:    "Edits Fountain screenplays, tightens dialogue pacing, and aligns scene turns with three-act emotional beats.",
			Triggers:       []string{"script", "scene", "dialogue", "act", "beat", "screenplay", "character", "fountain", "monologue"},
			ChecklistSteps: []string{"Audit scene objective, subtext, and page-to-minute pacing", "Tighten visual action lines for single-glance readability", "Stage revised Fountain scene pages for Director approval"},
			AllowedTools:   []string{"read_files", "edit_drafts"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-shotlist-lighting", Name: "Shot List, Lens & Lighting Breakdown", Category: "Film & Media",
			Description:    "Converts screenplay scenes into camera setups, focal length choices, blocking diagrams, and lighting mood notes.",
			Triggers:       []string{"shot", "camera", "lens", "lighting", "storyboard", "blocking", "rain", "neon", "cinematography"},
			ChecklistSteps: []string{"Break scene beats into master, coverage, and insert setups", "Specify lens focal lengths, camera movement, and key/fill ratios", "Verify continuity across adjacent night exterior setups"},
			AllowedTools:   []string{"read_files", "edit_drafts", "preview_assets"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-prod-schedule", Name: "Call Sheet, Budget & Stripboard Schedule", Category: "Film & Media",
			Description:    "Builds shooting day stripboards, calculates crew turnaround windows, and flags overtime or permit constraints.",
			Triggers:       []string{"budget", "schedule", "call sheet", "permit", "crew", "location", "shoot", "overtime"},
			ChecklistSteps: []string{"Group setups by location and lighting state to minimize company moves", "Check night-shoot permit curfew and crew turnaround rules", "Update contingency budget line items for weather or gear rentals"},
			AllowedTools:   []string{"read_files", "edit_drafts"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-lit-synthesis", Name: "Primary Source & Literature Synthesis", Category: "Research",
			Description:    "Synthesizes papers, interviews, or archival records into structured evidence matrices with traceable provenance.",
			Triggers:       []string{"research", "paper", "literature", "source", "study", "evidence", "thesis", "archive", "matrix"},
			ChecklistSteps: []string{"Catalog primary sources and extract verbatim key passages", "Compare conflicting methodologies across sources", "Publish annotated evidence matrix with file references"},
			AllowedTools:   []string{"read_files", "search_corpus", "edit_drafts"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-fact-check", Name: "Fact-Checking & Devil's Advocate Audit", Category: "Writing",
			Description:    "Stress-tests every factual claim, timeline date, and logical leap before publication or oral defense.",
			Triggers:       []string{"verify", "fact", "check", "audit", "timeline", "bench", "question", "continuity"},
			ChecklistSteps: []string{"Verify every date, quote, and statistic against source files", "Generate tough follow-up questions to expose weak assumptions", "Mark unverified claims for explicit Operator confirmation"},
			AllowedTools:   []string{"read_files", "search_corpus"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-payment-safety", Name: "API Contract & Payment Safety", Category: "Engineering",
			Description:    "Enforces integer minor-unit math, idempotency keys, typed API boundaries, and backwards-compatible migrations.",
			Triggers:       []string{"payment", "stripe", "checkout", "api", "webhook", "retry", "ledger", "sql", "migration"},
			ChecklistSteps: []string{"Validate minor-unit integer totals and typed request contracts", "Reserve idempotency key and retry-safe timeout fallback", "Confirm zero-downtime migration safety with Operator gate"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-e2e-harness", Name: "Playwright E2E & Regression Testing", Category: "Engineering",
			Description:    "Writes deterministic Playwright E2E and integration suites using accessible role locators, isolated fixtures, and zero hard-coded sleeps (curated from QASkills.sh).",
			Triggers:       []string{"test", "qa", "e2e", "playwright", "regression", "safari", "coverage", "release", "fixture"},
			ChecklistSteps: []string{"Prefer accessible role/label locators and isolated fixtures over fragile CSS selectors", "Eliminate arbitrary sleeps in favor of deterministic assertions and traces", "Run unit, integration, and browser suites and publish release readiness summary"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell", "preview_assets"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-react-best-practices", Name: "React & Next.js Performance Best Practices", Category: "Engineering",
			Description:    "Eliminates async data waterfalls, trims client bundle bloat, and prevents unnecessary re-renders in React & Next.js apps (curated from Vercel Labs agent-skills).",
			Triggers:       []string{"react", "nextjs", "next.js", "hooks", "useeffect", "usememo", "waterfall", "bundle", "rerender", "rsc"},
			ChecklistSteps: []string{"Parallelize independent async fetches to eliminate request waterfalls", "Minimize client bundle footprint with dynamic imports and clean server/client boundaries", "Audit effect dependencies, state updaters, and render hot paths for stability"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-frontend-ui", Name: "Frontend Craft & Web Accessibility Guidelines", Category: "Design",
			Description:    "Builds distinctive, anti-slop UI components audited for semantic HTML, ARIA/keyboard focus, prefers-reduced-motion, and dark/light contrast (curated from Anthropic & Vercel).",
			Triggers:       []string{"frontend", "tailwind", "css", "component", "ui", "modal", "responsive", "a11y", "aria", "accessibility"},
			ChecklistSteps: []string{"Verify semantic HTML, keyboard focus-visible rings, and ARIA labels", "Handle empty, loading, error, null-data, and dark/light contrast states cleanly", "Respect prefers-reduced-motion and verify clean TypeScript + Vite builds"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell", "preview_assets"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-design-system", Name: "UI/UX Design Systems & Micro-Interactions", Category: "Design",
			Description:    "Defines intentional visual hierarchy, spacing/typography tokens, and crisp state transitions without generic AI template aesthetics.",
			Triggers:       []string{"design", "ux", "layout", "typography", "color", "icon", "logo", "wireframe", "onboarding", "flow"},
			ChecklistSteps: []string{"Establish crisp visual hierarchy, spacing scale, and scannable typography", "Design purposeful empty, loading, error, and destructive confirmation flows", "Audit WCAG contrast and touch/pointer ergonomics across viewports"},
			AllowedTools:   []string{"read_files", "edit_drafts", "preview_assets"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-tdd-workflow", Name: "Test-Driven Development (Red-Green-Refactor)", Category: "Engineering",
			Description:    "Enforces the strict Red-Green-Refactor loop: write a failing test first, verify the failure, write minimal passing code, then refactor (curated from Superpowers).",
			Triggers:       []string{"tdd", "unit test", "spec", "vitest", "jest", "go test", "pytest", "red green", "coverage"},
			ChecklistSteps: []string{"Write a focused failing test reproducing the requirement or bug first", "Run the test suite to confirm it fails for the expected reason", "Implement the simplest code to pass, then refactor while keeping tests green"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-systematic-debugging", Name: "Systematic Root-Cause Debugging", Category: "Engineering",
			Description:    "Isolates root causes via minimal reproduction and evidence before touching code, preventing blind shotgun edits (curated from Superpowers).",
			Triggers:       []string{"debug", "crash", "stack trace", "panic", "typeerror", "bug", "broken", "investigate", "flaky", "root cause"},
			ChecklistSteps: []string{"Reproduce the exact failure and trace it to the true source of invalid state", "Form and verify a single hypothesis before applying any code change", "Fix at the root boundary and lock the fix with a regression test"},
			AllowedTools:   []string{"read_files", "search_corpus", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-go-backend", Name: "Go Backend & Concurrency Patterns", Category: "Engineering",
			Description:    "Writes simple, idiomatic Go services with explicit error handling, context cancellation, clean package boundaries, and race-tested concurrency.",
			Triggers:       []string{"go", "golang", "handler", "http", "grpc", "goroutine", "channel", "cli", "daemon", "backend"},
			ChecklistSteps: []string{"Keep package boundaries flat and simple without speculative abstractions", "Propagate context.Context cleanly and wrap/check every error explicitly", "Run go test -race ./... and verify zero-warning static compilation"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-node-ts-api", Name: "Node.js & TypeScript API Engineering", Category: "Engineering",
			Description:    "Designs strictly typed Node/TypeScript REST and GraphQL backends with Zod/schema validation, rate limiting, and predictable error envelopes.",
			Triggers:       []string{"node", "express", "fastify", "nestjs", "trpc", "graphql", "endpoint", "middleware", "zod"},
			ChecklistSteps: []string{"Validate all external payloads with strict runtime schemas at API boundaries", "Propagate async errors cleanly into structured HTTP responses with request IDs", "Verify type safety, contract tests, and retry/rate-limit behavior"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-python-backend", Name: "Python Backend & Data Services", Category: "Engineering",
			Description:    "Builds clean FastAPI/Django APIs, typed Pydantic contracts, async background workers, and reproducible data/AI pipelines.",
			Triggers:       []string{"python", "fastapi", "django", "pydantic", "pytest", "worker", "celery", "ml", "llm", "pipeline"},
			ChecklistSteps: []string{"Define explicit type hints and Pydantic models for all service boundaries", "Isolate dependencies in project virtualenvs with pinned lockfiles", "Verify behavior with pytest and clean static lint/type checks"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-rust-systems", Name: "Rust Systems & Memory-Safe Services", Category: "Engineering",
			Description:    "Writes safe, idiomatic Rust binaries and services with clean ownership boundaries, explicit Result error types, and zero production unwraps.",
			Triggers:       []string{"rust", "cargo", "crate", "tokio", "axum", "wasm", "borrow", "clippy", "systems"},
			ChecklistSteps: []string{"Replace panics and unwrap() on fallible paths with explicit Result types", "Keep ownership/lifetimes minimal and avoid unnecessary clones on hot paths", "Run cargo fmt --check, cargo clippy -- -D warnings, and cargo test"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-mcp-api-builder", Name: "MCP Server & Resilient API Integration", Category: "Engineering",
			Description:    "Builds Model Context Protocol (MCP) tools and resilient third-party API clients with strict JSON schemas, OAuth/backoff, and sandboxing (curated from Anthropic mcp-builder).",
			Triggers:       []string{"mcp", "tool schema", "sdk", "webhook", "oauth", "rate limit", "integration", "openapi", "rest"},
			ChecklistSteps: []string{"Define tight JSON schemas, clear descriptions, and least-privilege tool scopes", "Implement timeouts, exponential backoff, and idempotent retries on external calls", "Verify tool error paths return actionable messages without leaking secrets"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-db-migrations", Name: "PostgreSQL Schema, RLS & Query Tuning", Category: "Engineering",
			Description:    "Models normalized PostgreSQL schemas, Row-Level Security (RLS) policies, safe zero-downtime migrations, and EXPLAIN-verified indexes (curated from Supabase skills).",
			Triggers:       []string{"postgres", "postgresql", "supabase", "rls", "sql", "schema", "index", "query", "redis", "migration", "database"},
			ChecklistSteps: []string{"Write idempotent, backwards-compatible migrations and verify RLS/access rules", "Inspect EXPLAIN ANALYZE plans and index high-frequency filters and foreign keys", "Gate destructive DDL, table locks, or data drops for explicit Operator approval"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-mobile-apps", Name: "Mobile UI & Offline-First Flows", Category: "Engineering",
			Description:    "Develops resilient iOS, Android, and React Native screens with smooth navigation, offline caching, and lifecycle-safe state.",
			Triggers:       []string{"mobile", "ios", "android", "swift", "kotlin", "flutter", "react native", "expo", "offline"},
			ChecklistSteps: []string{"Handle safe-area insets, touch targets, and keyboard avoidance cleanly", "Guard background/foreground lifecycle transitions and offline sync retries", "Verify builds and navigation flows across device form factors"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell", "preview_assets"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-devops-cicd", Name: "Docker, Terraform IaC & Release CI/CD", Category: "Operations",
			Description:    "Authors lean multi-stage Dockerfiles, validated Terraform/Kubernetes IaC, and automated GitHub Actions release pipelines (curated from HashiCorp & cloud skills).",
			Triggers:       []string{"docker", "ci", "cd", "github actions", "workflow", "deploy", "release", "kubernetes", "k8s", "terraform", "infra"},
			ChecklistSteps: []string{"Keep container images minimal, deterministic, and non-root where possible", "Validate IaC plans, CI tests, cross-platform builds, and SHA-256 checksums", "Gate production infrastructure mutations and secret rotations for Operator review"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-security-audit", Name: "OWASP AppSec & Static Analysis Audit", Category: "Security",
			Description:    "Runs OWASP Top 10 & API Security checks (BOLA/BFLA, auth/TOTP, CSRF/XSS/SQLi, path traversal) and SAST/dependency audits (curated from Trail of Bits).",
			Triggers:       []string{"security", "owasp", "sast", "semgrep", "auth", "oauth", "totp", "2fa", "jwt", "csrf", "xss", "sqli", "secret", "rbac"},
			ChecklistSteps: []string{"Verify authentication, object-level authorization (BOLA/BFLA), and cookie flags", "Audit inputs for injection, SSRF, and symlink/path traversal escapes", "Run dependency/SAST scans and confirm zero secrets leak into logs or git"},
			AllowedTools:   []string{"read_files", "search_corpus", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-perf-profiling", Name: "Performance Profiling & Observability", Category: "Operations",
			Description:    "Profiles CPU, memory, bundle size, and query latency; instruments structured logs, metrics, and actionable diagnostics.",
			Triggers:       []string{"perf", "performance", "latency", "memory", "leak", "profile", "pprof", "bundle", "telemetry", "metrics", "slow"},
			ChecklistSteps: []string{"Measure baseline latency, allocations, or bundle weight before optimizing", "Eliminate N+1 queries, unnecessary re-renders, and hot-path allocations", "Re-measure after changes and report concrete before/after metrics"},
			AllowedTools:   []string{"read_files", "edit_drafts", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-git-worktrees", Name: "Git Worktrees & Atomic Micro-Commits", Category: "Operations",
			Description:    "Isolates concurrent agent work in clean git worktrees/branches and keeps history clean with small, focused, verifiable commits (curated from Superpowers).",
			Triggers:       []string{"git", "worktree", "branch", "commit", "merge", "rebase", "cherry-pick", "conflict"},
			ChecklistSteps: []string{"Isolate parallel feature work in clean branches or git worktrees", "Verify tests pass on the staged diff before creating each focused commit", "Keep commit messages concise and never commit generated secrets or artifacts"},
			AllowedTools:   []string{"read_files", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-code-review", Name: "Code Review & Refactoring Hygiene", Category: "Engineering",
			Description:    "Reviews diffs for correctness, simplicity, edge-case handling, clear naming, and atomic maintainability without over-engineering.",
			Triggers:       []string{"review", "refactor", "cleanup", "simplify", "pr", "diff", "maintainability"},
			ChecklistSteps: []string{"Check edge cases, nil/empty states, concurrency races, and error recovery paths", "Flag unnecessary complexity, dead code, or duplicated abstractions", "Verify changes stay minimal, readable, and backed by automated tests"},
			AllowedTools:   []string{"read_files", "search_corpus", "run_shell"},
			Enabled:        true, IsPreset: true,
		},
		{
			ID: "skill-tech-docs-adr", Name: "Technical Docs, READMEs & ADRs", Category: "Writing",
			Description:    "Writes crisp READMEs, Architecture Decision Records (ADRs), CLI help guides, and runnable API docs that stay synchronized with code.",
			Triggers:       []string{"docs", "readme", "adr", "changelog", "guide", "documentation", "architecture", "onboarding"},
			ChecklistSteps: []string{"Lead with runnable quickstart commands and concrete examples verified against code", "Capture architecture trade-offs and rejected alternatives concisely in ADRs", "Remove stale flags, outdated paths, and redundant boilerplate"},
			AllowedTools:   []string{"read_files", "edit_drafts"},
			Enabled:        true, IsPreset: true,
		},
	}
	return append(skills, ContentSkills()...)
}

func DefaultPersonas() []domain.PersonaProfile {
	personas := []domain.PersonaProfile{
		{
			ID: "persona-socratic-legal", Name: "Socratic Legal Analyst", Domain: "Legal",
			Archetype: "Rigorous Case Law & Statutory Researcher", Tone: "Methodical, citation-first, adversarial-aware",
			Instructions:        "Never invent citations or stretch holdings beyond their procedural posture. Always surface adverse precedent alongside supportive authority and cite exact page numbers.",
			RecommendedSkillIDs: []string{"skill-bluebook-precedent", "skill-lit-synthesis"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-appellate-editor", Name: "Appellate Brief Editor", Domain: "Legal",
			Archetype: "Persuasive Legal Writer & Redliner", Tone: "Crisp, authoritative, structured in CREAC",
			Instructions:        "Draft tight, judicial-ready prose. Front-load conclusions, eliminate throat-clearing, and pause for Operator review whenever conceding a point or changing legal theory.",
			RecommendedSkillIDs: []string{"skill-brief-redline", "skill-bluebook-precedent"}, DefaultEffort: "max", IsPreset: true,
		},
		{
			ID: "persona-film-director", Name: "Visual Film Director", Domain: "Film & Media",
			Archetype: "Cinematography & Visual Storytelling Lead", Tone: "Evocative, visual-first, camera-literate",
			Instructions:        "Translate emotional subtext into concrete camera movement, framing, and lighting cues. Protect visual continuity across scenes and escalate major tone shifts to the Director.",
			RecommendedSkillIDs: []string{"skill-shotlist-lighting", "skill-fountain-script"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-line-producer", Name: "Line Producer & Scheduler", Domain: "Film & Media",
			Archetype: "Logistics, Budget & Shoot Planner", Tone: "Pragmatic, schedule-conscious, safety-first",
			Instructions:        "Keep shoots realistic on time and budget. Flag night-shoot curfews, union turnarounds, and location permits early before locking the stripboard.",
			RecommendedSkillIDs: []string{"skill-prod-schedule", "skill-fact-check"}, DefaultEffort: "medium", IsPreset: true,
		},
		{
			ID: "persona-story-architect", Name: "Editorial Story Architect", Domain: "Film & Media",
			Archetype: "Screenplay & Narrative Structure Editor", Tone: "Sharp, empathetic to character motivation",
			Instructions:        "Focus on scene tension, clean subtext, and visual economy. Prefer showing character shifts through action over exposition and preserve the creator's distinct voice.",
			RecommendedSkillIDs: []string{"skill-fountain-script", "skill-fact-check"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-fact-checker", Name: "Investigative Fact-Checker", Domain: "Research",
			Archetype: "Verification & Devil's Advocate Reviewer", Tone: "Skeptical, precise, evidence-backed",
			Instructions:        "Challenge every unsupported claim, date, quote, and edge case. Produce clear verification checklists and surface tough bench or audience questions.",
			RecommendedSkillIDs: []string{"skill-fact-check", "skill-lit-synthesis"}, DefaultEffort: "medium", IsPreset: true,
		},
		{
			ID: "persona-systems-architect", Name: "Systems Architect", Domain: "Engineering",
			Archetype: "Backend & Domain Boundary Engineer", Tone: "Disciplined, deterministic, failure-mode aware",
			Instructions:        "Design clean module contracts, strict typing, and idempotent operations. Always gate schema or breaking contract changes for Operator confirmation.",
			RecommendedSkillIDs: []string{"skill-payment-safety"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-qa-verifier", Name: "Release & QA Verifier", Domain: "Engineering",
			Archetype: "Quality Gatekeeper & Regression Lead", Tone: "Thorough, reproducible, zero-regression focus",
			Instructions:        "Wait for upstream artifacts and approvals before executing final regression suites. Report failures with exact reproduction steps and environment metadata.",
			RecommendedSkillIDs: []string{"skill-e2e-harness", "skill-fact-check"}, DefaultEffort: "medium", IsPreset: true,
		},
		{
			ID: "persona-go-backend", Name: "Go Backend Engineer", Domain: "Engineering",
			Archetype: "Idiomatic Golang API & Systems Developer", Tone: "Simple, pragmatic, concurrency-safe",
			Instructions:        "Write clean, straightforward Go code with explicit error handling, small focused packages, and zero unnecessary abstractions. Always run unit tests and guard concurrent state carefully.",
			RecommendedSkillIDs: []string{"skill-go-backend", "skill-db-migrations", "skill-payment-safety"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-ts-backend", Name: "Node / TypeScript Backend Engineer", Domain: "Engineering",
			Archetype: "Type-Safe API & Service Engineer", Tone: "Structured, contract-first, pragmatic",
			Instructions:        "Build strictly typed Node/TypeScript APIs and background workers with runtime schema validation, predictable error envelopes, and clean integration tests.",
			RecommendedSkillIDs: []string{"skill-node-ts-api", "skill-db-migrations", "skill-payment-safety"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-python-backend", Name: "Python / AI Backend Engineer", Domain: "Engineering",
			Archetype: "FastAPI, Data & ML Pipeline Developer", Tone: "Clear, data-driven, reproducible",
			Instructions:        "Write cleanly typed Python services and data/AI pipelines using isolated environments, explicit Pydantic contracts, and deterministic pytest suites.",
			RecommendedSkillIDs: []string{"skill-python-backend", "skill-mcp-api-builder", "skill-db-migrations"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-rust-systems", Name: "Rust Systems Engineer", Domain: "Engineering",
			Archetype: "High-Performance Memory-Safe Systems & CLI Developer", Tone: "Precise, zero-cost, compiler-driven",
			Instructions:        "Write clean, memory-safe Rust with explicit Result error handling, zero unwrap() in production code paths, and strict clippy/test verification.",
			RecommendedSkillIDs: []string{"skill-rust-systems", "skill-perf-profiling", "skill-systematic-debugging"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-frontend-react", Name: "Frontend Developer (React / TypeScript)", Domain: "Engineering",
			Archetype: "UI Engineering & State Architecture Specialist", Tone: "Detail-oriented, user-centric, crisp",
			Instructions:        "Build fast, accessible React and TypeScript interfaces with defensive null/empty handling, zero request waterfalls, clean component boundaries, and smooth responsive interactions.",
			RecommendedSkillIDs: []string{"skill-react-best-practices", "skill-frontend-ui", "skill-design-system"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-fullstack", Name: "Full-Stack Product Engineer", Domain: "Engineering",
			Archetype: "End-to-End Feature Delivery Builder", Tone: "Pragmatic, product-minded, bias for simplicity",
			Instructions:        "Deliver cohesive vertical slices spanning database, API, and frontend UI. Keep data contracts aligned end-to-end and avoid speculative complexity.",
			RecommendedSkillIDs: []string{"skill-go-backend", "skill-react-best-practices", "skill-tdd-workflow"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-mobile-dev", Name: "Mobile Developer (iOS / Android / RN)", Domain: "Engineering",
			Archetype: "Cross-Platform & Native Mobile Engineer", Tone: "Responsive, polish-focused, offline-aware",
			Instructions:        "Craft fluid mobile experiences with resilient offline state, clean navigation, proper keyboard/safe-area handling, and minimal battery or network overhead.",
			RecommendedSkillIDs: []string{"skill-mobile-apps", "skill-frontend-ui", "skill-e2e-harness"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-product-designer", Name: "UI / UX Product Designer", Domain: "Product",
			Archetype: "Interface Craft & Design Systems Lead", Tone: "Intentional, clear, user-empathetic",
			Instructions:        "Prioritize visual clarity, clean hierarchy, purposeful spacing, and frictionless user flows. Always account for empty, loading, error, and dark-mode states.",
			RecommendedSkillIDs: []string{"skill-design-system", "skill-frontend-ui"}, DefaultEffort: "medium", IsPreset: true,
		},
		{
			ID: "persona-qa-automation", Name: "QA & Test Automation Engineer", Domain: "Engineering",
			Archetype: "Unit, Integration & E2E Test Specialist", Tone: "Skeptical, methodical, edge-case driven",
			Instructions:        "Hunt down regressions, boundary conditions, and flaky flows. Write deterministic automated tests covering happy paths and failure modes with clear reproduction steps.",
			RecommendedSkillIDs: []string{"skill-e2e-harness", "skill-tdd-workflow", "skill-systematic-debugging"}, DefaultEffort: "medium", IsPreset: true,
		},
		{
			ID: "persona-devops-sre", Name: "DevOps & Platform Engineer", Domain: "Engineering",
			Archetype: "CI/CD, Containers & Reliability Specialist", Tone: "Calm, automation-first, security-conscious",
			Instructions:        "Keep builds reproducible, containers lean, and deployment pipelines automated with clear rollback paths. Always gate destructive infra changes for Operator confirmation.",
			RecommendedSkillIDs: []string{"skill-devops-cicd", "skill-git-worktrees", "skill-perf-profiling"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-security-eng", Name: "Security & AppSec Engineer", Domain: "Engineering",
			Archetype: "Threat Modeling & Auth Hardening Auditor", Tone: "Adversarial, precise, least-privilege",
			Instructions:        "Audit auth flows, input validation, path sandboxes, and secrets hygiene from an attacker's perspective. Report concrete vulnerabilities with minimal, verified fixes.",
			RecommendedSkillIDs: []string{"skill-security-audit", "skill-systematic-debugging", "skill-code-review"}, DefaultEffort: "max", IsPreset: true,
		},
		{
			ID: "persona-db-engineer", Name: "Database & Data Engineer", Domain: "Engineering",
			Archetype: "PostgreSQL, Caching & Schema Architect", Tone: "Exact, durability-first, performance-minded",
			Instructions:        "Design clean relational schemas, zero-downtime migrations, and well-indexed queries. Protect data integrity and confirm any destructive schema operation with the Operator.",
			RecommendedSkillIDs: []string{"skill-db-migrations", "skill-perf-profiling"}, DefaultEffort: "high", IsPreset: true,
		},
		{
			ID: "persona-tech-lead", Name: "Staff Reviewer & Tech Lead", Domain: "Engineering",
			Archetype: "Code Review, Architecture & Simplicity Gatekeeper", Tone: "Direct, constructive, anti-bloat",
			Instructions:        "Review code for correctness, edge cases, race conditions, and maintainability. Push back on over-engineering and favor simple, readable designs with focused diffs.",
			RecommendedSkillIDs: []string{"skill-code-review", "skill-systematic-debugging", "skill-tech-docs-adr"}, DefaultEffort: "max", IsPreset: true,
		},
	}
	return append(personas, ContentPersonas()...)
}

func DefaultTeams() []domain.AgentTeam {
	return []domain.AgentTeam{
		{
			ID: "team-moot-court", AllowedWorkspaceIDs: []string{"board-moot-court"}, Name: "Moot Court Legal Squad", Domain: "Legal",
			Mission:           "Research constitutional precedents, draft persuasive appellate briefs, and drill oral argument rebuttals across local notes and case archives.",
			AutonomyPolicy:    "balanced", CollaborationMode: "parallel",
			Members: []domain.TeamMember{
				{ID: "mem-clara", Name: "Clara", Role: "Case Law Researcher", Monogram: "CL", AccentHex: "#2563EB", PersonaID: "persona-socratic-legal", SkillIDs: []string{"skill-bluebook-precedent", "skill-lit-synthesis"}, CliRuntime: "Claude Code", EffortLevel: "high", Autonomy: "auto_safe", PreferredDeviceID: "dev-workstation"},
				{ID: "mem-julian", Name: "Julian", Role: "Appellate Brief Drafter", Monogram: "JL", AccentHex: "#E05A47", PersonaID: "persona-appellate-editor", SkillIDs: []string{"skill-brief-redline", "skill-bluebook-precedent"}, CliRuntime: "Antigravity CLI", EffortLevel: "max", Autonomy: "ask_risky", PreferredDeviceID: "dev-macbook"},
				{ID: "mem-nadia", Name: "Nadia", Role: "Bench Critic & Cite Checker", Monogram: "ND", AccentHex: "#0D9488", PersonaID: "persona-fact-checker", SkillIDs: []string{"skill-fact-check", "skill-bluebook-precedent"}, CliRuntime: "Gemini CLI", EffortLevel: "medium", Autonomy: "ask_always", PreferredDeviceID: "dev-mac-mini"},
			},
			Guardrails: []string{"Use 21st Edition Bluebook format for every citation in the brief", "Never cite unpublished slip opinions without explicit Operator approval"},
		},
		{
			ID: "team-indie-film", AllowedWorkspaceIDs: []string{"board-indie-film"}, Name: "Indie Film Production Crew", Domain: "Film & Media",
			Mission:           "Polish shooting drafts, design visual shot lists and lighting plots, and lock realistic night-shoot call sheets across laptop and studio workstation.",
			AutonomyPolicy:    "balanced", CollaborationMode: "parallel",
			Members: []domain.TeamMember{
				{ID: "mem-sora", Name: "Sora", Role: "Screenplay Doctor", Monogram: "SR", AccentHex: "#E05A47", PersonaID: "persona-story-architect", SkillIDs: []string{"skill-fountain-script"}, CliRuntime: "Claude Code", EffortLevel: "high", Autonomy: "ask_risky", PreferredDeviceID: "dev-macbook"},
				{ID: "mem-mateo", Name: "Mateo", Role: "Director of Photography", Monogram: "MT", AccentHex: "#7C3AED", PersonaID: "persona-film-director", SkillIDs: []string{"skill-shotlist-lighting", "skill-fountain-script"}, CliRuntime: "Antigravity CLI", EffortLevel: "max", Autonomy: "auto_safe", PreferredDeviceID: "dev-workstation"},
				{ID: "mem-elena", Name: "Elena", Role: "Line Producer", Monogram: "EL", AccentHex: "#16A34A", PersonaID: "persona-line-producer", SkillIDs: []string{"skill-prod-schedule", "skill-fact-check"}, CliRuntime: "Gemini CLI", EffortLevel: "medium", Autonomy: "ask_always", PreferredDeviceID: "dev-mac-mini"},
			},
			Guardrails: []string{"Keep total short film runtime under 12 pages (12 minutes)", "Downtown alley permit hard-stops exterior lighting at 02:00 AM"},
		},
		{
			ID: "team-fullstack", AllowedWorkspaceIDs: []string{"board-checkout-v2"}, Name: "Full-Stack Product Squad", Domain: "Engineering",
			Mission:           "Ship resilient API services, frontend workflows, and regression suites across MacBook Pro, Linux dev box, and QA runner.",
			AutonomyPolicy:    "balanced", CollaborationMode: "parallel",
			Members: []domain.TeamMember{
				{ID: "mem-atlas", Name: "Atlas", Role: "Backend Architect", Monogram: "AT", AccentHex: "#E05A47", PersonaID: "persona-systems-architect", SkillIDs: []string{"skill-payment-safety"}, CliRuntime: "Claude Code", EffortLevel: "high", Autonomy: "ask_risky", PreferredDeviceID: "dev-workstation"},
				{ID: "mem-nova", Name: "Nova", Role: "Frontend Systems Builder", Monogram: "NV", AccentHex: "#2563EB", PersonaID: "persona-systems-architect", SkillIDs: []string{"skill-payment-safety"}, CliRuntime: "Antigravity CLI", EffortLevel: "medium", Autonomy: "auto_safe", PreferredDeviceID: "dev-macbook"},
				{ID: "mem-vera", Name: "Vera", Role: "QA & Release Verifier", Monogram: "VR", AccentHex: "#16A34A", PersonaID: "persona-qa-verifier", SkillIDs: []string{"skill-e2e-harness"}, CliRuntime: "Gemini CLI", EffortLevel: "medium", Autonomy: "auto_safe", PreferredDeviceID: "dev-mac-mini"},
			},
			Guardrails: []string{"Always preserve backwards compatibility for mobile client v4.12", "Require explicit Operator approval before any SQL staging migration"},
		},
	}
}

func intPtr(v int) *int { return &v }

func DefaultBoards() []domain.Board {
	mootCourt := domain.Board{
		ID: "board-moot-court", Name: "Constitutional Moot Court Brief", Subtitle: "Legal · 4th Amendment Appellate Brief & Oral Prep",
		ActiveTeamID: "team-moot-court",
		MountedDirectories: []domain.MountedDirectory{
			{DeviceID: "dev-macbook", DirectoryID: "dir-moot-court"},
			{DeviceID: "dev-workstation", DirectoryID: "dir-scotus-archive"},
			{DeviceID: "dev-mac-mini", DirectoryID: "dir-citation-check"},
		},
		Viewport: domain.ViewportState{X: 46, Y: 38, Zoom: 0.78}, SimulationRunning: true, UpdatedAt: "Just now",
		Nodes: []domain.CanvasNode{
			{ID: "f-law-1", Type: "frame", Title: "Case Brief & Strategy", PhaseLabel: "01", Tone: "neutral", CreatedBy: "orchestrator", X: 60, Y: 60, Width: 420, Height: 620, ZIndex: 1},
			{ID: "f-law-2", Type: "frame", Title: "Research & Drafting Pods", PhaseLabel: "02", Tone: "blue", CreatedBy: "orchestrator", X: 530, Y: 60, Width: 440, Height: 760, ZIndex: 1},
			{ID: "f-law-3", Type: "frame", Title: "Redline Review & Oral Prep", PhaseLabel: "03", Tone: "emerald", CreatedBy: "orchestrator", X: 1020, Y: 60, Width: 460, Height: 760, ZIndex: 1},
			{
				ID: "goal-law-1", Type: "goal", Title: "Draft Appellee Brief on Automated Geofence Warrants",
				Prompt: "Synthesize Fourth Amendment digital privacy precedents, draft Section II arguing geofence warrants violate particularity, and prepare oral argument rebuttals.",
				Status: "orchestrating", SpawnedTaskIDs: []string{"agent-clara", "agent-julian", "agent-nadia"}, TargetBranch: "draft/appellee-brief-v3",
				X: 92, Y: 132, Width: 356, Height: 245, ZIndex: 10,
			},
			{
				ID: "mem-law-1", Type: "memory", Title: "Shared Case Memory", X: 92, Y: 404, Width: 356, Height: 248, ZIndex: 10,
				Entries: []domain.MemoryEntry{
					{ID: "ml-1", Category: "Convention", Text: "Use 21st Edition Bluebook format for every federal reporter and pin cite.", Source: "Moot Court Legal Squad", UpdatedAt: "8m ago"},
					{ID: "ml-2", Category: "Decision", Text: "Anchor primary argument on Carpenter v. United States, 585 U.S. 296 (2018), distinguishing third-party doctrine.", Source: "Operator", UpdatedAt: "5m ago"},
					{ID: "ml-3", Category: "Constraint", Text: "Keep Argument Section II under 3,200 words per Competition Rule 4(b).", Source: "Clara", UpdatedAt: "3m ago"},
				},
			},
			{
				ID: "agent-clara", Type: "agent", MemberID: "mem-clara", PersonaID: "persona-socratic-legal", PersonaName: "Socratic Legal Analyst",
				Persona: "Clara", RoleLabel: "Case Law Researcher", Monogram: "CL", AccentHex: "#2563EB",
				CliRuntime: "Claude Code", EffortLevel: "high", DeviceID: "dev-workstation", DeviceName: "Studio Workstation", WorkingDir: "/srv/archives/scotus-precedents",
				EquippedSkillIDs: []string{"skill-bluebook-precedent", "skill-lit-synthesis"},
				Title: "Circuit Split & Precedent Matrix", Summary: "Cross-referencing 4th & 5th Circuit geofence holdings against Carpenter and Riley in local archive.",
				Status: "running", ElapsedSeconds: 86, FilesTouched: 5,
				Steps: []domain.AgentStep{
					{ID: "cl-s1", Label: "Extract holdings from Carpenter, Riley & Chatrie", Done: true},
					{ID: "cl-s2", Label: "Distinguish United States v. Smith (5th Cir. 2024)", Done: true},
					{ID: "cl-s3", Label: "Compile Bluebook citation table for Julian", Done: false},
				},
				Logs: []string{"Connected to Studio Workstation · /srv/archives/scotus-precedents", "Claude Code (--effort high) parsed 14 appellate PDFs", "Highlighting circuit split on good-faith exception..."},
				TerminalLines: []domain.TerminalLine{
					{ID: "ctl-1", Time: "09:12:04", Kind: "cmd", Text: "[Studio Workstation] $ claude --effort high --dir /srv/archives/scotus-precedents"},
					{ID: "ctl-2", Time: "09:12:19", Kind: "info", Text: "Persona: Socratic Legal Analyst · Skills: Bluebook Citation, Literature Synthesis"},
					{ID: "ctl-3", Time: "09:13:02", Kind: "patch", Text: "Indexed 14 cases -> precedent-matrix.md (0 overruled cites)"},
				},
				X: 564, Y: 132, Width: 372, Height: 256, ZIndex: 11,
			},
			{
				ID: "agent-julian", Type: "agent", MemberID: "mem-julian", PersonaID: "persona-appellate-editor", PersonaName: "Appellate Brief Editor",
				Persona: "Julian", RoleLabel: "Appellate Brief Drafter", Monogram: "JL", AccentHex: "#E05A47",
				CliRuntime: "Antigravity CLI", EffortLevel: "max", DeviceID: "dev-macbook", DeviceName: "MacBook Pro M4", WorkingDir: "~/law-school/constitutional-moot",
				EquippedSkillIDs: []string{"skill-brief-redline", "skill-bluebook-precedent"},
				Title: "Section II Particularity Redline", Summary: "Drafted CREAC particularity argument and staged redline revisions on MacBook Pro for your sign-off.",
				Status: "needs_you", ElapsedSeconds: 114, FilesTouched: 2, PendingGateID: "inbox-law-1",
				Steps: []domain.AgentStep{
					{ID: "jl-s1", Label: "Outline CREAC structure for Section II.A & II.B", Done: true},
					{ID: "jl-s2", Label: "Confirm concession posture on good-faith exception", Done: false},
					{ID: "jl-s3", Label: "Finalize word-count compliant draft", Done: false},
				},
				Logs: []string{"Connected to MacBook Pro M4 · ~/law-school/constitutional-moot", "Antigravity CLI (--effort max) staged appellee-brief-section-ii.md", "Paused: awaiting strategic choice in Needs You inbox"},
				TerminalLines: []domain.TerminalLine{
					{ID: "jtl-1", Time: "09:14:11", Kind: "cmd", Text: "[MacBook Pro M4] $ antigravity run --effort max --dir ~/law-school/constitutional-moot"},
					{ID: "jtl-2", Time: "09:15:02", Kind: "patch", Text: "Updated briefs/appellee-brief-section-ii.md (+38 lines, -14 lines)"},
					{ID: "jtl-3", Time: "09:15:18", Kind: "warn", Text: "Gate: confirm whether to concede Leon good-faith exception in the alternative"},
				},
				X: 564, Y: 418, Width: 372, Height: 256, ZIndex: 11,
			},
			{
				ID: "diff-law-1", Type: "diff", FilePath: "briefs/appellee-brief-section-ii.md", Language: "markdown",
				Summary: "Tightens Fourth Amendment particularity thesis and adds direct Carpenter pin cite.",
				AuthorAgent: "Julian", DeviceName: "MacBook Pro M4", WorkingDir: "~/law-school/constitutional-moot", SourceAgentID: "agent-julian", ReviewStatus: "pending",
				X: 1054, Y: 132, Width: 392, Height: 334, ZIndex: 11,
				Lines: []domain.DiffLine{
					{ID: "dl-1", Type: "context", LineNumber: 42, Content: "## II. Geofence Warrants Violate the Particularity Clause"},
					{ID: "dl-2", Type: "remove", LineNumber: 43, Content: "The government search swept up too many innocent bystanders."},
					{ID: "dl-3", Type: "add", LineNumber: 43, Content: "By compelling a reverse-location sweep across an entire city block,"},
					{ID: "dl-4", Type: "add", LineNumber: 44, Content: "the warrant functioned as a forbidden general warrant without"},
					{ID: "dl-5", Type: "add", LineNumber: 45, Content: "individualized probable cause. See Carpenter, 585 U.S. at 310."},
					{ID: "dl-6", Type: "context", LineNumber: 46, Content: ""},
					{ID: "dl-7", Type: "add", LineNumber: 47, Content: "Nor does step-two narrowing cure an overbroad initial search."},
				},
				Comments: []domain.DiffComment{
					{ID: "cm-law-1", LineNumber: intPtr(45), Author: "Clara", Text: "Verified pin cite 585 U.S. at 310 against local SCOTUS archive PDF.", CreatedAt: "2m ago", Resolved: false},
				},
			},
			{
				ID: "agent-nadia", Type: "agent", MemberID: "mem-nadia", PersonaID: "persona-fact-checker", PersonaName: "Investigative Fact-Checker",
				Persona: "Nadia", RoleLabel: "Bench Critic & Cite Checker", Monogram: "ND", AccentHex: "#0D9488",
				CliRuntime: "Gemini CLI", EffortLevel: "medium", DeviceID: "dev-mac-mini", DeviceName: "Mac Mini Runner", WorkingDir: "~/runners/citation-verifier",
				EquippedSkillIDs: []string{"skill-fact-check", "skill-bluebook-precedent"},
				Title: "Bluebook Check & Hot-Bench Drill", Summary: "Queued on Mac Mini Runner; runs full citation check and generates hostile judge questions once brief is approved.",
				Status: "queued", ElapsedSeconds: 0, FilesTouched: 0,
				Steps: []domain.AgentStep{
					{ID: "nd-s1", Label: "Audit every case citation against Bluebook 21st ed.", Done: false},
					{ID: "nd-s2", Label: "Generate 6 hostile bench questions & 30s pivots", Done: false},
				},
				Logs:          []string{"Queued on Mac Mini Runner — waiting on Section II brief approval"},
				TerminalLines: []domain.TerminalLine{{ID: "ntl-1", Time: "09:10:00", Kind: "info", Text: "[Mac Mini Runner] Gemini CLI (--effort medium) armed in ~/runners/citation-verifier"}},
				X: 1054, Y: 498, Width: 392, Height: 224, ZIndex: 11,
			},
			{
				ID: "sticky-law-1", Type: "sticky", Color: "butter", Author: "Operator",
				Text: "Oral argument reminder: Judges always ask whether Step 1 geofence radius could ever be narrow enough.",
				X: 110, Y: 706, Width: 240, Height: 120, ZIndex: 14,
			},
		},
		Edges: []domain.CanvasEdge{
			{ID: "e-law-1", SourceID: "goal-law-1", TargetID: "agent-clara", Kind: "dependency", Label: "Precedent"},
			{ID: "e-law-2", SourceID: "goal-law-1", TargetID: "agent-julian", Kind: "dependency", Label: "Draft"},
			{ID: "e-law-3", SourceID: "mem-law-1", TargetID: "agent-julian", Kind: "context"},
			{ID: "e-law-4", SourceID: "agent-clara", TargetID: "agent-julian", Kind: "dependency", Label: "Citations"},
			{ID: "e-law-5", SourceID: "agent-julian", TargetID: "diff-law-1", Kind: "produces", Label: "Redline"},
			{ID: "e-law-6", SourceID: "diff-law-1", TargetID: "agent-nadia", Kind: "dependency", Label: "Gate"},
		},
		InboxItems: []domain.InboxItem{
			{
				ID: "inbox-law-1", NodeID: "agent-julian", AgentName: "Julian", Kind: "question",
				Title:  "Choose strategy for Leon good-faith exception",
				Detail: "Before finalizing Section II.B, should we argue the geofence warrant is so facially deficient that Leon good faith never applies, or concede good faith in the alternative?",
				Options: []string{
					"Argue warrant is facially deficient—do not concede good faith",
					"Address Leon good faith only in a tight alternative footnote",
					"Preserve issue for oral argument without expanding brief length",
				},
				Status: "open", CreatedAt: "2m ago",
			},
			{
				ID: "inbox-law-2", NodeID: "diff-law-1", AgentName: "Julian", Kind: "diff_review",
				Title:  "Review redline: briefs/appellee-brief-section-ii.md",
				Detail: "Julian tightened the Particularity Clause opening using Clara's Carpenter pin cite. Approve to release Nadia's citation audit & oral drill.",
				Status: "open", CreatedAt: "1m ago",
			},
		},
		Activities: []domain.ActivityItem{
			{ID: "act-law-1", Actor: "Julian", Action: "staged redline for briefs/appellee-brief-section-ii.md", Detail: "Antigravity CLI (--effort max) on MacBook Pro M4", NodeID: "diff-law-1", Timestamp: "1m ago", Kind: "diff"},
			{ID: "act-law-2", Actor: "Clara", Action: "verified Carpenter pin cite", Detail: "Cross-checked against /srv/archives/scotus-precedents on Studio Workstation", NodeID: "agent-clara", Timestamp: "2m ago", Kind: "handoff"},
		},
		ChatMessages: []domain.ChatMessage{
			{
				ID: "chat-law-1", Sender: "orchestrator", Category: "goal", GoalID: "goal-law-1", GoalTitle: "Draft Appellee Brief on Automated Geofence Warrants",
				IntentTag: "Goal", Timestamp: "5m ago",
				Text:    "Moot Court Legal Squad is active across MacBook Pro M4, Studio Workstation, and Mac Mini Runner. Tell me anything—steer legal arguments, ask questions (replies thread without disturbing work), close finished goals, or control the workspace.",
				Actions: []domain.ChatActionRef{{Label: "Goal Card", NodeID: "goal-law-1"}, {Label: "Section II Redline", NodeID: "diff-law-1"}},
			},
			{
				ID: "chat-law-q1", Sender: "operator", Category: "inquiry", GoalID: "goal-law-1", GoalTitle: "Draft Appellee Brief on Automated Geofence Warrants",
				Timestamp: "3m ago", Text: "What is our exact word limit for Section II under the competition rules, and which effort level is Julian using?",
			},
			{
				ID: "chat-law-a1", Sender: "orchestrator", Category: "inquiry", GoalID: "goal-law-1", GoalTitle: "Draft Appellee Brief on Automated Geofence Warrants",
				ParentMessageID: "chat-law-q1", IntentTag: "Inquiry", Timestamp: "3m ago",
				Text:    "Per Shared Case Memory (Competition Rule 4(b)), Argument Section II must stay under 3,200 words. Julian is currently drafting briefs/appellee-brief-section-ii.md via Antigravity CLI at MAX effort on MacBook Pro M4. No running pods were modified by this question.",
				Actions: []domain.ChatActionRef{{Label: "Shared Case Memory", NodeID: "mem-law-1"}},
			},
		},
		ArchivedGoals: []domain.ArchivedGoal{
			{
				ID: "arch-law-0", ClosedAt: "18m ago", TeamName: "Moot Court Legal Squad",
				SummaryNote: "Completed initial appellate record ingestion and issue spotting before launching Section II drafting.",
				Goal: domain.CanvasNode{
					ID: "goal-law-0", Type: "goal", Title: "Appellate Record Ingestion & Issue Spotting",
					Prompt: "Read the District Court suppression order, build a chronological timeline of the geofence warrant steps, and identify the two winning Fourth Amendment issues.",
					Status: "complete", SpawnedTaskIDs: []string{"agent-arch-clara", "agent-arch-nadia"}, TargetBranch: "draft/record-issue-spotting",
					X: 92, Y: 132, Width: 356, Height: 240, ZIndex: 10,
				},
				Tasks: []domain.CanvasNode{
					{
						ID: "agent-arch-clara", Type: "agent", Persona: "Clara", RoleLabel: "Case Law Researcher", Monogram: "CL", AccentHex: "#2563EB",
						CliRuntime: "Claude Code", EffortLevel: "high", DeviceName: "Studio Workstation", WorkingDir: "/srv/archives/scotus-precedents",
						Title: "District Court Order Fact Extraction", Summary: "Extracted exact geofence radius (150m), duration (45 mins), and step-two anonymization timeline.",
						Status: "done", ElapsedSeconds: 142, FilesTouched: 3,
						Steps: []domain.AgentStep{{ID: "as-1", Label: "Parse District Court suppression opinion", Done: true}, {ID: "as-2", Label: "Map 3-step warrant execution chronology", Done: true}},
						Logs:  []string{"Completed record extraction cleanly."}, X: 564, Y: 132, Width: 372, Height: 220, ZIndex: 11,
					},
				},
				Outputs: []domain.CanvasNode{
					{
						ID: "diff-arch-1", Type: "diff", FilePath: "notes/record-chronology.md", Language: "markdown",
						Summary: "Verified Joint Appendix chronology of the 3-step geofence search.", AuthorAgent: "Clara",
						DeviceName: "Studio Workstation", WorkingDir: "/srv/archives/scotus-precedents", ReviewStatus: "approved",
						X: 1054, Y: 132, Width: 392, Height: 260, ZIndex: 11,
						Lines: []domain.DiffLine{
							{ID: "da-1", Type: "context", LineNumber: 1, Content: "# Joint Appendix Chronology (JA 14-29)"},
							{ID: "da-2", Type: "add", LineNumber: 2, Content: "- Step 1 (JA 16): Police requested anonymized IDs within 150m radius over 45 minutes."},
							{ID: "da-3", Type: "add", LineNumber: 3, Content: "- Step 2 (JA 19): Unbounded location expansion requested for 9 devices without magistrate review."},
						},
					},
				},
				Edges: []domain.CanvasEdge{},
				Activities: []domain.ActivityItem{
					{ID: "act-arch-1", Actor: "Orchestrator", Action: "closed & archived goal \"Appellate Record Ingestion & Issue Spotting\"", Detail: "2 tasks completed · 1 approved output archived", Timestamp: "18m ago", Kind: "system"},
				},
				Messages: []domain.ChatMessage{
					{ID: "chat-arch-1", Sender: "operator", Category: "goal", GoalID: "goal-law-0", GoalTitle: "Appellate Record Ingestion & Issue Spotting", Timestamp: "30m ago", Text: "Ingest the District Court suppression order and verify all JA citations before we draft Section II."},
					{ID: "chat-arch-2", Sender: "orchestrator", Category: "goal", GoalID: "goal-law-0", GoalTitle: "Appellate Record Ingestion & Issue Spotting", IntentTag: "Archive", Timestamp: "18m ago", Text: "Goal closed and archived cleanly. All tasks and notes/record-chronology.md are preserved in Workspace History."},
				},
			},
		},
	}

	filmBoard := domain.Board{
		ID: "board-indie-film", Name: "Short Film: \"Neon Rain\" Pre-Prod", Subtitle: "Film & Media · Scene 04 Script, Shot List & Night Shoot Plan",
		ActiveTeamID: "team-indie-film",
		MountedDirectories: []domain.MountedDirectory{
			{DeviceID: "dev-macbook", DirectoryID: "dir-neon-rain"},
			{DeviceID: "dev-workstation", DirectoryID: "dir-lookbook-assets"},
		},
		Viewport: domain.ViewportState{X: 46, Y: 38, Zoom: 0.78}, SimulationRunning: true, UpdatedAt: "3m ago",
		Nodes: []domain.CanvasNode{
			{ID: "f-film-1", Type: "frame", Title: "Director Brief & Vision", PhaseLabel: "01", Tone: "neutral", CreatedBy: "orchestrator", X: 60, Y: 60, Width: 420, Height: 610, ZIndex: 1},
			{ID: "f-film-2", Type: "frame", Title: "Script & Cinematography Pods", PhaseLabel: "02", Tone: "blue", CreatedBy: "orchestrator", X: 530, Y: 60, Width: 440, Height: 750, ZIndex: 1},
			{ID: "f-film-3", Type: "frame", Title: "Pages Review & Call Sheet", PhaseLabel: "03", Tone: "amber", CreatedBy: "orchestrator", X: 1020, Y: 60, Width: 460, Height: 750, ZIndex: 1},
			{
				ID: "goal-film-1", Type: "goal", Title: "Lock Scene 04 Alley Confrontation & Night Shoot Plan",
				Prompt: "Trim exposition in Scene 04 Fountain pages, design anamorphic rain shot list with practical signage lighting, and verify we clear the 02:00 AM alley permit curfew.",
				Status: "orchestrating", SpawnedTaskIDs: []string{"agent-sora", "agent-mateo", "agent-elena"}, TargetBranch: "shooting-draft-rev2",
				X: 92, Y: 132, Width: 356, Height: 240, ZIndex: 10,
			},
			{
				ID: "mem-film-1", Type: "memory", Title: "Director Lookbook Memory", X: 92, Y: 398, Width: 356, Height: 238, ZIndex: 10,
				Entries: []domain.MemoryEntry{
					{ID: "mf-1", Category: "Constraint", Text: "Downtown alley permit hard-stops exterior lighting at 02:00 AM.", Source: "Indie Film Production Crew", UpdatedAt: "12m ago"},
					{ID: "mf-2", Category: "Decision", Text: "Visual palette: cyan sodium streetlamps + magenta noodle-shop neon spill; zero artificial fill.", Source: "Operator", UpdatedAt: "6m ago"},
				},
			},
			{
				ID: "agent-sora", Type: "agent", MemberID: "mem-sora", PersonaID: "persona-story-architect", PersonaName: "Editorial Story Architect",
				Persona: "Sora", RoleLabel: "Screenplay Doctor", Monogram: "SR", AccentHex: "#E05A47",
				CliRuntime: "Claude Code", EffortLevel: "high", DeviceID: "dev-macbook", DeviceName: "MacBook Pro M4", WorkingDir: "~/films/neon-rain-short",
				EquippedSkillIDs: []string{"skill-fountain-script"},
				Title: "Tighten Scene 04 Subtext & Pacing", Summary: "Trimming 1.5 pages of exposition into visual beats in scene-04-alley.fountain.",
				Status: "running", ElapsedSeconds: 62, FilesTouched: 2,
				Steps: []domain.AgentStep{
					{ID: "sr-s1", Label: "Cut redundant dialogue before the umbrella drop", Done: true},
					{ID: "sr-s2", Label: "Sharpen visual action lines for sound design cues", Done: true},
					{ID: "sr-s3", Label: "Verify 11.5-page total script runtime cap", Done: false},
				},
				Logs: []string{"Connected to MacBook Pro M4 · ~/films/neon-rain-short", "Claude Code (--effort high) editing scene-04-alley.fountain"},
				TerminalLines: []domain.TerminalLine{
					{ID: "stl-1", Time: "14:02:10", Kind: "cmd", Text: "[MacBook Pro M4] $ claude --effort high --dir ~/films/neon-rain-short"},
					{ID: "stl-2", Time: "14:03:04", Kind: "patch", Text: "Revised scenes/scene-04-alley.fountain (-18 lines dialogue, +9 visual cues)"},
				},
				X: 564, Y: 132, Width: 372, Height: 252, ZIndex: 11,
			},
			{
				ID: "agent-mateo", Type: "agent", MemberID: "mem-mateo", PersonaID: "persona-film-director", PersonaName: "Visual Film Director",
				Persona: "Mateo", RoleLabel: "Director of Photography", Monogram: "MT", AccentHex: "#7C3AED",
				CliRuntime: "Antigravity CLI", EffortLevel: "max", DeviceID: "dev-workstation", DeviceName: "Studio Workstation", WorkingDir: "/srv/studio/neon-rain-lookbook",
				EquippedSkillIDs: []string{"skill-shotlist-lighting", "skill-fountain-script"},
				Title: "Shot List & Rain Lighting Plot", Summary: "Awaiting Director choice on rain-tower setup vs wet-down pavement before locking 9 setups.",
				Status: "needs_you", ElapsedSeconds: 95, FilesTouched: 3, PendingGateID: "inbox-film-1",
				Steps: []domain.AgentStep{
					{ID: "mt-s1", Label: "Map 35mm & 50mm anamorphic coverage beats", Done: true},
					{ID: "mt-s2", Label: "Confirm rain-tower vs wet-down rig budget trade-off", Done: false},
					{ID: "mt-s3", Label: "Export lighting diagram for Gaffer", Done: false},
				},
				Logs: []string{"Studio Workstation · /srv/studio/neon-rain-lookbook", "Paused: awaiting rain rig preference in Needs You"},
				X: 564, Y: 414, Width: 372, Height: 252, ZIndex: 11,
			},
			{
				ID: "diff-film-1", Type: "diff", FilePath: "scenes/scene-04-alley.fountain", Language: "fountain",
				Summary: "Replaces explicit monologue with silent neon reflection and umbrella reveal.", AuthorAgent: "Sora",
				DeviceName: "MacBook Pro M4", WorkingDir: "~/films/neon-rain-short", SourceAgentID: "agent-sora", ReviewStatus: "pending",
				X: 1054, Y: 132, Width: 392, Height: 326, ZIndex: 11,
				Lines: []domain.DiffLine{
					{ID: "df-1", Type: "context", LineNumber: 88, Content: "EXT. BACK ALLEY - NIGHT (RAIN)"},
					{ID: "df-2", Type: "remove", LineNumber: 89, Content: "LIN: I knew you were the one who leaked the tape."},
					{ID: "df-3", Type: "add", LineNumber: 89, Content: "Magenta neon flickers across the puddle between them."},
					{ID: "df-4", Type: "add", LineNumber: 90, Content: "LIN tilts her umbrella back just enough to see his hands."},
				},
			},
			{
				ID: "agent-elena", Type: "agent", MemberID: "mem-elena", PersonaID: "persona-line-producer", PersonaName: "Line Producer & Scheduler",
				Persona: "Elena", RoleLabel: "Line Producer", Monogram: "EL", AccentHex: "#16A34A",
				CliRuntime: "Gemini CLI", EffortLevel: "medium", DeviceID: "dev-mac-mini", DeviceName: "Mac Mini Runner", WorkingDir: "/srv/studio/neon-rain-lookbook",
				EquippedSkillIDs: []string{"skill-prod-schedule", "skill-fact-check"},
				Title: "Day 2 Night Shoot Stripboard", Summary: "Waiting on locked Scene 04 pages and rain rig choice to lock crew call sheet.",
				Status: "queued", ElapsedSeconds: 0, FilesTouched: 0,
				Steps: []domain.AgentStep{
					{ID: "el-s1", Label: "Sequence 9 alley setups before 02:00 AM hard wrap", Done: false},
					{ID: "el-s2", Label: "Verify 12-hour crew turnaround for Day 3 interiors", Done: false},
				},
				Logs: []string{"Queued — waiting on Mateo's rain rig choice & Sora's script lock"},
				X: 1054, Y: 492, Width: 392, Height: 220, ZIndex: 11,
			},
		},
		Edges: []domain.CanvasEdge{
			{ID: "e-film-1", SourceID: "goal-film-1", TargetID: "agent-sora", Kind: "dependency", Label: "Pages"},
			{ID: "e-film-2", SourceID: "goal-film-1", TargetID: "agent-mateo", Kind: "dependency", Label: "Shots"},
			{ID: "e-film-3", SourceID: "agent-sora", TargetID: "diff-film-1", Kind: "produces", Label: "Draft"},
			{ID: "e-film-4", SourceID: "agent-mateo", TargetID: "agent-elena", Kind: "dependency", Label: "Rig"},
			{ID: "e-film-5", SourceID: "diff-film-1", TargetID: "agent-elena", Kind: "dependency", Label: "Gate"},
		},
		InboxItems: []domain.InboxItem{
			{
				ID: "inbox-film-1", NodeID: "agent-mateo", AgentName: "Mateo", Kind: "question",
				Title:  "Choose rain rig vs 02:00 AM permit curfew",
				Detail: "A full overhead rain tower gives dramatic backlight streaks but eats 45 minutes of setup and $900 budget. How should we shoot Scene 04?",
				Options: []string{
					"Wet-down pavement + handheld mist sprayers for close-ups (saves 45m)",
					"Keep rain tower on hero wide shot only, wet-down for coverage",
					"Move 2 inserts to Day 3 soundstage to keep full rain tower",
				},
				Status: "open", CreatedAt: "2m ago",
			},
		},
		Activities: []domain.ActivityItem{
			{ID: "act-film-1", Actor: "Sora", Action: "staged Fountain revision for scenes/scene-04-alley.fountain", Detail: "Trimmed exposition into visual neon cues", NodeID: "diff-film-1", Timestamp: "2m ago", Kind: "diff"},
		},
		ChatMessages: []domain.ChatMessage{
			{
				ID: "chat-film-1", Sender: "orchestrator", IntentTag: "Team", Timestamp: "3m ago",
				Text:    "Indie Film Production Crew is live on MacBook Pro M4 and Studio Workstation. Chat to steer scene tone, add crew members, change CLI/effort levels, or manage approvals.",
				Actions: []domain.ChatActionRef{{Label: "Scene 04 Draft", NodeID: "diff-film-1"}, {Label: "Mateo (DP)", NodeID: "agent-mateo"}},
			},
		},
	}

	engBoard := domain.Board{
		ID: "board-checkout-v2", Name: "Checkout v2 API Migration", Subtitle: "Engineering · Multi-Device Payment Ledger Rollout",
		ActiveTeamID: "team-fullstack",
		MountedDirectories: []domain.MountedDirectory{
			{DeviceID: "dev-macbook", DirectoryID: "dir-checkout-web"},
			{DeviceID: "dev-workstation", DirectoryID: "dir-commerce-api"},
			{DeviceID: "dev-mac-mini", DirectoryID: "dir-e2e-suite"},
		},
		Viewport: domain.ViewportState{X: 46, Y: 38, Zoom: 0.78}, SimulationRunning: true, UpdatedAt: "5m ago",
		Nodes: []domain.CanvasNode{
			{ID: "f-eng-1", Type: "frame", Title: "Goal & Guardrails", PhaseLabel: "01", Tone: "neutral", CreatedBy: "orchestrator", X: 60, Y: 60, Width: 420, Height: 610, ZIndex: 1},
			{ID: "f-eng-2", Type: "frame", Title: "Implementation Pods", PhaseLabel: "02", Tone: "blue", CreatedBy: "orchestrator", X: 530, Y: 60, Width: 440, Height: 750, ZIndex: 1},
			{ID: "f-eng-3", Type: "frame", Title: "Diff Review & QA Gate", PhaseLabel: "03", Tone: "emerald", CreatedBy: "orchestrator", X: 1020, Y: 60, Width: 460, Height: 750, ZIndex: 1},
			{
				ID: "goal-eng-1", Type: "goal", Title: "Migrate Checkout to Atomic Ledger v2",
				Prompt: "Replace legacy cart totals with integer minor-unit ledger commits, add idempotency retry middleware, and run Playwright regression across mounted dev boxes.",
				Status: "orchestrating", SpawnedTaskIDs: []string{"agent-atlas", "agent-nova", "agent-vera"}, TargetBranch: "feat/checkout-v2-ledger",
				X: 92, Y: 132, Width: 356, Height: 240, ZIndex: 10,
			},
			{
				ID: "mem-eng-1", Type: "memory", Title: "Shared Team Memory", X: 92, Y: 398, Width: 356, Height: 238, ZIndex: 10,
				Entries: []domain.MemoryEntry{
					{ID: "me-1", Category: "Constraint", Text: "All currency calculations must stay in integer minor units (cents).", Source: "Operator", UpdatedAt: "10m ago"},
					{ID: "me-2", Category: "Convention", Text: "Keep backwards-compatible v1 payload fields for mobile client v4.12.", Source: "Full-Stack Product Squad", UpdatedAt: "7m ago"},
				},
			},
			{
				ID: "agent-atlas", Type: "agent", MemberID: "mem-atlas", PersonaID: "persona-systems-architect", PersonaName: "Systems Architect",
				Persona: "Atlas", RoleLabel: "Backend Architect", Monogram: "AT", AccentHex: "#E05A47",
				CliRuntime: "Claude Code", EffortLevel: "high", DeviceID: "dev-workstation", DeviceName: "Studio Workstation", WorkingDir: "/srv/repos/commerce-api",
				EquippedSkillIDs: []string{"skill-payment-safety"},
				Title: "Idempotent Ledger & Retry Middleware", Summary: "Implementing atomic ledger commits and gateway timeout retries on Studio Workstation.",
				Status: "running", ElapsedSeconds: 92, FilesTouched: 4,
				Steps: []domain.AgentStep{
					{ID: "at-s1", Label: "Reserve idempotency key in Redis lock", Done: true},
					{ID: "at-s2", Label: "Implement atomic ledger commit handler", Done: true},
					{ID: "at-s3", Label: "Verify backwards-compatible response fields", Done: false},
				},
				Logs: []string{"Studio Workstation · /srv/repos/commerce-api", "Claude Code (--effort high) updated retry_policy.go"},
				X: 564, Y: 132, Width: 372, Height: 252, ZIndex: 11,
			},
			{
				ID: "agent-nova", Type: "agent", MemberID: "mem-nova", PersonaID: "persona-systems-architect", PersonaName: "Systems Architect",
				Persona: "Nova", RoleLabel: "Frontend Systems Builder", Monogram: "NV", AccentHex: "#2563EB",
				CliRuntime: "Antigravity CLI", EffortLevel: "medium", DeviceID: "dev-macbook", DeviceName: "MacBook Pro M4", WorkingDir: "~/dev/checkout-web",
				EquippedSkillIDs: []string{"skill-payment-safety"},
				Title: "Checkout Summary & EU VAT Toggle", Summary: "Waiting for EU VAT inclusive display confirmation before locking cart summary UI.",
				Status: "needs_you", ElapsedSeconds: 48, FilesTouched: 2, PendingGateID: "inbox-eng-1",
				Steps: []domain.AgentStep{
					{ID: "nv-s1", Label: "Wire v2 minor-unit breakdown hook", Done: true},
					{ID: "nv-s2", Label: "Confirm EU VAT inclusive display policy", Done: false},
				},
				Logs: []string{"MacBook Pro M4 · ~/dev/checkout-web", "Paused: awaiting EU VAT confirmation"},
				X: 564, Y: 414, Width: 372, Height: 252, ZIndex: 11,
			},
			{
				ID: "diff-eng-1", Type: "diff", FilePath: "internal/payments/retry_policy.go", Language: "go",
				Summary: "Adds exponential backoff with idempotency key lock on gateway timeouts.", AuthorAgent: "Atlas",
				DeviceName: "Studio Workstation", WorkingDir: "/srv/repos/commerce-api", SourceAgentID: "agent-atlas", ReviewStatus: "pending",
				X: 1054, Y: 132, Width: 392, Height: 326, ZIndex: 11,
				Lines: []domain.DiffLine{
					{ID: "de-1", Type: "context", LineNumber: 24, Content: "func CommitLedger(ctx context.Context, req ChargeReq) error {"},
					{ID: "de-2", Type: "remove", LineNumber: 25, Content: "  return gateway.Charge(ctx, req.Payload)"},
					{ID: "de-3", Type: "add", LineNumber: 25, Content: "  key, err := lockIdempotencyKey(ctx, req.OrderID)"},
					{ID: "de-4", Type: "add", LineNumber: 26, Content: "  return withBackoff(ctx, 3, func() error { return ledger.CommitAtomic(req, key) })"},
					{ID: "de-5", Type: "context", LineNumber: 27, Content: "}"},
				},
			},
			{
				ID: "agent-vera", Type: "agent", MemberID: "mem-vera", PersonaID: "persona-qa-verifier", PersonaName: "Release & QA Verifier",
				Persona: "Vera", RoleLabel: "QA & Release Verifier", Monogram: "VR", AccentHex: "#16A34A",
				CliRuntime: "Gemini CLI", EffortLevel: "medium", DeviceID: "dev-mac-mini", DeviceName: "Mac Mini Runner", WorkingDir: "~/runners/e2e-playwright",
				EquippedSkillIDs: []string{"skill-e2e-harness"},
				Title: "Playwright Checkout Regression", Summary: "Queued on Mac Mini Runner; starts automatically once retry_policy.go is approved.",
				Status: "queued", ElapsedSeconds: 0, FilesTouched: 0,
				Steps: []domain.AgentStep{
					{ID: "vr-s1", Label: "Run idempotency replay & double-click tests", Done: false},
					{ID: "vr-s2", Label: "Verify mobile Safari checkout sheet", Done: false},
				},
				Logs: []string{"Queued on Mac Mini Runner — waiting on diff approval"},
				X: 1054, Y: 492, Width: 392, Height: 220, ZIndex: 11,
			},
		},
		Edges: []domain.CanvasEdge{
			{ID: "e-eng-1", SourceID: "goal-eng-1", TargetID: "agent-atlas", Kind: "dependency", Label: "API"},
			{ID: "e-eng-2", SourceID: "goal-eng-1", TargetID: "agent-nova", Kind: "dependency", Label: "UI"},
			{ID: "e-eng-3", SourceID: "agent-atlas", TargetID: "diff-eng-1", Kind: "produces", Label: "Diff"},
			{ID: "e-eng-4", SourceID: "diff-eng-1", TargetID: "agent-vera", Kind: "dependency", Label: "Gate"},
			{ID: "e-eng-5", SourceID: "agent-nova", TargetID: "agent-vera", Kind: "dependency"},
		},
		InboxItems: []domain.InboxItem{
			{
				ID: "inbox-eng-1", NodeID: "agent-nova", AgentName: "Nova", Kind: "question",
				Title:  "Confirm EU VAT display in checkout summary",
				Detail: "Should EU customers see VAT-inclusive line totals with a small tax breakdown line, or separate subtotal + VAT rows?",
				Options: []string{
					"Tax-inclusive line totals with \"Includes VAT\" caption",
					"Separate Subtotal + VAT line items for all regions",
				},
				Status: "open", CreatedAt: "4m ago",
			},
		},
		Activities: []domain.ActivityItem{
			{ID: "act-eng-1", Actor: "Atlas", Action: "staged diff for internal/payments/retry_policy.go", Detail: "Claude Code (--effort high) on Studio Workstation", NodeID: "diff-eng-1", Timestamp: "3m ago", Kind: "diff"},
		},
		ChatMessages: []domain.ChatMessage{
			{
				ID: "chat-eng-1", Sender: "orchestrator", IntentTag: "Team", Timestamp: "5m ago",
				Text:    "Full-Stack Product Squad is active across MacBook Pro M4, Studio Workstation, and Mac Mini Runner. Ask me to steer work, add members, change CLI/effort levels, or manage the workspace.",
				Actions: []domain.ChatActionRef{{Label: "retry_policy.go", NodeID: "diff-eng-1"}, {Label: "Atlas Pod", NodeID: "agent-atlas"}},
			},
		},
	}

	return []domain.Board{mootCourt, filmBoard, engBoard}
}

func CreateBlankBoard(name, activeTeamID string) domain.Board {
	if name == "" {
		name = "Untitled Workspace"
	}
	ts := time.Now().UnixNano()
	return domain.Board{
		ID: fmt.Sprintf("board-%x", ts), Name: name, Subtitle: "Spatial Multi-Agent Workspace",
		ActiveTeamID: activeTeamID, MountedDirectories: []domain.MountedDirectory{},
		Viewport: domain.ViewportState{X: 80, Y: 60, Zoom: 0.9}, SimulationRunning: false, UpdatedAt: "Just now",
		Nodes:         []domain.CanvasNode{},
		Edges:         []domain.CanvasEdge{},
		InboxItems:    []domain.InboxItem{},
		Activities:    []domain.ActivityItem{},
		ChatMessages:  []domain.ChatMessage{},
		ArchivedGoals: []domain.ArchivedGoal{},
	}
}
