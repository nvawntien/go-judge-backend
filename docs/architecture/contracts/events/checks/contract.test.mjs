import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { checkConsumer, checkProducer, examples, registry, wireValueBytes } from './contract.mjs';

const fixture = (name) => {
  const record = examples.find((item) => item.name === name);
  assert.ok(record, 'missing fixture: ' + name);
  return structuredClone(record);
};
const judge = 'submission-judged';
const denied = 'moderation-problem-rejected';
const reminder = 'reminder-first';

test('registry and examples cover the sixteen reviewed types', () => {
  assert.equal(Object.keys(registry.events).length, 16);
  assert.deepEqual(new Set(examples.map(({ event }) => event.type)), new Set(Object.keys(registry.events)));
  assert.equal(new Set(examples.map(({ name }) => name)).size, examples.length);
  assert.equal(new Set(examples.map(({ event }) => event.id)).size, examples.length);
  const route = registry.events['astracode.quiz.answered.v1'];
  assert.equal(route.producer, 'problem');
  assert.deepEqual(registry.producers[route.producer], {
    source: 'astracode/problem-service', topic: 'astracode.problem.events',
  });
  assert.equal(registry.kafkaKey, 'subject');
  for (const [type, { schema, subjectField, correlation }] of Object.entries(registry.events)) {
    assert.equal(schema, type + '.json');
    assert.ok(subjectField);
    assert.ok(['by-origin', 'scheduled-only'].includes(correlation));
  }
});

for (const { name } of examples) {
  test('accepted by producer and consumer: ' + name, () => {
    assert.equal(checkConsumer(fixture(name)), 'accepted');
    assert.equal(checkProducer(fixture(name)), 'accepted');
  });
}

test('all reviewed terminal verdicts keep submission and attempt provenance', () => {
  const reviewed = [
    'accepted', 'wrong_answer', 'time_limit_exceeded', 'memory_limit_exceeded',
    'output_limit_exceeded', 'runtime_error', 'compilation_error', 'system_error',
  ];
  const { properties, required } = JSON.parse(readFileSync(
    new URL('../astracode.submission.judged.v1.json', import.meta.url), 'utf8',
  ));
  assert.deepEqual(new Set(properties.verdict.enum), new Set(reviewed));
  for (const field of ['attempt_id', 'submitted_at', 'verdict']) assert.ok(required.includes(field));
  for (const verdict of reviewed) {
    const record = fixture(judge);
    record.event.data.verdict = verdict;
    assert.equal(checkProducer(record), 'accepted', verdict);
  }
});

test('moderation fixtures cover all six outcome and content combinations', () => {
  for (const kind of ['problem', 'quiz']) {
    for (const outcome of ['approved', 'changes_requested', 'rejected']) {
      const record = fixture('moderation-' + kind + '-' + outcome.replaceAll('_', '-'));
      assert.equal(record.event.data.decision, outcome);
      assert.equal(record.event.data.content_kind, kind);
      if (outcome === 'rejected') assert.ok(record.event.data.reason_category);
      else assert.ok(!Object.hasOwn(record.event.data, 'reason_category'));
    }
  }
});
for (const kind of ['problem', 'quiz']) {
  test('failed ' + kind + ' pre-check identifies the author, content and review', () => {
    const record = fixture('pre-check-' + kind + '-failed');
    const { data } = record.event;
    assert.deepEqual(Object.keys(data).sort(), ['content_id', 'content_kind', 'outcome', 'review_id', 'user_id']);
    assert.equal(data.outcome, 'failed');
    assert.equal(data.content_kind, kind);
    assert.equal(typeof data.content_id, kind === 'problem' ? 'number' : 'string');
    assert.equal(record.event.subject, String(data.content_id));
    assert.equal(record.key, record.event.subject);
    for (const field of ['user_id', 'review_id', 'content_kind', 'content_id', 'outcome']) {
      const incomplete = structuredClone(record);
      delete incomplete.event.data[field];
      assert.equal(checkProducer(incomplete), 'invalid-payload', field);
    }
    data.content_id = kind === 'problem' ? data.review_id : 19;
    assert.equal(checkProducer(record), 'invalid-payload');
  });
}

