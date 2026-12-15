'use client';

import { useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react';
import { Icon } from '@/components/ui';
import { tokenizeLine } from '@/lib/highlight';
import styles from './Landing.module.css';

const reducedMotion = () =>
  typeof window !== 'undefined' &&
  window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true;

/* ------------------------------------------------------------- headline */

type Segment = { text: string; accent?: boolean };
const LINES: Segment[][] = [
  [{ text: 'If ' }, { text: 'MANGOS', accent: true }, { text: ' is the goal,' }],
  [{ text: 'start here.' }],
];
const HEADLINE = 'If MANGOS is the goal, start here.';
const TOTAL = LINES.flat().reduce((n, s) => n + s.text.length, 0);

/**
 * Approved hero headline with a one-time typewriter reveal.
 * Every glyph is rendered from the first paint (untyped glyphs are transparent), so the final
 * layout is reserved and nothing shifts. The caret is zero-width. Screen readers get the full
 * sentence once; the animated copy is aria-hidden. Reduced motion shows the final state.
 */
export function TypedHeadline({ id, className }: { id: string; className: string }) {
  const [count, setCount] = useState(TOTAL);
  const [phase, setPhase] = useState<'idle' | 'typing' | 'settling' | 'done'>('done');

  // Layout effect: reset before the first paint so the full line never flashes before typing.
  useLayoutEffect(() => {
    if (reducedMotion()) return;
    setCount(0);
    setPhase('typing');
    let frame = 0;
    let start = 0;
    const delay = 280;
    const perChar = 46; // ~1.8 s for the full line: readable, not a wait
    const tick = (now: number) => {
      if (!start) start = now;
      const n = Math.max(0, Math.min(TOTAL, Math.floor((now - start - delay) / perChar)));
      setCount(n);
      if (n < TOTAL) frame = requestAnimationFrame(tick);
      else setPhase('settling');
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, []);

  useEffect(() => {
    if (phase !== 'settling') return;
    const timer = window.setTimeout(() => setPhase('done'), 2400); // caret blinks ~3 times, then rests
    return () => window.clearTimeout(timer);
  }, [phase]);

  let index = 0;
  const caretAt = phase === 'done' ? -1 : count;
  const caret = <span className={styles.caret} data-phase={phase} />;
  return (
    <h1 id={id} className={className}>
      <span className="ac-visually-hidden">{HEADLINE}</span>
      <span aria-hidden="true">
        {LINES.map((line, li) => (
          <span key={li} className={styles.headLine}>
            {li > 0 && <span className={styles.headSpace}> </span>}
            {line.map((seg, si) => (
              <span key={si} className={seg.accent ? styles.mangos : undefined}>
                {[...seg.text].map((ch) => {
                  const i = index++;
                  return (
                    <span key={i} className={i < count ? undefined : styles.ghost}>
                      {i === caretAt && caret}
                      {ch}
                    </span>
                  );
                })}
              </span>
            ))}
            {li === LINES.length - 1 && caretAt === TOTAL && caret}
          </span>
        ))}
      </span>
    </h1>
  );
}

/* ------------------------------------------------------- pointer lighting */

/**
 * Gently shifts the hero light fields toward the pointer. The pointer only sets a target; a
 * requestAnimationFrame loop eases toward it and writes two CSS variables (-1..1). Disabled for
 * reduced motion and coarse/touch pointers. Decorative layers never receive pointer events.
 */
export function usePointerLight(ref: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const el = ref.current;
    if (!el || reducedMotion() || !window.matchMedia?.('(pointer: fine)').matches) return;
    const target = { x: 0, y: 0 };
    const current = { x: 0, y: 0 };
    let frame = 0;
    const step = () => {
      current.x += (target.x - current.x) * 0.06;
      current.y += (target.y - current.y) * 0.06;
      el.style.setProperty('--px', current.x.toFixed(4));
      el.style.setProperty('--py', current.y.toFixed(4));
      frame =
        Math.abs(target.x - current.x) > 0.001 || Math.abs(target.y - current.y) > 0.001
          ? requestAnimationFrame(step)
          : 0;
    };
    const kick = () => {
      if (!frame) frame = requestAnimationFrame(step);
    };
    const onMove = (event: PointerEvent) => {
      if (event.pointerType !== 'mouse') return;
      const rect = el.getBoundingClientRect();
      target.x = Math.max(-1, Math.min(1, ((event.clientX - rect.left) / rect.width) * 2 - 1));
      target.y = Math.max(-1, Math.min(1, ((event.clientY - rect.top) / rect.height) * 2 - 1));
      kick();
    };
    const onLeave = () => {
      target.x = 0;
      target.y = 0;
      kick();
    };
    el.addEventListener('pointermove', onMove);
    el.addEventListener('pointerleave', onLeave);
    return () => {
      el.removeEventListener('pointermove', onMove);
      el.removeEventListener('pointerleave', onLeave);
      cancelAnimationFrame(frame);
    };
  }, [ref]);
}

/* -------------------------------------------------------- workspace demo */

const SAMPLE = [
  '// Prefix sums answer each range query in O(1).',
  'vector<long long> pre(n + 1, 0);',
  'for (int i = 0; i < n; ++i) pre[i + 1] = pre[i] + a[i];',
  'while (q--) {',
  '  int l, r; cin >> l >> r;',
  '  cout << pre[r] - pre[l - 1] << "\\n";',
  '}',
];
const SAMPLE_CHARS = SAMPLE.reduce((n, l) => n + l.length, 0);

type DemoPhase = 'idle' | 'typing' | 'pressing' | 'running' | 'accepted';

/**
 * Illustrative editor sequence:
 * 1. Code types progressively.
 * 2. Run action is visually demonstrated.
 * 3. Evaluating state appears.
 * 4. Accepted verdict is revealed.
 * 5. Preview settles into its completed state.
 * Plays once when scrolled into view. Glyph space is reserved, so the frame never resizes.
 * Clearly distinguished from actual judge execution; no judge is contacted.
 */
export function WorkspaceDemo() {
  const ref = useRef<HTMLElement>(null);
  const [phase, setPhase] = useState<DemoPhase>('accepted');
  const [typed, setTyped] = useState(SAMPLE_CHARS);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || reducedMotion() || typeof IntersectionObserver === 'undefined') return;
    setPhase('idle');
    setTyped(SAMPLE[0].length);
    let frame = 0;
    const timers: number[] = [];
    const play = () => {
      setPhase('typing');
      setTyped(0);
      let start = 0;
      const perChar = 11;
      const tick = (now: number) => {
        if (!start) start = now;
        const n = Math.min(SAMPLE_CHARS, Math.floor((now - start) / perChar));
        setTyped(n);
        if (n < SAMPLE_CHARS) frame = requestAnimationFrame(tick);
        else {
          timers.push(window.setTimeout(() => setPhase('pressing'), 180));
          timers.push(window.setTimeout(() => setPhase('running'), 480));
          timers.push(window.setTimeout(() => setPhase('accepted'), 1650));
        }
      };
      frame = requestAnimationFrame(tick);
    };
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          observer.disconnect();
          play();
        }
      },
      { threshold: 0.15 },
    );
    observer.observe(el);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame);
      timers.forEach((t) => window.clearTimeout(t));
    };
  }, []);

  let remaining = typed;
  return (
    <figure ref={ref} className={styles.editor} aria-label="Illustrative product preview in the editor">
      <div className={styles.editorBar}>
        <span>main.cpp · Illustrative demo</span>
        <span className={styles.editorActions}>
          <span className={styles.editorLang}>C++</span>
          <span className={styles.runChip} data-phase={phase} aria-hidden="true">
            <Icon.Play size={10} /> {phase === 'running' ? 'Running…' : 'Run'}
          </span>
        </span>
      </div>
      <pre className={styles.code} data-idle={phase === 'idle' || undefined}>
        {SAMPLE.map((line, n) => {
          const visible = Math.max(0, Math.min(line.length, remaining));
          remaining -= line.length;
          const active = phase === 'typing' && visible > 0 && visible < line.length;
          let used = 0;
          return (
            <span key={n} className={styles.codeLine} data-active={active || undefined}>
              <span className={styles.gutter} aria-hidden="true">
                {n + 1}
              </span>
              <code>
                {tokenizeLine(line, 'CPP').map((t, i) => {
                  const shown = Math.max(0, Math.min(t.text.length, visible - used));
                  used += t.text.length;
                  return (
                    <span key={i} style={{ color: t.color }}>
                      {t.text.slice(0, shown)}
                      {shown < t.text.length && (
                        <span className={styles.ghost}>{t.text.slice(shown)}</span>
                      )}
                    </span>
                  );
                })}
              </code>
            </span>
          );
        })}
      </pre>
      <figcaption className={styles.verdictBar} aria-live="polite">
        <VerdictState phase={phase} />
      </figcaption>
    </figure>
  );
}

function VerdictState({ phase }: { phase: DemoPhase }): ReactNode {
  if (phase === 'pressing')
    return <span className={styles.evaluating}>Triggering sample run…</span>;
  if (phase === 'running')
    return (
      <span className={styles.evaluating}>
        <span className={styles.evalDots} aria-hidden="true">
          <i />
          <i />
          <i />
        </span>
        Evaluating · 3 / 3 sample tests
      </span>
    );
  if (phase === 'accepted')
    return (
      <>
        <span className={styles.verdictOk}>
          <Icon.Check size={14} /> Accepted
        </span>
        <span className={`${styles.verdictMeta} ac-tabular`}>12 ms · 3.1 MB</span>
        <span className={styles.verdictNote}>Illustrative preview · not live judge</span>
      </>
    );
  return <span className={styles.verdictNote}>Ready · Illustrative preview</span>;
}
