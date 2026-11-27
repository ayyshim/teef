import React, { useState } from 'react';
import { Check, Copy, LogOut, Shield, ShieldCheck, ShieldOff, X } from 'lucide-react';
import { AuthStatus, hubApi } from '../lib/api';

interface SecurityModalProps {
  open: boolean;
  authStatus: AuthStatus;
  onClose: () => void;
  onAuthChanged: () => void;
}

export const SecurityModal: React.FC<SecurityModalProps> = ({
  open,
  authStatus,
  onClose,
  onAuthChanged,
}) => {
  const [setupData, setSetupData] = useState<{ secret: string; otpauthUri: string } | null>(null);
  const [code, setCode] = useState('');
  const [copied, setCopied] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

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

  const handleLogout = async () => {
    await hubApi.logout();
    onClose();
    onAuthChanged();
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-md rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl overflow-hidden"
      >
        <div className="px-5 py-4 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between">
          <div>
            <h2 className="font-display text-base font-semibold text-[#14171F] dark:text-[#F1F4F9]">
              Account &amp; Security
            </h2>
            <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
              {user?.displayName || 'Operator'} · {user?.email || 'local'}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close security modal"
            className="p-1.5 rounded-lg text-[#5B6270] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="p-5 space-y-4">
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
                Hub started with <code className="font-mono">--no-auth</code>. Restart <code className="font-mono">teef</code> without <code className="font-mono">--no-auth</code> to use Magic Link + TOTP sign-in.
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
                    className="flex-1 font-mono-tabular text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none"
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
                    title="Copy TOTP secret"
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
                    className="flex-1 font-mono-tabular text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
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
        </div>
      </div>
    </div>
  );
};
