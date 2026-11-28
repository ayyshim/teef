import type { ClientDevice, EffortLevel, PersonaProfile, RuntimeEngine } from '../types/board';

// Runtime settings a new member or suggestion takes from its persona.
// The persona's CLI is used unless devices are online and none of them has it.
export function personaRuntimeDefaults(
  persona: PersonaProfile | undefined,
  devices: ClientDevice[],
  fallbackCli: RuntimeEngine
): { cliRuntime: RuntimeEngine; model?: string; effortLevel?: EffortLevel } {
  const personaCli = persona?.defaultCliRuntime;
  const online = devices.filter((d) => d.status !== 'offline');
  const available = !online.length || online.some((d) => d.installedClis.includes(personaCli as RuntimeEngine));
  const cliRuntime = personaCli && available ? personaCli : fallbackCli;
  return {
    cliRuntime,
    model: cliRuntime === personaCli ? persona?.defaultModel || undefined : undefined,
    effortLevel: persona?.defaultEffort,
  };
}
