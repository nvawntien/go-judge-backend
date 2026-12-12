// The protected operator builds this probe from the reviewed source. It uses
// the existing deployed Auth listener and does not run inside the Auth server.
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/mail"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	endpoint = "auth-service.astracode-app.svc:9092"
	dnsName  = "auth-service.astracode-app.svc"
	maxInput = 1 << 20
)

type caseInput struct {
	AuthorID   string `json:"author_id"`
	ReviewID   string `json:"review_id"`
	RevisionID string `json:"revision_id"`
	UserID     string `json:"user_id"`
	Eligible   bool   `json:"eligible"`
	Address    string `json:"expected_address,omitempty"`
}

type probeInput struct {
	Cases     []caseInput `json:"cases"`
	Directory []string    `json:"directory_population"`
}

type replayState struct {
	RequestID string   `json:"request_id"`
	DueAt     string   `json:"due_at"`
	PageSize  int      `json:"page_size"`
	PageSums  []string `json:"page_sha256"`
}

type options struct {
	mode, caFile, certFile, keyFile, inputFile, stateFile string
}

func main() {
	var opts options
	flag.StringVar(&opts.mode, "mode", "", "review, recipient, directory-first or directory-replay")
	flag.StringVar(&opts.caFile, "ca", "", "mounted Auth server trust bundle")
	flag.StringVar(&opts.certFile, "cert", "", "mounted certificate for this workload only")
	flag.StringVar(&opts.keyFile, "key", "", "mounted private key for this workload only")
	flag.StringVar(&opts.inputFile, "input", "", "owner-private JSON with approved fixture inputs")
	flag.StringVar(&opts.stateFile, "state", "", "owner-private Directory replay state")
	flag.Parse()

	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	fmt.Printf("PASS Auth private authority probe (%s)\n", opts.mode)
}

func run(opts options) error {
	switch opts.mode {
	case "review", "recipient", "directory-first", "directory-replay":
	default:
		return errors.New("invalid Auth probe mode")
	}
	var inputs probeInput
	if err := readPrivateJSON(opts.inputFile, &inputs); err != nil {
		return errors.New("invalid or missing owner-private Auth probe input")
	}
	root, err := os.ReadFile(opts.caFile)
	if err != nil {
		return errors.New("Auth server trust bundle unavailable")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(root) {
		return errors.New("invalid Auth server trust bundle")
	}
	pair, err := tls.LoadX509KeyPair(opts.certFile, opts.keyFile)
	if err != nil {
		return errors.New("workload certificate unavailable")
	}
	conn, err := grpc.NewClient(endpoint, grpc.WithDisableRetry(), grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		MinVersion: tls.VersionTLS12, ServerName: dnsName, RootCAs: roots, Certificates: []tls.Certificate{pair},
	})))
	if err != nil {
		return errors.New("Auth client setup failed")
	}
	defer conn.Close()

	switch opts.mode {
	case "review":
		return probeReview(conn, inputs.Cases)
	case "recipient":
		return probeRecipient(conn, inputs.Cases)
	default:
		return probeDirectory(conn, inputs.Directory, opts.stateFile, opts.mode == "directory-replay")
	}
}

func readPrivateJSON(path string, dest any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > maxInput {
		return errors.New("expected an owner-private regular input")
	}
	decoder := json.NewDecoder(io.LimitReader(f, maxInput))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected data after Auth input")
	}
	return nil
}

func validUUID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func observe(client authv1.ReviewAccountServiceClient, req *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return client.ObserveAccount(ctx, req)
}

func recipient(client authv1.NotificationRecipientServiceClient, userID string) (*authv1.GetEmailRecipientResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return client.GetEmailRecipient(ctx, &authv1.GetEmailRecipientRequest{UserId: userID})
}

func page(client authv1.ModeratorDirectoryServiceClient, req *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return client.ListDigestRecipients(ctx, req)
}

func probeReview(conn *grpc.ClientConn, cases []caseInput) error {
	if len(cases) != 2 || cases[0].Eligible == cases[1].Eligible || cases[0].AuthorID == cases[1].AuthorID {
		return errors.New("D01 requires distinct eligible and ineligible approved cases")
	}
	client := authv1.NewReviewAccountServiceClient(conn)
	for _, c := range cases {
		if !validUUID(c.AuthorID) || !validUUID(c.ReviewID) || !validUUID(c.RevisionID) {
			return errors.New("invalid D01 fixture binding")
		}
		req := &authv1.ReviewAccountRequest{RequestId: uuid.NewString(), AuthorId: c.AuthorID, ReviewId: c.ReviewID, RevisionId: c.RevisionID, Purpose: "review-admission-v1"}
		start := time.Now()
		resp, err := observe(client, req)
		if err != nil {
			return fmt.Errorf("D01 returned %s", status.Code(err))
		}
		at := resp.GetObservedAt()
		if !proto.Equal(resp.GetOriginalRequest(), req) || resp.GetEligible() != c.Eligible || at.CheckValid() != nil ||
			at.AsTime().Before(start.Add(-2*time.Second)) || at.AsTime().After(time.Now().Add(2*time.Second)) {
			return errors.New("D01 eligibility, binding or observation time mismatch")
		}
	}
	if _, err := recipient(authv1.NewNotificationRecipientServiceClient(conn), cases[0].AuthorID); status.Code(err) != codes.PermissionDenied {
		return fmt.Errorf("Problem workload EmailRecipient ACL returned %s", status.Code(err))
	}
	if _, err := page(authv1.NewModeratorDirectoryServiceClient(conn), &authv1.ListDigestRecipientsRequest{}); status.Code(err) != codes.PermissionDenied {
		return fmt.Errorf("Problem workload Directory ACL returned %s", status.Code(err))
	}
	return nil
}

