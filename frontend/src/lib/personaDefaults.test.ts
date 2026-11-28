import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { ClientDevice, PersonaProfile, RuntimeEngine } from '../types/board';
import { personaRuntimeDefaults } from './personaDefaults';

// Run with: JITI_JSX=1 node --import jiti/register --test src/lib/personaDefaults.test.ts

const persona: PersonaProfile = {
  id: 'p',
  name: 'P',
  domain: 'Content & Marketing',
  archetype: 'A',
  tone: 't',
  instructions: 'i',
  recommendedSkillIds: [],
  defaultEffort: 'medium',
  defaultCliRuntime: 'Claude Code',
  defaultModel: 'opus',
};

const device = (status: ClientDevice['status'], clis: RuntimeEngine[]): ClientDevice => ({
  id: 'd',
  name: 'd',
  hostname: 'd',
  os: 'macOS',
  status,
  location: '',
  installedClis: clis,
  directories: [],
  lastSeen: '',
});

describe('personaRuntimeDefaults', () => {
  it('uses the persona CLI and model when an online device has it', () => {
    const r = personaRuntimeDefaults(persona, [device('online', ['Claude Code'])], 'Gemini CLI');
    assert.deepEqual(r, { cliRuntime: 'Claude Code', model: 'opus', effortLevel: 'medium' });
  });

  it('falls back, without a model, when online devices lack the persona CLI', () => {
    const r = personaRuntimeDefaults(persona, [device('online', ['Gemini CLI'])], 'Gemini CLI');
    assert.equal(r.cliRuntime, 'Gemini CLI');
    assert.equal(r.model, undefined);
  });

  it('keeps the persona CLI and model when no device is online', () => {
    const r = personaRuntimeDefaults(persona, [device('offline', ['Gemini CLI'])], 'Gemini CLI');
    assert.equal(r.cliRuntime, 'Claude Code');
    assert.equal(r.model, 'opus');
    assert.equal(personaRuntimeDefaults(persona, [], 'Gemini CLI').cliRuntime, 'Claude Code');
  });

  it('uses the fallback CLI and the persona effort for a persona without defaults', () => {
    const plain = { ...persona, defaultCliRuntime: undefined, defaultModel: undefined };
    assert.deepEqual(personaRuntimeDefaults(plain, [], 'Codex CLI'), {
      cliRuntime: 'Codex CLI',
      model: undefined,
      effortLevel: 'medium',
    });
  });

  it('returns only the fallback CLI without a persona', () => {
    assert.deepEqual(personaRuntimeDefaults(undefined, [], 'OpenCode'), {
      cliRuntime: 'OpenCode',
      model: undefined,
      effortLevel: undefined,
    });
  });
});
