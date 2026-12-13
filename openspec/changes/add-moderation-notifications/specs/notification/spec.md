## ADDED Requirements

### Requirement: NC-03 Private moderation outcomes

The system SHALL create author in-app notifications for Problem/Quiz approval, requested changes, rejection and failed pre-check facts. Notifications SHALL preserve content/review/decision identity and controlled categories. The authenticated frontend SHALL retrieve reason/comment from Problem under current author/staff authorization and historical visibility; Notification SHALL neither retain those details nor fetch them through a private detail dependency.

#### Scenario: Author decisions and failed pre-check
- **WHEN** a supported author outcome or failed pre-check commits at its owner
- **THEN** the author receives one safe reference notice, including the controlled rejection category where required

#### Scenario: Nonfailed pre-check
- **WHEN** a pre-check is passed or has system-error outcome
- **THEN** it does not create an author failure notification

#### Scenario: Details denied or unavailable
- **WHEN** a notification is opened but the authoritative detail read is forbidden or unavailable
- **THEN** no details are disclosed from notification storage and the existing inbox notice remains with a safe unavailable state

### Requirement: NC-04 Daily authoritative moderator digest

The system SHALL trigger a count-only digest once daily at 09:00 Asia/Ho_Chi_Minh for active review-capable recipients when authoritative Problem/Quiz waiting counts are nonzero. The scheduled job SHALL hold a PostgreSQL advisory lock while running and retain durable completion evidence; the lock alone SHALL NOT replace uniqueness or recovery. One daily recipient effect SHALL survive repeated/concurrent scheduling and restart. Under the approved Orchestrator product direction, new same-day effect attempts SHALL NOT start at/after 09:15 and no historical daily backlog SHALL be sent. Missing source evidence SHALL not be interpreted as zero. At cutoff the system SHALL cancel outstanding work and reconcile already-started transactions. An effect transaction admitted before cutoff that commits late in a cancellation/COMMIT race MAY be retained as the actual committed effect; the system SHALL NOT invent a commit timestamp or create replacement attempts after cutoff. This digest-only admission policy SHALL NOT relax Contest Reminder, email execution or ADR-0014 deadlines.

#### Scenario: Nonzero due batch
- **WHEN** the daily trigger has a successful authoritative count and completed eligible recipient snapshot
- **THEN** one count-only digest is created per recipient using that frozen daily evidence

#### Scenario: Zero or unavailable source
- **WHEN** counts are zero or the counts/directory source is unavailable
- **THEN** zero produces no notice; unavailable work defers within the approved window without invented counts or a falsely completed batch

#### Scenario: Partial fanout replay and cutoff
- **WHEN** a batch restarts after some recipients committed or reaches its approved cutoff
- **THEN** committed effects recover without duplicates and no new effect starts at/after cutoff or for an older daily backlog

#### Scenario: Advisory lock loss and daily cutoff
- **WHEN** a digest controller loses its lock/session or reaches the exclusive cutoff with work in progress
- **THEN** it starts no new effects, cancels outstanding work, retains uncertain commit recovery, and later recovers authoritative actual commits (including an already-admitted late commit) without replacement attempts or historical catch-up

#### Scenario: Lost initial snapshot response and controller restart
- **WHEN** a controller restarts after a durably reserved RPC whose response or reservation acknowledgement was lost
- **THEN** it recovers the same durable request identity and consumed retry budget, recovers immutable source evidence and never silently substitutes a new population

#### Scenario: Commit races with cutoff cancellation
- **WHEN** a transaction admitted before 09:15 commits despite cutoff cancellation and its acknowledgement is lost
- **THEN** primary recovery retains the real daily recipient effect once, reports observation separately from commit time and starts no replacement after cutoff
