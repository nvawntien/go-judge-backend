# Data Structures & Algorithms — Zero to Advanced

See [the versioned candidate](../../content/astracode-v1/README.md) for staging. The local demo below is separate.

Development data for the existing flat Learning contract. The English readings, examples and self-checks are original. The graph has 52 nodes and 98 prerequisite edges. Array order is intentional. The roadmap ID is `dsa-zero-to-advanced`, track `dsa`.

## Offline handoff

Use `preview.json` without a server. Select `states.partial.roadmap` as the existing learner `Roadmap` and `states.partial.achievements` as `Achievements`. The other keys are `new`, `completed-branch`, `multiple-branches`, `locked-merge`, `advanced`, and `complete`. The outer wrapper is only a fixture index. Never send it to the API or enable it in production. Each roadmap is the decoded response data, without an HTTP envelope.

The partial state shows the Queue reading marked with practice still pending. In locked-merge the frequency-map branch is ready but prefix sums are missing for target-sum counting. Use complete to inspect all readings. Display XP and streaks describe synthetic account histories, independent of this roadmap. The generator calls Learning's own projection, achievement summarizer and HTTP DTO code without a database. It never emits events.

## Import a local draft

Use a seeded isolated Learning Compose environment from [the runtime guide](../../services/learning/RUNTIME.md). Run commands at the repository root with Python 3 and requests. Do not restart existing stacks. The existing local template demo uses the following command from this worktree.

```sh
python3 scripts/dsa/import_local.py --port 8980 --demo ../cpp-template/environment/.learning
```

For a standard, fresh local Learning environment without FIFO, use the following instead.

```sh
python3 scripts/dsa/import_local.py --reading-only
```

The tool reads only local fixture credentials. It creates an unpublished definition via the staff API, compares the complete staff readback, checks role boundaries and verifies guest and learner visibility. Identical imports do nothing. Conflicts stop without updating anything. No deletion, progress write, migration, publication to managed environments or user setup occurs.

Use the existing staff editor at `/admin/learning/edit/dsa-zero-to-advanced` to explicitly publish an existing draft in the isolated demo. For a fresh ID only, `--publish-local` selects published creation. A published roadmap appears at `/library/dsa-zero-to-advanced`. An unpublished roadmap is intentionally unavailable there.

## Practice and references

- `roadmap.json` is the sole curriculum source. Its Queue problem ID was resolved on the template demo. The importer verifies the published DSA FIFO component, matching its slug, title and Judge mode, and resolves its local ID again. Never copy numeric IDs across catalogs. Reading-only imports omit that activity.
- The preview leaves 51 activities empty. The candidate resolver binds additional verified catalog records by slug. The 52 self-checks are reading material and grant no quiz credit.
- `quiz-drafts.json` holds 12 original inputs keyed by node for the existing Quiz authoring form at `/contributions/quiz/new`. Each has four choices and a one-based answer. Keep them separate until normal review, publication and owner verification. Do not use a draft or a review ID as practice.
- Each node includes external resources. The 104 distinct DSA URLs include 15 MIT 6.006 video IDs from the corresponding MIT OpenCourseWare lecture pages, their 15 course pages, 19 Princeton Algorithms sections, 15 CP-Algorithms articles and 7 USACO Guide pages, plus external exercises and documentation. Video metadata was checked with YouTube oEmbed. Availability and captions can change.

## Verification and regeneration

Validate the committed curriculum, offline preview scenarios and local importer from this repository checkout:

```sh
python3 -m unittest discover -s scripts/dsa
(cd website && npm test -- tests/dsa-curriculum.test.ts tests/learning-journey.test.ts tests/learning-staff.test.ts)
```

If `roadmap.json` changes and `preview.json` must be regenerated, run the offline Learning DTO generator (`TestDSACurriculumPreview` with `WRITE_DSA_PREVIEW=1` in `services/learning/internal/application/usecase/learning/curriculum_preview_test.go`) from the curriculum authoring branch `content/dsa-zero-advanced` (`387e052ac66e8fe6848c7c1c43235ca4baad06d1`), then copy the updated JSON files back and re-run the checks above.

Review both JSON files after editing the curriculum. Update the preview examples if the node order changes. The fixture has no dependencies on a running backend. The website test checks the real authoring and learner decoders, renders SkillTree for all seven scenarios and validates the quiz inputs through the authoring helper.
