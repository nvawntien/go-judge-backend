// @vitest-environment jsdom

import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { stubCookieLock } from './helpers/cookie-lock';
import { Board, blank, isDiagramConnected, type Drawing } from '../src/features/learning/Board';
import {
  SystemDesignAccessGate,
  SystemDesignStudioView,
  SystemDesignWorkspace,
  type DesignBrief,
  type DesignCommand,
  type DesignStudioPage,
} from '../src/features/learning/SystemDesignStudio';
import { renderReact } from './helpers/react-dom';

let activeToken: object | null = { session: 'initial' };
const tokenListeners = new Set<() => void>();

function setCredentialToken(next: object | null) {
  activeToken = next;
  for (const listener of tokenListeners) listener();
}

const mockCredentials = {
  capture: () => activeToken,
  isCurrent: (scope: object) => activeToken === scope,
  subscribe: (onChange: () => void) => {
    tokenListeners.add(onChange);
    return () => {
      tokenListeners.delete(onChange);
    };
  },
};

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));

vi.mock('@/components/AuthProvider', () => ({
  useAuth: () => ({
    notificationCredentials: mockCredentials,
  }),
}));

const brief: DesignBrief = {
  id: '11111111-1111-4111-8111-111111111501',
  title: 'Short links',
  prompt: 'Design an expiring short link redirect service.',
  rubric: ['Capacity', 'Data model', 'Request flow', 'Resilience', 'Trade-offs'],
  status: 'published',
};

let view: Awaited<ReturnType<typeof renderReact>> | undefined;

function setInputValue(el: HTMLInputElement | HTMLTextAreaElement, nextValue: string) {
  const proto =
    el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(proto, 'value')!.set!;
  setter.call(el, nextValue);
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
}

