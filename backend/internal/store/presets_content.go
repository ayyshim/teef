package store

import "github.com/ayyshim/teef/backend/internal/domain"

const contentDomain = "Content & Marketing"

// ContentSkills returns the Content & Marketing skill presets. Triggers are matched as lowercase
// substrings, so they are chosen not to appear inside other domains' text (see presets_test.go).
func ContentSkills() []domain.Skill {
	rw := []string{"read_files", "edit_drafts"}
	rsw := []string{"read_files", "search_corpus", "edit_drafts"}
	rsweb := []string{"read_files", "search_corpus", "web_research", "edit_drafts"}
	return []domain.Skill{
		{
			ID: "skill-hook-writing", Name: "Hook & Headline Writing", Category: contentDomain,
			Description: "Writes scroll-stopping openers (headlines, email subject lines, first lines and the first 3 seconds of video) as tested variants for one audience and one promise.",
			Triggers:    []string{"headline", "subject line", "opening hook", "scroll-stopping", "thumb-stopping", "first 3 seconds", "pattern interrupt"},
			ChecklistSteps: []string{
				"Name the audience, their pain or desire, and the one promise before writing any hook",
				"Draft 5-10 hook variants across angles (curiosity, contrarian, outcome, pain, proof, question), each under 12 words or 3 seconds spoken",
				"Cut any hook the content cannot pay off; no clickbait or false urgency",
				"Recommend the top 2 hooks with a one-line rationale and an A/B test pairing",
			},
			AllowedTools: rw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-ad-scriptwriting", Name: "Ad Scriptwriting (Video & Audio)", Category: contentDomain,
			Description: "Turns a brief into timed video, UGC and audio ad scripts with visuals, on-screen text, voiceover and one clear call to action.",
			Triggers:    []string{"ad script", "video ad", "ugc", "radio spot", "podcast ad", "pre-roll ad"},
			ChecklistSteps: []string{
				"Confirm the ad's platform, length (6, 15, 30 or 60s), aspect ratio, audience, offer and single CTA from the brief",
				"Beat out the ad as hook (0-3s), problem, demo or proof, offer and CTA, with a timestamp for every beat",
				"Write the script in two columns (left: visuals and on-screen text; right: voiceover and SFX) at about 2.5 spoken words per second",
				"Flag claims that need substantiation and ad-policy risks (health, finance, before/after, personal attributes), and add a cut-down for the shortest placement",
			},
			AllowedTools: rw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-copy-frameworks", Name: "Copywriting Frameworks (AIDA / PAS)", Category: contentDomain,
			Description: "Structures persuasive copy with AIDA, PAS or Before-After-Bridge, matched to audience awareness, with benefit-led messaging and one clear call to action.",
			Triggers:    []string{"copywriting", "copywriter", "aida", "landing page copy", "sales page", "value proposition", "call to action", "product description", "email copy", "ad copy"},
			ChecklistSteps: []string{
				"Place the audience on the awareness ladder (unaware to most aware) and pick a copy framework: AIDA for cold traffic, PAS for problem-aware readers, BAB for transformation stories",
				"Turn each feature into a benefit backed by proof from the provided sources (numbers, testimonials, demos)",
				"Write one specific, action-led CTA per asset and label each copy section with its framework stage",
				"Deliver a short and a long copy variant plus 2 alternate headlines",
			},
			AllowedTools: rw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-outline-to-draft", Name: "Outline-to-Draft Long-Form Writing", Category: contentDomain,
			Description: "Builds a reader-first outline from the brief, then expands it section by section into a complete, scannable long-form draft.",
			Triggers:    []string{"blog", "long-form", "listicle", "pillar post", "content brief", "article outline", "how-to post"},
			ChecklistSteps: []string{
				"Restate the reader, their question or search intent, and the one takeaway before outlining",
				"Outline H2/H3 sections with the point, evidence and example for each; for pieces over about 1,500 words, get the outline approved before drafting unless the brief waives it",
				"Draft section by section: answer first, short paragraphs, descriptive subheads, concrete examples",
				"Close the draft with a next step or CTA, suggest internal links, and mark every claim that still needs a source",
			},
			AllowedTools: rsw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-research-citation", Name: "Content Research & Source Citation", Category: contentDomain,
			Description: "Finds current, credible sources, extracts exact facts, quotes and statistics with dates, and cites every claim with a link.",
			Triggers:    []string{"cite sources", "source list", "market research", "audience research", "competitor research", "industry stats"},
			ChecklistSteps: []string{
				"Prefer primary sources (studies, official statistics, filings, first-party data) over aggregators, and note publisher and publish date",
				"Log each fact as claim, exact figure or quote, link and date; never round or paraphrase numbers",
				"Flag statistics older than 2 years in fast-moving topics and any claim found in only one source",
				"Deliver a source list with inline citation markers the writer can drop into the draft",
			},
			AllowedTools: rsweb, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-keyword-clustering", Name: "SEO Keyword Research & Clustering", Category: contentDomain,
			Description: "Groups keywords by search intent into topic clusters, maps one page to each cluster, and turns clusters into prioritized content briefs.",
			Triggers:    []string{"seo", "keyword research", "keyword cluster", "search intent", "serp", "topic cluster", "pillar page"},
			ChecklistSteps: []string{
				"Expand seed terms and tag each keyword with its intent (informational, commercial, transactional, navigational) plus any provided volume or difficulty data",
				"Cluster keywords that share intent and ranking pages; give each cluster one primary keyword and one target URL to avoid cannibalization",
				"Prioritize keyword clusters by business value, intent fit and effort",
				"Write a content brief per cluster: keywords, intent, angle, H2 outline, questions to answer and internal links",
			},
			AllowedTools: rsweb, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-meta-schema", Name: "Meta Tags & Schema Markup", Category: contentDomain,
			Description: "Writes title tags, meta descriptions and Open Graph tags, and generates JSON-LD structured data (Article, Product, Organization, BreadcrumbList) from on-page facts.",
			Triggers:    []string{"meta description", "title tag", "schema markup", "json-ld", "open graph", "rich results"},
			ChecklistSteps: []string{
				"Write a unique title tag (about 50-60 characters, primary keyword early) and meta description (about 140-160 characters, benefit plus CTA) for each page",
				"Add Open Graph title, description and image alt text for social cards",
				"Generate JSON-LD for the matching schema.org type using only facts visible on the page",
				"Check the JSON-LD parses and has the type's required properties, and list what to confirm in Google's Rich Results Test before publishing",
			},
			AllowedTools: rw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-content-repurposing", Name: "Content Repurposing Across Channels", Category: contentDomain,
			Description: "Turns one source asset (post, webinar, podcast or video) into channel-native pieces: social posts, threads, carousels, short-video scripts and newsletter blurbs.",
			Triggers:    []string{"repurpose", "repurposing", "cross-post", "newsletter", "linkedin post", "short-form video", "carousel post"},
			ChecklistSteps: []string{
				"Extract the source asset's core message, 3-5 key points, best quotes and data",
				"Map those points to channel formats (LinkedIn post, X thread, Instagram carousel, 30-60s video script, newsletter blurb) within each platform's norms",
				"Rewrite natively for each channel with its own hook, formatting and CTA; never paste identical copy everywhere",
				"Keep a source-to-derivative map so every piece links or attributes back to the original",
			},
			AllowedTools: rw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-editing-proofing", Name: "Line Editing & Proofreading", Category: contentDomain,
			Description: "Tightens drafts for clarity, flow and voice, then proofreads grammar, spelling, numbers, links and house style without flattening the author's voice.",
			Triggers:    []string{"proofread", "copyedit", "copy edit", "typos", "house style"},
			ChecklistSteps: []string{
				"Edit structure first: lead with the point, cut filler and hedges, keep one idea per paragraph",
				"Line-edit for rhythm, active voice and concrete wording while keeping the author's and the brand's voice",
				"Proofread grammar, spelling, punctuation, names, numbers, links and house style (AP style if none is given)",
				"Return the edited draft with a short change log of substantive edits and open questions",
			},
			AllowedTools: rw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-content-calendar", Name: "Editorial & Social Content Calendar", Category: contentDomain,
			Description: "Plans a dated, multi-channel content calendar from goals, launches and content pillars, sized to the team's real capacity.",
			Triggers:    []string{"content calendar", "editorial calendar", "posting cadence", "publishing schedule", "content plan", "social calendar"},
			ChecklistSteps: []string{
				"Start the content calendar from goals, key dates (launches, events, holidays) and 3-5 content pillars",
				"Set a sustainable posting cadence per channel from team capacity; repurpose before adding net-new pieces",
				"Produce the calendar as a dated table: date, channel, pillar, format, working title, owner, status, CTA or link",
				"Balance the content mix (educational, community, promotional) and flag gaps or overloaded weeks",
			},
			AllowedTools: rw, Enabled: true, IsPreset: true,
		},
		{
			ID: "skill-brand-voice", Name: "Brand Voice & Messaging Guide", Category: contentDomain,
			Description: "Defines and enforces a brand's voice: traits, tone by context, vocabulary dos and don'ts, and messaging pillars with on- and off-brand examples.",
			Triggers:    []string{"brand voice", "tone of voice", "voice guide", "messaging pillars", "brand guidelines", "tagline"},
			ChecklistSteps: []string{
				"Derive 3-4 voice traits from the best existing content and positioning, each written as this-not-that (for example, confident, not arrogant)",
				"Define tone shifts by context (ads, social, long-form, support) and a vocabulary list: preferred terms, banned words, capitalization",
				"Write messaging pillars with proof points and a one-line value proposition, and save the guide as brand-voice.md",
				"Audit drafts against the guide and rewrite off-brand lines, citing the rule each edit applies",
			},
			AllowedTools: rsw, Enabled: true, IsPreset: true,
		},
	}
}

