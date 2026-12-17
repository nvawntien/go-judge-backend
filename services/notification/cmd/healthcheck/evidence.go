package main

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
)

var owningTables = []string{"event_receipts", "effect_receipts", "recipient_state", "inbox_items", "channel_deliveries", "reminder_fact_aliases", "delivery_attempts", "attempt_evidence", "digest_batches", "digest_recipients", "transport_dispositions"}

func snapshotTables(version int) []string {
	if version == postgres.AdmissionSchemaVersion || version == postgres.SocialSchemaVersion {
		return append(slices.Clone(owningTables), "notification_email_candidate_state", "notification_inapp_admissions")
	}
	if version == postgres.DeliverySchemaVersion {
		return append(slices.Clone(owningTables), "notification_email_candidate_state")
	}
	return owningTables
}

type evidenceSnapshot struct {
	SchemaVersion    int               `json:"schema_version"`
	Role             string            `json:"role"`
	FeaturesDisabled bool              `json:"features_disabled"`
	ListenAddress    string            `json:"listen_address"`
	Counts           map[string]int64  `json:"counts"`
	Fingerprints     map[string]string `json:"fingerprints"`
}

func snapshot(ctx context.Context, pool *pgxpool.Pool, version int) (evidenceSnapshot, error) {
	result := evidenceSnapshot{SchemaVersion: version, FeaturesDisabled: true, ListenAddress: "127.0.0.1:8084", Counts: map[string]int64{}, Fingerprints: map[string]string{}}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return result, err
	}
	defer tx.Rollback(context.Background())
	if err = tx.QueryRow(ctx, `SELECT current_user`).Scan(&result.Role); err != nil {
		return result, err
	}
	for _, name := range snapshotTables(version) {
		var count int64
		var fingerprint string
		// Identifiers come only from the fixed owning inventory; no row values leave the process.
		query := fmt.Sprintf(`SELECT count(*),md5(coalesce(string_agg(md5(row_to_json(t)::text),'' ORDER BY md5(row_to_json(t)::text)),'')) FROM public.%s t`, name)
		if err = tx.QueryRow(ctx, query).Scan(&count, &fingerprint); err != nil {
			return result, err
		}
		result.Counts[name] = count
		result.Fingerprints[name] = fingerprint
	}
	return result, tx.Commit(ctx)
}
