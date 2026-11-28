import React, { useEffect, useState } from 'react';
import {
  Bell,
  Bot,
  Check,
  Copy,
  Loader2,
  LogOut,
  Mail,
  Send,
  Settings2,
  Shield,
  ShieldCheck,
  ShieldOff,
  Sparkles,
  X,
} from 'lucide-react';
import {
  AuthStatus,
  DiscordConfigInput,
  EmailConfigInput,
  EmailProvider,
  hubApi,
  HubSettingsMasked,
  OrchestratorConfigInput,
  OrchestratorProvider,
} from '../lib/api';

interface SecurityModalProps {
  open: boolean;
  authStatus: AuthStatus;
  onClose: () => void;
  onAuthChanged: () => void;
}

const EMAIL_PROVIDERS: { id: EmailProvider; label: string }[] = [
  { id: 'none', label: 'Console (Dev)' },
  { id: 'smtp', label: 'SMTP' },
  { id: 'ses', label: 'AWS SES' },
  { id: 'resend', label: 'Resend' },
  { id: 'postmark', label: 'Postmark' },
];

const ORCHESTRATOR_PROVIDERS: { id: OrchestratorProvider; label: string; hint: string }[] = [
  { id: 'auto', label: 'Auto (Recommended)', hint: 'Uses API key / env key if configured, otherwise your connected teefd CLI' },
  { id: 'device_cli', label: 'Device CLI (teefd)', hint: 'Runs flagship Claude Code / Antigravity / Gemini / Codex CLI on your paired machine' },
  { id: 'anthropic', label: 'Anthropic API', hint: 'Direct Messages API (claude-opus-4-1, claude-sonnet-4-5)' },
  { id: 'openai', label: 'OpenAI / Compatible', hint: 'OpenAI, OpenRouter, Ollama, or any /v1/chat/completions endpoint' },
  { id: 'gemini', label: 'Google Gemini API', hint: 'Direct Gemini API (gemini-2.5-pro, gemini-2.5-flash)' },
];