test('entitlement fixtures cover grant, extension, and revocation', () => {
  for (const change of ['granted', 'extended', 'revoked']) {
    const record = fixture('entitlement-' + change);
    assert.equal(record.event.data.change, change);
    assert.equal(Object.hasOwn(record.event.data, 'premium_until'), change !== 'revoked');
  }
});

const shapeNegatives = [
  ['problem rejection without reason category', denied, (x) => { delete x.event.data.reason_category; }, 'invalid-payload'],
  ['quiz rejection without reason category', 'moderation-quiz-rejected', (x) => { delete x.event.data.reason_category; }, 'invalid-payload'],
  ['missing required attempt', judge, (x) => { delete x.event.data.attempt_id; }, 'invalid-payload'],
  ['missing required submitted_at', judge, (x) => { delete x.event.data.submitted_at; }, 'invalid-payload'],
  ['wrong Boolean field type', 'quiz-answered', (x) => { x.event.data.correct = 'true'; }, 'invalid-payload'],
  ['invalid event UUID', judge, (x) => { x.event.id = 'invalid'; }, 'invalid-envelope'],
  ['invalid attempt UUID', judge, (x) => { x.event.data.attempt_id = 'not-a-uuid'; }, 'invalid-payload'],
  ['invalid envelope calendar date', judge, (x) => { x.event.time = '2026-02-30T12:00:00Z'; }, 'invalid-envelope'],
  ['invalid payload calendar date', reminder, (x) => { x.event.data.starts_at = '2026-02-30T12:00:00Z'; }, 'invalid-payload'],
  ['payload timestamp without UTC Z', judge, (x) => { x.event.data.submitted_at = '2026-12-06T02:01:00+00:00'; }, 'invalid-payload'],
  ['numeric ID zero', judge, (x) => { x.event.data.submission_id = 0; }, 'invalid-payload'],
  ['numeric ID negative', judge, (x) => { x.event.data.problem_id = -1; }, 'invalid-payload'],
  ['numeric ID fractional', judge, (x) => { x.event.data.submission_id = 3.5; }, 'invalid-payload'],
  ['numeric ID string', judge, (x) => { x.event.data.problem_id = '17'; }, 'invalid-payload'],
  ['quiz with a numeric moderation ID', 'moderation-quiz-rejected', (x) => { x.event.data.content_id = 17; }, 'invalid-payload'],
  ['judging is not a terminal verdict', judge, (x) => { x.event.data.verdict = 'judging'; }, 'invalid-payload'],
  ['pending is not a terminal verdict', judge, (x) => { x.event.data.verdict = 'pending'; }, 'invalid-payload'],
  ['legacy casing in domain verdict', judge, (x) => { x.event.data.verdict = 'ACCEPTED'; }, 'invalid-payload'],
  ['grant without expiry', 'entitlement-granted', (x) => { delete x.event.data.premium_until; }, 'invalid-payload'],
  ['extension without expiry', 'entitlement-extended', (x) => { delete x.event.data.premium_until; }, 'invalid-payload'],
  ['revocation with an expiry', 'entitlement-revoked', (x) => { x.event.data.premium_until = x.event.time; }, 'invalid-payload'],
];
for (const [label, name, change, expected] of shapeNegatives) {
  test(label + ' => ' + expected, () => {
    const record = fixture(name);
    change(record);
    assert.equal(checkConsumer(record), expected);
    assert.equal(checkProducer(record), expected);
  });
}

const correlationCases = JSON.parse(readFileSync(new URL('correlation-fixtures.json', import.meta.url), 'utf8'));
for (const item of correlationCases) {
  test('correlation ' + item.name, () => {
    const record = fixture(item.fixture);
    if (Object.hasOwn(item, 'context')) record.context = item.context;
    if (Object.hasOwn(item, 'correlationid')) record.event.correlationid = item.correlationid;
    else delete record.event.correlationid;
    assert.equal(checkConsumer(record), item.consumer);
    assert.equal(checkProducer(record), item.producer);
  });
}

for (const [idSource, getUnprovenId] of [
  ['event ID', (event) => event.id],
  ['AttemptID', (event) => event.data.attempt_id],
]) {
  test('unknown request origin cannot infer correlation from ' + idSource, () => {
    const record = fixture(judge);
    record.context = { origin: 'unknown' };
    record.event.correlationid = getUnprovenId(record.event);
    assert.equal(checkConsumer(record), 'accepted');
    assert.equal(checkProducer(record), 'invalid-correlation');
    record.context.originatingRequestId = record.event.correlationid;
    assert.equal(checkProducer(record), 'invalid-correlation');
  });
}

