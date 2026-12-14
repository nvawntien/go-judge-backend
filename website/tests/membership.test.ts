// @vitest-environment jsdom
import { stubCookieLock } from './helpers/cookie-lock';
import { act, createElement, StrictMode, useLayoutEffect, useRef } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { MembershipPage } from '../src/features/membership/MembershipPage';
import { AdminMembershipPage } from '../src/features/membership/AdminMembershipPage';
import { membershipApi } from '../src/features/membership/api';
import { MembershipConfirmation, MembershipStatus } from '../src/features/membership/components';
import { deferred, renderReact } from './helpers/react-dom';

const session = vi.hoisted(() => ({
  user: { id: '12345678-1234-4234-8234-123456789abc', role: 'user' } as {
    id: string;
    role: string;
  } | null,
  loading: false,
  refresh: vi.fn(async () => ({ id: '12345678-1234-4234-8234-123456789abc', role: 'user' })),
}));
vi.mock('../src/components/AuthProvider', () => ({ useAuth: () => session }));
const target = '12345678-1234-4234-8234-123456789abc';
const other = '22345678-1234-4234-8234-123456789abc';
const inactive = { user_id: target, premium_until: null, active: false };
const active = { user_id: target, premium_until: '2027-01-10T12:34:56Z', active: true };
type Call = ReturnType<typeof deferred<Response>> & { path: string; init: RequestInit };
let calls: Call[];
let view: Awaited<ReturnType<typeof renderReact>> | undefined;

beforeEach(() => {
  stubCookieLock();
  calls = [];
  session.user = { id: '12345678-1234-4234-8234-123456789abc', role: 'user' };
  session.loading = false;
  session.refresh.mockClear();
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init: RequestInit) => {
      const call = {
        ...deferred<Response>(),
        path: new URL(url, 'http://localhost').pathname,
        init,
      };
      calls.push(call);
      return call.promise; // Resolve aborted calls too to verify ownership checks.
    }),
  );
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  // Aborting the mocked transport does not settle it. Drain cookie writers so
  // changeSession's serialization cannot carry an unfinished action into a test.
  for (let index = 0; index < calls.length; index++) {
    await reply(calls[index], null, 503);
  }
  vi.useRealTimers();
  vi.unstubAllGlobals();
});
async function reply(call: Call, body: unknown, status = 200) {
  await act(async () => call.resolve(Response.json({ data: body }, { status })));
}
function button(label: string) {
  const found = [...view!.container.querySelectorAll('button')].find(
    (node) => node.textContent === label,
  );
  expect(found, label).toBeDefined();
  return found!;
}
async function click(label: string) {
  await act(async () => button(label).click());
}
async function mountAdmin() {
  session.user = { id: 'admin-a', role: 'admin' };
  view = await renderReact(createElement(AdminMembershipPage));
}
async function input(value: string) {
  await act(async () => {
    const node = view!.container.querySelector('input')!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(node, value);
    node.dispatchEvent(new Event('input', { bubbles: true }));
  });
}
async function lookup(value = target) {
  await input(value);
  await act(async () =>
    view!.container
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true })),
  );
}

it('expires the displayed membership at the exact boundary using bounded waits, without fetching', async () => {
  vi.useFakeTimers();
  const start = Date.parse('2026-12-11T00:00:00Z');
  vi.setSystemTime(start);
  const membership = { ...active, premium_until: new Date(start + 60_001).toISOString() };
  view = await renderReact(createElement(MembershipStatus, { membership }));
  expect(view.container.textContent).toContain('Premium active');
  expect(vi.getTimerCount()).toBe(1);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });
  expect(view.container.textContent).toContain('Premium active');
  expect(vi.getTimerCount()).toBe(1);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1);
  });
  expect(view.container.textContent).toContain('Premium inactive');
  expect(view.container.querySelector('time')?.textContent).toBe(membership.premium_until);
  expect(vi.getTimerCount()).toBe(0);
  expect(calls).toHaveLength(0);
});

it.each([
  { active: true, premium_until: null },
  { active: true, premium_until: 'invalid' },
  { active: true, premium_until: '2026-12-11T00:00:00Z' },
  { active: true, premium_until: '2026-12-10T00:00:00Z' },
  { active: false, premium_until: '2027-01-10T00:00:00Z' },
])('never displays active for denied or invalid/expired entitlement %j', async (status) => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-12-11T00:00:00Z'));
  view = await renderReact(
    createElement(MembershipStatus, { membership: { ...inactive, ...status } }),
  );
  expect(view.container.textContent).toContain('Premium inactive');
  expect(vi.getTimerCount()).toBe(0);
});