func probeRecipient(conn *grpc.ClientConn, cases []caseInput) error {
	if len(cases) != 2 || cases[0].Eligible == cases[1].Eligible || cases[0].UserID == cases[1].UserID {
		return errors.New("EmailRecipient requires distinct eligible and ineligible approved cases")
	}
	client := authv1.NewNotificationRecipientServiceClient(conn)
	for _, c := range cases {
		if !validUUID(c.UserID) {
			return errors.New("invalid EmailRecipient fixture binding")
		}
		if c.Eligible {
			mailbox, err := mail.ParseAddress(c.Address)
			if err != nil || mailbox.Address != c.Address {
				return errors.New("eligible EmailRecipient case requires an exact approved mailbox")
			}
		} else if c.Address != "" {
			return errors.New("ineligible EmailRecipient case must have no approved mailbox")
		}
		resp, err := recipient(client, c.UserID)
		if err != nil {
			return fmt.Errorf("EmailRecipient returned %s", status.Code(err))
		}
		if c.Eligible {
			if resp.GetEligible().GetAddress() != c.Address {
				return errors.New("EmailRecipient did not return the approved eligible mailbox")
			}
		} else if resp.GetIneligible() == nil {
			return errors.New("EmailRecipient did not return ineligible evidence")
		}
	}
	if _, err := observe(authv1.NewReviewAccountServiceClient(conn), &authv1.ReviewAccountRequest{}); status.Code(err) != codes.PermissionDenied {
		return fmt.Errorf("Notification workload D01 ACL returned %s", status.Code(err))
	}
	return nil
}

func probeDirectory(conn *grpc.ClientConn, expected []string, stateFile string, replay bool) error {
	if len(expected) < 2 || len(expected) > 10000 || stateFile == "" {
		return errors.New("Directory requires an approved multi-page population and replay state path")
	}
	for i, id := range expected {
		if !validUUID(id) || (i > 0 && expected[i-1] >= id) {
			return errors.New("Directory fixture population must be sorted canonical UUIDs")
		}
	}
	zone := time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
	now := time.Now().In(zone)
	due := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, zone).UTC()
	expires := due.Add(15 * time.Minute)
	if now.Before(due) || !now.Before(expires) {
		return errors.New("outside the approved Directory snapshot window")
	}

	size := (len(expected) + 99) / 100
	state := replayState{RequestID: uuid.NewString(), DueAt: due.Format(time.RFC3339), PageSize: size}
	if replay {
		if err := readPrivateJSON(stateFile, &state); err != nil || !validUUID(state.RequestID) ||
			state.DueAt != due.Format(time.RFC3339) || state.PageSize != size || len(state.PageSums) < 2 {
			return errors.New("missing or invalid current-window Directory replay state")
		}
	} else if _, err := os.Lstat(stateFile); !errors.Is(err, os.ErrNotExist) {
		return errors.New("Directory probe requires a new replay state path")
	}

	client := authv1.NewModeratorDirectoryServiceClient(conn)
	req := &authv1.ListDigestRecipientsRequest{RequestId: state.RequestID, DueAt: timestamppb.New(due), PageSize: uint32(size)}
	var first *authv1.ListDigestRecipientsResponse
	var members, sums []string
	for i := 0; i < 100; i++ {
		response, err := page(client, req)
		if err != nil {
			return fmt.Errorf("Directory returned %s", status.Code(err))
		}
		observed, end := response.GetObservedAt(), response.GetExpiresAt()
		if !validUUID(response.GetSnapshotId()) || observed.CheckValid() != nil || end.CheckValid() != nil ||
			observed.AsTime().Before(due) || !observed.AsTime().Before(expires) || !end.AsTime().Equal(expires) {
			return errors.New("Directory snapshot evidence is invalid")
		}
		if i == 0 {
			first = response
		} else if response.GetSnapshotId() != first.GetSnapshotId() || !proto.Equal(observed, first.GetObservedAt()) || !proto.Equal(end, first.GetExpiresAt()) {
			return errors.New("Directory snapshot evidence changed between pages")
		}
		ids, token := response.GetUserIds(), response.GetNextPageToken()
		if len(ids) == 0 || len(ids) > size || (token != "" && (len(ids) != size || token == req.GetPageToken())) {
			return errors.New("Directory returned invalid page boundaries")
		}
		members = append(members, ids...)
		encoded, err := proto.MarshalOptions{Deterministic: true}.Marshal(response)
		if err != nil {
			return errors.New("could not hash Directory evidence")
		}
		sums = append(sums, fmt.Sprintf("%x", sha256.Sum256(encoded)))
		if token == "" {
			if len(sums) < 2 || !slices.Equal(members, expected) {
				return errors.New("Directory population differs from the approved census")
			}
			if replay {
				if !slices.Equal(sums, state.PageSums) {
					return errors.New("Directory evidence changed across restart")
				}
				return nil
			}
			state.PageSums = sums
			return writeReplayState(stateFile, state)
		}
		req.SnapshotId, req.PageToken = &first.SnapshotId, token
	}
	return errors.New("Directory snapshot did not complete within the approved page limit")
}

func writeReplayState(path string, state replayState) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("could not reserve Directory replay state")
	}
	if err := json.NewEncoder(f).Encode(state); err != nil {
		_ = f.Close()
		return errors.New("could not write Directory replay state")
	}
	if err := f.Close(); err != nil {
		return errors.New("could not close Directory replay state")
	}
	return nil
}