const producerNegatives = [
  ['source does not identify the registered producer', 'quiz-answered',
    (x) => { x.event.source = 'astracode/quiz-service'; }, 'routing-mismatch'],
  ['topic follows event domain instead of producer', 'quiz-answered',
    (x) => { x.topic = 'astracode.quiz.events'; }, 'routing-mismatch'],
  ['key differs from subject', judge, (x) => { x.key = '82'; }, 'routing-mismatch'],
  ['subject and key agree but identify the wrong aggregate', judge,
    (x) => { x.key = x.event.subject = '82'; }, 'routing-mismatch'],
  ['recipient ID used as reminder subject and key', reminder,
    (x) => { x.key = x.event.subject = x.event.data.user_id; }, 'routing-mismatch'],
  ['request loses originating correlation', judge,
    (x) => { delete x.event.correlationid; }, 'invalid-correlation'],
  ['request correlation differs from context', judge,
    (x) => { x.context.originatingRequestId = 'fa9b767f-be10-48e4-9640-0000000000dd'; }, 'invalid-correlation'],
  ['missing origin context', judge, (x) => { delete x.context; }, 'invalid-correlation'],
  ['scheduled event carries request correlation', reminder,
    (x) => { x.event.correlationid = 'fa9b767f-be10-48e4-9640-0000000000cc'; }, 'invalid-correlation'],
  ['scheduled context claims a request ID', reminder,
    (x) => { x.context.originatingRequestId = 'fa9b767f-be10-48e4-9640-0000000000cc'; }, 'invalid-correlation'],
  ['scheduled-only event claims request origin', reminder,
    (x) => { x.context = { origin: 'request', originatingRequestId: 'fa9b767f-be10-48e4-9640-0000000000cc' }; x.event.correlationid = 'fa9b767f-be10-48e4-9640-0000000000cc'; }, 'invalid-correlation'],
  ['scheduled-only event has unverified origin', reminder,
    (x) => { x.context = { origin: 'unknown' }; }, 'invalid-correlation'],
  ['free-text pre-check failure detail', 'pre-check-problem-failed',
    (x) => { x.event.data.reason = 'synthetic'; }, 'undeclared-payload-field'],
  ['author email in pre-check event', 'pre-check-quiz-failed',
    (x) => { x.event.data.email = 'author@example.invalid'; }, 'undeclared-payload-field'],
  ['token in envelope', 'auth-verified', (x) => { x.event.token = 'synthetic'; }, 'undeclared-envelope-field'],
  ['token in payload', 'auth-verified', (x) => { x.event.data.token = 'synthetic'; }, 'undeclared-payload-field'],
  ['email in reminder payload', reminder, (x) => { x.event.data.email = 'recipient@example.invalid'; }, 'undeclared-payload-field'],
  ['free-text moderation comment', denied, (x) => { x.event.data.comment = 'synthetic'; }, 'undeclared-payload-field'],
  ['submission source code', judge, (x) => { x.event.data.source_code = 'synthetic'; }, 'undeclared-payload-field'],
  ['submission testcase output', judge, (x) => { x.event.data.test_cases = []; }, 'undeclared-payload-field'],
];
for (const [label, name, change, expected] of producerNegatives) {
  test(label + ' => ' + expected, () => {
    const record = fixture(name);
    change(record);
    assert.equal(checkProducer(record), expected);
  });
}
test('consumer accepts future optional envelope and payload fields', () => {
  const payloadExtension = fixture(denied);
  payloadExtension.event.data.future_optional = { synthetic: true };
  assert.equal(checkConsumer(payloadExtension), 'accepted');
  assert.equal(checkProducer(payloadExtension), 'undeclared-payload-field');
  const envelopeExtension = fixture(denied);
  envelopeExtension.event.futureextension = true;
  assert.equal(checkConsumer(envelopeExtension), 'accepted');
  assert.equal(checkProducer(envelopeExtension), 'undeclared-envelope-field');
});

