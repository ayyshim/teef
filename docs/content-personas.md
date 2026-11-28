# Content & Marketing personas and skills

Adds a Content & Marketing family to the Studio Library: 7 personas and 11 skills for ad scripts, marketing copy, blogs, research, SEO, social and brand voice. It also covers the few model, backfill and matcher changes the family needs.

- Baseline: `main` @ `954fd9c`. Find code by symbol name; line numbers drift.
- Branch: `feat/content-creator-personas`.
- Worktree: `/Users/odin/Workspace/own/teef/.worktrees/content-creator-personas`. David, Ada and Maya work only here, never in the main checkout.
- Owners: David `backend/`, Ada `frontend/`, Maya QA. Screenshots go to `/Users/odin/Workspace/own/teef/.teef-media/content-creator-personas/`.

## Decisions

1. **Reuse the Library.** Personas and skills already exist (Studio → Library), attach to team members and reach the agent's system prompt. No new entity, endpoint, table or SQL migration.
2. **One new value**, `Content & Marketing`, used for both persona `domain` and skill `category`.
3. **Existing persona fields cover most of the request.** Name is `name`, role is `archetype`, the system prompt is `instructions`, effort is `defaultEffort` and attached skills are `recommendedSkillIds`. Only the default CLI and model are new, as two optional fields: `defaultCliRuntime` and `defaultModel`.
4. **A skill's playbook is its existing `checklistSteps`.** A skill's personas are derived from the personas' `recommendedSkillIds`, not stored on the skill.
5. **Existing hubs get the new presets once.** A versioned backfill on load adds missing preset IDs. It never overwrites edits and never re-adds a preset the Operator deleted.
6. **Fix the four matcher issues the new presets would trigger** (§3.4). Two of them were reproduced against the real code.
7. **All seven personas default to Claude Code.** It is teef's default runtime, it has web search, and it is installed on the Operator's machine; Gemini CLI is not. Opus goes to the two voice-critical roles and Sonnet to the rest.

## 0. How the Library works today

| Concern | Where | Notes |
|---|---|---|
| Preset data (hub) | `backend/internal/store/presets.go`: `DefaultSkills()` (27), `DefaultPersonas()` (21) | Only `seedDefaults` writes them: on first boot or a hub-wide reset. Existing hubs never receive new presets. |
| Preset data (UI) | `frontend/src/data/ideCatalog.ts`: `INITIAL_SKILLS`, `INITIAL_PERSONAS` | Mirror used in offline/simulator mode and before the first hub snapshot arrives. |
| Model | `domain.Skill`, `domain.PersonaProfile` in `backend/internal/domain/models.go`; TS mirror in `frontend/src/types/board.ts` | Go uses plain strings. TS `DomainTag` and `SkillCategory` are closed unions. |
| Storage | The whole `persistedState` as JSON, in the state file or in `hub_state_snapshots.state` (Postgres) | The `library_skills` and `library_personas` tables in `0001_init.sql` are never written. |
| Scope | `workspaceId` empty means a global preset; otherwise the entry belongs to that workspace | The Library UI saves through the global `/api/library/*` routes. Editing a preset rewrites it globally with `isPreset: false`. Presets can also be deleted from the UI. |
| Prompt | `Scheduler.buildDispatchPayload` → `daemon.AssembleSystemPrompt` | The prompt starts with "You are {member} ({role})…", then the persona `instructions` and the member's `customInstructions`. The `checklistSteps` of every equipped skill are flattened under "Skill Checklist:" without skill names. `allowedTools` are joined into "Equipped Capabilities:", which is advisory text that nothing enforces. `tone` and `archetype` never reach the prompt. |
| Pod skills | `CanvasNode.EquippedSkillIDs` comes from the member's `skillIds` | A persona's `recommendedSkillIds` only seed a member's skills when the member is created. |

## 1. Persona family: Content & Marketing

Every persona below has `domain: "Content & Marketing"` and `isPreset: true`. Append them after the existing presets in this order; the Studio suggests the first three domain matches.

| ID | Name | Role (`archetype`) | CLI | Model | Effort | Skills (`recommendedSkillIds`) |
|---|---|---|---|---|---|---|
| `persona-ad-script-writer` | Ad Script Writer | Video & Audio Ad Scriptwriter | Claude Code | `opus` | high | `skill-hook-writing`, `skill-ad-scriptwriting`, `skill-copy-frameworks` |
| `persona-marketing-copywriter` | Marketing Copywriter | Conversion Copywriter | Claude Code | `sonnet` | high | `skill-copy-frameworks`, `skill-hook-writing`, `skill-editing-proofing` |
| `persona-blog-writer-editor` | Blog Writer & Content Editor | Long-Form Writer & Line Editor | Claude Code | `sonnet` | high | `skill-outline-to-draft`, `skill-editing-proofing`, `skill-research-citation` |
| `persona-content-researcher` | Content Researcher | Source-Backed Content Researcher | Claude Code | `sonnet` | high | `skill-research-citation`, `skill-fact-check` (existing) |
| `persona-seo-specialist` | SEO Specialist | Search Intent & On-Page SEO Lead | Claude Code | `sonnet` | medium | `skill-keyword-clustering`, `skill-meta-schema` |
| `persona-social-media-manager` | Social Media Manager | Channel-Native Social Lead | Claude Code | `sonnet` | medium | `skill-content-repurposing`, `skill-content-calendar`, `skill-hook-writing` |
| `persona-brand-voice-strategist` | Brand Voice Strategist | Brand Voice & Messaging Lead | Claude Code | `opus` | high | `skill-brand-voice`, `skill-editing-proofing`, `skill-copy-frameworks` |

- Models are Claude Code aliases from `CLI_MODEL_PRESETS`, so they follow the latest model of each tier.
- Names and archetypes avoid the `reAuditPersona` words (`audit|review|verify|critic|fact|cite|qa`) and do not overlap existing persona names.
- The writers share one convention: `brand-voice.md` in the working folder, written by the Brand Voice Strategist.

