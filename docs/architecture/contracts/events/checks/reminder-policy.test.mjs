import assert from 'node:assert/strict';
import test from 'node:test';
import { checkProducer, examples, registry } from './contract.mjs';

// Sequential contract examples only: no claim of durable transactions, real clocks or physical SMTP fencing.
class AuthorizationFixture {
  revision = '1'; starts = 3600; eligible = true;
  decisions = new Map(); latest = new Map(); outcomes = new Map();
  request({ id, revision = this.revision, channel = 'email', fence = 1, now = 3500, predecessor } = {}) {
    const binding = { id, revision, channel, fence, predecessor };
    if (this.decisions.has(id)) {
      const decision = this.decisions.get(id);
      return JSON.stringify(decision.binding) === JSON.stringify(binding) ? decision : { denied: 'binding-conflict' };
    }
    const lane = revision + '/' + channel; const previous = this.latest.get(lane);
    let denied;
    if (revision !== this.revision || !this.eligible || now < this.starts - 1800 || now >= this.starts) denied = 'ineligible';
    else if (previous && (previous !== predecessor || !['TRANSIENT_NOT_ACCEPTED', 'NOT_STARTED'].includes(this.outcomes.get(previous)))) denied = 'unresolved-predecessor';
    const decision = denied ? { binding, denied } : { binding, authorizedAt: now, startsAt: this.starts, notAfter: Math.min(now + 30, this.starts) };
    this.decisions.set(id, decision);
    if (!denied) this.latest.set(lane, id);
    return decision;
  }
  reschedule(starts) { this.starts = starts; this.revision = String(Number(this.revision) + 1); }
}
class DeliveryFixture {
  fence = 1; state = 'READY';
  launch(grant, now, fence = this.fence) {
    if (grant.denied || grant.binding.fence !== fence || fence !== this.fence || this.state !== 'READY' || now >= grant.notAfter || now >= grant.startsAt) return false;
    this.state = 'MAY_HAVE_STARTED'; return true;
  }
  restart() { this.fence++; if (this.state === 'MAY_HAVE_STARTED') this.state = 'INDETERMINATE'; }
}