test('two reminder recipients share contest subject and key, with distinct event IDs', () => {
  const first = fixture(reminder);
  const second = fixture('reminder-second');
  assert.equal(first.event.subject, second.event.subject);
  assert.equal(first.key, second.key);
  assert.notEqual(first.event.id, second.event.id);
  assert.notEqual(first.event.data.user_id, second.event.data.user_id);
  for (const record of [first, second]) {
    assert.equal(record.context.origin, 'scheduled');
    assert.ok(!Object.hasOwn(record.event, 'correlationid'));
  }
  const request = fixture(judge);
  assert.equal(request.context.origin, 'request');
  assert.equal(request.event.correlationid, request.context.originatingRequestId);
});

const identityFixtures = JSON.parse(readFileSync(new URL('identity-fixtures.json', import.meta.url), 'utf8'));
const facts = Object.fromEntries(Object.entries(identityFixtures.facts).map(([name, { v1Fixture, v2 }]) => [
  name, { v1: fixture(v1Fixture), v2 },
]));

test('synthetic version pairs preserve fact identity and have distinct publication types', () => {
  const ids = new Set();
  for (const { v1, v2 } of Object.values(facts)) {
    for (const field of ['id', 'source', 'subject', 'time', 'correlationid']) {
      assert.equal(v2.event[field], v1.event[field], field);
    }
    assert.equal(v2.key, v1.key);
    assert.equal(v2.topic, v1.topic);
    assert.equal(v2.event.data.decision, v1.event.data.decision);
    assert.equal(v2.event.type, v1.event.type.replace(/\.v1$/, '.v2'));
    assert.equal(checkProducer(v1), 'accepted');
    assert.equal(checkConsumer(v2), 'skip-unsupported-type');
    assert.equal(checkProducer(v2), 'unsupported-producer-type');
    assert.ok(!ids.has(v1.event.id), 'backlog must be a distinct fact');
    ids.add(v1.event.id);
  }
});

// In-memory model for one consumer effect in a fixture. These steps exercise contract semantics.
function applyFixtureDelivery(selectedType, { event }, processed) {
  if (event.type !== selectedType) return 'skip-unsupported-type';
  if (processed.has(event.id)) return 'already-processed';
  processed.add(event.id);
  return 'applied';
}

for (const { name, steps } of identityFixtures.scenarios) {
  test(name, () => {
    const processed = new Set();
    for (const step of steps) {
      const versions = facts[step.fact];
      const selectedType = versions[step.selectedVersion].event.type;
      const delivery = versions[step.deliveredVersion];
      assert.equal(applyFixtureDelivery(selectedType, delivery, processed), step.result);
      assert.deepEqual(processed, new Set(step.processed.map((fact) => facts[fact].v1.event.id)));
    }
  });
}

function sizedWireValue(bytes, unit) {
  const record = fixture(judge);
  record.event.data.future_optional = '';
  const padding = bytes - wireValueBytes(record.event);
  const width = Buffer.byteLength(unit, 'utf8');
  record.event.data.future_optional = unit.repeat(Math.floor(padding / width)) + 'x'.repeat(padding % width);
  return record;
}

for (const [label, unit] of [['ASCII', 'a'], ['Unicode', '\u00e9']]) {
  test(label + ' wire value: consumer boundary and producer allowlist', () => {
    assert.equal(registry.maxValueBytes, 65536);
    const maximum = sizedWireValue(65536, unit);
    const oversize = sizedWireValue(65537, unit);
    assert.equal(wireValueBytes(maximum.event), 65536);
    assert.equal(wireValueBytes(oversize.event), 65537);
    assert.ok(Buffer.byteLength(JSON.stringify(maximum), 'utf8') > 65536, 'wrapper is not the wire value');
    if (label === 'Unicode') assert.ok(JSON.stringify(oversize.event).length < 65536);
    assert.equal(checkConsumer(maximum), 'accepted');
    assert.equal(checkConsumer(oversize), 'value-too-large');
    assert.equal(checkProducer(maximum), 'undeclared-payload-field');
    assert.equal(checkProducer(oversize), 'value-too-large');
  });
}

for (const [field, value] of [['source', 'astracode/auth-service'], ['subject', '999']]) {
  test('consumer rejects forged ' + field + ' without effect marker', () => {
    const r = fixture(judge); r.event[field] = value;
    const history = new Set();
    assert.equal(checkConsumer(r), 'routing-mismatch');
    assert.equal(history.size, 0);
  });
}
for (const field of ['topic', 'key']) test('consumer rejects wrong broker ' + field, () => {
  const r = fixture(judge); r[field] = 'incorrect';
  assert.equal(checkConsumer(r), 'routing-mismatch');
});

