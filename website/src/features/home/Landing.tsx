'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { useTheme } from '@/components/ThemeProvider';
import { Icon, Logo, Wordmark } from '@/components/ui';
import { contestApi } from '@/features/contests/api';
import { contestDate, contestStateLabel } from '@/features/contests/presentation';
import type { Contest } from '@/features/contests/types';
import { learningApi, type Roadmap } from '@/features/learning/api';
import { SkillTree } from '@/features/learning/SkillTree';
import { tokenizeLine } from '@/lib/highlight';
import { illustrativeRoadmap } from './landingPreviewFixture';
import styles from './Landing.module.css';

/**
 * Public landing (Public Layout family). The product is the visual asset: the Journey preview is
 * the real published roadmap rendered by the real path component, and the Arena list is the real
 * public contest schedule. No statistics, testimonials or capabilities are invented here.
 */
export function Landing() {
  const { resolved } = useTheme();
  return (
    <div className={`${styles.page} ${resolved === 'dark' ? styles.night : styles.cream}`}>
      <a className={styles.skip} href="#landing-main">
        Skip to content
      </a>
      <PublicNav />
      <main id="landing-main">
        <Hero />
        <Pillars />
        <WorkspaceStory />
        <ArenaStory />
        <FinalCall />
      </main>
      <footer className={styles.footer}>
        <div className={styles.footerInner}>
          <span className={styles.footerBrand}>
            <Logo size={20} /> <Wordmark fontSize={15} />
          </span>
          <nav aria-label="Footer">
            <Link href="/library">Learn</Link>
            <Link href="/problems">Practice</Link>
            <Link href="/contests">Compete</Link>
            <Link href="/discuss">Community</Link>
            <Link href="/membership">Membership</Link>
          </nav>
          <small>© {new Date().getFullYear()} AstraCode</small>
        </div>
      </footer>
    </div>
  );
}

function PublicNav() {
  const { resolved, toggle } = useTheme();
  return (
    <header className={`${styles.nav} ${styles.night}`}>
      <div className={styles.navInner}>
        <Link href="/" className={styles.brand} aria-label="AstraCode home">
          <Logo size={24} />
          <Wordmark fontSize={17} />
        </Link>
        <nav aria-label="Primary" className={styles.navLinks}>
          <Link href="/library">Learn</Link>
          <Link href="/problems">Practice</Link>
          <Link href="/contests">Compete</Link>
          <Link href="/discuss">Community</Link>
        </nav>
        <div className={styles.navActions}>
          <button
            type="button"
            className="ac-icon-button"
            onClick={toggle}
            aria-label={resolved === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
          >
            {resolved === 'dark' ? <Icon.Sun /> : <Icon.Moon />}
          </button>
          <Link href="/login" className={`ac-button ac-button-ghost ${styles.signIn}`}>
            Sign in
          </Link>
          <Link href="/login?mode=register" className="ac-button ac-button-primary">
            Get started
          </Link>
        </div>
      </div>
    </header>
  );
}

function Hero() {
  const [roadmap, setRoadmap] = useState<Roadmap | null | 'none'>(null);
  const [illustrative, setIllustrative] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    // Development builds may fall back to a labelled illustrative roadmap while the published
    // curriculum is thin or unreachable. NODE_ENV is inlined, so production drops this path.
    const fallback = (published: Roadmap | null) => {
      if (controller.signal.aborted) return;
      if (process.env.NODE_ENV !== 'production' && (!published || published.nodes.length < 6)) {
        setIllustrative(true);
        setRoadmap(illustrativeRoadmap());
        return;
      }
      setRoadmap(published ?? 'none');
    };
    learningApi
      .catalog(false, '', '', { signal: controller.signal })
      .then((page) => {
        const open = page.items.filter((r) => r.access === 'full');
        const pick = open.sort((a, b) => b.nodes.length - a.nodes.length)[0];
        if (!pick) return fallback(null);
        return learningApi
          .roadmap(false, pick.id, { signal: controller.signal })
          .then((full) => fallback(full));
      })
      .catch(() => fallback(null));
    return () => controller.abort();
  }, []);

  return (
    <section className={`${styles.heroBand} ${styles.night}`} aria-labelledby="hero-title">
      <div className={styles.atmosphere} aria-hidden="true">
        <span className={styles.glowCoral} />
        <span className={styles.glowCream} />
        <span className={styles.pane} />
        <span className={styles.grain} />
      </div>
      <div className={styles.hero}>
      <div className={styles.heroCopy}>
        <p className={styles.kicker}>
          <span>Learn</span>
          <span aria-hidden="true">·</span>
          <span>Practice</span>
          <span aria-hidden="true">·</span>
          <span>Compete</span>
        </p>
        <h1 id="hero-title" className={styles.display}>
          Build your next level<span className={styles.dot}>.</span>
        </h1>
        <p className={styles.lede}>
          Learn with clarity. Practice with purpose. Compete with confidence. AstraCode connects a
          guided skill path, a focused coding workspace and live contests in one place.
        </p>
        <div className={styles.heroActions}>
          <Link href="/library" className={`ac-button ac-button-primary ${styles.cta}`}>
            Start your journey <Icon.ArrowRight size={16} />
          </Link>
          <Link href="/problems" className={`ac-button ac-button-secondary ${styles.cta} ${styles.ghostCta}`}>
            Browse problems
          </Link>
        </div>
      </div>

      <figure className={`${styles.preview} ${styles.cream}`} aria-label="Astra Journey preview">
        <figcaption className={styles.previewBar}>
          <span className={styles.previewTitle}>
            <Icon.Route size={14} /> Astra Journey
          </span>
          {roadmap && roadmap !== 'none' && (
            <span className={styles.previewMeta}>
              {roadmap.title} · <span className="ac-tabular">{roadmap.total} skills</span>
            </span>
          )}
        </figcaption>
        {illustrative && (
          <p className={styles.illustrative}>
            Illustrative roadmap · development preview only, not published curriculum
          </p>
        )}
        <div className={styles.previewBody} inert={illustrative || undefined}>
          {roadmap === null ? (
            <div className={styles.previewLoading} aria-busy="true">
              <span className="ac-skeleton" />
              <span className="ac-skeleton" />
              <span className="ac-skeleton" />
            </div>
          ) : roadmap === 'none' ? (
            <div className={styles.previewEmpty}>
              <Icon.Route size={28} />
              <p>Roadmaps appear here as soon as they are published.</p>
              <Link href="/library">Open the library</Link>
            </div>
          ) : (
            <SkillTree roadmap={roadmap} />
          )}
        </div>
      </figure>
      </div>
    </section>
  );
}