it('replaces the expiry timer on a new status and clears it on unmount', async () => {
  vi.useFakeTimers();
  const start = Date.parse('2026-12-11T00:00:00Z');
  vi.setSystemTime(start);
  view = await renderReact(
    createElement(MembershipStatus, {
      membership: { ...active, premium_until: new Date(start + 100).toISOString() },
    }),
  );
  await view.rerender(
    createElement(MembershipStatus, {
      membership: { ...active, premium_until: new Date(start + 200).toISOString() },
    }),
  );
  expect(vi.getTimerCount()).toBe(1);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(100);
  });
  expect(view.container.textContent).toContain('Premium active');
  await view.unmount();
  expect(vi.getTimerCount()).toBe(0);
});

it('retries an action interrupted by StrictMode with a live controller and the same UUID, ignoring its late result', async () => {
  const attempts: {
    id: string;
    signal: AbortSignal;
    result: ReturnType<typeof deferred<typeof active>>;
  }[] = [];
  const onSuccess = vi.fn();
  function Harness() {
    const started = useRef(false);
    // Start in the first commit so StrictMode's effect replay interrupts it.
    useLayoutEffect(() => {
      if (!started.current) {
        started.current = true;
        document.querySelector<HTMLButtonElement>('button')!.click();
      }
    }, []);
    return createElement(MembershipConfirmation, {
      label: 'Confirm test',
      description: 'Test membership action',
      onClose: vi.fn(),
      onSuccess,
      execute: (id, signal) => {
        const result = deferred<typeof active>();
        attempts.push({ id, signal, result });
        return result.promise;
      },
    });
  }
  view = await renderReact(createElement(StrictMode, null, createElement(Harness)));
  expect(attempts).toHaveLength(1);
  expect(attempts[0].signal.aborted).toBe(true);
  await click('Retry confirm test');
  expect(attempts).toHaveLength(2);
  expect(attempts[1].id).toBe(attempts[0].id);
  expect(attempts[1].signal.aborted).toBe(false);
  expect(attempts[1].signal).not.toBe(attempts[0].signal);
  await act(async () => attempts[0].result.resolve(active));
  expect(onSuccess).not.toHaveBeenCalled();
  expect(button('Updating…').disabled).toBe(true);
  await act(async () => attempts[1].result.reject(new Error('ambiguous failure')));
  await click('Retry confirm test');
  expect(attempts[2].id).toBe(attempts[0].id);
  expect(attempts[2].signal.aborted).toBe(false);
  await act(async () => attempts[2].result.resolve(active));
  expect(onSuccess).toHaveBeenCalledTimes(1);
  expect(view.container.textContent).toContain('Membership updated.');
});

it('requires confirmation, sends only mock checkout fields, locks clicks and creates a new UUID for deliberate renewal', async () => {
  view = await renderReact(createElement(MembershipPage));
  expect(calls).toHaveLength(1);
  expect(calls[0].init.method).toBe('GET');
  await reply(calls[0], inactive);
  expect(view.container.querySelectorAll('input')).toHaveLength(0);
  expect(view.container.textContent).toContain('No payment is collected');
  const card = view.container.querySelectorAll('select')[1];
  await act(async () => {
    card.value = '1';
    card.dispatchEvent(new Event('change', { bubbles: true }));
  });
  expect(view.container.textContent).toContain('Sample Learner');
  expect(view.container.textContent).toContain('0000 0000 0000 0002');
  expect(view.container.querySelectorAll('input,textarea,[contenteditable]')).toHaveLength(0);
  await click('Activate membership');
  expect(calls).toHaveLength(1);
  await act(async () => {
    button('Confirm mock checkout').click();
    button('Confirm mock checkout').click();
  });
  expect(calls).toHaveLength(2);
  const body = JSON.parse(calls[1].init.body as string);
  expect(body).toEqual({
    request_id: expect.stringMatching(/^[a-f0-9-]{36}$/),
    confirm: true,
    expected_actor_id: '12345678-1234-4234-8234-123456789abc',
  });
  expect(calls[1].init.credentials).toBe('include');
  const receipt = {
    id: 'receipt-one',
    created_at: '2026-01-01T00:00:00Z',
    premium_until: active.premium_until,
  };
  await reply(calls[1], { membership: active, credentials: {}, receipt });
  expect(view.container.textContent).toContain('Receipt receipt-one');
  expect(view.container.querySelector('time')?.textContent).toBe(active.premium_until);
  expect(session.refresh).toHaveBeenCalledTimes(1);
  expect(view.container.textContent).toContain('Membership updated.');
  await click('Start another membership action');
  await click('Renew membership');
  await click('Confirm mock checkout');
  expect(JSON.parse(calls[2].init.body as string).request_id).not.toBe(body.request_id);
});