for (const [identity, expected] of [
  ['1', 'accepted'], ['9007199254740991', 'accepted'], ['9007199254740992', 'accepted'],
  ['9007199254740993', 'accepted'], ['9223372036854775807', 'accepted'],
  ['9223372036854775808', 'invalid-numeric-identity'], ['0', 'invalid-numeric-identity'], ['-1', 'invalid-numeric-identity'],
]) test('raw lossless int64 identity ' + identity, () => {
  const r = fixture(judge); const old = r.event.data.submission_id;
  r.event.subject = identity; r.key = identity;
  r.rawValue = JSON.stringify(r.event).replace('"submission_id":' + old, '"submission_id":' + identity);
  assert.equal(checkConsumer(r), expected);
  if (expected === 'accepted') assert.equal(checkProducer(r), 'accepted');
});
test('already rounded Number is refused', () => {
  const r = fixture(judge); r.event.data.submission_id = Number('9007199254740993');
  assert.equal(checkConsumer(r), 'invalid-numeric-identity');
});
for (const [label, encode] of [
  ['pretty whitespace', (e) => JSON.stringify(e, null, 2)],
  ['escaped unicode', (e) => JSON.stringify(e).replaceAll('é', '\\u00e9')],
  ['multibyte UTF8', (e) => JSON.stringify(e)],
]) test('actual raw bytes boundary: ' + label, () => {
  const r = fixture(judge); r.event.data.future_optional = 'é';
  const base = encode(r.event);
  for (const size of [65536, 65537]) {
    r.rawValue = Buffer.from(base + ' '.repeat(size - Buffer.byteLength(base)));
    assert.equal(r.rawValue.length, size);
    assert.equal(checkConsumer(r), size === 65536 ? 'accepted' : 'value-too-large');
  }
});
test('malformed and invalid UTF8 raw inputs have no acceptance', () => {
  const r = fixture(judge);
  for (const rawValue of ['{', Buffer.from([0xff])]) assert.equal(checkConsumer({...r, rawValue}), 'invalid-envelope');
});

for (const field of ['attempt_revision', 'track', 'completed_at', 'admitted_at']) test('judged requires ' + field, () => {
  const r = fixture(judge); delete r.event.data[field];
  assert.equal(checkConsumer(r), 'invalid-payload');
});

// Synthetic projection of contract semantics; no durable runtime guarantee.
function project(rows) {
  const facts = new Map(); let current; let reconciled = false;
  for (const row of rows) {
    if (!row.revision) { reconciled = true; continue; }
    if (facts.has(row.id)) {
      const prior = facts.get(row.id);
      if (prior.revision !== row.revision || prior.attempt !== row.attempt || prior.verdict !== row.verdict) reconciled = true;
      continue;
    }
    facts.set(row.id, row);
    if (!current || BigInt(row.revision) > BigInt(current.revision)) current = row;
    else if (row.revision === current.revision && (row.attempt !== current.attempt || row.verdict !== current.verdict)) reconciled = true;
  }
  return { current, reconciled };
}
const oldAttempt = {id:'fact-1', revision:'1', attempt:'a', verdict:'accepted'};
const rejudge = {id:'fact-2', revision:'2', attempt:'b', verdict:'wrong_answer'};
for (const [name, rows] of [
  ['duplicate verdict fact', [oldAttempt, oldAttempt, rejudge]],
  ['old attempt after new', [rejudge, oldAttempt]],
  ['rejudge replaces projected contribution', [oldAttempt, rejudge]],
  ['out-of-order replay', [rejudge, oldAttempt, rejudge]],
]) test(name, () => {
  const {current, reconciled} = project(rows);
  assert.equal(current.verdict, 'wrong_answer'); assert.equal(reconciled, false);
});
test('unknown applicability and conflicting equal revision require reconciliation', () => {
  assert.equal(project([{id:'unknown'}]).reconciled, true);
  assert.equal(project([oldAttempt, {...oldAttempt, id:'conflict', attempt:'other'}]).reconciled, true);
});
test('late verdict preserves trusted admission and original receipt', () => {
  const r = fixture(judge); const admission = r.event.data.admitted_at;
  r.event.data.completed_at = '2026-12-31T12:00:00Z';
  assert.equal(checkConsumer(r), 'accepted'); assert.equal(r.event.data.admitted_at, admission);
});

