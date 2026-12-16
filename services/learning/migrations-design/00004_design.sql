-- +goose Up
ALTER TABLE learning_roadmaps DROP CONSTRAINT learning_roadmaps_track_check,
 ADD CONSTRAINT learning_roadmaps_track_check CHECK(track IN ('dsa','beyond-leetcode','system-design'));
ALTER TABLE learning_solved_items DROP CONSTRAINT learning_solved_items_kind_check,
 ADD CONSTRAINT learning_solved_items_kind_check CHECK(kind IN ('problem','quiz','design'));

CREATE TABLE design_challenges (
 id uuid PRIMARY KEY,
 author_id uuid,
 brief jsonb NOT NULL CHECK(jsonb_typeof(brief)='object'),
 status text NOT NULL CHECK(status IN ('pending','published','rejected')),
 reviewer_id uuid,
 reason text NOT NULL DEFAULT '',
 CHECK(author_id IS DISTINCT FROM reviewer_id OR author_id IS NULL),
 CHECK((author_id IS NULL AND status='published') OR
       (author_id IS NOT NULL AND (status='pending')=(reviewer_id IS NULL)))
);
CREATE INDEX design_pending ON design_challenges(author_id) WHERE status='pending';
CREATE TABLE design_answers (
 id uuid PRIMARY KEY,
 challenge_id uuid NOT NULL REFERENCES design_challenges(id),
 author_id uuid NOT NULL,
 drawing jsonb NOT NULL CHECK(jsonb_typeof(drawing)='object'),
 reviewer_id uuid,
 grade jsonb,
 graded_at timestamptz,
 score smallint CHECK(score BETWEEN 0 AND 100),
 UNIQUE(challenge_id,author_id),
 CHECK(author_id IS DISTINCT FROM reviewer_id),
 CHECK(num_nonnulls(grade,reviewer_id,graded_at,score) IN (0,4))
);
CREATE INDEX design_history ON design_answers(author_id,graded_at DESC);
CREATE INDEX design_ungraded ON design_answers(id) WHERE grade IS NULL;
ALTER TABLE learning_activity_receipts DROP CONSTRAINT learning_activity_receipts_owner_check,
 DROP CONSTRAINT learning_activity_receipts_check,
 ADD CONSTRAINT learning_activity_receipts_owner_check CHECK(owner IN ('submission','problem','contest','learning')),
 ADD CONSTRAINT learning_activity_receipts_check CHECK(
 (kind='participation' AND owner='contest' AND difficulty='' AND points=0)
 OR (kind='problem' AND owner='submission' AND (difficulty,points) IN (('easy',10),('medium',20),('hard',40)))
 OR (kind='quiz' AND owner='problem' AND (difficulty,points) IN (('easy',2),('medium',5),('hard',10)))
 OR (kind='design' AND owner='learning' AND difficulty='' AND points BETWEEN 0 AND 100));
ALTER TABLE learning_first_awards DROP CONSTRAINT learning_first_awards_kind_check,
 ADD CONSTRAINT learning_first_awards_kind_check CHECK(kind IN ('problem','quiz','design'));

INSERT INTO design_challenges(id,status,brief) VALUES
('0615e9b1-f6dc-4955-bda5-4adb795a2f33','published',
 '{"title":"Short links for a campus","prompt":"Design a URL shortener for a university. Expect 500 new links and 100,000 redirects each day. Explain how you allocate codes, expire links and handle a sudden burst when grades appear.","reference":"Allocate a unique code with a database uniqueness constraint and retry collisions. Cache popular lookups with bounded TTL, check expiry and retain a database fallback with rate limits.","rubric":["Estimate peak reads and writes","Explain the redirect path","Guarantee code uniqueness","Handle cache failure","Justify expiration and trade-offs"]}'),
('86659146-5783-4a29-8ab0-d1bf7a920597','published',
 '{"title":"Reliable team chat","prompt":"Design a chat service for 20,000 active study groups. Show how a message reaches online and offline devices. Explain ordering within a group and recovery after a reconnect.","reference":"Assign sequence numbers per group, persist before acknowledging, fan out to connected gateways and synchronize missed sequences from a durable log. Deduplicate client retries.","rubric":["Define ordering scope","Separate storage and fan-out","Handle retries","Recover missed messages","Discuss hot groups and cost"]}'),
('2d30fe34-6da8-4f81-a4db-3afeca0ca8da','published',
 '{"title":"Online judge at contest start","prompt":"Design an asynchronous judge for 2,000 submissions in the first minute. Preserve the submitted source, return a tracking ID, isolate runs and prevent duplicate terminal verdicts after retries.","reference":"Persist source and an outbox record together. Queue attempt-scoped jobs. Bound isolated execution, commit only a matching attempt and push updates with a persisted read fallback.","rubric":["Estimate execution capacity","Persist accepted work","Isolate tenants","Fence retry results","Explain backpressure and recovery"]}');

INSERT INTO learning_roadmaps(id,title,owner_id,track,published,nodes)
VALUES ('design-studio','System Design Studio','learning','system-design',true,
'[
{"ID":"requirements","Title":"Estimate demand","Reading":"Start with the busiest minute. 60,000 reads per minute means 1,000 reads per second on average. What happens if half arrive in the first five seconds? Size reads and writes separately, and state the maximum delay a user will tolerate.","Practice":[],"Prerequisites":[],"Resources":[]},
{"ID":"links","Title":"Cache and route","Reading":"Draw a redirect from client to storage. Add a cache only after naming the latency it removes. A cached redirect that outlives its link is a correctness bug. Bound the TTL by the remaining lifetime.","Prerequisites":["requirements"],"Practice":[{"Kind":"design","ID":"0615e9b1-f6dc-4955-bda5-4adb795a2f33"}],"Resources":[]},
{"ID":"chat","Title":"Ordering and delivery","Reading":"An acknowledgement can be lost after a successful write. Give each message a stable client key. Show how a device asks for all messages after its last confirmed position, even when the live channel missed an update.","Prerequisites":["requirements"],"Practice":[{"Kind":"design","ID":"86659146-5783-4a29-8ab0-d1bf7a920597"}],"Resources":[]},
{"ID":"judge","Title":"Bounded asynchronous work","Reading":"A queue absorbs bursts but cannot create capacity. A pool of ten slots handling two-second jobs sustains about five jobs per second. Identify where you would apply backpressure and how you would reject stale results.","Prerequisites":["links","chat"],"Practice":[{"Kind":"design","ID":"2d30fe34-6da8-4f81-a4db-3afeca0ca8da"}],"Resources":[]}
]');
INSERT INTO learning_node_identities(roadmap_id,node_id)
 SELECT id,node->>'ID' FROM learning_roadmaps CROSS JOIN LATERAL jsonb_array_elements(nodes) node WHERE id='design-studio';
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Design submissions and grades require forward recovery'; END $$;
-- +goose StatementEnd