export const SecurityModal: React.FC<SecurityModalProps> = ({
  open,
  authStatus,
  onClose,
  onAuthChanged,
}) => {
  const [tab, setTab] = useState<'security' | 'orchestrator' | 'hub'>('orchestrator');

  // 2FA state
  const [setupData, setSetupData] = useState<{ secret: string; otpauthUri: string } | null>(null);
  const [code, setCode] = useState('');
  const [copied, setCopied] = useState(false);

  // Hub settings state
  const [loadedSettings, setLoadedSettings] = useState<HubSettingsMasked | null>(null);
  const [instanceTitle, setInstanceTitle] = useState('Teef');
  const [publicUrl, setPublicUrl] = useState('');
  const [adminEmail, setAdminEmail] = useState('');
  const [allowedDomainsText, setAllowedDomainsText] = useState('');
  const [email, setEmail] = useState<EmailConfigInput>({
    provider: 'none',
    fromEmail: '',
    fromName: 'Teef',
    smtpHost: '',
    smtpPort: '587',
    smtpUser: '',
    smtpPass: '',
    sesRegion: 'us-east-1',
    sesAccessKey: '',
    sesSecretKey: '',
    apiKey: '',
  });
  const [discord, setDiscord] = useState<DiscordConfigInput>({
    enabled: false,
    webhookUrl: '',
    channelLabel: '',
    notifyGoals: true,
    notifyGates: true,
    notifySteer: true,
    notifyDisband: true,
    notifyDevice: true,
  });
  const [orchestratorCfg, setOrchestratorCfg] = useState<OrchestratorConfigInput>({
    provider: 'auto',
    model: '',
    apiKey: '',
    clearApiKey: false,
    baseUrl: '',
    cliRuntime: 'auto',
    effortLevel: 'low',
    customSystemPrompt: '',
  });

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setNotice(null);
    void hubApi
      .getSettings()
      .then((s) => {
        setLoadedSettings(s);
        setInstanceTitle(s.instanceTitle || 'Teef');
        setPublicUrl(s.publicUrl || window.location.origin);
        setAdminEmail(s.adminEmail || authStatus.user?.email || '');
        setAllowedDomainsText((s.allowedEmailDomains ?? []).join(', '));
        setEmail({
          provider: s.email.provider || 'none',
          fromEmail: s.email.fromEmail || '',
          fromName: s.email.fromName || s.instanceTitle || 'Teef',
          smtpHost: s.email.smtpHost || '',
          smtpPort: s.email.smtpPort || '587',
          smtpUser: s.email.smtpUser || '',
          smtpPass: '',
          sesRegion: s.email.sesRegion || 'us-east-1',
          sesAccessKey: s.email.sesAccessKey || '',
          sesSecretKey: '',
          apiKey: '',
        });
        setDiscord({
          enabled: s.discord.enabled,
          webhookUrl: '',
          channelLabel: s.discord.channelLabel || '',
          notifyGoals: s.discord.notifyGoals,
          notifyGates: s.discord.notifyGates,
          notifySteer: s.discord.notifySteer,
          notifyDisband: s.discord.notifyDisband,
          notifyDevice: s.discord.notifyDevice,
        });
        if (s.orchestrator) {
          setOrchestratorCfg({
            provider: s.orchestrator.provider || 'auto',
            model: s.orchestrator.model || '',
            apiKey: '',
            clearApiKey: false,
            baseUrl: s.orchestrator.baseUrl || '',
            cliRuntime: s.orchestrator.cliRuntime || 'auto',
            effortLevel: s.orchestrator.effortLevel || 'low',
            customSystemPrompt: s.orchestrator.customSystemPrompt || '',
          });
        }
      })
      .catch(() => {
        // offline local preview
      });
  }, [open, authStatus.user?.email]);

  if (!open) return null;

  const user = authStatus.user;
  const totpEnabled = Boolean(user?.totpEnabled);

  const handleStartSetup = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const data = await hubApi.setupTotp();
      setSetupData(data);
      setCode('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to start 2FA setup');
    } finally {
      setBusy(false);
    }
  };

  const handleConfirmSetup = async (e: React.FormEvent) => {
    e.preventDefault();
    if (code.length !== 6) return;
    setBusy(true);
    setError(null);
    try {
      await hubApi.confirmTotp(code);
      setSetupData(null);
      setCode('');
      setNotice('2FA TOTP enabled. Future magic-link sign-ins will require a 6-digit code.');
      onAuthChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Verification failed');
    } finally {
      setBusy(false);
    }
  };

  const handleDisable = async (e: React.FormEvent) => {
    e.preventDefault();
    if (code.length !== 6) return;
    setBusy(true);
    setError(null);
    try {
      await hubApi.disableTotp(code);
      setCode('');
      setNotice('2FA TOTP disabled.');
      onAuthChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not disable 2FA');
    } finally {
      setBusy(false);
    }
  };

  const handleSaveHubSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const updated = await hubApi.updateSettings({
        instanceTitle,
        publicUrl,
        adminEmail,
        // Only send once settings loaded, so a failed load never clears the list.
        ...(loadedSettings
          ? { allowedEmailDomains: allowedDomainsText.split(/[\s,]+/).filter(Boolean) }
          : {}),
        email,
        discord,
        orchestrator: orchestratorCfg,
      });
      setLoadedSettings(updated);
      setAllowedDomainsText((updated.allowedEmailDomains ?? []).join(', '));
      setOrchestratorCfg((prev) => ({ ...prev, apiKey: '', clearApiKey: false }));
      setNotice('Hub settings saved.');
      onAuthChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save Hub settings');
    } finally {
      setBusy(false);
    }
  };

  const handleTestOrchestrator = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const res = await hubApi.testOrchestrator({ orchestrator: orchestratorCfg });
      setNotice(`Connected (${res.backend}): ${res.reply}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Orchestrator AI test failed');
    } finally {
      setBusy(false);
    }
  };

  const handleTestEmail = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const res = await hubApi.testEmail({
        to: adminEmail || user?.email || '',
        instanceTitle,
        email,
      });
      setNotice(`Test email dispatched via ${res.provider}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Test email failed');
    } finally {
      setBusy(false);
    }
  };

  const handleTestDiscord = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await hubApi.testDiscord({ instanceTitle, discord });
      setNotice('Test Orchestrator notice posted to Discord.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Discord webhook test failed');
    } finally {
      setBusy(false);
    }
  };

  const handleLogout = async () => {
    await hubApi.logout();
    onClose();
    onAuthChanged();
  };

  const inputCls =
    'w-full text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]';

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-xl max-h-[86vh] rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl flex flex-col overflow-hidden"
      >
        <div className="px-5 py-4 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between shrink-0">
          <div>
            <h2 className="font-display text-base font-semibold text-[#14171F] dark:text-[#F1F4F9]">
              Hub Settings &amp; Security
            </h2>
            <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
              {user?.displayName || 'Operator'} · {user?.email || 'local'}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close settings modal"
            className="p-1.5 rounded-lg text-[#5B6270] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="px-5 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center gap-6 text-xs font-medium shrink-0">
          <button
            type="button"
            onClick={() => setTab('orchestrator')}
            className={`inline-flex items-center gap-1.5 py-2.5 border-b-2 transition-colors cursor-pointer ${
              tab === 'orchestrator'
                ? 'border-[#E05A47] text-[#14171F] dark:text-[#F1F4F9]'
                : 'border-transparent text-[#5B6270] dark:text-[#94A0B8]'
            }`}
          >
            <Bot className="w-3.5 h-3.5" />
            <span>Orchestrator AI</span>
          </button>
          <button
            type="button"
            onClick={() => setTab('security')}
            className={`inline-flex items-center gap-1.5 py-2.5 border-b-2 transition-colors cursor-pointer ${
              tab === 'security'
                ? 'border-[#E05A47] text-[#14171F] dark:text-[#F1F4F9]'
                : 'border-transparent text-[#5B6270] dark:text-[#94A0B8]'
            }`}
          >
            <Shield className="w-3.5 h-3.5" />
            <span>Account &amp; 2FA</span>
          </button>
          <button
            type="button"
            onClick={() => setTab('hub')}
            className={`inline-flex items-center gap-1.5 py-2.5 border-b-2 transition-colors cursor-pointer ${
              tab === 'hub'
                ? 'border-[#E05A47] text-[#14171F] dark:text-[#F1F4F9]'
                : 'border-transparent text-[#5B6270] dark:text-[#94A0B8]'
            }`}
          >
            <Settings2 className="w-3.5 h-3.5" />
            <span>Instance, Email &amp; Discord</span>
          </button>
        </div>

        <div className="p-5 overflow-y-auto space-y-4">
          {error && (
            <div className="px-3 py-2 rounded-lg bg-[#FEF2F2] dark:bg-[#2A161A] text-xs text-[#B91C1C] dark:text-[#FCA5A5]">
              {error}
            </div>
          )}
          {notice && (
            <div className="px-3 py-2 rounded-lg bg-[#F0FDF4] dark:bg-[#12261C] text-xs text-[#15803D] dark:text-[#86EFAC]">
              {notice}
            </div>
          )}

          {tab === 'orchestrator' && (
            <form onSubmit={handleSaveHubSettings} autoComplete="off" className="space-y-4">
              <div className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E5E2D9] dark:border-[#232A38] space-y-3">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                    <Sparkles className="w-3.5 h-3.5 text-[#E05A47]" />
                    <span>Lead Orchestrator Brain</span>
                  </div>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={handleTestOrchestrator}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-[#E05A47] hover:underline disabled:opacity-45 cursor-pointer"
                  >
                    <Send className="w-3 h-3" />
                    Test Orchestrator AI
                  </button>
                </div>

                <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                  Powers Hub Orchestrator conversations, architectural planning, live <code className="font-mono">@device&gt;/path</code> file reading, and intelligent task decomposition across your team.
                </p>

                <div className="flex flex-wrap gap-1.5">
                  {ORCHESTRATOR_PROVIDERS.map((p) => (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => setOrchestratorCfg((c) => ({ ...c, provider: p.id }))}
                      className={`px-2.5 py-1 rounded-md border text-[11px] cursor-pointer ${
                        orchestratorCfg.provider === p.id
                          ? 'border-[#E05A47] bg-[#E05A47]/15 text-[#E05A47] font-medium'
                          : 'border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8]'
                      }`}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
                <p className="text-[11px] text-[#8D93A0]">
                  {ORCHESTRATOR_PROVIDERS.find((p) => p.id === orchestratorCfg.provider)?.hint}
                </p>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1">
                      Model Override (leave blank for flagship default)
                    </label>
                    <input
                      type="text"
                      name="teef-orchestrator-model"
                      autoComplete="off"
                      data-1p-ignore="true"
                      data-lpignore="true"
                      value={orchestratorCfg.model || ''}
                      onChange={(e) => setOrchestratorCfg((c) => ({ ...c, model: e.target.value }))}
                      placeholder={
                        orchestratorCfg.provider === 'anthropic'
                          ? 'claude-opus-4-1'
                          : orchestratorCfg.provider === 'gemini'
                            ? 'gemini-2.5-pro'
                            : orchestratorCfg.provider === 'openai'
                              ? 'gpt-5'
                              : 'opus / gemini-4-neon-high'
                      }
                      className={`${inputCls} font-mono`}
                    />
                  </div>

                  {(orchestratorCfg.provider === 'auto' || orchestratorCfg.provider === 'device_cli') && (
                    <div>
                      <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        Preferred Device CLI
                      </label>
                      <select
                        value={orchestratorCfg.cliRuntime || 'auto'}
                        onChange={(e) =>
                          setOrchestratorCfg((c) => ({ ...c, cliRuntime: e.target.value }))
                        }
                        className={inputCls}
                      >
                        <option value="auto">Auto (smartest installed CLI)</option>
                        <option value="Claude Code">Claude Code</option>
                        <option value="Antigravity CLI">Antigravity CLI</option>
                        <option value="Gemini CLI">Gemini CLI</option>
                        <option value="Codex CLI">Codex CLI</option>
                        <option value="OpenCode">OpenCode</option>
                      </select>
                    </div>
                  )}

                  {(orchestratorCfg.provider === 'auto' || orchestratorCfg.provider === 'device_cli') && (
                    <div>
                      <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        Reasoning Effort
                      </label>
                      <select
                        value={orchestratorCfg.effortLevel || 'low'}
                        onChange={(e) =>
                          setOrchestratorCfg((c) => ({ ...c, effortLevel: e.target.value }))
                        }
                        className={inputCls}
                      >
                        <option value="low">Low (Fastest — Recommended)</option>
                        <option value="medium">Medium</option>
                        <option value="high">High</option>
                        <option value="xhigh">Extra High</option>
                        <option value="max">Max</option>
                      </select>
                    </div>
                  )}

                  {(orchestratorCfg.provider === 'anthropic' ||
                    orchestratorCfg.provider === 'openai' ||
                    orchestratorCfg.provider === 'gemini') && (
                    <div className={orchestratorCfg.provider === 'openai' ? '' : 'sm:col-span-2'}>
                      <div className="flex items-center justify-between mb-1">
                        <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                          API Key
                        </label>
                        {loadedSettings?.orchestrator?.hasApiKey && !orchestratorCfg.clearApiKey && (
                          <button
                            type="button"
                            onClick={() =>
                              setOrchestratorCfg((c) => ({ ...c, apiKey: '', clearApiKey: true }))
                            }
                            className="text-[10.5px] text-[#DC2626] hover:underline cursor-pointer"
                          >
                            Clear saved key
                          </button>
                        )}
                      </div>
                      <input
                        type="password"
                        name="teef-orchestrator-apikey"
                        autoComplete="new-password"
                        data-1p-ignore="true"
                        data-lpignore="true"
                        value={orchestratorCfg.apiKey || ''}
                        onChange={(e) =>
                          setOrchestratorCfg((c) => ({
                            ...c,
                            apiKey: e.target.value,
                            clearApiKey: false,
                          }))
                        }
                        placeholder={
                          orchestratorCfg.clearApiKey
                            ? 'Saved key will be cleared on Save'
                            : loadedSettings?.orchestrator?.hasApiKey
                              ? '•••••••• (saved — leave blank to keep)'
                              : 'Paste provider API key (or set env var)'
                        }
                        className={`${inputCls} font-mono`}
                      />
                    </div>
                  )}

                  {(orchestratorCfg.provider === 'auto' || orchestratorCfg.provider === 'device_cli') &&
                    loadedSettings?.orchestrator?.hasApiKey &&
                    !orchestratorCfg.clearApiKey && (
                      <div className="sm:col-span-2 flex items-center justify-between gap-2 px-3 py-2 rounded-lg bg-[#FFFBEB] dark:bg-[#261E11] border border-[#D97706]/30 text-[11px] text-[#B45309] dark:text-[#FCD34D]">
                        <span>A direct API key is currently saved and overrides Device CLI in Auto mode.</span>
                        <button
                          type="button"
                          onClick={() =>
                            setOrchestratorCfg((c) => ({ ...c, apiKey: '', clearApiKey: true }))
                          }
                          className="font-semibold underline shrink-0 cursor-pointer"
                        >
                          Clear API key
                        </button>
                      </div>
                    )}

                  {orchestratorCfg.provider === 'openai' && (
                    <div>
                      <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        Base URL (optional — OpenRouter / Ollama)
                      </label>
                      <input
                        type="text"
                        name="teef-orchestrator-baseurl"
                        autoComplete="off"
                        value={orchestratorCfg.baseUrl || ''}
                        onChange={(e) => setOrchestratorCfg((c) => ({ ...c, baseUrl: e.target.value }))}
                        placeholder="https://api.openai.com/v1"
                        className={`${inputCls} font-mono`}
                      />
                    </div>
                  )}
                </div>

                <div>
                  <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1">
                    Custom Orchestrator Guidelines (optional)
                  </label>
                  <textarea
                    rows={2}
                    value={orchestratorCfg.customSystemPrompt || ''}
                    onChange={(e) =>
                      setOrchestratorCfg((c) => ({ ...c, customSystemPrompt: e.target.value }))
                    }
                    placeholder="e.g. Always propose a short architecture plan before dispatching backend changes..."
                    className={inputCls}
                  />
                </div>
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={busy}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-45 text-white text-xs font-medium cursor-pointer"
                >
                  {busy && <Loader2 className="w-3.5 h-3.5 animate-spin" />}
                  <span>Save Orchestrator Settings</span>
                </button>
              </div>
            </form>
          )}

          {tab === 'security' && (
            <>
              <div className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E5E2D9] dark:border-[#232A38] space-y-3">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2 text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                    {totpEnabled ? (
                      <ShieldCheck className="w-4 h-4 text-[#16A34A]" />
                    ) : (
                      <Shield className="w-4 h-4 text-[#5B6270]" />
                    )}
                    <span>2FA Authenticator App (TOTP)</span>
                  </div>
                  <span
                    className={`text-[11px] font-medium ${
                      totpEnabled ? 'text-[#16A34A] dark:text-[#4ADE80]' : 'text-[#8D93A0]'
                    }`}
                  >
                    {totpEnabled ? 'Enabled' : 'Optional · Off'}
                  </span>
                </div>

                {!authStatus.authRequired ? (
                  <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
                    Hub started with <code className="font-mono">--no-auth</code>. Restart{' '}
                    <code className="font-mono">teef</code> without <code className="font-mono">--no-auth</code> to use Magic Link + TOTP sign-in.
                  </p>
                ) : totpEnabled ? (
                  <form onSubmit={handleDisable} className="space-y-2.5">
                    <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
                      Enter a current 6-digit code from your authenticator app to turn off 2FA.
                    </p>
                    <div className="flex items-center gap-2">
                      <input
                        inputMode="numeric"
                        maxLength={6}
                        value={code}
                        onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
                        placeholder="123456"
                        className={`${inputCls} flex-1 font-mono-tabular`}
                      />
                      <button
                        type="submit"
                        disabled={code.length !== 6 || busy}
                        className="inline-flex items-center gap-1 px-3 py-2 rounded-lg border border-[#DC2626]/40 text-[#DC2626] text-xs font-medium disabled:opacity-40 cursor-pointer"
                      >
                        <ShieldOff className="w-3.5 h-3.5" />
                        Disable 2FA
                      </button>
                    </div>
                  </form>
                ) : setupData ? (
                  <form onSubmit={handleConfirmSetup} className="space-y-3">
                    <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                      Add this key to 1Password, Google Authenticator, or Authy, then enter the generated 6-digit code below.
                    </p>
                    <div className="p-2.5 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] flex items-center justify-between gap-2">
                      <code className="font-mono text-xs break-all text-[#14171F] dark:text-[#F1F4F9]">
                        {setupData.secret}
                      </code>
                      <button
                        type="button"
                        onClick={() => {
                          navigator.clipboard?.writeText(setupData.secret);
                          setCopied(true);
                          window.setTimeout(() => setCopied(false), 1600);
                        }}
                        className="p-1.5 rounded text-[#5B6270] hover:text-[#E05A47] cursor-pointer shrink-0"
                      >
                        {copied ? <Check className="w-3.5 h-3.5 text-[#16A34A]" /> : <Copy className="w-3.5 h-3.5" />}
                      </button>
                    </div>
                    <div className="text-[10.5px] font-mono text-[#8D93A0] break-all">
                      {setupData.otpauthUri}
                    </div>
                    <div className="flex items-center gap-2">
                      <input
                        autoFocus
                        inputMode="numeric"
                        maxLength={6}
                        value={code}
                        onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
                        placeholder="Enter 6-digit code"
                        className={`${inputCls} flex-1 font-mono-tabular`}
                      />
                      <button
                        type="submit"
                        disabled={code.length !== 6 || busy}
                        className="px-3.5 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-40 text-white text-xs font-medium cursor-pointer"
                      >
                        Confirm
                      </button>
                    </div>
                  </form>
                ) : (
                  <div className="flex items-center justify-between gap-3">
                    <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
                      Add an authenticator code check after Magic Link sign-in.
                    </p>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={handleStartSetup}
                      className="px-3 py-1.5 rounded-lg bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#14171F] text-xs font-medium whitespace-nowrap shrink-0 cursor-pointer"
                    >
                      Enable 2FA
                    </button>
                  </div>
                )}
              </div>

              {authStatus.authRequired && (
                <div className="pt-2 border-t border-[#ECEAE3] dark:border-[#232A38] flex justify-end">
                  <button
                    type="button"
                    onClick={handleLogout}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#5B6270] hover:text-[#DC2626] hover:border-[#DC2626]/50 cursor-pointer"
                  >
                    <LogOut className="w-3.5 h-3.5" />
                    <span>Sign Out</span>
                  </button>
                </div>
              )}
            </>
          )}

          {tab === 'hub' && (
            <form onSubmit={handleSaveHubSettings} className="space-y-4">
              <div className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E5E2D9] dark:border-[#232A38] space-y-3">
                <div className="text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                  Hub Identity
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1">
                      Instance Title
                    </label>
                    <input
                      value={instanceTitle}
                      onChange={(e) => setInstanceTitle(e.target.value)}
                      className={inputCls}
                    />
                  </div>
                  <div>
                    <label className="block text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1">
                      Public Hub URL
                    </label>
                    <input
                      value={publicUrl}
                      onChange={(e) => setPublicUrl(e.target.value)}
                      className={`${inputCls} font-mono`}
                    />
                  </div>
                </div>
              </div>

              <div className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E5E2D9] dark:border-[#232A38] space-y-3">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                    <Mail className="w-3.5 h-3.5 text-[#E05A47]" />
                    <span>Email Delivery</span>
                  </div>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={handleTestEmail}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-[#E05A47] hover:underline cursor-pointer"
                  >
                    <Send className="w-3 h-3" />
                    Test Email
                  </button>
                </div>

                <div className="flex flex-wrap gap-1.5">
                  {EMAIL_PROVIDERS.map((p) => (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => setEmail((c) => ({ ...c, provider: p.id }))}
                      className={`px-2.5 py-1 rounded-md border text-[11px] cursor-pointer ${
                        email.provider === p.id
                          ? 'border-[#E05A47] bg-[#E05A47]/15 text-[#E05A47] font-medium'
                          : 'border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8]'
                      }`}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>

                {email.provider !== 'none' && (
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                    <input
                      value={email.fromEmail}
                      onChange={(e) => setEmail((c) => ({ ...c, fromEmail: e.target.value }))}
                      placeholder="From email"
                      className={inputCls}
                    />
                    <input
                      value={email.fromName}
                      onChange={(e) => setEmail((c) => ({ ...c, fromName: e.target.value }))}
                      placeholder="From name"
                      className={inputCls}
                    />
                    {email.provider === 'smtp' && (
                      <>
                        <input
                          value={email.smtpHost || ''}
                          onChange={(e) => setEmail((c) => ({ ...c, smtpHost: e.target.value }))}
                          placeholder="SMTP host"
                          className={`${inputCls} font-mono`}
                        />
                        <input
                          value={email.smtpPort || '587'}
                          onChange={(e) => setEmail((c) => ({ ...c, smtpPort: e.target.value }))}
                          placeholder="SMTP port"
                          className={`${inputCls} font-mono`}
                        />
                        <input
                          value={email.smtpUser || ''}
                          onChange={(e) => setEmail((c) => ({ ...c, smtpUser: e.target.value }))}
                          placeholder="SMTP user"
                          className={inputCls}
                        />
                        <input
                          type="password"
                          value={email.smtpPass || ''}
                          onChange={(e) => setEmail((c) => ({ ...c, smtpPass: e.target.value }))}
                          placeholder={loadedSettings?.email.hasSmtpPass ? '•••••••• (saved)' : 'SMTP password'}
                          className={inputCls}
                        />
                      </>
                    )}
                    {email.provider === 'ses' && (
                      <>
                        <input
                          value={email.sesRegion || ''}
                          onChange={(e) => setEmail((c) => ({ ...c, sesRegion: e.target.value }))}
                          placeholder="AWS region (us-east-1)"
                          className={`${inputCls} font-mono`}
                        />
                        <input
                          value={email.sesAccessKey || ''}
                          onChange={(e) => setEmail((c) => ({ ...c, sesAccessKey: e.target.value }))}
                          placeholder="AWS Access Key ID"
                          className={`${inputCls} font-mono`}
                        />
                        <input
                          type="password"
                          value={email.sesSecretKey || ''}
                          onChange={(e) => setEmail((c) => ({ ...c, sesSecretKey: e.target.value }))}
                          placeholder={
                            loadedSettings?.email.hasSesSecretKey
                              ? '•••••••• (saved — leave blank to keep)'
                              : 'AWS Secret Access Key'
                          }
                          className={`${inputCls} sm:col-span-2 font-mono`}
                        />
                      </>
                    )}
                    {(email.provider === 'resend' || email.provider === 'postmark') && (
                      <input
                        type="password"
                        value={email.apiKey || ''}
                        onChange={(e) => setEmail((c) => ({ ...c, apiKey: e.target.value }))}
                        placeholder={
                          loadedSettings?.email.hasApiKey
                            ? '•••••••• (saved — leave blank to keep)'
                            : 'Provider API Key'
                        }
                        className={`${inputCls} sm:col-span-2 font-mono`}
                      />
                    )}
                  </div>
                )}
              </div>

              <div className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E5E2D9] dark:border-[#232A38] space-y-3">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                  <ShieldCheck className="w-3.5 h-3.5 text-[#E05A47]" />
                  <span>Allowed Domains</span>
                </div>
                <input
                  type="text"
                  value={allowedDomainsText}
                  onChange={(e) => setAllowedDomainsText(e.target.value)}
                  placeholder="acme.com, partner.io"
                  aria-label="Allowed domains"
                  aria-describedby="allowed-domains-help"
                  autoComplete="off"
                  spellCheck={false}
                  className={`${inputCls} font-mono`}
                />
                <p id="allowed-domains-help" className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                  Only emails at these domains can create an account. Existing accounts can still sign in. Leave empty to allow any email.
                </p>
              </div>

              <div className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E5E2D9] dark:border-[#232A38] space-y-3">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                    <Bell className="w-3.5 h-3.5 text-[#E05A47]" />
                    <span>Discord Orchestrator Webhooks</span>
                  </div>
                  <div className="flex items-center gap-3">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={handleTestDiscord}
                      className="inline-flex items-center gap-1 text-[11px] font-medium text-[#E05A47] hover:underline cursor-pointer"
                    >
                      <Send className="w-3 h-3" />
                      Test
                    </button>
                    <label className="inline-flex items-center gap-1.5 text-xs cursor-pointer">
                      <input
                        type="checkbox"
                        checked={discord.enabled}
                        onChange={(e) => setDiscord((c) => ({ ...c, enabled: e.target.checked }))}
                        className="accent-[#E05A47]"
                      />
                      <span>Enabled</span>
                    </label>
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                  <input
                    value={discord.webhookUrl || ''}
                    onChange={(e) => setDiscord((c) => ({ ...c, webhookUrl: e.target.value }))}
                    placeholder={
                      loadedSettings?.discord.hasWebhookUrl
                        ? 'Webhook saved — paste new URL to replace'
                        : 'https://discord.com/api/webhooks/...'
                    }
                    className={`${inputCls} sm:col-span-2 font-mono`}
                  />
                  <input
                    value={discord.channelLabel || ''}
                    onChange={(e) => setDiscord((c) => ({ ...c, channelLabel: e.target.value }))}
                    placeholder="#teef-updates"
                    className={inputCls}
                  />
                </div>

                <div className="flex flex-wrap gap-3 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                  {(
                    [
                      ['notifyGoals', 'Goals'],
                      ['notifyGates', 'Needs You Gates'],
                      ['notifySteer', 'Steering'],
                      ['notifyDisband', 'Disbands'],
                      ['notifyDevice', 'Devices'],
                    ] as const
                  ).map(([key, label]) => (
                    <label key={key} className="inline-flex items-center gap-1 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={discord[key]}
                        onChange={(e) => setDiscord((c) => ({ ...c, [key]: e.target.checked }))}
                        className="accent-[#E05A47]"
                      />
                      <span>{label}</span>
                    </label>
                  ))}
                </div>
              </div>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={busy}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-45 text-white text-xs font-medium cursor-pointer"
                >
                  {busy && <Loader2 className="w-3.5 h-3.5 animate-spin" />}
                  <span>Save Hub Settings</span>
                </button>
              </div>
            </form>
          )}
        </div>
      </div>
    </div>
  );
};