for (const field of ['schedule_revision', 'reminder_id', 'remind_at', 'expires_at']) test('reminder requires ' + field, () => {
  const r = fixture(reminder); delete r.event.data[field]; assert.equal(checkConsumer(r), 'invalid-payload');
});
for (const [name, mutate] of [
  ['wrong 30 minute interval', r => {r.event.data.remind_at = r.event.data.starts_at;}],
  ['expired creation', r => {r.event.time = r.event.data.expires_at;}],
  ['revision zero', r => {r.event.data.schedule_revision = '0';}],
  ['extended expiry', r => {r.event.data.expires_at = '2099-01-01T00:00:00Z';}],
]) test(name, () => {
  const r = fixture(reminder); mutate(r); assert.equal(checkConsumer(r), 'invalid-payload');
});
test('logical reminder uniqueness across different scheduler fact IDs and schedule revisions', () => {
  const obligations = new Map();
  const persist = r => {
    const d = r.event.data; const key = [d.contest_id, d.schedule_revision, d.user_id, '30m'].join('/');
    if (!obligations.has(key)) obligations.set(key, r.event.id);
    return obligations.get(key);
  };
  const first = fixture(reminder); const other = structuredClone(first); other.event.id = fixture('reminder-second').event.id;
  assert.equal(persist(first), persist(other)); assert.equal(obligations.size, 1);
  other.event.data.schedule_revision = '2'; persist(other); assert.equal(obligations.size, 2);
  const valid = (r, revision, now) => r.event.data.schedule_revision === revision && now < Date.parse(r.event.data.expires_at);
  assert.equal(valid(first, '2', 0), false); // both earlier/later reschedules obsolete old work
  assert.equal(valid(other, '2', Date.parse(other.event.data.expires_at)), false);
  assert.equal(valid(other, '2', Date.parse(other.event.data.remind_at)), true);
});
test('standings is independent of ratings; combined completion requires rating evidence', () => {
  const standings = fixture('contest.standings-finalized');
  assert.equal(checkProducer(standings), 'accepted');
  const finished = structuredClone(examples.find(r => r.event.type === 'astracode.contest.finished.v1'));
  delete finished.event.data.rating_application_id;
  assert.equal(checkConsumer(finished), 'invalid-payload');
});

test('malformed supported and unsupported facts cannot poison later valid delivery', () => {
  const history = new Set();
  const apply = r => {
    const result = checkConsumer(r);
    if (result !== 'accepted') return result;
    const identity = r.event.source + '/' + r.event.id;
    if (history.has(identity)) return 'duplicate';
    history.add(identity); return 'effect';
  };
  const r = fixture(judge); const malformed = structuredClone(r); delete malformed.event.data.verdict;
  const unsupported = structuredClone(r); unsupported.event.type = unsupported.event.type.replace('.v1', '.v99');
  assert.equal(apply(malformed), 'invalid-payload'); assert.equal(apply(unsupported), 'skip-unsupported-type');
  assert.equal(history.size, 0); assert.equal(apply(r), 'effect'); assert.equal(apply(r), 'duplicate');
});
for (const offset of [-3600000, 3600000]) test('new schedule reminder snapshot ' + offset, () => {
  const r = fixture(reminder); const d = r.event.data; d.schedule_revision = '2';
  d.starts_at = new Date(Date.parse(d.starts_at) + offset).toISOString();
  d.expires_at = d.starts_at; d.remind_at = new Date(Date.parse(d.starts_at) - 1800000).toISOString();
  r.event.time = d.remind_at;
  assert.equal(checkProducer(r), 'accepted');
});

for (const token of ['9223372036854775808', '1e100']) test('unknown optional numeric field remains compatible: ' + token, () => {
  const r = fixture(judge);
  r.rawValue = JSON.stringify(r.event).replace('"data":{', '"data":{"future_numeric":' + token + ',');
  assert.equal(checkConsumer(r), 'accepted');
  assert.equal(checkProducer(r), 'undeclared-payload-field');
});

