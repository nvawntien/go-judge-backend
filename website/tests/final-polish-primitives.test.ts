// @vitest-environment jsdom

import { act, createElement, useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Avatar, CopyableId, Select, TrackSelect } from '../src/components/primitives';
import { avatarUrl, ratingTier } from '../src/lib/format';
import { renderReact } from './helpers/react-dom';

let view: Awaited<ReturnType<typeof renderReact>> | undefined;

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('Shared UI primitives & formatting', () => {
  it('supports keyboard navigation, Escape dismissal, and hidden form input on Select', async () => {
    const onChange = vi.fn();
    function Harness() {
      const [val, setVal] = useState('dsa');
      return createElement(Select, {
        name: 'track',
        ariaLabel: 'Select track',
        value: val,
        options: [
          { value: 'dsa', label: 'Algorithms & DSA' },
          { value: 'beyond-leetcode', label: 'Beyond LeetCode' },
          { value: 'system-design', label: 'System Design' },
        ],
        onChange: (next) => {
          setVal(next);
          onChange(next);
        },
      });
    }

    view = await renderReact(createElement(Harness));
    const trigger = view.container.querySelector<HTMLButtonElement>(
      'button[aria-label="Select track"]',
    )!;
    const hidden = view.container.querySelector<HTMLInputElement>(
      'input[type="hidden"][name="track"]',
    )!;
    expect(hidden.value).toBe('dsa');
    expect(trigger.getAttribute('aria-expanded')).toBe('false');

    await act(async () => {
      trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    });
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    expect(document.querySelector('[role="listbox"]')).not.toBeNull();

    await act(async () => {
      trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    });
    await act(async () => {
      trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    });

    expect(onChange).toHaveBeenCalledWith('beyond-leetcode');
    expect(hidden.value).toBe('beyond-leetcode');
    expect(trigger.getAttribute('aria-expanded')).toBe('false');

    await act(async () => trigger.click());
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    await act(async () => {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
  });

  it('preserves canonical ContentTrack values in TrackSelect', async () => {
    const onChange = vi.fn();
    view = await renderReact(
      createElement(TrackSelect, {
        value: '',
        ariaLabel: 'Filter by track',
        onChange,
      }),
    );
    const trigger = view.container.querySelector<HTMLButtonElement>(
      'button[aria-label="Filter by track"]',
    )!;
    await act(async () => trigger.click());
    const values = [...document.querySelectorAll('[role="option"]')].map((el) =>
      el.getAttribute('data-value'),
    );
    expect(values).toEqual(['', 'dsa', 'beyond-leetcode']);
  });

  it('normalizes relative and absolute avatar URLs and falls back cleanly on image error', async () => {
    expect(avatarUrl('/avatars/users/abc.png', '')).toBe('/avatars/users/abc.png');
    expect(avatarUrl('avatars/users/abc.png', 'https://staging.astracode.app')).toBe(
      'https://staging.astracode.app/avatars/users/abc.png',
    );
    expect(avatarUrl('https://cdn.example.com/u.webp', 'https://staging.astracode.app')).toBe(
      'https://cdn.example.com/u.webp',
    );
    expect(avatarUrl(null, '')).toBeNull();

    view = await renderReact(
      createElement(Avatar, {
        src: '/avatars/users/u1.png',
        name: 'Ada Lovelace',
        size: 40,
      }),
    );
    const img = view.container.querySelector('img');
    expect(img).not.toBeNull();
    expect(img?.getAttribute('src')).toContain('/avatars/users/u1.png');

    await act(async () => {
      img!.dispatchEvent(new Event('error'));
    });
    expect(view.container.querySelector('img')).toBeNull();
    expect(view.container.textContent).toContain('AL');
  });

  it('truncates long UUIDs in CopyableId and classifies contest rating tiers', async () => {
    view = await renderReact(
      createElement(CopyableId, {
        value: 'f2962f9a-1234-4567-89ab-cdef01234567',
        prefix: 'UUID',
        chars: 8,
      }),
    );
    expect(view.container.textContent).toContain('UUID f2962f…4567');
    expect(ratingTier(1500)).toBe('Specialist');
    expect(ratingTier(2250)).toBe('Grandmaster');
  });
});