`tone` is display-only, so all voice guidance is in `instructions`. Use these strings exactly.

**Ad Script Writer.** Tone: `Punchy, visual, conversion-minded`
> Write ad scripts that win attention in the first 3 seconds and land one message and one call to action. Script to the platform, length and format in the brief, time every beat, and write for both ear and eye: voiceover, on-screen text and visuals. Follow brand-voice.md and Shared Team Memory when present. Never invent claims, prices, results or testimonials; flag anything that needs substantiation or may break ad-platform policy.

**Marketing Copywriter.** Tone: `Clear, benefit-led, persuasive without hype`
> Write conversion copy for landing pages, emails, ads and product pages. Lead with the reader's problem and a specific benefit, support every claim with proof from the brief or sources, and close with one clear call to action. Follow brand-voice.md and Shared Team Memory when present, cut jargon and hype, and deliver a primary version plus alternate headlines and CTAs. Never invent statistics, testimonials or guarantees.

**Blog Writer & Content Editor.** Tone: `Helpful, structured, plain-spoken`
> Turn briefs into useful long-form posts: outline first, answer the reader's question early, and use descriptive subheads, short paragraphs and concrete examples. Cite a source for every statistic or factual claim and mark unverified ones [VERIFY]. When editing someone else's draft, keep their voice and brand-voice.md, and list substantive changes in a short change log.

**Content Researcher.** Tone: `Curious, skeptical, citation-first`
> Research topics, audiences and competitors so writers work from facts. Prefer primary, recent sources; record publisher, date and link for every fact; quote numbers exactly; and keep evidence separate from interpretation. Deliver a research brief with key findings, quotable stats, open questions and a source list. Mark single-source or outdated claims and never fill gaps with guesses.

**SEO Specialist.** Tone: `Data-driven, reader-first, precise`
> Optimize for search intent, not keyword counts. Build keyword clusters with one target page each, then write content briefs, title tags, meta descriptions and JSON-LD, and suggest internal links. Write for people first: no keyword stuffing, doorway pages, or markup for content that is not on the page. Say which numbers come from provided tools or exports and which are estimates.

**Social Media Manager.** Tone: `Conversational, platform-fluent, on-brand`
> Plan and write social content that feels native to each platform. Repurpose long-form assets before creating new ones, open every post with a strong hook, respect each platform's length and format norms, and use one call to action per post. Keep the content calendar current, label sponsored or affiliate posts with the required disclosure, and escalate sensitive topics or replies to the Operator.

**Brand Voice Strategist.** Tone: `Principled, articulate, consistency-focused`
> Define and protect the brand's voice. Build brand-voice.md in the working folder from existing content and positioning: voice traits as this-not-that, tone by context, vocabulary dos and don'ts, and messaging pillars. Review drafts against it and rewrite off-brand lines, citing the rule each edit applies. Escalate changes to positioning, taglines or product claims to the Operator.

## 2. Skills

### 2.1 Skill model

The existing `domain.Skill` already covers the requested model:

| Requested | Field | Notes |
|---|---|---|
| id | `id` | `skill-<slug>`. Stable, because personas and members reference it. |
| name | `name` | |
| description | `description` | One sentence, shown on the card. |
| instructions or playbook | `checklistSteps` | Four imperative steps. Each must make sense on its own, because the prompt merges the steps of all equipped skills into one unlabelled list. |
| which personas use it | derived | The personas whose `recommendedSkillIds` contain the skill's id. Storing it on both sides would let the two drift apart. |
| (existing) | `category`, `triggers`, `allowedTools`, `enabled`, `isPreset` | `category: "Content & Marketing"`, `enabled: true`, `isPreset: true`. |

**Trigger rules.** `matchSkills`, `pickMember` and the suggestions scorer all match triggers with a lowercase substring check. A content trigger must therefore not appear inside other domains' text:

- `hook` is inside `hooks` and `webhook`, and `script` inside `typescript`.
- `schema` belongs to databases, and `post` is inside `postgres`.
- `draft`, `research` and `citation` appear in legal work.
- `voiceover` and `pre-roll` appear in film work.
- `outline`, `carousel` and `positioning` appear in UI work.

The lists below were checked against every existing preset string and a fixed set of engineering, legal and film phrases (the test in §3.6). Three overlaps were accepted because they only add a little to a score: `ad script` also matches `load script`, `headline` matches design-token names, and `newsletter` matches newsletter signup-form work.

`allowedTools` reuses the existing labels and adds one advisory label, `web_research`, for skills that need live sources.

### 2.2 The 11 skills

| ID | Name | `allowedTools` | Used by |
|---|---|---|---|
| `skill-hook-writing` | Hook & Headline Writing | `read_files`, `edit_drafts` | Ad Script Writer, Marketing Copywriter, Social Media Manager |
| `skill-ad-scriptwriting` | Ad Scriptwriting (Video & Audio) | `read_files`, `edit_drafts` | Ad Script Writer |
| `skill-copy-frameworks` | Copywriting Frameworks (AIDA / PAS) | `read_files`, `edit_drafts` | Ad Script Writer, Marketing Copywriter, Brand Voice Strategist |
| `skill-outline-to-draft` | Outline-to-Draft Long-Form Writing | `read_files`, `search_corpus`, `edit_drafts` | Blog Writer & Content Editor |
| `skill-research-citation` | Content Research & Source Citation | `read_files`, `search_corpus`, `web_research`, `edit_drafts` | Blog Writer & Content Editor, Content Researcher |
| `skill-keyword-clustering` | SEO Keyword Research & Clustering | `read_files`, `search_corpus`, `web_research`, `edit_drafts` | SEO Specialist |
| `skill-meta-schema` | Meta Tags & Schema Markup | `read_files`, `edit_drafts` | SEO Specialist |
| `skill-content-repurposing` | Content Repurposing Across Channels | `read_files`, `edit_drafts` | Social Media Manager |
| `skill-editing-proofing` | Line Editing & Proofreading | `read_files`, `edit_drafts` | Marketing Copywriter, Blog Writer & Content Editor, Brand Voice Strategist |
| `skill-content-calendar` | Editorial & Social Content Calendar | `read_files`, `edit_drafts` | Social Media Manager |
| `skill-brand-voice` | Brand Voice & Messaging Guide | `read_files`, `search_corpus`, `edit_drafts` | Brand Voice Strategist |