for (const value of ['not-a-revision', { nested: 'opaque' }, '9223372036854775808', 9223372036854775808n]) {
  test('unknown optional revision is opaque to consumer: ' + String(value), () => {
    const r = fixture(judge);
    if (typeof value === 'bigint') {
      r.rawValue = JSON.stringify(r.event).replace('"data":{', '"data":{"future_revision":9223372036854775808,');
    } else {
      r.event.data.future_revision = value;
    }
    assert.doesNotThrow(() => checkConsumer(r));
    assert.doesNotThrow(() => checkProducer(r));
    assert.equal(checkConsumer(r), 'accepted');
    assert.equal(checkProducer(r), 'undeclared-payload-field');
  });
}
for (const name of ['attempt_revision', 'schedule_revision', 'standings_revision']) {
  test('only declared revision range is enforced: ' + name, () => {
    const r = structuredClone(examples.find(x => Object.hasOwn(x.event.data, name)));
    for (const value of ['9223372036854775808', 'oops', {}, null]) {
      r.event.data[name] = value;
      assert.doesNotThrow(() => checkConsumer(r));
      assert.equal(checkConsumer(r), 'invalid-payload');
    }
    r.event.data[name] = '9223372036854775807';
    assert.equal(checkProducer(r), 'accepted');
  });
}

function rawIdentityRecord(token, field = 'submission_id', name = judge) {
  const r = fixture(name);
  const old = r.event.data[field];
  r.rawValue = JSON.stringify(r.event).replace('"' + field + '":' + old, '"' + field + '":' + token);
  return r;
}
for (const token of [
  '1.00000000000000001', '0.99999999999999999', '9007199254740991.1',
  '9223372036854775807.1', '1.0', '1.5', '1e0', '1E+0', '1e-0', '10e-1',
  '1e100', '-1', '-0', '0', '9223372036854775808', '-9223372036854775809',
]) test('declared numeric identity rejects original noncanonical/out-of-range token: ' + token, () => {
  const r = rawIdentityRecord(token);
  assert.doesNotThrow(() => checkConsumer(r));
  assert.equal(checkConsumer(r), 'invalid-numeric-identity');
  assert.equal(checkProducer(r), 'invalid-numeric-identity');
});
for (const token of ['01', '+1', '1.', '.1', '1e', 'NaN', 'Infinity', '--1']) {
  test('malformed numeric broker JSON is controlled: ' + token, () => {
    const r = rawIdentityRecord(token);
    assert.doesNotThrow(() => checkConsumer(r));
    assert.equal(checkConsumer(r), 'invalid-envelope');
    assert.equal(checkProducer(r), 'invalid-envelope');
  });
}
for (const [field, name] of [['problem_id', judge], ['content_id', denied]]) {
  test('all declared numeric identity fields use original tokens: ' + field, () => {
    assert.equal(checkConsumer(rawIdentityRecord('1.00000000000000001', field, name)), 'invalid-numeric-identity');
  });
}
for (const token of ['1.00000000000000001', '1e0', '1e100', '9223372036854775808']) {
  test('unknown optional numeric token is not constrained: ' + token, () => {
    const r = fixture(judge);
    r.rawValue = JSON.stringify(r.event).replace('"data":{', '"data":{"future_numeric":' + token + ',');
    assert.equal(checkConsumer(r), 'accepted');
    assert.equal(checkProducer(r), 'undeclared-payload-field');
  });
  test('unsupported payload identity rules are skipped: ' + token, () => {
    const r = rawIdentityRecord(token);
    r.rawValue = r.rawValue.replace('.judged.v1', '.judged.v99');
    const history = new Set();
    assert.equal(checkConsumer(r), 'skip-unsupported-type');
    assert.equal(history.size, 0);
    assert.equal(checkProducer(r), 'unsupported-producer-type');
    r.rawValue = r.rawValue.replace('"specversion":"1.0"', '"specversion":"2.0"');
    assert.equal(checkConsumer(r), 'invalid-envelope');
  });
}
test('unsupported type still observes original raw byte cap', () => {
  const r = rawIdentityRecord('1.00000000000000001');
  r.rawValue = r.rawValue.replace('.judged.v1', '.judged.v99') + ' '.repeat(65536);
  assert.equal(checkConsumer(r), 'value-too-large');
});

