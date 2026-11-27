import React, { useState } from 'react';
import {
  ArrowRight,
  Bell,
  CheckCircle2,
  Loader2,
  Mail,
  Send,
  Settings2,
} from 'lucide-react';
import { DiscordConfigInput, EmailConfigInput, EmailProvider, hubApi } from '../lib/api';

interface SetupWizardProps {
  defaultPublicUrl?: string;
  onCompleted: () => void;
}

const EMAIL_PROVIDERS: { id: EmailProvider; label: string; hint: string }[] = [
  { id: 'none', label: 'Local Console (Dev)', hint: 'Logs magic links to stdout & sign-in UI' },
  { id: 'smtp', label: 'SMTP Server', hint: 'Any SMTP host (Gmail, Mailgun, Fastmail, etc.)' },
  { id: 'ses', label: 'AWS SES', hint: 'AWS SES v2 API (SigV4 signed)' },
  { id: 'resend', label: 'Resend', hint: 'Resend transactional email API' },
  { id: 'postmark', label: 'Postmark', hint: 'Postmark server token API' },
];

export const SetupWizard: React.FC<SetupWizardProps> = ({ defaultPublicUrl, onCompleted }) => {
  const [instanceTitle, setInstanceTitle] = useState('Teef');
  const [publicUrl, setPublicUrl] = useState(
    defaultPublicUrl || (typeof window !== 'undefined' ? window.location.origin : 'http://localhost:8080')
  );
  const [adminEmail, setAdminEmail] = useState('');
  const [adminName, setAdminName] = useState('');

  const [email, setEmail] = useState<EmailConfigInput>({
    provider: 'none',
    fromEmail: 'noreply@teef.local',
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
    channelLabel: '#teef-orchestrator',
    notifyGoals: true,
    notifyGates: true,
    notifySteer: true,
    notifyDisband: true,
    notifyDevice: true,
  });

  const [busy, setBusy] = useState(false);
  const [testingEmail, setTestingEmail] = useState(false);
  const [testingDiscord, setTestingDiscord] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const handleTestEmail = async () => {
    if (!adminEmail.trim()) {
      setError('Enter your Operator Admin Email above first to send a test email.');
      return;
    }
    setTestingEmail(true);
    setError(null);
    setNotice(null);
    try {
      const res = await hubApi.testEmail({ to: adminEmail.trim(), instanceTitle, email }, true);
      setNotice(`Test email dispatched via ${res.provider}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Test email failed');
    } finally {
      setTestingEmail(false);
    }
  };

  const handleTestDiscord = async () => {
    if (!discord.webhookUrl?.trim()) {
      setError('Paste a Discord webhook URL to send a test notice.');
      return;
    }
    setTestingDiscord(true);
    setError(null);
    setNotice(null);
    try {
      await hubApi.testDiscord({ instanceTitle, discord: { ...discord, enabled: true } }, true);
      setNotice('Test Orchestrator notice posted to Discord.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Discord webhook test failed');
    } finally {
      setTestingDiscord(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!adminEmail.trim() || busy) return;
    setBusy(true);
    setError(null);
    try {
      await hubApi.completeSetup({
        instanceTitle: instanceTitle.trim() || 'Teef',
        publicUrl: publicUrl.trim(),
        adminEmail: adminEmail.trim(),
        adminName: adminName.trim() || undefined,
        email: { ...email, fromName: email.fromName || instanceTitle.trim() || 'Teef' },
        discord,
      });
      onCompleted();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Setup failed');
    } finally {
      setBusy(false);
    }
  };

  const inputCls =
    'w-full text-xs px-3 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0E1117] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#EEF2F7] outline-none focus:border-[#E05A47]';

  return (
    <div
      className="h-screen w-screen overflow-y-auto bg-[#F6F5F1] dark:bg-[#0E1117] text-[#14171F] dark:text-[#EEF2F7] py-10 px-4"
      style={{
        backgroundImage: 'radial-gradient(var(--canvas-dot) 1px, transparent 1px)',
        backgroundSize: '22px 22px',
      }}
    >
      <form
        onSubmit={handleSubmit}
        className="max-w-2xl mx-auto rounded-2xl bg-white dark:bg-[#151922] border border-[#E5E2D9] dark:border-[#252C3B] shadow-xl overflow-hidden"
      >
        {/* Header */}
        <div className="px-7 py-6 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center gap-3.5">
          <span className="w-9 h-9 rounded-xl bg-[#E05A47] inline-flex items-center justify-center text-white font-display text-sm font-bold shrink-0">
            T
          </span>
          <div>
            <h1 className="font-display text-lg font-bold tracking-tight">
              Initial Teef Hub Setup
            </h1>
            <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
              Configure your instance identity, email delivery for Magic Link auth, and Discord Orchestrator notices.
            </p>
          </div>
        </div>

        <div className="p-7 space-y-6">
          {error && (
            <div className="px-3.5 py-2.5 rounded-xl bg-[#FEF2F2] dark:bg-[#2A161A] border border-[#FECACA] dark:border-[#7F1D1D] text-xs text-[#B91C1C] dark:text-[#FCA5A5]">
              {error}
            </div>
          )}
          {notice && (
            <div className="px-3.5 py-2.5 rounded-xl bg-[#F0FDF4] dark:bg-[#12261C] border border-[#BBF7D0] dark:border-[#166534] text-xs text-[#15803D] dark:text-[#86EFAC] flex items-center gap-2">
              <CheckCircle2 className="w-4 h-4 shrink-0" />
              <span>{notice}</span>
            </div>
          )}

          {/* Section 1: Hub Identity & Operator */}
          <section className="space-y-3">
            <div className="flex items-center gap-2 text-xs font-display font-semibold uppercase tracking-wide text-[#5B6270] dark:text-[#94A0B8]">
              <Settings2 className="w-3.5 h-3.5 text-[#E05A47]" />
              <span>1. Hub Identity &amp; Operator Account</span>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                  Teef Instance Title
                </label>
                <input
                  required
                  value={instanceTitle}
                  onChange={(e) => setInstanceTitle(e.target.value)}
                  placeholder="Teef · Studio Hub"
                  className={inputCls}
                />
              </div>
              <div>
                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                  Public Hub URL
                </label>
                <input
                  required
                  value={publicUrl}
                  onChange={(e) => setPublicUrl(e.target.value)}
                  placeholder="https://teef.yourdomain.com"
                  className={`${inputCls} font-mono`}
                />
              </div>
              <div>
                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                  Operator Admin Email
                </label>
                <input
                  required
                  type="email"
                  value={adminEmail}
                  onChange={(e) => setAdminEmail(e.target.value)}
                  placeholder="operator@studio.dev"
                  className={inputCls}
                />
              </div>
              <div>
                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                  Operator Display Name
                </label>
                <input
                  value={adminName}
                  onChange={(e) => setAdminName(e.target.value)}
                  placeholder="Ashim"
                  className={inputCls}
                />
              </div>
            </div>
          </section>

          {/* Section 2: Email Delivery */}
          <section className="pt-5 border-t border-[#ECEAE3] dark:border-[#232A38] space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-xs font-display font-semibold uppercase tracking-wide text-[#5B6270] dark:text-[#94A0B8]">
                <Mail className="w-3.5 h-3.5 text-[#E05A47]" />
                <span>2. Email Delivery Service (Magic Links)</span>
              </div>
              <button
                type="button"
                disabled={testingEmail}
                onClick={handleTestEmail}
                className="inline-flex items-center gap-1.5 text-[11px] font-medium text-[#E05A47] hover:underline disabled:opacity-40 cursor-pointer"
              >
                {testingEmail ? <Loader2 className="w-3 h-3 animate-spin" /> : <Send className="w-3 h-3" />}
                <span>Send Test Email</span>
              </button>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
              {EMAIL_PROVIDERS.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => setEmail((cur) => ({ ...cur, provider: p.id }))}
                  className={`px-2.5 py-2 rounded-lg border text-left text-xs transition-colors cursor-pointer ${
                    email.provider === p.id
                      ? 'border-[#E05A47] bg-[#E05A47]/10 text-[#14171F] dark:text-[#EEF2F7] font-medium'
                      : 'border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8] hover:border-[#E05A47]/50'
                  }`}
                >
                  {p.label}
                </button>
              ))}
            </div>

            {email.provider !== 'none' && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
                <div>
                  <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                    From Email
                  </label>
                  <input
                    value={email.fromEmail}
                    onChange={(e) => setEmail((c) => ({ ...c, fromEmail: e.target.value }))}
                    placeholder="noreply@yourdomain.com"
                    className={inputCls}
                  />
                </div>
                <div>
                  <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                    From Name
                  </label>
                  <input
                    value={email.fromName}
                    onChange={(e) => setEmail((c) => ({ ...c, fromName: e.target.value }))}
                    placeholder={instanceTitle || 'Teef'}
                    className={inputCls}
                  />
                </div>

                {email.provider === 'smtp' && (
                  <>
                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        SMTP Host
                      </label>
                      <input
                        value={email.smtpHost || ''}
                        onChange={(e) => setEmail((c) => ({ ...c, smtpHost: e.target.value }))}
                        placeholder="smtp.gmail.com"
                        className={`${inputCls} font-mono`}
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        SMTP Port
                      </label>
                      <input
                        value={email.smtpPort || '587'}
                        onChange={(e) => setEmail((c) => ({ ...c, smtpPort: e.target.value }))}
                        placeholder="587"
                        className={`${inputCls} font-mono`}
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        SMTP Username
                      </label>
                      <input
                        value={email.smtpUser || ''}
                        onChange={(e) => setEmail((c) => ({ ...c, smtpUser: e.target.value }))}
                        className={inputCls}
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        SMTP Password
                      </label>
                      <input
                        type="password"
                        value={email.smtpPass || ''}
                        onChange={(e) => setEmail((c) => ({ ...c, smtpPass: e.target.value }))}
                        className={inputCls}
                      />
                    </div>
                  </>
                )}

                {email.provider === 'ses' && (
                  <>
                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        AWS Region
                      </label>
                      <input
                        value={email.sesRegion || 'us-east-1'}
                        onChange={(e) => setEmail((c) => ({ ...c, sesRegion: e.target.value }))}
                        placeholder="us-east-1"
                        className={`${inputCls} font-mono`}
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        AWS Access Key ID
                      </label>
                      <input
                        value={email.sesAccessKey || ''}
                        onChange={(e) => setEmail((c) => ({ ...c, sesAccessKey: e.target.value }))}
                        placeholder="AKIA..."
                        className={`${inputCls} font-mono`}
                      />
                    </div>
                    <div className="sm:col-span-2">
                      <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                        AWS Secret Access Key
                      </label>
                      <input
                        type="password"
                        value={email.sesSecretKey || ''}
                        onChange={(e) => setEmail((c) => ({ ...c, sesSecretKey: e.target.value }))}
                        className={`${inputCls} font-mono`}
                      />
                    </div>
                  </>
                )}

                {(email.provider === 'resend' || email.provider === 'postmark') && (
                  <div className="sm:col-span-2">
                    <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                      {email.provider === 'resend' ? 'Resend API Key' : 'Postmark Server Token'}
                    </label>
                    <input
                      type="password"
                      value={email.apiKey || ''}
                      onChange={(e) => setEmail((c) => ({ ...c, apiKey: e.target.value }))}
                      placeholder={email.provider === 'resend' ? 're_...' : 'pm-...'}
                      className={`${inputCls} font-mono`}
                    />
                  </div>
                )}
              </div>
            )}
          </section>

          {/* Section 3: Discord Orchestrator Webhooks */}
          <section className="pt-5 border-t border-[#ECEAE3] dark:border-[#232A38] space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-xs font-display font-semibold uppercase tracking-wide text-[#5B6270] dark:text-[#94A0B8]">
                <Bell className="w-3.5 h-3.5 text-[#E05A47]" />
                <span>3. Discord Webhooks (Orchestrator Updates &amp; Notices)</span>
              </div>
              <label className="inline-flex items-center gap-2 text-xs cursor-pointer">
                <input
                  type="checkbox"
                  checked={discord.enabled}
                  onChange={(e) => setDiscord((c) => ({ ...c, enabled: e.target.checked }))}
                  className="accent-[#E05A47]"
                />
                <span>Enable</span>
              </label>
            </div>

            {discord.enabled && (
              <div className="space-y-3">
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                  <div className="sm:col-span-2">
                    <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                      Discord Webhook URL
                    </label>
                    <input
                      value={discord.webhookUrl || ''}
                      onChange={(e) => setDiscord((c) => ({ ...c, webhookUrl: e.target.value }))}
                      placeholder="https://discord.com/api/webhooks/..."
                      className={`${inputCls} font-mono`}
                    />
                  </div>
                  <div>
                    <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                      Channel Label
                    </label>
                    <input
                      value={discord.channelLabel || ''}
                      onChange={(e) => setDiscord((c) => ({ ...c, channelLabel: e.target.value }))}
                      placeholder="#teef-orchestrator"
                      className={inputCls}
                    />
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-3 text-xs text-[#5B6270] dark:text-[#94A0B8]">
                    {(
                      [
                        ['notifyGoals', 'Goals & Archives'],
                        ['notifyGates', 'Needs You Gates'],
                        ['notifySteer', 'Steering'],
                        ['notifyDisband', 'Disbands'],
                        ['notifyDevice', 'Devices'],
                      ] as const
                    ).map(([key, label]) => (
                      <label key={key} className="inline-flex items-center gap-1.5 cursor-pointer">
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
                  <button
                    type="button"
                    disabled={testingDiscord}
                    onClick={handleTestDiscord}
                    className="inline-flex items-center gap-1.5 text-[11px] font-medium text-[#E05A47] hover:underline disabled:opacity-40 cursor-pointer"
                  >
                    {testingDiscord ? <Loader2 className="w-3 h-3 animate-spin" /> : <Send className="w-3 h-3" />}
                    <span>Test Discord Notice</span>
                  </button>
                </div>
              </div>
            )}
          </section>
        </div>

        {/* Footer */}
        <div className="px-7 py-4 bg-[#FAF9F6] dark:bg-[#10141D] border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-3">
          <span className="text-[11px] text-[#8D93A0]">
            You can update all settings and enable optional 2FA TOTP anytime from Hub Settings.
          </span>
          <button
            type="submit"
            disabled={!adminEmail.trim() || busy}
            className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-45 text-white text-xs font-medium transition-colors whitespace-nowrap shrink-0 cursor-pointer"
          >
            {busy ? <Loader2 className="w-4 h-4 animate-spin" /> : <ArrowRight className="w-4 h-4" />}
            <span>Initialize Teef Hub</span>
          </button>
        </div>
      </form>
    </div>
  );
};
