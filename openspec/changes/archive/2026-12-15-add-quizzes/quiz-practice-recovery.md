# Quiz practice fact recovery — NON-BREAKING

Issue135. Producer-owned extension to the existing QuizEvaluation adapter; no
new event, public route, grader, database reader in Learning or relay. This is
the source contract for Codex8 implementation and Codex1 native registration,
not a claim that a reader, schema or transport is active.

## Original evidence

Retain astracode.quiz.answered.v1, source astracode/problem-service,
destination astracode.problem.events, mapping problem-quiz-evaluation-v1,
lane quiz-evaluation.v1 and cohort quiz-evaluation. The original Kafka key AND
envelope subject are the Quiz AttemptID, not the public QuizID. Envelope id is
the original event UUID. Original data contains user_id, quiz_id,
quiz_attempt_id, correct and track; no answer key, selection or explanation.
The existing authoritative immutable receipt, event and publication commit
atomically. Recovery must preserve their identities and exact committed bytes.

Only original committed correct=true, track=dsa events qualify. A later
revision, hide or deletion cannot revoke legitimately earned Learning credit.
Recovery therefore must not join current visibility/publication pointers or
re-evaluate a mutable Quiz definition. Interactive GET/answer/saved-feedback
replay still enforce current publication and access through their existing
owning transactions; historical recovery does not expose feedback.

## Private application method

Codex8 adds the following method on the EXISTING QuizEvaluation. Names mirror
Submission182; transport DTOs remain Codex1-owned and are not public API:

```go
ReadQualifiedQuizFacts(ctx context.Context, after int64, limit int) ([]QualifiedQuizFact, error)

type QualifiedQuizFact struct {
    Position int64
    Key, EventID, AttemptID string
    Value, Digest []byte
}
```

Position is positive; after is nonnegative, exclusive, initially0; limit is
1–100. Value is the exact original Kafka envelope byte sequence, Digest is its
32 raw SHA256 bytes, and Key is its original Kafka key. EventID and AttemptID
must agree with the envelope and original receipt/publication. A result is
ordered, contiguous from after+1, and has at most limit rows. Empty means
caught up at this read, not complete coverage of all historical answers.
Malformed input, missing/corrupt evidence, a gap or digest/identity mismatch
returns a safe error with no usable partial page; retry the same cursor.
Cancellation must not return a successful page.

Use one owning consistent read joining immutable references, attempt receipts
and original publication bytes/key; validate source/type/destination,
key=subject=data.quiz_attempt_id=AttemptID, event id=EventID, actor/Quiz/correct/
track against the committed receipt, and payload SHA256. Reject malformed,
foreign/nonqualifying or missing original evidence. Never rebuild an envelope,
UUID, event time, key or grade from current data. A detached receipt that lacks
retained original event/publication evidence does not establish coverage.

Codex1 exposes this only through an authenticated Learning-only native port,
with bounded requests and cancellation, no cross-service SQL/public route.
Any serialized int64 position uses an exact representation (canonical decimal
string where JSON is consumed by JavaScript), never a lossy number conversion.

## Commit-safe capture

Match Submission182: an append-only reference records original event, attempt
and publication identities plus SHA256. A singleton counter UPDATE assigns
last_position+1 and holds its row lock until transaction commit. Capture is the
final short write in the SAME existing answer/receipt/Outbox transaction; no
network call or later owning lock acquisition follows it. Rollback consumes no
position, and readers cannot observe a position before its evidence commits.
A sequence, timestamp, UUID order or max(committed identity) is insufficient:
a slower earlier transaction must never commit below an advanced cursor.

Only qualifying first commits allocate a position. Same AttemptID exact replay
allocates no new attempt, event, publication or recovery position. Outbox or
reference/counter failure rolls back all answer effects and returns no feedback.
Maintain consistent lock order with existing Quiz/anchor locks. Preserve
original bytes and prohibit update/delete/truncate of references and evidence;
retention/role grants belong to the owning schema and shared Outbox policy.

## Consumer and explicit coverage

Subscribe before bounded recovery using the existing Learning event decoder.
Deduplicate source+event ID and require equal SHA256 on overlap. Credit is
monotonic per account/public Quiz identity. Advance durable recovery cursor
only through contiguous durably applied or identically processed rows; live
messages alone never advance it. Unknown references follow Learning's accepted
handling; duplicate delivery cannot create a second completion/publication.

Coverage starts at position1, the first qualifying answer committed AFTER
capture activation. There is no claim about pre-cutover/unrecorded attempts.
Codex1/8 must record the actual cutover and stop incompatible old writers before
enabling capture; no mixture of capturing and legacy writers. Fresh currently
inactive Quiz installs may start directly with capture. A backfill, if needed,
requires separately verified retained original evidence and a quiesced owning
cutover; no reconstruction from mutable definitions or fabricated history.

Codex8 owns additive counter/reference schema and reader/capture implementation.
Codex1 coordinates official Problem migration allocation (current reserve Quiz9,
not authorization to renumber/promote) and runtime read/insert reference plus
read/update counter grants. Codex2 owns rollout. No new env name is introduced
by this contract. Capture, retention and native authorization are prerequisites
for claiming historical recovery or a genuine Quiz-to-Learning demo.

## Required owner acceptance tests

- Correct DSA commit emits the original bytes/key/digest once; incorrect or
  non-DSA answers allocate no qualifying position.
- Same AttemptID replay creates one event/reference; changed actor/input
  conflicts. Outbox/reference failure rolls back attempt and counter.
- Two transactions blocked in reverse timing cannot commit a skipped lower
  position; rolled-back capture leaves no gap.
- Bounded ordered pages, invalid cursor/limit, cancellation, gap, missing
  publication, tampered bytes/key/identity/digest all fail safely.
- Revision replacement/hide/delete preserve historical credit while interactive
  read/answer/replay deny hidden/deleted content.
- Recovery/live overlap yields one durable Learning credit; restart resumes
  from contiguous applied cursor; explicit pre-cutover boundary remains honest.
