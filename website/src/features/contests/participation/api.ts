import { apiRequest } from '@/lib/api';
import { isContestId, parseContestInteger, parseContestRegistration } from '../api';
import { LANGUAGES, isTerminalSubmissionStatus } from '@/lib/format';
import type { LanguageCode } from '@/lib/types';

export type ParticipationRequest = Pick<
  Parameters<typeof apiRequest>[1] & {},
  'credentialScope' | 'credentialInvalidation'
>;
export type Statement = {
  id: string;
  title: string;
  description: string;
  input_format: string;
  output_format: string;
  time_limit: number;
  memory_limit: number;
  constraints: string[];
  hints: string[];
  examples: { input: string; expected_output: string }[];
};
export type OfficialIntent = Readonly<{
  contest_id: string;
  operation_id: string;
  problem_id: string;
  language: LanguageCode;
  source_code: string;
}>;
export type Receipt = { id: string; problem_id: string; language: LanguageCode; status: string };
export type OfficialVerdict = Receipt & {
  attempt_id: string;
  user_id: string;
  execution_time_ms: number | null;
  memory_used_kb: number | null;
  passed_testcases: number | null;
  total_testcases: number | null;
  compile_output: string | null;
  error_message: string | null;
};
function invalid(): never {
  throw new Error('Invalid Contest participation response');
}
function record(raw: unknown): Record<string, unknown> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return invalid();
  return raw as Record<string, unknown>;
}
function text(raw: unknown): string {
  return typeof raw === 'string' ? raw : invalid();
}
function number(raw: unknown, minimum = 0): number {
  return typeof raw === 'number' && Number.isFinite(raw) && raw >= minimum ? raw : invalid();
}
function count(raw: unknown): number | null {
  return raw === null || raw === undefined
    ? null
    : Number.isSafeInteger(raw)
      ? number(raw)
      : invalid();
}
function uuid(raw: unknown): string {
  return isContestId(raw) ? raw : invalid();
}
function language(raw: unknown): LanguageCode {
  return LANGUAGES.some((l) => l.code === raw) ? (raw as LanguageCode) : invalid();
}
function status(raw: unknown): string {
  return raw === 'PENDING' ||
    raw === 'JUDGING' ||
    (typeof raw === 'string' && isTerminalSubmissionStatus(raw))
    ? raw
    : invalid();
}
/** Keep JSON strings intact; preserve unsafe integer tokens before JSON.parse can round them.
 * The full transformed document still passes the native JSON grammar validator. */
export function parseParticipationJson(source: string): unknown {
  return JSON.parse(
    source.replace(
      /"(?:[^"\\]|\\.)*"|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g,
      (token: string, offset: number) => {
        if (!/^-?(?:0|[1-9][0-9]*)$/.test(token)) return token;
        const before = source.slice(0, offset).trimEnd().at(-1);
        const after = source.slice(offset + token.length).trimStart()[0];
        // Only value positions; transforming a malformed numeric object key or
        // adjacent token must not turn invalid JSON into an accepted document.
        if (
          (before !== undefined && ![':', '[', ','].includes(before)) ||
          (after !== undefined && ![',', ']', '}'].includes(after))
        )
          return token;
        if (token.replace(/^-/, '').length > 16) return JSON.stringify(token);
        const exact = BigInt(token);
        return exact > BigInt(Number.MAX_SAFE_INTEGER) || exact < BigInt(Number.MIN_SAFE_INTEGER)
          ? JSON.stringify(token)
          : token;
      },
    ),
  );
}
export function numericId(raw: unknown): string {
  return parseContestInteger(
    typeof raw === 'number' && Number.isSafeInteger(raw) ? String(raw) : raw,
  );
}
export function serializeOfficialIntent(raw: unknown): string {
  const v = record(raw);
  const id = parseContestInteger(v.problem_id);
  return `{"problem_id":${id},"contest_id":${JSON.stringify(uuid(v.contest_id))},"operation_id":${JSON.stringify(uuid(v.operation_id))},"language":${JSON.stringify(language(v.language))},"source_code":${JSON.stringify(text(v.source_code))}}`;
}
function statement(raw: unknown, id: string): Statement {
  const v = record(raw);
  if (numericId(v.id) !== id || v.track !== 'dsa') return invalid();
  const strings = (raw: unknown): string[] =>
    raw == null ? [] : Array.isArray(raw) ? raw.map(text) : invalid();
  return {
    id,
    title: text(v.title),
    description: text(v.description),
    input_format: text(v.input_format),
    output_format: text(v.output_format),
    time_limit: number(v.time_limit),
    memory_limit: number(v.memory_limit),
    constraints: strings(v.constraints),
    hints: strings(v.hints),
    examples:
      v.examples == null
        ? []
        : Array.isArray(v.examples)
          ? v.examples.map((raw) => {
              const e = record(raw);
              return { input: text(e.input), expected_output: text(e.expected_output) };
            })
          : invalid(),
  };
}
function receipt(raw: unknown, intent: OfficialIntent): Receipt {
  const v = record(raw);
  if (numericId(v.problem_id) !== intent.problem_id || language(v.language) !== intent.language)
    return invalid();
  return {
    id: numericId(v.id),
    problem_id: intent.problem_id,
    language: intent.language,
    status: status(v.status),
  };
}
export const participationApi = {
  async registration(contest: string, options: ParticipationRequest) {
    uuid(contest);
    return parseContestRegistration(
      await apiRequest<unknown>(`/api/v1/contests/${contest}/registration`, options),
    );
  },
  async statement(contest: string, problem: string, options: ParticipationRequest) {
    uuid(contest);
    parseContestInteger(problem);
    return statement(
      await apiRequest<unknown>(`/api/v1/contests/${contest}/problems/${problem}/statement`, {
        ...options,
        parseJson: parseParticipationJson,
      }),
      problem,
    );
  },
  async submit(intent: OfficialIntent, options: ParticipationRequest): Promise<Receipt> {
    serializeOfficialIntent(intent);
    return receipt(
      await apiRequest<unknown>('/api/v1/submissions', {
        ...options,
        method: 'POST',
        body: intent,
        noRetry: true,
        serializeBody: serializeOfficialIntent,
        parseJson: parseParticipationJson,
      }),
      intent,
    );
  },
  async verdict(
    r: Receipt,
    intent: OfficialIntent,
    actor: string,
    options: ParticipationRequest,
  ): Promise<OfficialVerdict> {
    const v = record(
      await apiRequest<unknown>(`/api/v1/submissions/${parseContestInteger(r.id)}`, {
        ...options,
        parseJson: parseParticipationJson,
      }),
    );
    const parsed = receipt(v, intent);
    if (parsed.id !== r.id || v.user_id !== actor || v.source_code !== intent.source_code)
      return invalid();
    const passed = count(v.passed_testcases),
      total = count(v.total_testcases);
    if (passed !== null && total !== null && passed > total) return invalid();
    return {
      ...parsed,
      attempt_id: text(v.attempt_id).trim() ? text(v.attempt_id) : invalid(),
      user_id: uuid(v.user_id),
      execution_time_ms: count(v.execution_time_ms),
      memory_used_kb: count(v.memory_used_kb),
      passed_testcases: passed,
      total_testcases: total,
      compile_output: v.compile_output == null ? null : text(v.compile_output),
      error_message: v.error_message == null ? null : text(v.error_message),
    };
  },
};