test('D02 normal and catch-up use the same kind, trigger and expiry contract', () => {
  for (const name of ['reminder-first', 'reminder-late-registration-catch-up', 'reminder-reschedule-catch-up']) {
    const record = examples.find(x => x.name === name); assert.ok(record);
    assert.equal(checkProducer(record), 'accepted');
    assert.equal(Date.parse(record.event.data.starts_at) - Date.parse(record.event.data.remind_at), 1800000);
    assert.ok(Date.parse(record.event.time) < Date.parse(record.event.data.expires_at));
  }
});
test('15 event types cover seven ordering cohorts', () => {
  assert.equal(Object.keys(registry.events).length, 15);
  assert.equal(new Set(Object.values(registry.events).map(x => x.orderingCohort)).size, 7);
});
test('D01 reschedule before authorization refuses a new obsolete grant', () => {
  const c = new AuthorizationFixture(); c.reschedule(3700);
  assert.equal(c.request({id:'old', revision:'1'}).denied, 'ineligible');
  assert.ok(!c.request({id:'new', revision:'2'}).denied);
});
for (const newStart of [3510, 3700]) test('D01 authorization before reschedule retains original bounded permission: ' + newStart, () => {
  const c = new AuthorizationFixture(); const grant = c.request({id:'old', revision:'1'});
  c.reschedule(newStart);
  assert.equal(grant.notAfter, 3530); assert.equal(grant.startsAt, 3600);
  assert.equal(new DeliveryFixture().launch(grant, newStart === 3510 ? 3515 : 3502), true);
  assert.equal(c.request({id:'another-old', revision:'1'}).denied, 'ineligible');
  assert.deepEqual(c.request({id:'old', revision:'1', now:3515}), grant, 'same binding recovers existing evidence, never renews');
});
test('lost authorization response is recovered with same attempt and immutable deadline', () => {
  const c = new AuthorizationFixture(); const committed = c.request({id:'stable'});
  assert.deepEqual(c.request({id:'stable', now:3510}), committed);
  assert.equal(c.request({id:'stable', fence:2}).denied, 'binding-conflict');
  assert.equal(c.request({id:'new-id'}).denied, 'unresolved-predecessor');
});
test('authorization absence or an uncertain RPC response never grants physical execution', () => {
  const c = new AuthorizationFixture();
  assert.equal(c.decisions.has('unknown'), false);
  assert.equal(new DeliveryFixture().launch({denied:'no-evidence'},3500), false);
});
test('grant and applicable original contest-start deadlines are exclusive', () => {
  const c = new AuthorizationFixture(); const grant = c.request({id:'last',now:3599});
  assert.equal(grant.notAfter,3600);
  assert.equal(new DeliveryFixture().launch(grant,3600),false);
  assert.equal(new DeliveryFixture().launch(grant,3599),true);
  assert.equal(c.request({id:'too-late',now:3600}).denied,'ineligible');
  const earlier = new AuthorizationFixture().request({id:'short'});
  assert.equal(new DeliveryFixture().launch(earlier,3530),false);
});
test('stale worker and restarted generation cannot reuse a grant', () => {
  const c = new AuthorizationFixture(); const grant = c.request({id:'one'}); const worker = new DeliveryFixture();
  worker.restart(); assert.equal(worker.launch(grant,3501),false);
  assert.equal(worker.launch(grant,3501,1),false);
});
test('duplicate launch and uncertain post-intent recovery cannot resend', () => {
  const c = new AuthorizationFixture(); const grant = c.request({id:'one'}); const worker = new DeliveryFixture();
  assert.equal(worker.launch(grant,3501),true); assert.equal(worker.launch(grant,3502),false);
  worker.restart(); assert.equal(worker.state,'INDETERMINATE'); assert.equal(worker.launch(grant,3503),false);
  c.outcomes.set('one','INDETERMINATE');
  assert.equal(c.request({id:'retry',predecessor:'one'}).denied,'unresolved-predecessor');
});
for (const outcome of ['TRANSIENT_NOT_ACCEPTED','NOT_STARTED','RELAY_ACCEPTED','PERMANENT_NOT_ACCEPTED']) {
  test('new retry grant requires reliable permitted predecessor evidence: ' + outcome, () => {
    const c = new AuthorizationFixture(); c.request({id:'first'}); c.outcomes.set('first',outcome);
    const retry = c.request({id:'second',predecessor:'first',now:3505});
    assert.equal(!retry.denied,['TRANSIENT_NOT_ACCEPTED','NOT_STARTED'].includes(outcome));
  });
}
test('safe non-acceptance does not permit a new grant after reschedule', () => {
  const c = new AuthorizationFixture(); c.request({id:'first'}); c.outcomes.set('first','TRANSIENT_NOT_ACCEPTED'); c.reschedule(3700);
  assert.equal(c.request({id:'retry',revision:'1',predecessor:'first'}).denied,'ineligible');
});
test('in-app authorization is independent from email uncertainty', () => {
  const c = new AuthorizationFixture(); c.request({id:'mail'}); c.outcomes.set('mail','INDETERMINATE');
  assert.ok(!c.request({id:'inbox',channel:'in_app'}).denied);
});
test('normal and catch-up concurrency share the outstanding logical channel slot', () => {
  const c = new AuthorizationFixture(); assert.ok(!c.request({id:'normal'}).denied);
  assert.equal(c.request({id:'catch-up'}).denied,'unresolved-predecessor');
});

test('positive reminder examples do not fabricate two facts for one logical reminder', () => {
  const identities = new Set();
  for (const record of examples.filter(x=>x.event.type==='astracode.contest.starting-soon.v1')) {
    const d = record.event.data;const identity = [d.contest_id,d.schedule_revision,d.user_id,'30-minute-reminder'].join('/');
    assert.ok(!identities.has(identity),'duplicate logical example: '+record.name);identities.add(identity);
  }
});