The Brand Voice skill is not in the candidate list, but the Brand Voice Strategist needs a core skill. The Content Researcher also reuses the existing `skill-fact-check` instead of duplicating it.

#### `skill-hook-writing`: Hook & Headline Writing
- Description: Writes scroll-stopping openers (headlines, email subject lines, first lines and the first 3 seconds of video) as tested variants for one audience and one promise.
- Triggers: `headline`, `subject line`, `opening hook`, `scroll-stopping`, `thumb-stopping`, `first 3 seconds`, `pattern interrupt`
- Playbook:
  1. Name the audience, their pain or desire, and the one promise before writing any hook
  2. Draft 5-10 hook variants across angles (curiosity, contrarian, outcome, pain, proof, question), each under 12 words or 3 seconds spoken
  3. Cut any hook the content cannot pay off; no clickbait or false urgency
  4. Recommend the top 2 hooks with a one-line rationale and an A/B test pairing

#### `skill-ad-scriptwriting`: Ad Scriptwriting (Video & Audio)
- Description: Turns a brief into timed video, UGC and audio ad scripts with visuals, on-screen text, voiceover and one clear call to action.
- Triggers: `ad script`, `video ad`, `ugc`, `radio spot`, `podcast ad`, `pre-roll ad`
- Playbook:
  1. Confirm the ad's platform, length (6, 15, 30 or 60s), aspect ratio, audience, offer and single CTA from the brief
  2. Beat out the ad as hook (0-3s), problem, demo or proof, offer and CTA, with a timestamp for every beat
  3. Write the script in two columns (left: visuals and on-screen text; right: voiceover and SFX) at about 2.5 spoken words per second
  4. Flag claims that need substantiation and ad-policy risks (health, finance, before/after, personal attributes), and add a cut-down for the shortest placement

#### `skill-copy-frameworks`: Copywriting Frameworks (AIDA / PAS)
- Description: Structures persuasive copy with AIDA, PAS or Before-After-Bridge, matched to audience awareness, with benefit-led messaging and one clear call to action.
- Triggers: `copywriting`, `copywriter`, `aida`, `landing page copy`, `sales page`, `value proposition`, `call to action`, `product description`, `email copy`, `ad copy`
- Playbook:
  1. Place the audience on the awareness ladder (unaware to most aware) and pick a copy framework: AIDA for cold traffic, PAS for problem-aware readers, BAB for transformation stories
  2. Turn each feature into a benefit backed by proof from the provided sources (numbers, testimonials, demos)
  3. Write one specific, action-led CTA per asset and label each copy section with its framework stage
  4. Deliver a short and a long copy variant plus 2 alternate headlines

#### `skill-outline-to-draft`: Outline-to-Draft Long-Form Writing
- Description: Builds a reader-first outline from the brief, then expands it section by section into a complete, scannable long-form draft.
- Triggers: `blog`, `long-form`, `listicle`, `pillar post`, `content brief`, `article outline`, `how-to post`
- Playbook:
  1. Restate the reader, their question or search intent, and the one takeaway before outlining
  2. Outline H2/H3 sections with the point, evidence and example for each; for pieces over about 1,500 words, get the outline approved before drafting unless the brief waives it
  3. Draft section by section: answer first, short paragraphs, descriptive subheads, concrete examples
  4. Close the draft with a next step or CTA, suggest internal links, and mark every claim that still needs a source

#### `skill-research-citation`: Content Research & Source Citation
- Description: Finds current, credible sources, extracts exact facts, quotes and statistics with dates, and cites every claim with a link.
- Triggers: `cite sources`, `source list`, `market research`, `audience research`, `competitor research`, `industry stats`
- Playbook:
  1. Prefer primary sources (studies, official statistics, filings, first-party data) over aggregators, and note publisher and publish date
  2. Log each fact as claim, exact figure or quote, link and date; never round or paraphrase numbers
  3. Flag statistics older than 2 years in fast-moving topics and any claim found in only one source
  4. Deliver a source list with inline citation markers the writer can drop into the draft

#### `skill-keyword-clustering`: SEO Keyword Research & Clustering
- Description: Groups keywords by search intent into topic clusters, maps one page to each cluster, and turns clusters into prioritized content briefs.
- Triggers: `seo`, `keyword research`, `keyword cluster`, `search intent`, `serp`, `topic cluster`, `pillar page`
- Playbook:
  1. Expand seed terms and tag each keyword with its intent (informational, commercial, transactional, navigational) plus any provided volume or difficulty data
  2. Cluster keywords that share intent and ranking pages; give each cluster one primary keyword and one target URL to avoid cannibalization
  3. Prioritize keyword clusters by business value, intent fit and effort
  4. Write a content brief per cluster: keywords, intent, angle, H2 outline, questions to answer and internal links

#### `skill-meta-schema`: Meta Tags & Schema Markup
- Description: Writes title tags, meta descriptions and Open Graph tags, and generates JSON-LD structured data (Article, Product, Organization, BreadcrumbList) from on-page facts.
- Triggers: `meta description`, `title tag`, `schema markup`, `json-ld`, `open graph`, `rich results`
- Playbook:
  1. Write a unique title tag (about 50-60 characters, primary keyword early) and meta description (about 140-160 characters, benefit plus CTA) for each page
  2. Add Open Graph title, description and image alt text for social cards
  3. Generate JSON-LD for the matching schema.org type using only facts visible on the page
  4. Check the JSON-LD parses and has the type's required properties, and list what to confirm in Google's Rich Results Test before publishing