function jsonEnvelope(data: unknown, status = 200) {
  return new Response(JSON.stringify({ status: 'success', code: 20000, msg: '', data }), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function jsonError(status: number, msg: string) {
  return new Response(JSON.stringify({ status: 'error', code: status * 100, msg }), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

beforeEach(() => {
  stubCookieLock();
  window.localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: crypto.randomUUID(), phase: 'settled' }),
  );
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  activeToken = { session: 'initial' };
  tokenListeners.clear();
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  tokenListeners.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('validates weak graph connectivity including multi-component graphs where every node has an edge', () => {
  expect(isDiagramConnected(blank)).toBe(false);

  // Two separate connected pairs: Client -> Gateway and Worker -> Database (every node has degree 1, but graph is disconnected!)
  const twoComponents: Drawing = {
    nodes: [
      { id: 'client', label: 'Client', x: 10, y: 10 },
      { id: 'gateway', label: 'Gateway', x: 180, y: 10 },
      { id: 'worker', label: 'Worker', x: 10, y: 150 },
      { id: 'db', label: 'Database', x: 180, y: 150 },
    ],
    edges: [
      { from: 'client', to: 'gateway', label: 'HTTPS' },
      { from: 'worker', to: 'db', label: 'SQL' },
    ],
    explanation: 'Two separate components that have not been bridged yet.',
  };
  expect(isDiagramConnected(twoComponents)).toBe(false);

  // Bridging Gateway -> Worker makes the entire 4-node graph weakly connected
  const bridged: Drawing = {
    ...twoComponents,
    edges: [...twoComponents.edges, { from: 'gateway', to: 'worker', label: 'Dispatch' }],
  };
  expect(isDiagramConnected(bridged)).toBe(true);
});

it('disables learner submission when multiple components are disconnected and enables once bridged with >= 20-char explanation', async () => {
  const twoComponents: Drawing = {
    nodes: [
      { id: 'client', label: 'Client', x: 10, y: 10 },
      { id: 'gateway', label: 'Gateway', x: 180, y: 10 },
      { id: 'worker', label: 'Worker', x: 10, y: 150 },
      { id: 'db', label: 'Database', x: 180, y: 150 },
    ],
    edges: [
      { from: 'client', to: 'gateway', label: 'HTTPS' },
      { from: 'worker', to: 'db', label: 'SQL' },
    ],
    explanation: 'Persist short links in Postgres and enqueue async analytics.',
  };
  const baseProps = {
    data: { staff: false, can_propose: false, challenges: [brief], answers: [] },
    current: brief.id,
    busy: false,
    message: '',
    onRefresh: () => {},
    onChooseChallenge: () => {},
    onDrawChange: () => {},
    onSaveCommand: () => {},
    stableId: (k: string) => k,
  };

  view = await renderReact(
    createElement(SystemDesignStudioView, { ...baseProps, drawing: twoComponents }),
  );
  const findSubmit = () =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent?.trim() === 'Submit for grading',
    )!;
  expect(findSubmit().disabled).toBe(true);

  await view.rerender(
    createElement(SystemDesignStudioView, {
      ...baseProps,
      drawing: {
        ...twoComponents,
        edges: [...twoComponents.edges, { from: 'gateway', to: 'worker', label: 'Queue' }],
        explanation: 'Too short',
      },
    }),
  );
  expect(findSubmit().disabled).toBe(true);

  await view.rerender(
    createElement(SystemDesignStudioView, {
      ...baseProps,
      drawing: {
        ...twoComponents,
        edges: [...twoComponents.edges, { from: 'gateway', to: 'worker', label: 'Queue' }],
      },
    }),
  );
  expect(findSubmit().disabled).toBe(false);
});

it('inserts, nudges with arrow keys, connects, edits labels, and disconnects components', async () => {
  let latest: Drawing = blank;
  function Harness() {
    return createElement(Board, {
      value: latest,
      onChange: (next) => {
        latest = next;
      },
    });
  }
  view = await renderReact(createElement(Harness));
  const btn = (name: string) =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === name,
    )!;

  await act(async () => btn('+ Client').click());
  await view.rerender(createElement(Harness));
  await act(async () => btn('+ Gateway').click());
  await view.rerender(createElement(Harness));
  expect(latest.nodes).toHaveLength(2);

  const gatewayNode = btn('Gateway');
  const initialX = latest.nodes[1].x;
  await act(async () => {
    gatewayNode.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
  });
  expect(latest.nodes[1].x).toBe(initialX + 10);

  await view.rerender(createElement(Harness));
  await act(async () => btn('Client').click());
  await view.rerender(createElement(Harness));
  const connInput = view.container.querySelector<HTMLInputElement>('input[placeholder="HTTPS"]')!;
  await act(async () => setInputValue(connInput, 'GET /s'));
  await view.rerender(createElement(Harness));
  await act(async () => btn('Connect').click());
  await view.rerender(createElement(Harness));
  await act(async () => btn('Gateway').click());
  await view.rerender(createElement(Harness));

  expect(latest.edges).toEqual([
    { from: latest.nodes[0].id, to: latest.nodes[1].id, label: 'GET /s' },
  ]);
  expect(isDiagramConnected(latest)).toBe(true);

  await act(async () => btn('Disconnect').click());
  await view.rerender(createElement(Harness));
  expect(latest.edges).toHaveLength(0);
});

it('isolates approval from rejection form submission on Enter and hides review actions on own pending proposals', async () => {
  const commands: DesignCommand[] = [];
  const pendingBrief: DesignBrief = {
    ...brief,
    status: 'pending',
    own: false,
    reference: 'Use Redis bounded TTL and Postgres durable fallback.',
  };

  view = await renderReact(
    createElement(SystemDesignStudioView, {
      data: { staff: true, can_propose: true, challenges: [pendingBrief], answers: [] },
      current: pendingBrief.id,
      drawing: blank,
      busy: false,
      message: '',
      onRefresh: () => {},
      onChooseChallenge: () => {},
      onDrawChange: () => {},
      onSaveCommand: (cmd) => commands.push(cmd),
      stableId: (k) => k,
    }),
  );

  const rejectInput = view.container.querySelector<HTMLInputElement>(
    'input[name="reject_reason"]',
  )!;
  expect(rejectInput).toBeTruthy();

  // Typing a short rejection draft (< 5 chars) and pressing Enter (submitting rejectInput.form!) when prompt cancels must dispatch NOTHING and NEVER approve!
  vi.stubGlobal('prompt', () => null);
  await act(async () => setInputValue(rejectInput, 'no'));
  await act(async () => {
    rejectInput.form!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  });
  expect(commands).toEqual([]);

  // Typing a valid rejection reason (>= 5 chars) and pressing Enter submits ONLY the reject command, never approve!
  await act(async () => setInputValue(rejectInput, 'Specify peak read QPS and TTL bounds.'));
  await act(async () => {
    rejectInput.form!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  });
  expect(commands).toEqual([
    {
      action: 'reject',
      id: pendingBrief.id,
      reason: 'Specify peak read QPS and TTL bounds.',
    },
  ]);

  // Submitting the separate approval form dispatches approve
  const approveBtn = [...view.container.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.trim() === 'Approve and publish',
  )!;
  await act(async () => {
    approveBtn.form!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  });
  expect(commands[1]).toEqual({
    action: 'approve',
    id: pendingBrief.id,
    rubric: pendingBrief.rubric,
  });

  // Author viewing their own pending proposal cannot see Approve or Reject buttons
  await view.rerender(
    createElement(SystemDesignStudioView, {
      data: {
        staff: true,
        can_propose: true,
        challenges: [{ ...pendingBrief, own: true }],
        answers: [],
      },
      current: pendingBrief.id,
      drawing: blank,
      busy: false,
      message: '',
      onRefresh: () => {},
      onChooseChallenge: () => {},
      onDrawChange: () => {},
      onSaveCommand: (cmd) => commands.push(cmd),
      stableId: (k) => k,
    }),
  );
  expect(view.container.querySelector('input[name="reject_reason"]')).toBeNull();
  expect(view.container.textContent).not.toContain('Approve and publish');
});

it('renders learner graded feedback without reference leak AND renders functional moderator grading form for staff', async () => {
  const commands: DesignCommand[] = [];
  const learnerData: DesignStudioPage = {
    staff: false,
    can_propose: false,
    challenges: [brief],
    answers: [
      {
        id: '22222222-2222-4222-8222-222222222602',
        challenge_id: brief.id,
        drawing: {
          nodes: [
            { id: 'c', label: 'Client', x: 20, y: 20 },
            { id: 'g', label: 'Gateway', x: 220, y: 20 },
          ],
          edges: [{ from: 'c', to: 'g', label: 'HTTPS' }],
          explanation: 'Bound cache TTL by remaining link lifetime.',
        },
        grade: {
          scores: [19, 18, 19, 20, 15],
          feedback: 'Add a rate limit for cold cache bursts.',
        },
      },
    ],
  };

  view = await renderReact(
    createElement(SystemDesignStudioView, {
      data: learnerData,
      current: brief.id,
      drawing: blank,
      busy: false,
      message: '',
      onRefresh: () => {},
      onChooseChallenge: () => {},
      onDrawChange: () => {},
      onSaveCommand: (cmd) => commands.push(cmd),
      stableId: (k) => k,
    }),
  );

  expect(view.container.textContent).toContain('Graded · 91 / 100 XP');
  expect(view.container.textContent).toContain('Add a rate limit for cold cache bursts.');
  expect(view.container.textContent).not.toContain('Reference answer ·');
  expect(view.container.textContent).not.toContain('Publish final grade');

  // Switch to independent staff reviewing an ungraded answer with private reference
  const staffBrief: DesignBrief = {
    ...brief,
    reference: 'Keep canonical links in Postgres and cap Redis TTL at deadline - now.',
  };
  const staffData: DesignStudioPage = {
    staff: true,
    can_propose: true,
    challenges: [staffBrief],
    answers: [
      {
        id: '33333333-3333-4333-8333-333333333703',
        challenge_id: staffBrief.id,
        drawing: learnerData.answers[0].drawing,
      },
    ],
  };

  await view.rerender(
    createElement(SystemDesignStudioView, {
      data: staffData,
      current: staffBrief.id,
      drawing: blank,
      busy: false,
      message: '',
      onRefresh: () => {},
      onChooseChallenge: () => {},
      onDrawChange: () => {},
      onSaveCommand: (cmd) => commands.push(cmd),
      stableId: (k) => k,
    }),
  );

  expect(view.container.textContent).toContain('Reference answer ·');
  const pointInputs = [
    ...view.container.querySelectorAll<HTMLInputElement>('input[name="points"]'),
  ];
  expect(pointInputs).toHaveLength(5);
  const scores = [19, 18, 17, 20, 16];
  await act(async () => {
    scores.forEach((val, idx) => setInputValue(pointInputs[idx], String(val)));
  });
  expect(view.container.textContent).toContain('90 / 100 XP');

  const feedbackInput = view.container.querySelector<HTMLTextAreaElement>(
    'textarea[name="feedback"]',
  )!;
  await act(async () =>
    setInputValue(feedbackInput, 'Solid expiry bounds; add singleflight stampede protection.'),
  );
  const publishBtn = [...view.container.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.trim() === 'Publish final grade',
  )!;
  await act(async () => {
    publishBtn.form!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  });
  expect(commands).toEqual([
    {
      action: 'grade',
      id: '33333333-3333-4333-8333-333333333703',
      grade: {
        scores: [19, 18, 17, 20, 16],
        feedback: 'Solid expiry bounds; add singleflight stampede protection.',
      },
    },
  ]);

  await view.rerender(createElement(SystemDesignAccessGate, { mode: 'forbidden' }));
  expect(view.container.textContent).toContain('Premium membership is required.');
  expect(view.container.textContent).not.toContain('Short links');
});

it('exercises SystemDesignWorkspace pagination, credential scope invalidation, stable command IDs across retry, and Premium revocation', async () => {
  const secondBrief: DesignBrief = {
    ...brief,
    id: '44444444-4444-4444-8444-444444444804',
    title: 'Distributed rate limiter',
  };

  let resolveStalePage!: (res: Response) => void;
  const stalePromise = new Promise<Response>((res) => {
    resolveStalePage = res;
  });

  const submittedCommands: DesignCommand[] = [];
  let postBehavior: 'network-fail' | 'forbidden' = 'network-fail';
  let premiumRevoked = false;

  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), 'http://localhost');
    if (init?.method === 'POST') {
      const cmd = JSON.parse(String(init.body)) as DesignCommand;
      submittedCommands.push(cmd);
      if (postBehavior === 'network-fail') {
        throw new TypeError('network interrupted before response');
      }
      premiumRevoked = true;
      return jsonError(403, 'Premium membership required');
    }

    if (premiumRevoked) {
      return jsonError(403, 'Premium membership required');
    }

    const viewParam = url.searchParams.get('view');
    const afterParam = url.searchParams.get('after') ?? '';

    // Hold the very first session's page-2 response so we can rotate credentials mid-pagination
    if (
      (activeToken as { session?: string } | null)?.session === 'initial' &&
      viewParam === 'challenges' &&
      afterParam === 'cursor-1'
    ) {
      return stalePromise;
    }

    if (viewParam === 'challenges' && afterParam === '') {
      return jsonEnvelope({
        staff: false,
        can_propose: false,
        challenges: [brief],
        answers: [],
        next: 'cursor-1',
      });
    }
    if (viewParam === 'challenges' && afterParam === 'cursor-1') {
      return jsonEnvelope({
        staff: false,
        can_propose: false,
        challenges: [secondBrief],
        answers: [],
      });
    }
    return jsonEnvelope({
      staff: false,
      can_propose: false,
      challenges: [],
      answers: [],
    });
  });
  vi.stubGlobal('fetch', fetchMock);

  view = await renderReact(createElement(SystemDesignWorkspace));
  expect(view.container.textContent).toContain('Checking access…');

  // Rotate credentials while initial pagination is mid-flight, then resolve the stale page with poisoned data
  await act(async () => {
    setCredentialToken({ session: 'rotated' });
  });
  await act(async () => {
    resolveStalePage(
      jsonEnvelope({
        staff: true,
        can_propose: true,
        challenges: [{ ...brief, title: 'STALE LEAKED SESSION' }],
        answers: [],
      }),
    );
  });
  await act(async () => {
    await new Promise((r) => setTimeout(r, 20));
  });

  expect(view.container.textContent).not.toContain('STALE LEAKED SESSION');
  expect(view.container.textContent).toContain('Short links');
  expect(view.container.textContent).toContain('Distributed rate limiter');

  // Build a connected 2-node diagram + explanation and submit twice:
  // 1st attempt throws ambiguous network error -> 2nd attempt gets 403 Premium revocation -> both MUST carry identical stableId!
  const clickButton = (label: string) => {
    const target = [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === label,
    )!;
    target.click();
  };
  await act(async () => clickButton('+ Client'));
  await act(async () => clickButton('+ Gateway'));
  await act(async () => clickButton('Client'));
  await act(async () => clickButton('Connect'));
  await act(async () => clickButton('Gateway'));
  const explanation = view.container.querySelector<HTMLTextAreaElement>('textarea')!;
  await act(async () =>
    setInputValue(
      explanation,
      'Check expiry in Gateway before redirecting and bound Redis TTL to remaining link lifetime.',
    ),
  );

  await act(async () => clickButton('Submit for grading'));
  await act(async () => {
    await new Promise((r) => setTimeout(r, 15));
  });
  expect(view.container.textContent).toContain('Save could not be confirmed.');
  expect(submittedCommands).toHaveLength(1);

  // Retry after ambiguous failure; now backend returns 403 (active-session Premium expiry)
  postBehavior = 'forbidden';
  await act(async () => clickButton('Submit for grading'));
  await act(async () => {
    await new Promise((r) => setTimeout(r, 20));
  });

  expect(submittedCommands).toHaveLength(2);
  expect(submittedCommands[0].action).toBe('submit');
  expect(submittedCommands[1].action).toBe('submit');
  if (submittedCommands[0].action === 'submit' && submittedCommands[1].action === 'submit') {
    expect(submittedCommands[1].id).toBe(submittedCommands[0].id);
  }
  expect(view.container.textContent).toContain('Premium membership is required.');
  expect(view.container.textContent).not.toContain('Distributed rate limiter');
});

it('keeps shared JourneyViews production source completely free of synthetic preview problem catalog entries', () => {
  const source = readFileSync(
    join(process.cwd(), 'src/features/learning/JourneyViews.tsx'),
    'utf8',
  );
  expect(source).not.toContain('fifo-component');
  expect(source).not.toContain('FIFO component');
});
