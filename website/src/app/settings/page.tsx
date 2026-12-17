'use client';

import { useRouter } from 'next/navigation';
import { useEffect, useMemo, useRef, useState } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { useTheme, type ThemePreference } from '@/components/ThemeProvider';
import { useToast } from '@/components/ToastProvider';
import { Avatar, Card, Spinner } from '@/components/ui';
import { ApiError, NetworkError, SessionCoordinationError, authApi, userApi } from '@/lib/api';
import type { UpdateProfileRequest } from '@/lib/types';

const MAX_AVATAR_BYTES = 2 * 1024 * 1024;
const ALLOWED_AVATAR_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp']);

interface Fields {
  full_name: string;
  country: string;
  bio: string;
  school: string;
  company: string;
  github_url: string;
  website_url: string;
  linkedin_url: string;
}

const EMPTY: Fields = {
  full_name: '',
  country: '',
  bio: '',
  school: '',
  company: '',
  github_url: '',
  website_url: '',
  linkedin_url: '',
};

export default function SettingsPage() {
  const router = useRouter();
  const { user, loading: authLoading, logout, setUser } = useAuth();
  const { preference, setPreference } = useTheme();
  const { showToast } = useToast();
  const fileRef = useRef<HTMLInputElement>(null);

  const [fields, setFields] = useState<Fields>(EMPTY);
  const [saved, setSaved] = useState<Fields>(EMPTY);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [avatarError, setAvatarError] = useState('');

  const [pwOpen, setPwOpen] = useState(false);
  const [pwFields, setPwFields] = useState({ current: '', next: '', confirm: '' });
  const [pwSaving, setPwSaving] = useState(false);

  useEffect(() => {
    if (!authLoading && !user) router.replace('/login?next=/settings');
  }, [authLoading, user, router]);

  useEffect(() => {
    if (!user) return;
    const next: Fields = {
      full_name: user.full_name ?? '',
      country: user.country ?? '',
      bio: user.bio ?? '',
      school: user.school ?? '',
      company: user.company ?? '',
      github_url: user.github_url ?? '',
      website_url: user.website_url ?? '',
      linkedin_url: user.linkedin_url ?? '',
    };
    setFields(next);
    setSaved(next);
  }, [user]);

  const dirty = useMemo(
    () => (Object.keys(fields) as (keyof Fields)[]).some((key) => fields[key] !== saved[key]),
    [fields, saved],
  );

  const set = (key: keyof Fields) => (event: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
    setFields((current) => ({ ...current, [key]: event.target.value }));

  const onSave = async () => {
    if (saving || !dirty) return;
    setSaving(true);

    // Only send what changed; empty strings clear the field server-side.
    const patch: UpdateProfileRequest = {};
    (Object.keys(fields) as (keyof Fields)[]).forEach((key) => {
      if (fields[key] !== saved[key]) patch[key] = fields[key];
    });

    try {
      const updated = await userApi.updateProfile(patch);
      setUser(updated);
      setSaved(fields);
      showToast('Profile saved', 'success');
    } catch (err) {
      if (err instanceof NetworkError) showToast('AstraCode is temporarily unreachable. Check your connection and try again.', 'error');
      else if (err instanceof ApiError) showToast(err.message || 'Save failed', 'error');
      else showToast('Save failed', 'error');
    } finally {
      setSaving(false);
    }
  };

  const onAvatar = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;

    setAvatarError('');
    if (file.size <= 0) {
      const msg = 'Avatar file must not be empty.';
      setAvatarError(msg);
      showToast(msg, 'error');
      return;
    }
    if (file.size > MAX_AVATAR_BYTES) {
      const msg = 'Avatar file size must not exceed 2 MB.';
      setAvatarError(msg);
      showToast(msg, 'error');
      return;
    }
    if (file.type && !ALLOWED_AVATAR_TYPES.has(file.type.toLowerCase())) {
      const msg = 'Avatar must be a PNG, JPEG, or WebP image.';
      setAvatarError(msg);
      showToast(msg, 'error');
      return;
    }

    setUploading(true);
    try {
      const uploaded = await userApi.uploadAvatar(file);
      const me = await userApi.me();
      setUser(uploaded?.avatarUrl ? { ...me, avatar_url: me.avatar_url || uploaded.avatarUrl } : me);
      showToast('Avatar updated', 'success');
    } catch (err) {
      const msg = err instanceof ApiError ? err.message || 'Upload failed' : 'Upload failed';
      setAvatarError(msg);
      showToast(msg, 'error');
    } finally {
      setUploading(false);
    }
  };

  const onChangePassword = async (event: React.FormEvent) => {
    event.preventDefault();
    if (pwSaving) return;
    if (pwFields.next !== pwFields.confirm) {
      showToast('New passwords do not match', 'error');
      return;
    }
    if (pwFields.next.length < 8) {
      showToast('New password must be at least 8 characters', 'error');
      return;
    }

    setPwSaving(true);
    try {
      await authApi.changePassword({
        current_password: pwFields.current,
        new_password: pwFields.next,
        confirm_password: pwFields.confirm,
      });
      setPwFields({ current: '', next: '', confirm: '' });
      setPwOpen(false);
      try {
        await logout();
      } catch {
        // The password change has already invalidated this session server-side.
      }
      showToast('Password changed. Please sign in again.', 'success');
      router.replace('/login?password_changed=1');
    } catch (err) {
      if (err instanceof ApiError || err instanceof SessionCoordinationError) showToast(err.message || 'Could not change password', 'error');
      else showToast('Could not change password', 'error');
    } finally {
      setPwSaving(false);
    }
  };

  if (!user) return null;

  return (
    <AppShell maxWidth={900}>
      <PageHeading title="Settings" subtitle="Manage the information shown on your public profile and secure your account." />

      {dirty && (
        <div
          role="status"
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 10,
            background: 'var(--warn-bg)',
            border: '1px solid var(--warn)',
            borderRadius: 10,
            padding: '10px 14px',
            marginBottom: 16,
            animation: 'acFadeUp .2s ease',
          }}
        >
          <span style={{ width: 7, height: 7, borderRadius: '50%', background: 'var(--warn)' }} />
          <span style={{ fontSize: 12.5, fontWeight: 550, color: 'var(--text)' }}>
            You have unsaved changes
          </span>
        </div>
      )}

      <Card padding={22} style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
        <div>
          <span className="ac-eyebrow">Public profile</span>
          <h2 style={{ margin: '4px 0 0', fontSize: 16, fontWeight: 650 }}>Identity and details</h2>
          <p style={{ margin: '4px 0 0', color: 'var(--text3)', fontSize: 12.5 }}>Optional fields are hidden when left blank.</p>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 16, flexWrap: 'wrap' }}>
          <Avatar
            src={user.avatar_url}
            name={user.full_name}
            username={user.username}
            size={64}
            ring="accent"
            alt={`${user.full_name || user.username} avatar`}
          />
          <div>
            <input
              ref={fileRef}
              type="file"
              aria-label="Upload avatar image"
              accept="image/png,image/jpeg,image/webp"
              onChange={onAvatar}
              style={{ display: 'none' }}
            />
            <button
              type="button"
              onClick={() => fileRef.current?.click()}
              disabled={uploading}
              className="ac-hover-surface2"
              style={{
                height: 34,
                padding: '0 14px',
                border: '1px solid var(--border2)',
                borderRadius: 8,
                background: 'var(--surface)',
                color: 'var(--text)',
                fontSize: 12.5,
                fontWeight: 600,
                cursor: uploading ? 'progress' : 'pointer',
                display: 'flex',
                alignItems: 'center',
                gap: 8,
              }}
            >
              {uploading && <Spinner size={12} />}
              {uploading ? 'Uploading…' : 'Upload new avatar'}
            </button>
            <p style={{ margin: '6px 0 0', fontSize: 11.5, color: 'var(--text3)' }}>
              PNG, JPEG or WebP up to 2 MB. Square images render sharpest.
            </p>
            {avatarError && (
              <p role="alert" style={{ margin: '4px 0 0', fontSize: 12, color: 'var(--error)' }}>
                {avatarError}
              </p>
            )}
          </div>
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit,minmax(240px,1fr))', gap: 14 }}>
          <Field label="Full name" value={fields.full_name} onChange={set('full_name')} placeholder="Optional" />
          <Field label="Country" value={fields.country} onChange={set('country')} placeholder="Optional" />
        </div>

        <label style={labelStyle}>
          Biography <span style={{ color: 'var(--text3)', fontWeight: 500 }}>(optional)</span>
          <textarea
            value={fields.bio}
            onChange={set('bio')}
            rows={3}
            className="ac-field"
            style={{
              resize: 'vertical',
              borderRadius: 8,
              border: '1px solid var(--border2)',
              background: 'var(--surface)',
              padding: '10px 12px',
              fontSize: 13,
              color: 'var(--text)',
              lineHeight: 1.5,
              fontFamily: 'inherit',
            }}
          />
        </label>

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit,minmax(240px,1fr))', gap: 14 }}>
          <Field label="School" value={fields.school} onChange={set('school')} placeholder="Optional" />
          <Field
            label="Company"
            value={fields.company}
            onChange={set('company')}
            placeholder="Where you work"
          />
          <Field label="GitHub URL" value={fields.github_url} onChange={set('github_url')} mono type="url" placeholder="https://github.com/…" />
          <Field
            label="Website"
            value={fields.website_url}
            onChange={set('website_url')}
            placeholder="https://"
            mono
            type="url"
          />
          <Field
            label="LinkedIn URL"
            value={fields.linkedin_url}
            onChange={set('linkedin_url')}
            placeholder="https://linkedin.com/in/…"
            mono
            type="url"
          />
        </div>

        <div style={{ paddingTop: 2, borderTop: '1px solid var(--border)', paddingBottom: 2 }}>
          <span style={{ display: 'block', fontSize: 12, fontWeight: 600, color: 'var(--text2)', marginBottom: 6 }}>
            Theme preference
          </span>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            {(
              [
                { value: 'light', label: 'Light' },
                { value: 'dark', label: 'Dark' },
                { value: 'system', label: 'Follow system' },
              ] as { value: ThemePreference; label: string }[]
            ).map((option) => {
              const active = preference === option.value;
              return (
                <button
                  key={option.value}
                  type="button"
                  onClick={() => setPreference(option.value)}
                  aria-pressed={active}
                  className="ac-hover-surface2"
                  style={{
                    height: 36,
                    padding: '0 16px',
                    border: `1px solid ${active ? 'var(--accent)' : 'var(--border)'}`,
                    borderRadius: 8,
                    background: active ? 'var(--accent-soft)' : 'var(--surface)',
                    color: active ? 'var(--accent-fg)' : 'var(--text2)',
                    fontSize: 12.5,
                    fontWeight: 600,
                    cursor: 'pointer',
                  }}
                >
                  {option.label}
                </button>
              );
            })}
          </div>
        </div>

        <div
          style={{
            display: 'flex',
            justifyContent: 'flex-end',
            gap: 8,
            paddingTop: 14,
            borderTop: '1px solid var(--border)',
          }}
        >
          <button
            type="button"
            onClick={() => setFields(saved)}
            disabled={!dirty}
            className="ac-hover-surface2"
            style={{
              height: 38,
              padding: '0 16px',
              border: '1px solid var(--border)',
              borderRadius: 8,
              background: 'var(--surface)',
              color: 'var(--text2)',
              fontSize: 13,
              fontWeight: 600,
              cursor: dirty ? 'pointer' : 'not-allowed',
              opacity: dirty ? 1 : 0.5,
            }}
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={onSave}
            disabled={!dirty || saving}
            className="ac-hover-accent"
            style={{
              height: 38,
              padding: '0 18px',
              border: 'none',
              borderRadius: 8,
              background: 'var(--accent)',
              color: 'var(--accent-ink)',
              fontSize: 13,
              fontWeight: 600,
              cursor: dirty && !saving ? 'pointer' : 'not-allowed',
              opacity: dirty && !saving ? 1 : 0.6,
              display: 'flex',
              alignItems: 'center',
              gap: 8,
            }}
          >
            {saving && <Spinner size={13} color="currentColor" />}
            Save changes
          </button>
        </div>
      </Card>

      <Card padding={22} style={{ marginTop: 18, borderColor: 'var(--border2)' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
          <div style={{ flex: 1, minWidth: 220 }}>
            <span className="ac-eyebrow">Security</span>
            <h2 style={{ margin: '4px 0 3px', fontSize: 16, fontWeight: 650 }}>Password</h2>
            <p style={{ margin: 0, fontSize: 12.5, color: 'var(--text3)' }}>
              Changing it signs out every active session. You will need to sign in again.
            </p>
          </div>
          <button
            type="button"
            onClick={() => setPwOpen(!pwOpen)}
            aria-expanded={pwOpen}
            className="ac-hover-surface2"
            style={{
              height: 34,
              padding: '0 14px',
              border: '1px solid var(--border2)',
              borderRadius: 8,
              background: 'var(--surface)',
              color: 'var(--text)',
              fontSize: 12.5,
              fontWeight: 600,
              cursor: 'pointer',
            }}
          >
            {pwOpen ? 'Cancel' : 'Change password'}
          </button>
        </div>

        {pwOpen && (
          <form
            onSubmit={onChangePassword}
            style={{ marginTop: 16, display: 'flex', flexDirection: 'column', gap: 12 }}
          >
              <label style={labelStyle}>
                Current password
              <input
                type="password"
                autoComplete="current-password"
                value={pwFields.current}
                onChange={(event) => setPwFields({ ...pwFields, current: event.target.value })}
                className="ac-field"
                style={inputStyle()}
              />
            </label>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit,minmax(220px,1fr))', gap: 12 }}>
              <label style={labelStyle}>
                New password
                <input
                  type="password"
                  autoComplete="new-password"
                  value={pwFields.next}
                  onChange={(event) => setPwFields({ ...pwFields, next: event.target.value })}
                  className="ac-field"
                  style={inputStyle()}
                />
              </label>
              <label style={labelStyle}>
                Confirm new password
                <input
                  type="password"
                  autoComplete="new-password"
                  value={pwFields.confirm}
                  onChange={(event) => setPwFields({ ...pwFields, confirm: event.target.value })}
                  className="ac-field"
                  style={inputStyle()}
                />
              </label>
            </div>
            <p role="status" style={{ margin: 0, color: 'var(--warn)', fontSize: 12 }}>
              Updating your password immediately revokes all active sessions.
            </p>
            <button
              type="submit"
              disabled={pwSaving}
              className="ac-hover-accent"
              style={{
                alignSelf: 'flex-start',
                height: 36,
                padding: '0 16px',
                border: 'none',
                borderRadius: 8,
                background: 'var(--accent)',
                color: 'var(--accent-ink)',
                fontSize: 12.5,
                fontWeight: 600,
                cursor: 'pointer',
                display: 'flex',
                alignItems: 'center',
                gap: 8,
              }}
            >
              {pwSaving && <Spinner size={12} color="currentColor" />}
              Update password
            </button>
          </form>
        )}
      </Card>
    </AppShell>
  );
}

function Field({
  label,
  value,
  onChange,
  placeholder,
  mono = false,
  type = 'text',
}: {
  label: string;
  value: string;
  onChange: (event: React.ChangeEvent<HTMLInputElement>) => void;
  placeholder?: string;
  mono?: boolean;
  type?: string;
}) {
  return (
    <label style={labelStyle}>
      {label}
      <input
        type={type}
        value={value}
        onChange={onChange}
        placeholder={placeholder}
        className="ac-field"
        style={inputStyle(mono)}
      />
    </label>
  );
}

const labelStyle: React.CSSProperties = {
  display: 'flex',
  flexDirection: 'column',
  gap: 5,
  fontSize: 12,
  fontWeight: 600,
  color: 'var(--text2)',
};

function inputStyle(mono = false): React.CSSProperties {
  return {
    height: 38,
    borderRadius: 8,
    border: '1px solid var(--border2)',
    background: 'var(--surface)',
    padding: '0 12px',
    fontSize: mono ? 12 : 13,
    color: 'var(--text)',
    fontFamily: mono ? 'var(--font-mono)' : 'inherit',
  };
}
