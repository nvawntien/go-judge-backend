import { DifficultyPill } from './AdminData';
import { adminCard } from './AdminStates';
import { StatusBadge } from '@/components/primitives';
import type { AdminProblemDetail } from '@/lib/types';

// Uses only the independently authorized staff detail response. No judging links.
export function ProblemInspection({ problem }: { problem: AdminProblemDetail }) {
  return (
    <section aria-label="Problem inspection" style={{ ...adminCard, padding: 22, display: 'grid', gap: 16 }}>
      <header style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10, paddingBottom: 12, borderBottom: '1px solid var(--border)' }}>
        <div>
          <span style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em', color: 'var(--text3)' }}>
            Beyond LeetCode · Staff Inspection Only
          </span>
          <h2 style={{ margin: '4px 0 0', fontSize: 18, fontWeight: 700 }}>{problem.title}</h2>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center' }}>
          <DifficultyPill value={problem.difficulty} />
          <StatusBadge tone={problem.testcase.has_testcase ? 'success' : 'warning'}>
            Testcase package: {problem.testcase.has_testcase ? `${problem.testcase.test_count ?? 0} cases` : 'None'}
          </StatusBadge>
        </div>
      </header>

      <div>
        <h3 style={{ margin: '0 0 6px', fontSize: 12.5, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)' }}>
          Statement
        </h3>
        <p style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 14, lineHeight: 1.65, color: 'var(--text)' }}>
          {problem.description}
        </p>
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 260px), 1fr))', gap: 12 }}>
        <div style={{ padding: 12, borderRadius: 8, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
          <h3 style={{ margin: '0 0 4px', fontSize: 12, fontWeight: 700, color: 'var(--text2)' }}>Input format</h3>
          <p style={{ margin: 0, fontSize: 13.5, color: 'var(--text)', whiteSpace: 'pre-wrap' }}>{problem.input_format}</p>
        </div>
        <div style={{ padding: 12, borderRadius: 8, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
          <h3 style={{ margin: '0 0 4px', fontSize: 12, fontWeight: 700, color: 'var(--text2)' }}>Output format</h3>
          <p style={{ margin: 0, fontSize: 13.5, color: 'var(--text)', whiteSpace: 'pre-wrap' }}>{problem.output_format}</p>
        </div>
      </div>

      {(problem.examples ?? []).length > 0 && (
        <div>
          <h3 style={{ margin: '0 0 8px', fontSize: 12.5, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)' }}>
            Public examples
          </h3>
          <div style={{ display: 'grid', gap: 10 }}>
            {(problem.examples ?? []).map((example, index) => (
              <pre
                key={index}
                style={{
                  margin: 0,
                  padding: 12,
                  borderRadius: 8,
                  background: 'var(--surface2)',
                  border: '1px solid var(--border)',
                  fontFamily: 'var(--font-mono)',
                  fontSize: 12.5,
                  lineHeight: 1.5,
                  overflowX: 'auto',
                }}
              >
                {`Input:\n${example.input}\n\nOutput:\n${example.expected_output}${example.explanation ? `\n\nExplanation:\n${example.explanation}` : ''}`}
              </pre>
            ))}
          </div>
        </div>
      )}

      {problem.constraints.length > 0 && (
        <div>
          <h3 style={{ margin: '0 0 6px', fontSize: 12.5, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)' }}>
            Constraints
          </h3>
          <ul style={{ margin: 0, paddingLeft: 18, fontSize: 13.5, color: 'var(--text2)', display: 'grid', gap: 4 }}>
            {problem.constraints.map((text, index) => (
              <li key={index}>{text}</li>
            ))}
          </ul>
        </div>
      )}

      {problem.hints.length > 0 && (
        <div>
          <h3 style={{ margin: '0 0 6px', fontSize: 12.5, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)' }}>
            Hints
          </h3>
          <ul style={{ margin: 0, paddingLeft: 18, fontSize: 13.5, color: 'var(--text2)', display: 'grid', gap: 4 }}>
            {problem.hints.map((text, index) => (
              <li key={index}>{text}</li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