for (const name of [judge, 'quiz-answered']) test('track enum is exactly two supported values: ' + name, () => {
  for (const track of ['dsa', 'beyond-leetcode', 'system-design', '', 'DSA']) {
    const r = fixture(name);
    delete r.event.data.contest_id; delete r.event.data.admitted_at;
    r.event.data.track = track;
    assert.equal(checkConsumer(r), ['dsa', 'beyond-leetcode'].includes(track) ? 'accepted' : 'invalid-payload');
  }
});
test('contest-scoped judged event requires DSA and trusted admission; practice needs neither', () => {
  const r = fixture(judge);
  assert.equal(checkProducer(r), 'accepted');
  r.event.data.track = 'beyond-leetcode'; assert.equal(checkConsumer(r), 'invalid-payload');
  r.event.data.track = 'dsa'; delete r.event.data.admitted_at; assert.equal(checkConsumer(r), 'invalid-payload');
  delete r.event.data.contest_id; assert.equal(checkProducer(r), 'accepted');
  r.event.data.admitted_at = r.event.data.submitted_at; assert.equal(checkConsumer(r), 'invalid-payload');
});
for (const rows of [
  [oldAttempt, {...oldAttempt, id:'conflicting-fact', verdict:'wrong_answer'}],
  [{...oldAttempt, id:'conflicting-fact', verdict:'wrong_answer'}, oldAttempt],
]) test('equal revision and AttemptID with conflicting verdict require reconciliation', () => {
  assert.equal(project(rows).reconciled, true);
});

test('all sixteen event-side aggregate/cohort handoffs match the committed lane contract', () => {
  const expected = {
    'problem.content-submitted': ['content_kind', 'content-review'],
    'problem.pre-check-completed': ['content_kind', 'content-review'],
    'problem.review-pending': ['content_kind', 'content-review'],
    'problem.moderation-decided': ['content_kind', 'content-review'],
    'quiz.answered': ['quiz-attempt', 'quiz-evaluation'],
    'submission.judged': ['submission', 'submission-verdict'],
    'contest.registered': ['contest', 'contest-lifecycle'],
    'contest.starting-soon': ['contest', 'contest-lifecycle'],
    'contest.standings-finalized': ['contest', 'contest-lifecycle'],
    'contest.finished': ['contest', 'contest-lifecycle'],
    'learning.node-completed': ['roadmap-node', 'node-progress'],
    'auth.user-registered': ['user', 'account-lifecycle'],
    'auth.user-verified': ['user', 'account-lifecycle'],
    'auth.user-followed': ['user', 'user-follow'],
    'auth.entitlement-changed': ['user', 'account-lifecycle'],
    'auth.premium-notice': ['user', 'account-lifecycle'],
  };
  assert.equal(Object.keys(registry.events).length, Object.keys(expected).length);
  for (const [name, [kind, cohort]] of Object.entries(expected)) {
    const route = registry.events['astracode.' + name + '.v1'];
    assert.equal(route.aggregateKind ?? route.aggregateKindField, kind);
    assert.equal(route.orderingCohort, cohort);
    assert.ok(!Object.hasOwn(route, 'representationLane'), 'concrete lanes remain M1-13-owned');
    if (kind === 'content_kind') assert.deepEqual(route.aggregateKinds, ['problem', 'quiz']);
  }
});
test('identity-shaped unknown optional field belongs only to its selected schema', () => {
  const r = fixture('quiz-answered');
  r.rawValue = JSON.stringify(r.event).replace('"data":{', '"data":{"problem_id":1.00000000000000001,');
  assert.equal(checkConsumer(r), 'accepted');
  assert.equal(checkProducer(r), 'undeclared-payload-field');
});

test('primary design inventory contains exactly the sixteen registry types', () => {
  const design = readFileSync(new URL('../catalog.md', import.meta.url), 'utf8');
  const inventory = design.split('## Event inventory\n')[1].split('\nSee the [registry]')[0];
  const types = [...inventory.matchAll(/`(astracode\.[a-z.-]+\.v1)`/g)].map(match => match[1]);
  assert.equal(types.length, 16);
  assert.deepEqual(new Set(types), new Set(Object.keys(registry.events)));
});

for (const rows of [
  [oldAttempt, {...oldAttempt, verdict:'wrong_answer'}],
  [{...oldAttempt, verdict:'wrong_answer'}, oldAttempt],
]) test('conflicting verdict cannot masquerade as redelivery of the same fact', () => {
  assert.equal(project(rows).reconciled, true);
});
