import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { CLI_MODEL_PRESETS, DOMAIN_TAGS, INITIAL_PERSONAS, INITIAL_SKILLS } from './ideCatalog';

// Run with: JITI_JSX=1 node --import jiti/register --test src/data/ideCatalog.test.ts

const CONTENT = 'Content & Marketing';

describe('preset catalog', () => {
  it('has unique ids', () => {
    const dup = (ids: string[]) => ids.filter((id, i) => ids.indexOf(id) !== i);
    assert.deepEqual(dup(INITIAL_SKILLS.map((s) => s.id)), []);
    assert.deepEqual(dup(INITIAL_PERSONAS.map((p) => p.id)), []);
  });

  it('resolves every recommended skill', () => {
    const ids = new Set(INITIAL_SKILLS.map((s) => s.id));
    for (const p of INITIAL_PERSONAS) {
      for (const id of p.recommendedSkillIds) assert.ok(ids.has(id), `${p.id} -> ${id}`);
    }
  });

  it('adds 7 content personas and 11 content skills', () => {
    assert.equal(INITIAL_PERSONAS.filter((p) => p.domain === CONTENT).length, 7);
    const skills = INITIAL_SKILLS.filter((s) => s.category === CONTENT);
    assert.equal(skills.length, 11);
    for (const s of skills) assert.equal(s.checklistSteps.length, 4, s.id);
    assert.ok(DOMAIN_TAGS.includes(CONTENT));
  });

  it('gives content personas a default CLI and a model that CLI offers', () => {
    for (const p of INITIAL_PERSONAS.filter((p) => p.domain === CONTENT)) {
      assert.ok(p.defaultCliRuntime, p.id);
      assert.ok(CLI_MODEL_PRESETS[p.defaultCliRuntime!].includes(p.defaultModel ?? ''), p.id);
    }
  });
});
