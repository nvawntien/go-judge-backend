package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"go-judge-system/pkg/outbox"
)

func testRetainedPracticeUpgrade(t *testing.T, ctx context.Context, db *sql.DB) {
	prior, err := outbox.NewRegistry(ContestJudgedVersion, []outbox.Mapping{ContestJudgedMapping()})
	if err != nil {
		t.Fatal(err)
	}
	next, err := outbox.NewRegistry(PracticeJudgedVersion, []outbox.Mapping{PracticeJudgedMapping()})
	if err != nil || prior.Fingerprint() != "61094dfbb666fa8788e7972af25e020f5b4f45fe35ad6c90888376dab97383c4" || next.Fingerprint() != "bae1cd1fe96b8bf2d37352e430964b3a27d68dc3200c877f95c6745761d20772" {
		t.Fatal("migration preflight fingerprint drift")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO outbox_registry_versions VALUES ($1,$2)", prior.Version(), prior.Fingerprint())
	exec(`INSERT INTO outbox_streams SELECT 'submission','submission',n::text,$1,$2,1 FROM generate_series(1,257) AS n`, prior.Version(), prior.Fingerprint())
	exec(`INSERT INTO outbox_facts(id,event_id,producer,kind,aggregate_key,source,fact_time,sequence,mapping_version,mapping_fingerprint)
 VALUES ('fact','event','submission','submission','1','astracode/submission-service','2026-01-01T00:00:00Z',1,$1,$2)`, prior.Version(), prior.Fingerprint())
	exec(`INSERT INTO outbox_publications(id,fact_id,full_type,destination,message_key,lane,payload)
 VALUES ('publication','fact',$1,$2,'1',$3,'retained')`, ContestJudgedType, ContestJudgedTopic, ContestJudgedLane)
	refuse := func() {
		t.Helper()
		if err := AdvancePracticeMappings(ctx, db, tx); !errors.Is(err, outbox.ErrMapping) {
			t.Fatalf("wanted a closed drain gate, got %v", err)
		}
	}
	refuse()
	if !errors.Is(verifyMappings(ctx, tx), outbox.ErrMapping) {
		t.Fatal("legacy stream accepted by runtime")
	}
	exec("UPDATE outbox_publications SET state='PUBLISHED',dispatch_generation=0,outcome_generation=0,partition=0,broker_offset=12,published_at=now()")
	exec("SAVEPOINT incompatible")
	exec("UPDATE outbox_streams SET mapping_fingerprint='foreign' WHERE aggregate_key='2'")
	refuse()
	exec("ROLLBACK TO incompatible")
	exec("INSERT INTO outbox_messages(id,aggregate_id,topic,payload,created_at) VALUES (1,1,'test','{}',now())")
	refuse()
	exec("ROLLBACK TO incompatible")
	for range 2 {
		if err := AdvancePracticeMappings(ctx, db, tx); err != nil {
			t.Fatal(err)
		}
		var preserved bool
		err = tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM outbox_streams WHERE mapping_version=$1 AND next_sequence=1)=257
 AND EXISTS(SELECT FROM outbox_facts f JOIN outbox_publications p ON f.id=p.fact_id
 WHERE f.mapping_version=$2 AND f.event_id='event' AND p.state='PUBLISHED' AND p.broker_offset=12 AND p.payload='retained')`, PracticeJudgedVersion, prior.Version()).Scan(&preserved)
		if err != nil || !preserved {
			t.Fatal("lost mapping or retained fact", err)
		}
	}
}
