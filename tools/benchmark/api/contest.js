// One S2 iteration per registered synthetic account. No retries or redirects.
// Keep the account file outside the repository and out of k6 archives.
import http from 'k6/http';
import exec from 'k6/execution';
import { SharedArray } from 'k6/data';
import { sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const origin = 'https://staging.astracode.app/api/v1';
const contest = __ENV.CONTEST_ID;
function limit(key) {
  const raw = __ENV[key];
  if (!/^[1-9][0-9]*$/.test(raw) || !Number.isSafeInteger(Number(raw))) throw Error(key);
  return Number(raw);
}
const rate = limit('ARRIVALS_PER_SECOND');
const seconds = limit('DURATION_SECONDS');
const vus = limit('MAX_VUS');
const polls = limit('MAX_POLLS');
const count = rate * seconds;
if (!__ENV.S2_LOAD_APPROVAL || !/^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/.test(contest)
    || count > limit('MAX_SUBMISSIONS') || count * (polls + 3) > limit('MAX_REQUESTS')) {
  throw Error('Missing S2 approval, invalid round or campaign outside authorized limits');
}
const users = new SharedArray('contest-fixtures', () => {
  const data = JSON.parse(open(__ENV.SYNTHETIC_FIXTURE));
  if (data.synthetic !== true || data.contest_id !== contest || data.users.length !== count)
    throw Error('Synthetic account inventory does not match the approved workload');
  const seen = new Set();
  for (const u of data.users) {
    if (!u.cookies.access_token || seen.has(u.cookies.access_token) || !Number.isSafeInteger(u.problem_id)
        || u.problem_id <= 0 || !u.source_code || !u.language || !['practice', 'contest'].includes(u.lane)
        || !['ACCEPTED', 'WRONG_ANSWER'].includes(u.expected)) throw Error('Invalid fixture');
    seen.add(u.cookies.access_token);
  }
  if (new Set(data.users.map(u => u.lane)).size !== 2) throw Error('Both judging lanes required');
  return data.users.map(u => ({ token: u.cookies.access_token, problem: u.problem_id, language: u.language,
    source: u.source_code, expected: u.expected, lane: u.lane }));
});
const admitted = new Counter('admitted');
const verified = new Counter('verified_verdicts');
const latency = new Trend('verdict_ms', true);
export const options = {
  scenarios: { contest: { executor: 'constant-arrival-rate', rate, timeUnit: '1s',
    duration: seconds + 's', preAllocatedVUs: vus, maxVUs: vus, gracefulStop: limit('DRAIN_SECONDS') + 's' } },
  maxRedirects: 0,
  thresholds: { dropped_iterations: ['count==0'], http_req_failed: ['rate==0'],
    admitted: ['count==' + count], verified_verdicts: ['count==' + count] },
  systemTags: ['status', 'method', 'name', 'scenario', 'expected_response'],
};
export default function () {
  const index = exec.scenario.iterationInTest;
  if (index >= users.length) exec.test.abort('Workload exceeds account inventory');
  const u = users[index];
  function request(method, path, name, body) {
    const res = http.request(method, origin + path, body && JSON.stringify(body), {
      cookies: { access_token: u.token }, headers: { 'Content-Type': 'application/json' },
      tags: { name, lane: u.lane }, timeout: '5s', redirects: 0,
    });
    if ([401, 403, 429].includes(res.status) || res.status >= 500 || !res.status)
      exec.test.abort('Access, capacity or service failure');
    if (res.status < 200 || res.status >= 300) throw Error(name);
    return res.json('data');
  }
  request('GET', '/contests/' + contest + '/standings', 'standings');
  const body = { problem_id: u.problem, language: u.language, source_code: u.source };
  if (u.lane === 'contest') {
    request('GET', '/contests/' + contest + '/problems/' + u.problem + '/statement', 'statement');
    body.contest_id = contest;
    body.operation_id = crypto.randomUUID();
  }
  const start = Date.now();
  const receipt = request('POST', '/submissions', 'submit', body);
  if (!Number.isSafeInteger(receipt.id) || receipt.id <= 0) throw Error('Missing safe submission ID');
  admitted.add(1, { lane: u.lane });
  for (let i = 0; i < polls; i++) {
    sleep(1);
    const verdict = request('GET', '/submissions/' + receipt.id, 'verdict');
    if (verdict.id !== receipt.id || verdict.problem_id !== u.problem) exec.test.abort('Binding mismatch');
    if (['PENDING', 'JUDGING'].includes(verdict.status)) continue;
    if (verdict.status !== u.expected) exec.test.abort('Unexpected verdict');
    latency.add(Date.now() - start, { lane: u.lane });
    verified.add(1, { lane: u.lane });
    return;
  }
  exec.test.abort('Judging exceeded authorized poll budget');
}
