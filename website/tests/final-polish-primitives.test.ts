// @vitest-environment jsdom

import { act, createElement, useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Avatar, CopyableId, Modal, Select, TrackSelect } from '../src/components/primitives';
import { computeCatalogSolvedSummary } from '../src/features/problems/solvedSummary';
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
    expect(
      avatarUrl('/api/v1/avatars/users/11111111-1111-4111-8111-111111111111/123-abc.png', ''),
    ).toBe('/api/v1/avatars/users/11111111-1111-4111-8111-111111111111/123-abc.png');
    expect(
      avatarUrl(
        'http://minio:9000/avatars/users/11111111-1111-4111-8111-111111111111/123-abc.png',
        '',
      ),
    ).toBe('/api/v1/avatars/users/11111111-1111-4111-8111-111111111111/123-abc.png');
    expect(
      avatarUrl(
        'avatars/users/11111111-1111-4111-8111-111111111111/123-abc.png',
        'https://staging.astracode.app',
      ),
    ).toBe(
      'https://staging.astracode.app/api/v1/avatars/users/11111111-1111-4111-8111-111111111111/123-abc.png',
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

  it('preserves input focus inside Modal across parent rerenders with inline onClose and closes on Escape', async () => {
    let closedCount = 0;
    function ModalHarness() {
      const [open, setOpen] = useState(true);
      const [text, setText] = useState('');
      return createElement(
        'div',
        null,
        createElement('button', { type: 'button', id: 'opener' }, 'Opener'),
        createElement(
          Modal,
          {
            open,
            title: 'Edit tag',
            // Inline callback recreated on every render!
            onClose: () => {
              closedCount += 1;
              setOpen(false);
            },
          },
          createElement('input', {
            id: 'modal-input',
            value: text,
            onChange: (e) => setText((e.target as HTMLInputElement).value),
          }),
        ),
      );
    }

    view = await renderReact(createElement(ModalHarness));
    const input = document.getElementById('modal-input') as HTMLInputElement;
    expect(input).not.toBeNull();

    // Focus the input inside the modal, then trigger parent state rerenders
    input.focus();
    expect(document.activeElement).toBe(input);

    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set;
      setter?.call(input, 'graphs');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });

    // Focus MUST remain on the input rather than snapping back to dialogRef or opener
    expect(document.activeElement).toBe(input);

    // Escape still invokes the latest inline onClose callback
    await act(async () => {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(closedCount).toBe(1);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
  });

  it('B6: matches numerator and denominator populations in computeCatalogSolvedSummary across filtered, multi-page, and truncated states', () => {
    // 1. Filtered search: user has 50 solved overall, search matches 2 problems (1 solved) -> never 50 / 2 or 2500%!
    const filtered = computeCatalogSolvedSummary({
      problems: [{ id: 10 }, { id: 20 }],
      total: 2,
      page: 1,
      hasServerScopeFilters: true,
      solvedIds: new Set(Array.from({ length: 50 }, (_, i) => i + 1)),
      truncated: false,
    });
    expect(filtered.primaryLabel).toBe('2 / 2 solved on page');
    expect(filtered.secondaryLabel).toBe('50 solved overall');
    expect(filtered.ringRatio).toBe(1);

    // 2. Single-page unfiltered catalog where user also solved non-catalog private drafts (IDs 900, 901)
    const exactSinglePage = computeCatalogSolvedSummary({
      problems: [{ id: 1 }, { id: 2 }, { id: 3 }, { id: 4 }],
      total: 4,
      page: 1,
      hasServerScopeFilters: false,
      solvedIds: new Set([1, 3, 900, 901]),
      truncated: false,
    });
    expect(exactSinglePage.primaryLabel).toBe('2 / 4 solved');
    expect(exactSinglePage.secondaryLabel).toBe('50% catalog mastery');
    expect(exactSinglePage.ringRatio).toBe(0.5);

    // 3. Multi-page unfiltered catalog (25 loaded out of 60) -> page-scoped ratio without unverified catalog %
    const multiPage = computeCatalogSolvedSummary({
      problems: Array.from({ length: 25 }, (_, i) => ({ id: i + 1 })),
      total: 60,
      page: 1,
      hasServerScopeFilters: false,
      solvedIds: new Set([1, 2, 3, 4, 5, 40, 41]),
      truncated: false,
    });
    expect(multiPage.primaryLabel).toBe('5 / 25 solved on page');
    expect(multiPage.secondaryLabel).toBe('7 solved overall');
    expect(multiPage.ringRatio).toBe(0.2);

    // 4. Truncated submission history (>1,000 submissions) -> qualified N+ count and 0 ring/percentage claim
    const truncated = computeCatalogSolvedSummary({
      problems: [{ id: 1 }, { id: 2 }],
      total: 2,
      page: 1,
      hasServerScopeFilters: false,
      solvedIds: new Set([1, 2, 3]),
      truncated: true,
    });
    expect(truncated.primaryLabel).toBe('3+ solved');
    expect(truncated.secondaryLabel).toBe('Sampled from latest 1,000 submissions');
    expect(truncated.ringRatio).toBe(0);
  });
});
