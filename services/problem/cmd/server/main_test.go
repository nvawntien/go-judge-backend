package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/schema"
)

type commandTestTransport struct {
	sent   outbox.Record
	closed bool
}

func (t *commandTestTransport) Send(record outbox.Record) (outbox.Ack, error) {
	t.sent = record
	return outbox.Ack{Partition: 1, Offset: 12}, nil
}
func (t *commandTestTransport) Close() error { t.closed = true; return nil }

func TestModerationCommandDispatchesPrivateFrameBeforeStartup(t *testing.T) {
	var input, output bytes.Buffer
	const topic = "astracode.problem.events"
	request := outbox.WireRequest{Publication: outbox.Record{Input: outbox.Input{Destination: topic, Key: "17", Payload: []byte("event bytes")}}, Configuration: json.RawMessage(`{"fixture":true}`)}
	if err := outbox.WriteFrame(&input, request, moderationFrameLimit); err != nil {
		t.Fatal(err)
	}
	transport := &commandTestTransport{}
	err := runCommand([]string{moderationSenderArg}, &input, &output, func(profile json.RawMessage) (outbox.Transport, error) {
		if !bytes.Equal(profile, request.Configuration) {
			t.Fatal("private frame changed")
		}
		return transport, nil
	}, func() error { t.Fatal("helper entered normal startup"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	var result outbox.Result
	if err := outbox.ReadFrame(&output, &result, moderationFrameLimit); err != nil {
		t.Fatal(err)
	}
	if result.Outcome != outbox.Acknowledged || result.Ack.Offset != 12 || !transport.closed ||
		transport.sent.Input.Destination != topic || transport.sent.Input.Key != "17" ||
		!bytes.Equal(transport.sent.Input.Payload, request.Publication.Input.Payload) {
		t.Fatalf("unexpected helper result or transport state: %+v", result)
	}
}

func TestModerationCommandWithoutEnrolledFactoryFailsClosed(t *testing.T) {
	start := func() error { t.Fatal("helper entered normal startup"); return nil }
	if err := runCommand([]string{moderationSenderArg}, bytes.NewReader(nil), io.Discard, nil, start); err == nil {
		t.Fatal("helper accepted without an authenticated transport factory")
	}
	marker := errors.New("normal startup")
	if err := runCommand(nil, bytes.NewReader(nil), io.Discard, nil, func() error { return marker }); !errors.Is(err, marker) {
		t.Fatalf("normal startup returned %v", err)
	}
}

func TestModerationDatabaseRequiresOwningEnrollment(t *testing.T) {
	if version, err := provideProblemSchemaVersion(nil); err != nil || version != schema.ProblemVersion {
		t.Fatalf("default Problem schema changed: %d, %v", version, err)
	}
	for _, binding := range []*moderationBinding{{}, {schemaVersion: 3}} {
		if version, err := provideProblemSchemaVersion(binding); version != 0 || err == nil {
			t.Fatalf("unenrolled composition reached database startup: %v", err)
		}
	}
}

func TestModerationGrantCheckRequiresWritablePrimary(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := verifyModerationGrants(context.Background(), db, nil); err == nil {
		t.Fatal("missing grant verifier accepted")
	}
	marker := errors.New("owning grants refused")
	called := false
	verify := func(_ context.Context, primary *sql.DB) error {
		called = true
		if primary != db {
			t.Fatal("grant verifier received another pool")
		}
		return marker
	}
	for _, writable := range []bool{false, true} {
		mock.ExpectQuery("SELECT NOT pg_is_in_recovery").WillReturnRows(sqlmock.NewRows([]string{"writable"}).AddRow(writable))
		err := verifyModerationGrants(context.Background(), db, verify)
		if called != writable || err == nil || errors.Is(err, marker) != writable {
			t.Fatalf("writable=%t: verifier called=%t err=%v", writable, called, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := verifyModerationGrants(ctx, db, verify); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled verification returned %v", err)
	}
}
