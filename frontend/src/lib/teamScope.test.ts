import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { isTeamAllowed, mergeWorkspaceTeams, resolveActiveTeamId, teamsForWorkspace } from './teamScope';

// Run with: node --import jiti/register --test src/lib/teamScope.test.ts

const team = (id: string, allowedWorkspaceIds: string[]) => ({ id, allowedWorkspaceIds });

describe('team workspace scoping', () => {
  it('treats an empty allowed list as all workspaces', () => {
    assert.equal(isTeamAllowed(team('a', []), 'ws-1'), true);
    assert.equal(isTeamAllowed({ allowedWorkspaceIds: undefined as unknown as string[] }, 'ws-1'), true);
  });

  it('allows only listed workspaces otherwise', () => {
    const t = team('a', ['ws-1']);
    assert.equal(isTeamAllowed(t, 'ws-1'), true);
    assert.equal(isTeamAllowed(t, 'ws-2'), false);
  });

  it('lists only teams allowed in the workspace', () => {
    const teams = [team('all', []), team('one', ['ws-1']), team('two', ['ws-2'])];
    assert.deepEqual(teamsForWorkspace(teams, 'ws-1').map((t) => t.id), ['all', 'one']);
    assert.deepEqual(teamsForWorkspace(teams, 'ws-3').map((t) => t.id), ['all']);
  });

  it('merges a fresh workspace list without dropping teams moved elsewhere', () => {
    const moved = team('moved', ['ws-2']);
    const fresh = team('all', []);
    const merged = mergeWorkspaceTeams([team('gone', ['ws-1']), moved, team('all', [])], 'ws-1', [fresh]);
    assert.deepEqual(merged.map((t) => t.id), ['moved', 'all']);
    assert.equal(merged[1], fresh);
    const widened = team('moved', ['ws-1', 'ws-2']);
    assert.deepEqual(mergeWorkspaceTeams([moved], 'ws-1', [widened]), [widened]);
  });

  it('keeps the active team when it is allowed', () => {
    const teams = [team('one', ['ws-1']), team('all', [])];
    assert.equal(resolveActiveTeamId(teams, 'ws-1', 'all'), 'all');
  });

  it('falls back to an allowed team when the active team is not allowed', () => {
    const teams = [team('two', ['ws-2']), team('all', [])];
    assert.equal(resolveActiveTeamId(teams, 'ws-1', 'two'), 'all');
  });

  it('falls back to none when no team is allowed', () => {
    const teams = [team('two', ['ws-2'])];
    assert.equal(resolveActiveTeamId(teams, 'ws-1', 'two'), '');
    assert.equal(resolveActiveTeamId([], 'ws-1', ''), '');
  });

  it('treats a null allowed list from JSON as all workspaces', () => {
    assert.equal(isTeamAllowed({ allowedWorkspaceIds: null as unknown as string[] }, 'ws-1'), true);
  });

  it('reflects an edited allowed list immediately', () => {
    const before = [team('t', ['ws-1']), team('all', [])];
    assert.deepEqual(teamsForWorkspace(before, 'ws-2').map((t) => t.id), ['all']);
    const widened = before.map((t) => (t.id === 't' ? { ...t, allowedWorkspaceIds: ['ws-1', 'ws-2'] } : t));
    assert.deepEqual(teamsForWorkspace(widened, 'ws-2').map((t) => t.id), ['t', 'all']);
    const narrowed = widened.map((t) => (t.id === 't' ? { ...t, allowedWorkspaceIds: ['ws-2'] } : t));
    assert.deepEqual(teamsForWorkspace(narrowed, 'ws-1').map((t) => t.id), ['all']);
    assert.equal(resolveActiveTeamId(narrowed, 'ws-1', 't'), 'all');
  });
});