#### `skill-content-repurposing`: Content Repurposing Across Channels
- Description: Turns one source asset (post, webinar, podcast or video) into channel-native pieces: social posts, threads, carousels, short-video scripts and newsletter blurbs.
- Triggers: `repurpose`, `repurposing`, `cross-post`, `newsletter`, `linkedin post`, `short-form video`, `carousel post`
- Playbook:
  1. Extract the source asset's core message, 3-5 key points, best quotes and data
  2. Map those points to channel formats (LinkedIn post, X thread, Instagram carousel, 30-60s video script, newsletter blurb) within each platform's norms
  3. Rewrite natively for each channel with its own hook, formatting and CTA; never paste identical copy everywhere
  4. Keep a source-to-derivative map so every piece links or attributes back to the original

#### `skill-editing-proofing`: Line Editing & Proofreading
- Description: Tightens drafts for clarity, flow and voice, then proofreads grammar, spelling, numbers, links and house style without flattening the author's voice.
- Triggers: `proofread`, `copyedit`, `copy edit`, `typos`, `house style`
- Playbook:
  1. Edit structure first: lead with the point, cut filler and hedges, keep one idea per paragraph
  2. Line-edit for rhythm, active voice and concrete wording while keeping the author's and the brand's voice
  3. Proofread grammar, spelling, punctuation, names, numbers, links and house style (AP style if none is given)
  4. Return the edited draft with a short change log of substantive edits and open questions

#### `skill-content-calendar`: Editorial & Social Content Calendar
- Description: Plans a dated, multi-channel content calendar from goals, launches and content pillars, sized to the team's real capacity.
- Triggers: `content calendar`, `editorial calendar`, `posting cadence`, `publishing schedule`, `content plan`, `social calendar`
- Playbook:
  1. Start the content calendar from goals, key dates (launches, events, holidays) and 3-5 content pillars
  2. Set a sustainable posting cadence per channel from team capacity; repurpose before adding net-new pieces
  3. Produce the calendar as a dated table: date, channel, pillar, format, working title, owner, status, CTA or link
  4. Balance the content mix (educational, community, promotional) and flag gaps or overloaded weeks

#### `skill-brand-voice`: Brand Voice & Messaging Guide
- Description: Defines and enforces a brand's voice: traits, tone by context, vocabulary dos and don'ts, and messaging pillars with on- and off-brand examples.
- Triggers: `brand voice`, `tone of voice`, `voice guide`, `messaging pillars`, `brand guidelines`, `tagline`
- Playbook:
  1. Derive 3-4 voice traits from the best existing content and positioning, each written as this-not-that (for example, confident, not arrogant)
  2. Define tone shifts by context (ads, social, long-form, support) and a vocabulary list: preferred terms, banned words, capitalization
  3. Write messaging pillars with proof points and a one-line value proposition, and save the guide as brand-voice.md
  4. Audit drafts against the guide and rewrite off-brand lines, citing the rule each edit applies

## 3. Backend (David, `backend/`)

No new routes. `DispatchJobPayload`, teefd and the WebSocket protocol are unchanged.

### 3.1 Model

In `internal/domain/models.go`, add two fields to `PersonaProfile`:

```go
DefaultCliRuntime string `json:"defaultCliRuntime,omitempty"` // e.g. "Claude Code"; empty = no preference
DefaultModel      string `json:"defaultModel,omitempty"`      // model alias for DefaultCliRuntime only
```

`ClonePersona`, `Normalize` and import/export need no change, because the new fields are plain strings.

### 3.2 Presets

- Add a new file, `internal/store/presets_content.go`, with `ContentSkills()` (§2, 11 entries) and `ContentPersonas()` (§1, 7 entries).
- `DefaultSkills()` and `DefaultPersonas()` append them after the existing entries.
- Do not add a preset team, board or sim workspace.

### 3.3 Backfill (the only migration)

New file `internal/store/migrate_presets.go`:

- Add `const PresetVersion = 1`. When a release adds presets, bump it and add a step to `backfillPresets`.
- `func backfillPresets(snap *domain.WorkspaceSnapshot, from int) int`: when `from < 1`, append each entry of `ContentSkills()` and `ContentPersonas()` whose ID is not yet in `snap.Skills` or `snap.Personas`, in any scope. It returns the number added and never edits or deletes an entry.

In `internal/store/store.go`:

- Add `PresetVersion int` (`json:"presetVersion,omitempty"`) to `persistedState` and `presetVersion` to `Store`. `flushLocked` writes it, and `seedDefaults` sets it to `PresetVersion`, which covers fresh installs and `POST /api/reset-presets`.
- In the load branch of `New`, before `loaded.Snapshot.Normalize()`:
  1. If `loaded.PresetVersion < PresetVersion`, run `backfillPresets`.
  2. Set `s.presetVersion = max(loaded.PresetVersion, PresetVersion)`.
  3. Add "version changed" to the existing flush condition, with a log line such as `[store] added N preset personas/skills (preset version 1)`.

  Normalize then backfills short IDs for the new entries.

Persisting the version is what makes deletions stick. Re-adding every missing ID on each boot would bring back presets the Operator deleted, and the Library lets them delete presets.

### 3.4 Orchestrator fixes (`internal/orchestrator/`)

The new presets trigger four existing issues. Rows 1 and 2 were reproduced on `954fd9c` with a scratch test run through `go test -overlay`, so the tree was not touched:

| # | Path | Input | Today | With the content presets, without the fix |
|---|---|---|---|---|
| 1 | Chat add-member (`ProcessMessage`, "ADD NEW TEAM MEMBER" branch) | Legal team: `Add team member named Maya as research assistant` | `persona-socratic-legal` (domain fallback) | `persona-ad-script-writer`. Its token `ad` is a substring of `add`, so it scores on every add command and replaces the domain fallback. |
| 2 | AI `add_member` (`applyAIAddMember`) | role and persona `Ad Script Writer` | (new persona) | Skills `[skill-fountain-script, skill-ad-scriptwriting]`: `script` is a film trigger, and trigger hits replace the persona's skills. Model empty, effort `high`. |
| 3 | `BuildOrchestratorPrompts` (brain.go) | `LIBRARY PERSONAS` names, capped at 24 | 21 presets fit | 28 presets: Content Researcher, SEO Specialist, Social Media Manager and Brand Voice Strategist never reach the AI. Custom personas are prepended and push out more. |
| 4 | `suggestions.go` | a high-effort persona | Gemini CLI when online | The persona's default CLI is ignored. |

Fixes:

**a. Tokens match whole words or word starts.** In the chat add-member persona scoring, split the command into words with `reSlugClean.Split(lower, -1)`:

- A token of 3 characters or fewer (`ad`, `go`, `qa`, `ui`, `rn`, `ios`, `api`, `end`) counts only when it equals a word.
- A longer token counts when a word starts with it. So `engineer` still matches `engineers`, but `search` from the SEO archetype no longer matches inside `research`. Fixing only the short tokens would leave that hole.

This was checked with an overlay that patches `engine.go`, using the §1 names and archetypes:

| Command (team domain) | Today (substring) | Proposed |
|---|---|---|
| Legal: `…named Maya as research assistant` | `persona-ad-script-writer` | `persona-socratic-legal` |
| Content: `…named Kai as copywriter` | `persona-ad-script-writer` | `persona-marketing-copywriter` |
| Content: `…named Noa as blog writer` | `persona-ad-script-writer` | `persona-blog-writer-editor` |
| Engineering: `…named Bo as go developer` | `persona-go-backend` | `persona-go-backend` |
| Engineering: `…named Zed as QA engineer` | `persona-ts-backend` | `persona-ts-backend` (existing tie, see Out of scope) |

**b. Persona skills first.** In both add paths (the chat branch and `applyAIAddMember`): if a persona matched and at least one of its `recommendedSkillIds` is an existing, enabled skill, the member gets exactly those skills, in persona order. Otherwise today's `matchSkills` result applies.

**c. Persona runtime defaults.** In both add paths, match the persona before resolving the runtime. Then fill in only the values the command or AI plan left empty. Share one helper between the two paths.

| Value | 1st | 2nd | 3rd |
|---|---|---|---|
| CLI | named in the command or AI plan | persona `DefaultCliRuntime`, unless devices are online and none of them lists it in `InstalledClis` | today's fallback: the first online device's first CLI, then `Claude Code` |
| Model | AI plan `model` (the chat path has none) | persona `DefaultModel`, only if the final CLI equals `DefaultCliRuntime` | empty |
| Effort | named in the command or AI plan | persona `DefaultEffort` | `high` |

**d. Suggestions use the default CLI.** In `suggestions.go`, use `p.DefaultCliRuntime` when it is set and either no device is online or it is in `onlineCLIs`. Otherwise keep today's effort heuristic. `ChatCommand` names the chosen CLI, so the chat path (fix c) also applies the persona's model.

**e. Persona name cap.** In `BuildOrchestratorPrompts`, raise the `LIBRARY PERSONAS` cap from 24 to 64. It is a names-only list.

Fixes a and b change results for existing personas too. That is intended, and the tests cover it.

### 3.5 API contract

Add to the library bullets in `backend/API_CONTRACT.md`:

- Persona objects can carry `defaultCliRuntime` and `defaultModel`. This applies to `GET /api/state`, `GET /api/library/personas` and `GET /api/workspaces/{id}/personas[/{personaId}]`, and to `POST`/`PUT` on both route families.
  - Both fields are optional and omitted when empty.
  - A save replaces the whole persona, as it does today, so a body without them clears them.
- `domain` and `category` accept `Content & Marketing`.
- `GET /api/workspaces/{id}/suggestions`: `agentSuggestions[].cliRuntime` can come from the persona default.
- On boot, the hub adds preset personas and skills from newer releases once, tracked by `presetVersion` in the persisted state. It never overwrites edits or re-adds deleted presets.

### 3.6 Tests

