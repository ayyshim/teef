import type { AgentTeam } from '../types/board';

/** A team with no allowed workspaces is available in every workspace. */
export function isTeamAllowed(
  team: Pick<AgentTeam, 'allowedWorkspaceIds'>,
  workspaceId: string
): boolean {
  const allowed = team.allowedWorkspaceIds;
  return !Array.isArray(allowed) || allowed.length === 0 || allowed.includes(workspaceId);
}

export function teamsForWorkspace<T extends Pick<AgentTeam, 'allowedWorkspaceIds'>>(
  teams: T[],
  workspaceId: string
): T[] {
  return teams.filter((t) => isTeamAllowed(t, workspaceId));
}

/** Keep the active team if allowed in the workspace, else the first allowed team, else none. */
export function resolveActiveTeamId(
  teams: Pick<AgentTeam, 'id' | 'allowedWorkspaceIds'>[],
  workspaceId: string,
  activeTeamId: string
): string {
  const allowed = teamsForWorkspace(teams, workspaceId);
  if (activeTeamId && allowed.some((t) => t.id === activeTeamId)) return activeTeamId;
  return allowed[0]?.id ?? '';
}