const PILLARS = [
  {
    name: 'Astra Journey',
    verb: 'Learn',
    title: 'A skill path, not a course list.',
    body: 'Readings, practice problems and quizzes are arranged as connected skills. Prerequisites unlock the next step, and your progress is saved as you go.',
    href: '/library',
    link: 'Explore roadmaps',
    icon: <Icon.Route size={18} />,
  },
  {
    name: 'Astra Workspace',
    verb: 'Practice',
    title: 'A workspace built for solving.',
    body: 'Statement, examples and editor side by side. Run your own tests, submit to the judge and read every verdict with time and memory.',
    href: '/problems',
    link: 'Browse problems',
    icon: <Icon.Code size={18} />,
  },
  {
    name: 'Astra Arena',
    verb: 'Compete',
    title: 'Contests with clear rules.',
    body: 'Register, solve within the window and follow standings with solved counts and penalty minutes. Ratings follow finalized results.',
    href: '/contests',
    link: 'See contests',
    icon: <Icon.Trophy size={18} />,
  },
];

function Pillars() {
  return (
    <section className={styles.pillars} aria-label="Learn, practice and compete">
      {PILLARS.map((p, i) => (
        <article key={p.name} className={styles.pillar}>
          <span className={styles.pillarIndex}>0{i + 1}</span>
          <p className={styles.pillarName}>
            {p.icon} {p.name} <span>· {p.verb}</span>
          </p>
          <h2 className={styles.pillarTitle}>{p.title}</h2>
          <p className={styles.pillarBody}>{p.body}</p>
          <Link href={p.href} className={styles.pillarLink}>
            {p.link} <Icon.ArrowRight size={14} />
          </Link>
        </article>
      ))}
    </section>
  );
}

const SAMPLE = [
  '// Prefix sums answer each range query in O(1).',
  'vector<long long> pre(n + 1, 0);',
  'for (int i = 0; i < n; ++i) pre[i + 1] = pre[i] + a[i];',
  'while (q--) {',
  '  int l, r; cin >> l >> r;',
  '  cout << pre[r] - pre[l - 1] << "\\n";',
  '}',
];

