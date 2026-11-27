import React, { useEffect, useState } from 'react';
import { ArrowRight, CheckCircle2, KeyRound, Loader2, Mail, ShieldCheck } from 'lucide-react';
import { AuthStatus, hubApi } from '../lib/api';

interface AuthGateProps {
  authStatus: AuthStatus;
  instanceTitle?: string;
  onAuthenticated: () => void;
}

export const AuthGate: React.FC<AuthGateProps> = ({
  authStatus,
  instanceTitle,
  onAuthenticated,
}) => {
  const [email, setEmail] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [sentEmail, setSentEmail] = useState<string | null>(null);
  const [devMagicLink, setDevMagicLink] = useState<string | null>(null);
  const [devToken, setDevToken] = useState<string | null>(null);
  const [totpMode, setTotpMode] = useState(authStatus.totpRequired);
  const [totpCode, setTotpCode] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setTotpMode(authStatus.totpRequired);
  }, [authStatus.totpRequired]);

  // Automatically consume ?magic_token=... when arriving via magic link
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const token = params.get('magic_token');
    if (!token) return;

    window.history.replaceState({}, '', window.location.pathname);
    setBusy(true);
    setError(null);
    hubApi
      .verifyMagicLink(token)
      .then((res) => {
        if (res.totpRequired) {
          setTotpMode(true);
        } else {
          onAuthenticated();
        }
      })
      .catch((err) => {
        setError(err instanceof Error ? err.message : 'Magic link expired or invalid');
      })
      .finally(() => setBusy(false));
  }, [onAuthenticated]);

  const handleSendMagicLink = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email.trim() || busy) return;
    setBusy(true);
    setError(null);
    try {
      const res = await hubApi.requestMagicLink(email.trim(), displayName.trim() || undefined);
      setSentEmail(res.email);
      setDevMagicLink(res.devMagicLink ?? null);
      setDevToken(res.devToken ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not send magic link');
    } finally {
      setBusy(false);
    }
  };

  const handleVerifyDevToken = async () => {
    if (!devToken || busy) return;
    setBusy(true);
    setError(null);
    try {
      const res = await hubApi.verifyMagicLink(devToken);
      if (res.totpRequired) {
        setTotpMode(true);
      } else {
        onAuthenticated();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not verify magic link');
    } finally {
      setBusy(false);
    }
  };

  const handleVerifyTotp = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!totpCode.trim() || busy) return;
    setBusy(true);
    setError(null);
    try {
      await hubApi.verifyTotp(totpCode.trim());
      onAuthenticated();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Invalid authenticator code');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="h-screen w-screen flex items-center justify-center p-6 bg-[#F6F5F1] dark:bg-[#0E1117] text-[#14171F] dark:text-[#EEF2F7]"
      style={{
        backgroundImage: 'radial-gradient(var(--canvas-dot) 1px, transparent 1px)',
        backgroundSize: '22px 22px',
      }}
    >
      <div className="w-full max-w-md rounded-2xl bg-white dark:bg-[#151922] border border-[#E5E2D9] dark:border-[#252C3B] shadow-xl p-7 space-y-6">
        <div className="flex items-center gap-3">
          <span className="w-8 h-8 rounded-lg bg-[#E05A47] inline-flex items-center justify-center text-white font-display text-sm font-bold">
            T
          </span>
          <div>
            <h1 className="font-display text-lg font-bold tracking-tight">
              {instanceTitle || 'Teef'}
            </h1>
            <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
              Passwordless Magic Link sign-in · Optional 2FA TOTP
            </p>
          </div>
        </div>

        {error && (
          <div className="px-3.5 py-2.5 rounded-xl bg-[#FEF2F2] dark:bg-[#2A161A] border border-[#FECACA] dark:border-[#7F1D1D] text-xs text-[#B91C1C] dark:text-[#FCA5A5]">
            {error}
          </div>
        )}

        {totpMode ? (
          <form onSubmit={handleVerifyTotp} className="space-y-4">
            <div className="space-y-1">
              <div className="flex items-center gap-1.5 text-sm font-display font-semibold">
                <ShieldCheck className="w-4 h-4 text-[#16A34A]" />
                <span>Two-Factor Verification</span>
              </div>
              <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                Enter the 6-digit code from your authenticator app to unlock your workspace.
              </p>
            </div>

            <div>
              <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                6-Digit TOTP Code
              </label>
              <input
                autoFocus
                inputMode="numeric"
                maxLength={6}
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
                placeholder="123456"
                className="w-full font-mono-tabular text-center text-lg tracking-[0.35em] px-3 py-2.5 rounded-xl bg-[#F7F6F3] dark:bg-[#0E1117] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
              />
            </div>

            <button
              type="submit"
              disabled={totpCode.length !== 6 || busy}
              className="w-full inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-45 text-white text-xs font-medium transition-colors cursor-pointer"
            >
              {busy ? <Loader2 className="w-4 h-4 animate-spin" /> : <KeyRound className="w-4 h-4" />}
              <span>Verify &amp; Enter Workspace</span>
            </button>
          </form>
        ) : sentEmail ? (
          <div className="space-y-4">
            <div className="p-4 rounded-xl bg-[#FAF9F6] dark:bg-[#10141D] border border-[#E5E2D9] dark:border-[#252C3B] space-y-2">
              <div className="flex items-center gap-2 text-xs font-semibold text-[#16A34A] dark:text-[#4ADE80]">
                <CheckCircle2 className="w-4 h-4" />
                <span>Magic link sent to {sentEmail}</span>
              </div>
              <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                {authStatus.smtpEnabled
                  ? 'Open the sign-in link in your inbox (expires in 15 minutes).'
                  : 'Local Hub mode (SMTP not configured): the single-use sign-in link was logged to teef stdout and is ready below.'}
              </p>
            </div>

            {devMagicLink && (
              <div className="p-3.5 rounded-xl bg-[#F7F6F3] dark:bg-[#0E1117] border border-[#E5E2D9] dark:border-[#252C3B] space-y-2.5">
                <div className="text-[11px] font-mono text-[#5B6270] dark:text-[#94A0B8] break-all">
                  {devMagicLink}
                </div>
                <button
                  type="button"
                  disabled={busy}
                  onClick={handleVerifyDevToken}
                  className="w-full inline-flex items-center justify-center gap-2 px-4 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-45 text-white text-xs font-medium cursor-pointer"
                >
                  {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <ArrowRight className="w-3.5 h-3.5" />}
                  <span>Complete Magic Link Sign-In</span>
                </button>
              </div>
            )}

            <button
              type="button"
              onClick={() => {
                setSentEmail(null);
                setDevMagicLink(null);
                setDevToken(null);
              }}
              className="text-xs text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
            >
              Use a different email
            </button>
          </div>
        ) : (
          <form onSubmit={handleSendMagicLink} className="space-y-4">
            <div className="space-y-3">
              <div>
                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                  Email Address
                </label>
                <input
                  required
                  type="email"
                  autoFocus
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="you@studio.dev"
                  className="w-full text-xs px-3 py-2.5 rounded-xl bg-[#F7F6F3] dark:bg-[#0E1117] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                />
              </div>
              <div>
                <label className="block text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] mb-1">
                  Display Name (optional)
                </label>
                <input
                  value={displayName}
                  onChange={(e) => setDisplayName(e.target.value)}
                  placeholder="Operator"
                  className="w-full text-xs px-3 py-2.5 rounded-xl bg-[#F7F6F3] dark:bg-[#0E1117] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                />
              </div>
            </div>

            <button
              type="submit"
              disabled={!email.trim() || busy}
              className="w-full inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-45 text-white text-xs font-medium transition-colors cursor-pointer"
            >
              {busy ? <Loader2 className="w-4 h-4 animate-spin" /> : <Mail className="w-4 h-4" />}
              <span>Send Magic Sign-In Link</span>
            </button>
          </form>
        )}
      </div>
    </div>
  );
};
