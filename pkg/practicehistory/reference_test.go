package practicehistory

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	shared "go-judge-system/pkg/grpc"
	history "go-judge-system/pkg/pb/learning/v1"
	pb "go-judge-system/pkg/pb/problem/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type emptyReferences struct {
	pb.UnimplementedReferenceExecutionServer
}

func (emptyReferences) Claim(context.Context, *pb.ReferenceClaimRequest) (*pb.ReferenceClaim, error) {
	return &pb.ReferenceClaim{}, nil
}
func (emptyReferences) Seal(context.Context, *pb.ReferenceVerdict) (*pb.ReferenceConfirmation, error) {
	return &pb.ReferenceConfirmation{}, nil
}
func (emptyReferences) Confirm(context.Context, *pb.ReferenceVerdict) (*pb.ReferenceConfirmation, error) {
	return &pb.ReferenceConfirmation{}, nil
}

func TestReferenceMethodsRequireDedicatedJudge(t *testing.T) {
	for _, prefix := range []string{"spiffe://test.local/", "spiffe://astracode/s2/", "spiffe://astracode/s1/"} {
		t.Run(prefix, func(t *testing.T) { verifyReferenceMethods(t, prefix) })
	}
}

func verifyReferenceMethods(t *testing.T, host string) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fixture"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	root, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	issue := func(name string, n int64) string {
		dir := t.TempDir()
		write := func(file, kind string, raw []byte) {
			if err := os.WriteFile(filepath.Join(dir, file), pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: raw}), 0600); err != nil {
				t.Fatal(err)
			}
		}
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := url.Parse(host + name)
		leaf := &x509.Certificate{SerialNumber: big.NewInt(n), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, URIs: []*url.URL{id}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		if name == "problem" {
			leaf.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
			leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		}
		cert, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		write("ca.pem", "CERTIFICATE", root)
		write("cert.pem", "CERTIFICATE", cert)
		write("key.pem", "EC PRIVATE KEY", raw)
		return dir
	}
	server := issue("problem", 2)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	read := func(context.Context, int64, int) ([]Row, error) { return nil, nil }
	check := func(context.Context, string, string, contenttrack.Track, string) (bool, string, error) {
		return false, "", nil
	}
	invalidJudges := []string{host + "learning", host + "judge?", host + "judge#fragment", host + "%6audge", "spiffe://astracode/judge", "spiffe://test.local/s2/judge"}
	for _, foreign := range []string{"spiffe://astracode/s1/", "spiffe://astracode/s2/", "spiffe://test.local/s1/"} {
		if foreign != host {
			invalidJudges = append(invalidJudges, foreign+"judge")
		}
	}
	for _, invalid := range invalidJudges {
		if stop, err := ServeReferences(addr, server, host+"learning", read, check, nil, invalid, emptyReferences{}); err == nil {
			stop()
			t.Fatalf("accepted invalid Judge identity %q", invalid)
		}
	}
	stop, err := ServeReferences(addr, server, host+"learning", read, check, nil, host+"judge", emptyReferences{})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for i, name := range []string{"learning", "judge", "other"} {
		conn, err := shared.DialWorkload(addr, issue(name, int64(i+3)))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		client := pb.NewReferenceExecutionClient(conn)
		_, c := client.Claim(ctx, &pb.ReferenceClaimRequest{})
		_, s := client.Seal(ctx, &pb.ReferenceVerdict{})
		_, r := client.Confirm(ctx, &pb.ReferenceVerdict{})
		_, h := history.NewPracticeHistoryClient(conn).Read(ctx, &history.ReadRequest{Limit: 1})
		cancel()
		for _, e := range []error{c, s, r} {
			if name == "judge" && e != nil || name != "judge" && status.Code(e) != codes.PermissionDenied {
				t.Fatal(name, e)
			}
		}
		if name == "learning" && h != nil || name != "learning" && status.Code(h) != codes.PermissionDenied {
			t.Fatal(name, h)
		}
	}
}