it('never refreshes or replays checkout on 401 and preserves UUID on manual retry after authorization and network failures', async () => {
  view = await renderReact(createElement(MembershipPage));
  await reply(calls[0], active);
  await click('Renew membership');
  await click('Confirm mock checkout');
  await reply(calls[1], null, 401);
  expect(calls).toHaveLength(2);
  expect(session.refresh).not.toHaveBeenCalled();
  await click('Retry confirm mock checkout');
  expect(calls[2].init.body).toBe(calls[1].init.body);
  await act(async () => calls[2].reject(new Error('connection lost')));
  await click('Retry confirm mock checkout');
  expect(calls[3].init.body).toBe(calls[1].init.body);
});

it.each(['read', 'checkout'] as const)(
  'aborts and ignores stale %s across identity changes',
  async (phase) => {
    view = await renderReact(createElement(MembershipPage));
    if (phase === 'checkout') {
      await reply(calls[0], inactive);
      await click('Activate membership');
      await click('Confirm mock checkout');
    }
    const stale = calls.at(-1)!;
    session.user = { id: 'actor-b', role: 'user' };
    await view.rerender(createElement(MembershipPage));
    if (phase === 'read') expect(stale.init.signal?.aborted).toBe(true);
    else expect(stale.init.signal).toBeUndefined(); // Finish admitted cookie writes; ignore their retired UI result.
    await reply(calls.at(-1)!, inactive);
    await reply(stale, phase === 'read' ? active : { membership: active, credentials: {} });
    expect(view.container.textContent).not.toContain(active.premium_until);
    expect(session.refresh).not.toHaveBeenCalled();
  },
);

it('does not render another account membership under a captured actor', async () => {
  view = await renderReact(createElement(MembershipPage));
  await reply(calls[0], { ...active, user_id: other });
  expect(view.container.textContent).toContain('Could not load membership');
  expect(view.container.textContent).not.toContain(active.premium_until);
});

it('makes no membership calls while signed out or reconciling the session', async () => {
  session.loading = true;
  view = await renderReact(createElement(MembershipPage));
  expect(calls).toHaveLength(0);
  session.loading = false;
  session.user = null;
  await view.rerender(createElement(MembershipPage));
  expect(calls).toHaveLength(0);
  expect(view.container.textContent).toContain('Sign in');
});

it.each(['user', 'moderator'])('blocks the %s admin UI without API calls', async (role) => {
  session.user = { id: '12345678-1234-4234-8234-123456789abc', role };
  view = await renderReact(createElement(AdminMembershipPage));
  expect(calls).toHaveLength(0);
  expect(view.container.textContent).toContain('Administrator access required');
});

it('validates the target and sends lookup, confirmed grant and confirmed revoke with correct bodies', async () => {
  await mountAdmin();
  expect(calls).toHaveLength(0);
  await lookup('not-a-uuid');
  expect(calls).toHaveLength(0);
  expect(view!.container.textContent).toContain('Enter a valid user UUID');
  await lookup();
  expect(calls[0].path).toBe(`/api/v1/admin/users/${target}/membership`);
  await reply(calls[0], inactive);
  await click('Grant 30 days');
  expect(calls).toHaveLength(1);
  await click('Confirm grant');
  expect(calls[1].init.method).toBe('POST');
  expect(JSON.parse(calls[1].init.body as string)).toEqual({
    request_id: expect.any(String),
    expected_actor_id: 'admin-a',
  });
  await reply(calls[1], null, 503);
  await click('Retry confirm grant');
  expect(calls[2].init.body).toBe(calls[1].init.body);
  await reply(calls[2], active);
  await click('Start another membership action');
  await click('Revoke membership');
  await click('Confirm revoke');
  expect(calls[3].init.method).toBe('DELETE');
  expect(JSON.parse(calls[3].init.body as string)).toEqual({
    request_id: expect.any(String),
    expected_actor_id: 'admin-a',
  });
  expect(calls[3].init.body).not.toBe(calls[1].init.body);
  await reply(calls[3], inactive);
  expect(view!.container.textContent).toContain('Premium inactive');
});

it.each(['read', 'grant'] as const)('ignores stale admin %s when target changes', async (phase) => {
  await mountAdmin();
  await lookup();
  if (phase === 'grant') {
    await reply(calls[0], inactive);
    await click('Grant 30 days');
    await click('Confirm grant');
  }
  const stale = calls.at(-1)!;
  await lookup(other);
  expect(stale.init.signal?.aborted).toBe(true);
  await reply(calls.at(-1)!, { ...inactive, user_id: other });
  await reply(stale, active);
  expect(view!.container.textContent).not.toContain(active.premium_until);
  expect(view!.container.textContent).toContain(other);
});

it.each(['grant', 'revoke'] as const)(
  'does not automatically retry admin %s on 401',
  async (action) => {
    const done = membershipApi.change(target, action, other).catch((error: unknown) => error);
    await reply(calls[0], null, 401);
    expect(await done).toMatchObject({ httpStatus: 401 });
    expect(calls).toHaveLength(1);
  },
);
