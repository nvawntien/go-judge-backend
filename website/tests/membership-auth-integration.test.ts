// @vitest-environment jsdom
import { stubCookieLock } from './helpers/cookie-lock';
import { act, createElement } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { AuthProvider } from '../src/components/AuthProvider';
import { MembershipPage } from '../src/features/membership/MembershipPage';
import { deferred, renderReact } from './helpers/react-dom';

let view: Awaited<ReturnType<typeof renderReact>> | undefined;
afterEach(async () => {
  await view?.unmount();
  vi.unstubAllGlobals();
});

it('composes checkout with the real Auth provider and accepted credential coordinator', async () => {
  stubCookieLock();
  const actor = '12345678-1234-4234-8234-123456789abc';
  const me = { id: actor, username: 'synthetic-member', role: 'user' };
  const current = { user_id: actor, premium_until: null, active: false };
  const renewed = { user_id: actor, premium_until: '2099-01-01T00:00:00Z', active: true };
  const calls: { path: string; init: RequestInit; reply: ReturnType<typeof deferred<Response>> }[] =
    [];
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.stubGlobal(
    'fetch',
    vi.fn((path: string, init: RequestInit) => {
      const reply = deferred<Response>();
      calls.push({ path: new URL(path, 'http://localhost').pathname, init, reply });
      return reply.promise;
    }),
  );
  const respond = async (index: number, data: unknown) =>
    act(async () => calls[index].reply.resolve(Response.json({ data })));
  const click = async (label: string) =>
    act(async () => {
      const button = [...view!.container.querySelectorAll('button')].find(
        (b) => b.textContent === label,
      );
      expect(button, label).toBeDefined();
      button!.click();
    });
  view = await renderReact(createElement(AuthProvider, null, createElement(MembershipPage)));
  expect(calls[0].path).toBe('/api/v1/me');
  await respond(0, me);
  expect(calls[1].path).toBe('/api/v1/me/membership');
  await respond(1, current);
  await click('Activate membership');
  await click('Confirm mock checkout');
  expect(calls[2].path).toBe('/api/v1/me/membership/checkout');
  expect(calls[2].init.signal).toBeUndefined();
  expect(JSON.parse(calls[2].init.body as string).expected_actor_id).toBe(actor);
  await respond(2, { membership: renewed, credentials: {} });
  expect(calls[3].path).toBe('/api/v1/me');
  await respond(3, me);
  expect(view.container.textContent).toContain('Premium active');
  expect(calls.filter((c) => c.init.method === 'POST')).toHaveLength(1);
});