function WorkspaceStory() {
  return (
    <section className={styles.story} aria-labelledby="ws-title">
      <div className={styles.storyCopy}>
        <p className={styles.eyebrow}>Astra Workspace</p>
        <h2 id="ws-title" className={styles.h2}>
          Read, write, run, submit. Nothing in between.
        </h2>
        <ul className={styles.points}>
          <li>
            <Icon.BookOpen size={16} /> Statements with examples and exact constraints
          </li>
          <li>
            <Icon.Code size={16} /> C++, Go, Python and Java with saved drafts
          </li>
          <li>
            <Icon.Play size={14} /> Run against your own test cases before submitting
          </li>
          <li>
            <Icon.Check size={16} /> Queued, judging and final verdicts, never color alone
          </li>
        </ul>
        <Link href="/problems" className={styles.pillarLink}>
          Open a problem <Icon.ArrowRight size={14} />
        </Link>
      </div>
      <figure className={styles.editor} aria-label="Example solution in the editor">
        <div className={styles.editorBar}>
          <span>main.cpp</span>
          <span className={styles.editorLang}>C++</span>
        </div>
        <pre className={styles.code}>
          {SAMPLE.map((line, n) => (
            <span key={n} className={styles.codeLine}>
              <span className={styles.gutter} aria-hidden="true">
                {n + 1}
              </span>
              <code>
                {tokenizeLine(line, 'CPP').map((t, i) => (
                  <span key={i} style={{ color: t.color }}>
                    {t.text}
                  </span>
                ))}
              </code>
            </span>
          ))}
        </pre>
        <figcaption className={styles.verdictBar}>
          <span className={styles.verdictOk}>
            <Icon.Check size={14} /> Accepted
          </span>
          <span className={styles.verdictNote}>Example verdict layout · time and memory per submission</span>
        </figcaption>
      </figure>
    </section>
  );
}

function ArenaStory() {
  const [contests, setContests] = useState<Contest[] | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    contestApi
      .list(1, controller.signal)
      .then((page) => !controller.signal.aborted && setContests(page.items.slice(0, 4)))
      .catch(() => !controller.signal.aborted && setContests([]));
    return () => controller.abort();
  }, []);
  return (
    <section className={styles.story} data-reverse aria-labelledby="arena-title">
      <div className={styles.storyCopy}>
        <p className={styles.eyebrow}>Astra Arena</p>
        <h2 id="arena-title" className={styles.h2}>
          Compete on a clock you can trust.
        </h2>
        <p className={styles.storyBody}>
          Clear start and end times, transparent standings with solved counts and penalty minutes,
          and final results that stay put once a contest is finalized.
        </p>
        <Link href="/contests" className={styles.pillarLink}>
          View the schedule <Icon.ArrowRight size={14} />
        </Link>
      </div>
      <div className={styles.arena} aria-label="Contest schedule" aria-busy={!contests || undefined}>
        <div className={styles.arenaHead}>
          <span>Contest</span>
          <span>Status</span>
        </div>
        {!contests ? (
          <div className={styles.previewLoading}>
            <span className="ac-skeleton" />
            <span className="ac-skeleton" />
          </div>
        ) : contests.length === 0 ? (
          <p className={styles.arenaEmpty}>New contests are announced here.</p>
        ) : (
          <ul>
            {contests.map((c) => (
              <li key={c.contest_id}>
                <Link href={`/contests/${encodeURIComponent(c.contest_id)}`}>
                  <span className={styles.arenaTitle}>
                    <strong>{c.title}</strong>
                    <small className="ac-tabular">{contestDate(c.starts_at)}</small>
                  </span>
                  <span className={styles.arenaState} data-state={c.state}>
                    {contestStateLabel(c.state)}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

function FinalCall() {
  return (
    <section className={styles.final} aria-labelledby="final-title">
      <div className={`${styles.finalPanel} ${styles.night}`}>
        <div className={styles.atmosphere} aria-hidden="true">
          <span className={styles.glowCoral} data-variant="final" />
          <span className={styles.pane} data-variant="final" />
          <span className={styles.grain} />
        </div>
      <h2 id="final-title" className={styles.finalTitle}>
        Build your next level.
      </h2>
      <p className={styles.storyBody}>Create a free account to save progress, submit code and join contests.</p>
      <div className={styles.heroActions}>
        <Link href="/login?mode=register" className={`ac-button ac-button-primary ${styles.cta}`}>
          Create account
        </Link>
        <Link href="/library" className={`ac-button ac-button-secondary ${styles.cta} ${styles.ghostCta}`}>
          Explore first
        </Link>
      </div>
      </div>
    </section>
  );
}