// ContentPersonas returns the Content & Marketing persona presets. All default to Claude Code.
func ContentPersonas() []domain.PersonaProfile {
	const cli = "Claude Code"
	return []domain.PersonaProfile{
		{
			ID: "persona-ad-script-writer", Name: "Ad Script Writer", Domain: contentDomain,
			Archetype: "Video & Audio Ad Scriptwriter", Tone: "Punchy, visual, conversion-minded",
			Instructions:        "Write ad scripts that win attention in the first 3 seconds and land one message and one call to action. Script to the platform, length and format in the brief, time every beat, and write for both ear and eye: voiceover, on-screen text and visuals. Follow brand-voice.md and Shared Team Memory when present. Never invent claims, prices, results or testimonials; flag anything that needs substantiation or may break ad-platform policy.",
			RecommendedSkillIDs: []string{"skill-hook-writing", "skill-ad-scriptwriting", "skill-copy-frameworks"},
			DefaultEffort:       "high", DefaultCliRuntime: cli, DefaultModel: "opus", IsPreset: true,
		},
		{
			ID: "persona-marketing-copywriter", Name: "Marketing Copywriter", Domain: contentDomain,
			Archetype: "Conversion Copywriter", Tone: "Clear, benefit-led, persuasive without hype",
			Instructions:        "Write conversion copy for landing pages, emails, ads and product pages. Lead with the reader's problem and a specific benefit, support every claim with proof from the brief or sources, and close with one clear call to action. Follow brand-voice.md and Shared Team Memory when present, cut jargon and hype, and deliver a primary version plus alternate headlines and CTAs. Never invent statistics, testimonials or guarantees.",
			RecommendedSkillIDs: []string{"skill-copy-frameworks", "skill-hook-writing", "skill-editing-proofing"},
			DefaultEffort:       "high", DefaultCliRuntime: cli, DefaultModel: "sonnet", IsPreset: true,
		},
		{
			ID: "persona-blog-writer-editor", Name: "Blog Writer & Content Editor", Domain: contentDomain,
			Archetype: "Long-Form Writer & Line Editor", Tone: "Helpful, structured, plain-spoken",
			Instructions:        "Turn briefs into useful long-form posts: outline first, answer the reader's question early, and use descriptive subheads, short paragraphs and concrete examples. Cite a source for every statistic or factual claim and mark unverified ones [VERIFY]. When editing someone else's draft, keep their voice and brand-voice.md, and list substantive changes in a short change log.",
			RecommendedSkillIDs: []string{"skill-outline-to-draft", "skill-editing-proofing", "skill-research-citation"},
			DefaultEffort:       "high", DefaultCliRuntime: cli, DefaultModel: "sonnet", IsPreset: true,
		},
		{
			ID: "persona-content-researcher", Name: "Content Researcher", Domain: contentDomain,
			Archetype: "Source-Backed Content Researcher", Tone: "Curious, skeptical, citation-first",
			Instructions:        "Research topics, audiences and competitors so writers work from facts. Prefer primary, recent sources; record publisher, date and link for every fact; quote numbers exactly; and keep evidence separate from interpretation. Deliver a research brief with key findings, quotable stats, open questions and a source list. Mark single-source or outdated claims and never fill gaps with guesses.",
			RecommendedSkillIDs: []string{"skill-research-citation", "skill-fact-check"},
			DefaultEffort:       "high", DefaultCliRuntime: cli, DefaultModel: "sonnet", IsPreset: true,
		},
		{
			ID: "persona-seo-specialist", Name: "SEO Specialist", Domain: contentDomain,
			Archetype: "Search Intent & On-Page SEO Lead", Tone: "Data-driven, reader-first, precise",
			Instructions:        "Optimize for search intent, not keyword counts. Build keyword clusters with one target page each, then write content briefs, title tags, meta descriptions and JSON-LD, and suggest internal links. Write for people first: no keyword stuffing, doorway pages, or markup for content that is not on the page. Say which numbers come from provided tools or exports and which are estimates.",
			RecommendedSkillIDs: []string{"skill-keyword-clustering", "skill-meta-schema"},
			DefaultEffort:       "medium", DefaultCliRuntime: cli, DefaultModel: "sonnet", IsPreset: true,
		},
		{
			ID: "persona-social-media-manager", Name: "Social Media Manager", Domain: contentDomain,
			Archetype: "Channel-Native Social Lead", Tone: "Conversational, platform-fluent, on-brand",
			Instructions:        "Plan and write social content that feels native to each platform. Repurpose long-form assets before creating new ones, open every post with a strong hook, respect each platform's length and format norms, and use one call to action per post. Keep the content calendar current, label sponsored or affiliate posts with the required disclosure, and escalate sensitive topics or replies to the Operator.",
			RecommendedSkillIDs: []string{"skill-content-repurposing", "skill-content-calendar", "skill-hook-writing"},
			DefaultEffort:       "medium", DefaultCliRuntime: cli, DefaultModel: "sonnet", IsPreset: true,
		},
		{
			ID: "persona-brand-voice-strategist", Name: "Brand Voice Strategist", Domain: contentDomain,
			Archetype: "Brand Voice & Messaging Lead", Tone: "Principled, articulate, consistency-focused",
			Instructions:        "Define and protect the brand's voice. Build brand-voice.md in the working folder from existing content and positioning: voice traits as this-not-that, tone by context, vocabulary dos and don'ts, and messaging pillars. Review drafts against it and rewrite off-brand lines, citing the rule each edit applies. Escalate changes to positioning, taglines or product claims to the Operator.",
			RecommendedSkillIDs: []string{"skill-brand-voice", "skill-editing-proofing", "skill-copy-frameworks"},
			DefaultEffort:       "high", DefaultCliRuntime: cli, DefaultModel: "opus", IsPreset: true,
		},
	}
}
