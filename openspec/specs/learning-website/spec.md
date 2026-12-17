# learning-website Specification

## Purpose
Help learners discover roadmaps, complete readings and practice, and resume from their own verified progress.

## Requirements

### Requirement: Discoverable roadmap reading
The website SHALL provide a Library catalog with server cursor navigation and roadmap/node pages using existing layouts and safe Markdown rendering. Signed-out requests SHALL use Guest public paths; signed-in requests SHALL use personal paths. Locked content SHALL remain omitted and loading, empty and unavailable states SHALL offer honest navigation or recovery.

#### Scenario: Browse and read
- **WHEN** a learner opens Library and chooses a published roadmap/node
- **THEN** safe server-provided content and progress appear and catalog cursor navigation follows the owning API

### Requirement: Authoritative personal progress
The website SHALL support current-account follow/unfollow, eligible reading marks and Continue Learning through existing authenticated operations. It SHALL refetch authoritative progress, never infer practice completion, and prevent retired account/route replies or mutations from appearing as current success.

#### Scenario: Read and continue
- **WHEN** the owning service accepts a reading mark
- **THEN** the website reloads current node/roadmap progress and uses the owning next recommendation without claiming practice solved

#### Scenario: Account or route retirement
- **WHEN** Auth or the roadmap/node changes during a request
- **THEN** retired content/results disappear and old replies cannot update or replay the current journey

### Requirement: Accessible recommendations
The website SHALL offer a Continue link only for an accessible recommendation in a full roadmap.

#### Scenario: Membership no longer grants reading access
- **WHEN** the current response contains a followed roadmap with teaser access and a next node
- **THEN** the learner sees the membership link and retained progress without a Continue action for the locked node