| File | Test | Asserts |
|---|---|---|
| `store/presets_test.go` (new) | `TestContentPresetsValid` | <ul><li>7 personas and 11 skills in `Content & Marketing`, with IDs unique across `DefaultPersonas()` and `DefaultSkills()`.</li><li>Every `recommendedSkillIds` entry exists, and every content skill is used by at least one content persona.</li><li>CLI is `Claude Code`, model is `sonnet` or `opus`, and effort is one of low, medium, high or max.</li><li>Each skill has 4 steps and lowercase triggers.</li></ul> |
| | `TestContentTriggersStayInDomain` | No content trigger is a substring of the lowercased non-content preset text. That text is skill names, descriptions, triggers and steps; persona names, archetypes and instructions; and team missions and guardrails. It must also not be a substring of the phrases below. |
| `store/migrate_presets_test.go` (new) | `TestBackfillAddsContentPresetsOnce` | A legacy snapshot (base presets, version 0) gains 18 entries; a second run adds 0. |
| | `TestBackfillKeepsEditsAndCustomEntries` | An existing `persona-ad-script-writer` with edited text and a workspace-owned custom persona are unchanged afterwards, and nothing is duplicated. |
| | `TestStoreNewPersistsPresetVersion` | Through `FilePersistence`: a legacy file without `presetVersion` → `New` → the file has `presetVersion: 1` and the presets. Delete `persona-seo-specialist` with `Mutate`, call `New` again, and it is still absent. |
| | `TestFreshSeedHasCurrentPresetVersion` | A fresh `New` and a `ResetPresets` both write `presetVersion: 1` with all 28 personas and 38 skills. |
| `orchestrator/engine_test.go` | `TestChatAddMemberTokensMatchWordStarts` | With the content presets loaded, every row of the §3.4a table returns the "Proposed" persona. |
| | `TestAddMemberUsesPersonaSkillsAndDefaults` | Chat `Add team member named Lena as Ad Script Writer`, and an AI plan with role and persona `Ad Script Writer`, both with an online `Claude Code` device. Expect `persona-ad-script-writer`, exactly its 3 skills (no `skill-fountain-script`), `Claude Code`, `opus` and `high`. |
| | `TestAddMemberExplicitValuesWin` | An AI plan with `cliRuntime: "Codex CLI"` and `effortLevel: "low"` keeps both and leaves the model empty. |
| | `TestPersonaDefaultCLIFallsBackWhenNotInstalled` | With one online device that has only `Gemini CLI`, you get `Gemini CLI`, an empty model and effort `high`. With no devices, you get `Claude Code` and `opus`. |
| `orchestrator/suggestions_test.go` | `TestSuggestionsPreferPersonaDefaultCLI` | A content team with `Claude Code` and `Gemini CLI` online: content suggestions use `Claude Code`. An Engineering persona without defaults keeps today's choice. |
| `orchestrator/brain_test.go` | `TestOrchestratorPromptListsAllPresetPersonas` | The prompt built from `DefaultPersonas()` names `Brand Voice Strategist`. |
| `api/server_test.go` | `TestSavePersonaRoundTripsDefaults` | `PUT /api/library/personas/{id}` with both fields → the list returns them. |

Extra phrases for `TestContentTriggersStayInDomain`:

```text
typescript javascript react hooks webhook retry postgres schema migration metadata
article iii standing online editor focus outline draft the appellee brief
add team member named maya as research assistant using claude code at high effort
ui carousel component css positioning go style guide parser grammar data pipeline
ci/cd release notes changelog api docs
```

Gate: `cd backend && go test -count=1 ./...`. Commit in small steps, for example: `feat:add persona default cli and model`, `feat:add content marketing presets`, `feat:backfill new presets on load`, `fix:match short persona tokens as whole words`, `feat:apply persona skills and defaults when adding members`, `fix:list all library personas in orchestrator prompt`, `docs:document persona defaults in api contract`.

## 4. Frontend (Ada, `frontend/`)

No change is needed in `lib/api.ts` or `store/useBoardStore.ts`: the snapshot mapping spreads persona fields through.

### 4.1 Types and catalog

- In `src/types/board.ts`:
  - Add `'Content & Marketing'` to `DomainTag` and to `SkillCategory`.
  - Add `defaultCliRuntime?: RuntimeEngine` and `defaultModel?: string` to `PersonaProfile`.
- In `src/data/ideCatalog.ts`:
  - Add `'Content & Marketing'` to `DOMAIN_TAGS`. It feeds the team-domain and persona-domain selects.
  - Append the §2 skills to `INITIAL_SKILLS` and the §1 personas to `INITIAL_PERSONAS`, with identical values. This document is the source of truth for both catalogs.

### 4.2 Shared helper

Add `src/lib/personaDefaults.ts`. It replaces three inline CLI heuristics, which keeps them from drifting apart:

```ts
export function personaRuntimeDefaults(
  persona: PersonaProfile | undefined,
  devices: ClientDevice[],
  fallbackCli: RuntimeEngine
): { cliRuntime: RuntimeEngine; model?: string; effortLevel?: EffortLevel }
```

It follows the same rules as §3.4c:

- **CLI:** the persona's CLI, unless devices are online (`status !== 'offline'`) and none of them lists it. In that case, `fallbackCli`.
- **Model:** the persona's model only when the chosen CLI equals the persona's CLI.
- **Effort:** the persona's `defaultEffort`.

### 4.3 Studio (`src/components/StudioModal.tsx`)

- **Categories:** add `'Content & Marketing'` to `SKILL_CATEGORIES`.
- **Library filter chips:** build them from `['All', ...DOMAIN_TAGS]` for personas and `['All', ...SKILL_CATEGORIES]` for skills, replacing the two hard-coded arrays. Personas also gain a `General` chip, which is useful because custom personas default to General.
- **Persona editor:**
  - Add a "Default CLI" select ("No default" plus `ALL_CLIS`).
  - Add a "Default model" select ("No default" plus `CLI_MODEL_PRESETS[cli]`). Disable it when no CLI is set, and clear it when the CLI changes.
  - Load both fields in `startEditPersona` and send both in `handlePersonaSubmit`, as `undefined` when empty. This is required: a save replaces the whole persona, so a form that drops the fields erases the preset's defaults.
- **Persona card:** show `Claude Code · opus` before the effort label when set. Add a `Skills:` line with the names of the recommended skills, skipping unknown IDs.
- **Skill card:** add a `Used by:` line with the names of the personas whose `recommendedSkillIds` contain the skill. Hide it when the list is empty.
- **New member** (`startEditMember` without a member): use `personaRuntimeDefaults(domainPersona, devices, 'Claude Code')`.
  - Model: the helper's model, otherwise the first model for that CLI.
  - Effort: the helper's effort, otherwise `high`.
- **"Apply recommended skills & effort" button:** rename it to "Apply persona defaults".
  - Merge skills as today.
  - Take CLI, model and effort from the helper, with the member's current CLI as `fallbackCli`.
  - Keep the current model when the CLI did not change and the helper returns none.
