import React, { useEffect, useState } from 'react';
import {
  Bell,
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
  X,
} from 'lucide-react';
import {
  AuthStatus,
  DiscordConfigInput,
  EmailConfigInput,
  EmailProvider,
  hubApi,
  HubSettingsMasked,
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

export const SecurityModal: React.FC<SecurityModalProps> = ({
  open,
  authStatus,
  onClose,
  onAuthChanged,
}) => {
  const [tab, setTab] = useState<'security' | 'hub'>('security');

  // 2FA state
  const [setupData, setSetupData] = useState<{ secret: string; otpauthUri: string } | null>(null);
  const [code, setCode] = useState('');
  const [copied, setCopied] = useState(false);

  // Hub settings state
  const [loadedSettings, setLoadedSettings] = useState<HubSettingsMasked | null>(null);
  const [instanceTitle, setInstanceTitle] = useState('Teef');
  const [publicUrl, setPublicUrl] = useState('');
  const [adminEmail, setAdminEmail] = useState('');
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
        email,
        discord,
      });
      setLoadedSettings(updated);
      setNotice('Hub settings saved.');
      onAuthChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save Hub settings');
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
