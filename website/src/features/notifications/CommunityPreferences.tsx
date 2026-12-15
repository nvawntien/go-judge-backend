'use client';
import { useEffect, useRef, useState } from 'react';
import type { NotificationCredentialSource } from '@/components/AuthProvider';
import { apiRequest, CredentialScopeInvalidation } from '@/lib/api';
import styles from '@/features/discussion/Discussion.module.css';

const labels = {
  premium: 'Premium membership and expiration',
  followers: 'New followers',
  discussions: 'Likes, comments and replies',
  publications: 'Posts from authors I follow',
};
type Preferences = Partial<Record<'premium', boolean>> &
  Record<Exclude<keyof typeof labels, 'premium'>, boolean>;
const keys = Object.keys(labels) as (keyof Preferences)[];
const path = '/api/v1/notifications/community-preferences';

export function CommunityPreferences({
  credentials,
  token,
}: {
  credentials: NotificationCredentialSource;
  token: object;
}) {
  const [prefs, set] = useState<Preferences>();
  const [busy, wait] = useState(false);
  const [message, report] = useState('');
  const request = useRef<CredentialScopeInvalidation | null>(null);
  useEffect(() => {
    set(undefined);
    report('');
    wait(false);
    return () => {
      request.current?.invalidate();
      request.current = null;
    };
  }, [token]);
  async function load(next?: Preferences) {
    if (request.current || !credentials.isCurrent(token)) return;
    const guard = new CredentialScopeInvalidation();
    request.current = guard;
    const current = () => !guard.signal.aborted && credentials.isCurrent(token);
    wait(true);
    report('');
    try {
      const result = await apiRequest<Preferences>(path, {
        method: next ? 'PATCH' : 'GET',
        body: next,
        noRetry: true,
        credentialScope: current,
        credentialInvalidation: guard,
      });
      if (!current()) return;
      if (
        !keys.every(
          (k) => typeof result[k] === 'boolean' || (k === 'premium' && result[k] === undefined),
        )
      )
        throw Error();
      set(result);
      report(next ? 'Preferences saved.' : '');
    } catch {
      if (current()) {
        set(undefined);
        report('Preferences unavailable. Reload to check current settings.');
      }
    } finally {
      if (request.current === guard) {
        request.current = null;
        if (current()) wait(false);
      }
    }
  }
  return (
    <details className={styles.prefsDetails}>
      <summary className={styles.prefsSummary}>Community notifications</summary>
      <div className={styles.prefsBody}>
        <p style={{ margin: 0 }}>
          Choose what appears in your Inbox. Review decisions remain enabled.
        </p>
        {prefs ? (
          <fieldset disabled={busy} className={styles.prefsFieldset}>
            {keys
              .filter((k) => prefs[k] !== undefined)
              .map((k) => (
                <label className={styles.prefsCheck} key={k}>
                  <input
                    type="checkbox"
                    checked={prefs[k]}
                    onChange={(e) => {
                      report('');
                      set({ ...prefs, [k]: e.target.checked });
                    }}
                  />{' '}
                  {labels[k]}
                </label>
              ))}
            <div>
              <button
                type="button"
                className="ac-button ac-button-primary ac-button-sm"
                onClick={() => void load(prefs)}
              >
                Save preferences
              </button>
            </div>
          </fieldset>
        ) : (
          <div>
            <button
              type="button"
              disabled={busy}
              className="ac-button ac-button-secondary ac-button-sm"
              onClick={() => void load()}
            >
              Load preferences
            </button>
          </div>
        )}
        {message && (
          <p role="status" style={{ margin: 0 }}>
            {message}
          </p>
        )}
      </div>
    </details>
  );
}