- **Suggested-specialists chips:**
  - CLI: `personaRuntimeDefaults(p, devices, <today's effort heuristic>)`.
  - Model: the helper's model, otherwise `CLI_MODEL_PRESETS[cli][0]`.

### 4.4 Offline simulator (`src/engine/simulator.ts`)

This brings offline mode in line with the hub:

- **Suggestions:** `preferredCli` comes from the helper, with today's heuristic as the fallback.
- **Add-member:**
  - Skills: the persona's recommended skills first (§3.4b).
  - CLI, model and effort: from the helper when the command doesn't name them, with `Gemini CLI` as the fallback, as today.

### 4.5 Tests

| File | Asserts |
|---|---|
| `src/lib/personaDefaults.test.ts` (new) | <ul><li>Persona CLI on an online device → that CLI and the persona model.</li><li>Online devices without it → `fallbackCli` and no model.</li><li>No device online → the persona CLI and model.</li><li>A persona without defaults → `fallbackCli` and the persona effort.</li><li>No persona → `fallbackCli` only.</li></ul> |
| `src/data/ideCatalog.test.ts` (new) | <ul><li>IDs are unique.</li><li>Every `recommendedSkillIds` entry resolves in `INITIAL_SKILLS`.</li><li>7 personas and 11 skills in `Content & Marketing`.</li><li>Each content persona's `defaultModel` is in `CLI_MODEL_PRESETS[defaultCliRuntime]`.</li></ul> |

Run:

```bash
cd frontend
npm install
node --import jiti/register --test src/lib/personaDefaults.test.ts src/data/ideCatalog.test.ts
npm run lint
```

Suggested commits: `feat:add content marketing domain and persona defaults to types`, `feat:add content presets to offline catalog`, `feat:add persona runtime defaults helper`, `feat:edit and show persona defaults in library`, `feat:apply persona defaults to new members and suggestions`.

## 5. Migration and backward compatibility

There is no SQL migration. The only persisted changes are `presetVersion` and the 18 appended presets.

| Situation | Result |
|---|---|
| Fresh install, or `POST /api/reset-presets` | 28 personas and 38 skills, `presetVersion: 1`. |
| Existing hub, first boot of the new build | The 7 personas and 11 skills are appended after the existing ones, and `presetVersion: 1` is saved. |
| An entry (any scope) already uses a content preset's ID | That entry is kept unchanged and the preset is skipped. |
| A custom persona with the same *name* but a different ID | Both are listed; the Operator can delete one. There is no name-based dedupe. |
| The Operator deletes a content preset after the upgrade | It stays deleted on every later boot. |
| The Operator edits a content preset | The edit is kept and the entry becomes `isPreset: false`, like any preset edited in the UI today. |
| Downgrade to an older hub, then upgrade again | The old hub keeps the presets as ordinary entries but drops `presetVersion` when it saves. The next upgrade re-adds only content presets deleted in between. Accepted. |

- **Existing personas, skills and members:** their data is unchanged. Existing personas have no CLI or model defaults, so every CLI heuristic behaves as before. Team members are never rewritten; persona defaults only apply when a member is created.
- **Intended behavior changes:**
  - Chat add-member persona tokens match whole words or word starts, not any substring (§3.4a).
  - Both add paths attach a matched persona's full recommended skills (§3.4b).
  - The orchestrator sees up to 64 persona names (§3.4e).
- **Frontend:** the closed unions grow, which leaves existing data valid. The persona form must round-trip the new fields (§4.3).
- **API clients:** the changes are additive. A client that `PUT`s a persona without the new fields clears them, which is the same full-replace rule every field follows today.

## 6. QA (Maya)

Use the teef-browser for every UI step. Save screenshots to `/Users/odin/Workspace/own/teef/.teef-media/content-creator-personas/`. Every hub gets its own `--state-file`, `--pid-file` and port: the Operator runs a real hub from `~/.teef`.

**A. Automated.** In the worktree, run `make test` and the §4.5 node tests. Confirm the §3.6 and §4.5 tests exist and pass.

**B. Upgrade from `main` (API only).** The baseline comes from a clean export, so no extra worktree is created.

```bash
Q=/private/tmp/teef-qa-content; mkdir -p $Q/base
git -C /Users/odin/Workspace/own/teef archive 954fd9c backend | tar -x -C $Q/base
# 1) Baseline hub writes the old Library. Stop it with Ctrl-C once it is listening.
cd $Q/base/backend && env -u DATABASE_URL go run ./cmd/teef start --foreground --no-auth --no-sidecar \
  --state-file $Q/upgrade.json --pid-file $Q/hub.pid --addr :8093 --public-url http://localhost:8093
# 2) Branch hub on the same state file.
cd /Users/odin/Workspace/own/teef/.worktrees/content-creator-personas/backend && env -u DATABASE_URL go run ./cmd/teef start --foreground --no-auth --no-sidecar \
  --state-file $Q/upgrade.json --pid-file $Q/hub.pid --addr :8093 --public-url http://localhost:8093
```

```bash
H=http://localhost:8093
count() { python3 -c 'import json,sys; d=json.load(sys.stdin); k=sys.argv[1]; print(len(d), sum(x[k]=="Content & Marketing" for x in d))' "$1"; }
curl -s $H/api/library/personas | count domain     # 28 7
curl -s $H/api/library/skills   | count category   # 38 11
python3 -c 'import json; print(json.load(open("/private/tmp/teef-qa-content/upgrade.json"))["presetVersion"])'  # 1
curl -s -X DELETE $H/api/library/personas/persona-seo-specialist
curl -s $H/api/library/personas | python3 -c 'import json,sys; p=[x for x in json.load(sys.stdin) if x["id"]=="persona-ad-script-writer"][0]; p["tone"]="QA edited tone"; print(json.dumps(p))' \
  | curl -s -X PUT -H 'Content-Type: application/json' --data-binary @- $H/api/library/personas/persona-ad-script-writer
```

