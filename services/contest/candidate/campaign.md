# Contest PostgreSQL verification candidate

Run only under the separately authorized disposable GitHub-hosted SQL campaign. Use the exact reviewed source SHA in a clean checkout and install Go 1.25.8 before invoking the recipe. The Contest module and pgx dependency must be present in the integrated source.

```bash
CONTEST_SOURCE_SHA=<approved-full-commit-sha> \
CONTEST_DISPOSABLE_SQL_FIXTURE=1 services/contest/candidate/verify.sh
```

The script records the checked-out commit, PostgreSQL digest and server version, container network configuration, and SHA-256 for tracked Contest and workspace inputs. The image is PostgreSQL 15.6 Alpine, pinned in the [managed PostgreSQL Dockerfile](../../../infra/postgres/managed/Dockerfile). The [repository base manifest](../../../infra/kubernetes/base/postgres.yaml) uses the same digest with UID 70. Preserve the hosted run ID, source SHA, named test results, and cleanup result together. The run uses a private Unix socket, a networkless container, and a dedicated non-superuser role. It does not use a preexisting database connection string or print database logs.

The composed application and PostgreSQL test covers both orders for authorization with rescheduling, terminal sealing, competing attempts and predecessor outcome reevaluation. In the grant-first order, the real Begin operation queues behind the grant and then Confirm commits the reschedule. In the reverse order, the pending intent is prepared first and authorization queues directly behind Confirm. Separate cases cover lost replies and sealed chains with deferred, absent, foreign and cyclic ancestors. Raw `verify.sql` is storage-only test source outside this campaign.

The fixture role owns its temporary tables and can alter their triggers. Direct-write safeguards and role separation require independent production review. Global uniqueness of authorization UUIDs across unrelated attempts is not a candidate database constraint. The composed cases show committed operation ordering, while physical cutoff, migration and runtime activation remain separately gated.
