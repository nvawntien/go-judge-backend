import { useState } from 'react';
import { apiRequest } from '@/lib/api';
import { parseContestInteger } from '../api';
import { contestError } from '../presentation';

export function PracticeRelease({ id }: { id: string }) {
  const [state, setState] = useState<'ready' | 'publishing' | 'published'>('ready');
  const [error, setError] = useState('');
  async function publish() {
    setError('');
    setState('publishing');
    try {
      await apiRequest('/api/v1/admin/problems/' + parseContestInteger(id) + '/publish', {
        method: 'PATCH',
      });
      setState('published');
    } catch (cause) {
      setError(contestError(cause));
      setState('ready');
    }
  }
  return (
    <div style={{ marginBottom: 8 }}>
      <button
        type="button"
        className="ac-button ac-button-secondary"
        disabled={state !== 'ready'}
        onClick={publish}
      >
        {state === 'published'
          ? 'Published #' + id
          : state === 'publishing'
            ? 'Publishing…'
            : 'Publish #' + id + ' for practice'}
      </button>
      {error && <p role="alert">{error}</p>}
    </div>
  );
}