Restart the branch hub, then check:
- Personas count `27 6`: SEO Specialist stays deleted.
- Ad Script Writer keeps `QA edited tone` and `defaultCliRuntime: "Claude Code"`, with no duplicate.

**C. UI and chat (sim hub, fresh state).** Sim mode gives online simulated devices that have Claude Code, and chat uses the deterministic path.

```bash
cd /Users/odin/Workspace/own/teef/.worktrees/content-creator-personas/backend && env -u DATABASE_URL -u ANTHROPIC_API_KEY -u GEMINI_API_KEY -u OPENAI_API_KEY \
  go run ./cmd/teef start --foreground --no-auth --no-sidecar --sim \
  --state-file /private/tmp/teef-qa-content/sim.json --pid-file /private/tmp/teef-qa-content/sim.pid --addr :8094 --public-url http://localhost:8094
cd /Users/odin/Workspace/own/teef/.worktrees/content-creator-personas/frontend && VITE_HUB_URL=http://localhost:8094 npx vite --port 3010 --host 127.0.0.1
```

1. **Library personas.** In Studio → Library → Personas, choose the `Content & Marketing` chip. Expect 7 cards, each showing CLI · model, effort and a `Skills:` line. Screenshot: `library-personas.png`.
2. **Library skills.** In the Skills tab, choose `Content & Marketing`. Expect 11 cards with `Used by:` lines:
   - Content Research & Source Citation lists Blog Writer & Content Editor and Content Researcher.
   - The existing Fact-Checking skill now also lists Content Researcher.

   Screenshot: `library-skills.png`.
3. **Persona editor round-trip.** Edit SEO Specialist's tone and save. Reopen the editor, then reload the page: the CLI and model stay `Claude Code` and `sonnet`. Screenshot: `persona-editor.png`.
4. **Team suggestions.** Create a team with domain `Content & Marketing`. Suggested specialists show Ad Script Writer, Marketing Copywriter and Blog Writer & Content Editor, each with `Claude Code (high)`. Add Ad Script Writer and check: `Claude Code`, `opus`, `high`, and its 3 skills. Screenshot: `team-suggestions.png`.
5. **New member defaults.** Click "Add Member". The editor is prefilled from Ad Script Writer. Pick SEO Specialist and click "Apply persona defaults": you get `Claude Code`, `sonnet` and `medium`, and the SEO skills are added.
6. **Chat add on the content team.** Allow and activate the team in a workspace, then send `Add team member named Lena as Ad Script Writer` in chat. Lena gets the Ad Script Writer persona, its 3 skills (no Fountain Screenplay skill), `Claude Code`, `opus` and `high`. Screenshot: `chat-add-member.png`.
7. **Legal regression.** In the Moot Court workspace (Legal team active), send `Add team member named Maya as research assistant`. Maya gets Socratic Legal Analyst, not Ad Script Writer. Screenshot: `legal-regression.png`.
8. **Existing presets unchanged.** Go Backend Engineer shows no CLI or model, and its text is unchanged. On an Engineering team, its suggestion chip keeps today's CLI choice.

The AI `add_member` path needs an AI backend, so only the §3.6 tests cover it. Report each check as pass or fail, with repro steps for any bug, and list the absolute path of every screenshot.

## Out of scope (noted only)

- **Substring trigger matching in general.** Existing triggers such as `act`, `script` and `check` over-match. Word-boundary matching in `matchSkills`, `pickMember` and suggestions would fix that, but it changes every skill's matching, so it belongs in its own goal.
- **Duplicate persona tokens.** Chat add-member persona scoring counts a token every time it appears in the name and archetype. So `Add team member named Zed as QA engineer` picks the TypeScript backend persona: `engineer` counts twice, and it ties with QA & Test Automation Engineer but comes earlier in the list. This happens today and after this change. Deduplicating tokens would fix it.
- **Prompt duplicates.** "Equipped Capabilities" repeats labels, because `buildDispatchPayload` concatenates `allowedTools` without deduplicating. Checklist steps also appear without skill names.
- **Team-switch keywords.** The `reSwitchTeam` heuristics have no content keyword. The team name or domain still matches.
- **`matchSkills` fallback.** When nothing matches, `matchSkills` attaches the first Library skill.
- **Preset deletion.** The Library lets the Operator delete global presets.
- **Unused tables.** `library_*` SQL tables are unused.
- **Dead code.** `buildDomainArtifact` has no callers.

## Rejected alternatives

- **A new `playbook` or `instructions` field on skills.** It duplicates `checklistSteps` and adds plumbing through the struct, clone, payload, prompt and UI with no new behavior.
- **Storing `personaIds` on skills.** That creates two sources of truth.
- **Re-adding every missing preset on each boot.** It brings back presets the Operator deleted.
- **A SQL migration into the `library_*` tables.** The state is a JSON snapshot and those tables are never read.
- **Matching presets by name in the backfill.** Names are editable and not unique, so the ID is the only safe key.
- **Gemini CLI for research and SEO.** It is not installed on the Operator's machine, and Claude Code has web search.
- **A separate persona `role` field.** `archetype` is already used as the member role by the Studio, suggestions and the chat path.
- **A minimum token length of 3 in the persona matcher.** It drops the `qa` and `go` matches.
- **Whole-word matching for short tokens only.** `search` from the SEO archetype would still match inside `research`.
- **A preset Content team or sim workspace.** Real hubs start without teams. The domain-based Suggested specialists already cover team setup.

## Rollout

1. David (§3) and Ada (§4) can work in parallel; this document fixes the shared shapes and values.
2. Maya (§6) runs after both have committed.
3. Per team convention, a build pod then builds `teef` and `teefd` into `/Users/odin/Workspace/own/teef/bin/`, and a final pod pushes the branch and opens the PR. Commits follow `<type>:<message>` with no AI co-author.
