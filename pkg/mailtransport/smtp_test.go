package mailtransport

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A local scripted relay; it never contacts an external provider.
func scriptedRelay(t *testing.T, final, quit string) (int, <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer ln.Close()
		c, e := ln.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		r := bufio.NewReader(c)
		_, _ = fmt.Fprint(c, "220 test relay\r\n")
		for {
			line, e := r.ReadString('\n')
			if e != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
				_, _ = fmt.Fprint(c, "250 test\r\n")
			case strings.HasPrefix(line, "MAIL"), strings.HasPrefix(line, "RCPT"):
				_, _ = fmt.Fprint(c, "250 ok\r\n")
			case strings.HasPrefix(line, "DATA"):
				_, _ = fmt.Fprint(c, "354 send\r\n")
				for {
					v, e := r.ReadString('\n')
					if e != nil {
						return
					}
					if v == ".\r\n" {
						break
					}
				}
				if final == "drop" {
					return
				}
				_, _ = fmt.Fprint(c, final+"\r\n")
			case strings.HasPrefix(line, "QUIT"):
				if quit == "drop" {
					return
				}
				_, _ = fmt.Fprint(c, quit+"\r\n")
				return
			default:
				_, _ = fmt.Fprint(c, "500 unexpected\r\n")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, done
}
func TestOutcomeAndQuit(t *testing.T) {
	for _, tc := range []struct {
		name, final, quit string
		outcome           Outcome
		hasErr, hasQuit   bool
	}{
		{"accepted", "250 accepted", "221 bye", Accepted, false, false},
		{"accepted_quit_failure", "250 accepted", "drop", Accepted, false, true},
		{"transient", "451 unavailable", "221 bye", TransientNotAccepted, true, false},
		{"permanent", "550 rejected", "221 bye", PermanentNotAccepted, true, false},
		{"lost_final", "drop", "221 bye", Indeterminate, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port, done := scriptedRelay(t, tc.final, tc.quit)
			r := Send(context.Background(), Config{Host: "127.0.0.1", Port: port, Security: "none", Timeout: 2 * time.Second}, Envelope{From: "a@example.test", To: "b@example.test"}, []byte("Subject: test\r\n\r\nbody"))
			if r.Outcome != tc.outcome || (r.Err != nil) != tc.hasErr || (r.QuitErr != nil) != tc.hasQuit {
				t.Fatalf("unexpected result: %#v", r)
			}
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("relay not cleaned up")
			}
		})
	}
}
func TestCancellationAndDeadline(t *testing.T) {
	for _, cancelEarly := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelEarly), func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			done := make(chan struct{})
			go func() {
				defer close(done)
				c, e := ln.Accept()
				if e == nil {
					defer c.Close()
					_, _ = bufio.NewReader(c).ReadByte()
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			if cancelEarly {
				cancel()
			}
			start := time.Now()
			r := Send(ctx, Config{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "none", Timeout: time.Second}, Envelope{}, nil)
			if r.Err == nil || r.Outcome != Indeterminate || time.Since(start) > 2*time.Second {
				t.Fatalf("unexpected result %#v", r)
			}
			if !cancelEarly {
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("connection remains open")
				}
			}
		})
	}
}
func TestRejectedClassification(t *testing.T) {
	if rejected(fmt.Errorf("not a reply")) != Indeterminate {
		t.Fatal("unknown failure must remain indeterminate")
	}
}

func TestGreetingRejection(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		want        Outcome
	}{
		{"transient", "421 service unavailable\r\n", TransientNotAccepted},
		{"permanent", "554 service rejected\r\n", PermanentNotAccepted},
		{"unexpected", "200 unexpected greeting\r\n", Indeterminate},
		{"malformed", "not an SMTP reply\r\n", Indeterminate},
		{"lost", "", Indeterminate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			done := make(chan error, 1)
			go func() {
				c, err := ln.Accept()
				if err != nil {
					done <- err
					return
				}
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				if tc.reply == "" {
					done <- nil
					return
				}
				if _, err := io.WriteString(c, tc.reply); err != nil {
					done <- err
					return
				}
				var b [1]byte
				if n, err := c.Read(b[:]); n != 0 || err != io.EOF {
					done <- fmt.Errorf("rejected greeting must close without commands: bytes=%d err=%v", n, err)
					return
				}
				done <- nil
			}()
			r := Send(context.Background(), Config{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "none", Timeout: time.Second}, Envelope{}, nil)
			if r.Outcome != tc.want || r.Err == nil || r.QuitErr != nil {
				t.Fatalf("unexpected greeting result: %#v", r)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("greeting relay not cleaned up")
			}
		})
	}
}

func TestRequiresSTARTTLS(t *testing.T) {
	port, done := scriptedRelay(t, "250 accepted", "221 bye")
	result := Send(context.Background(), Config{Host: "127.0.0.1", Port: port, Security: "starttls", Timeout: time.Second}, Envelope{}, nil)
	if result.Err == nil || result.Outcome != Indeterminate {
		t.Fatalf("STARTTLS downgrade accepted: %#v", result)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("relay not closed")
	}
}
func TestRejectsUnknownSecurityMode(t *testing.T) {
	result := Send(context.Background(), Config{Host: "127.0.0.1", Port: 1, Security: "invalid", Timeout: time.Second}, Envelope{}, nil)
	if result.Err == nil || result.Outcome != Indeterminate {
		t.Fatalf("invalid mode accepted: %#v", result)
	}
}

// A TLS endpoint with a test CA must not be trusted by the default transport.
func TestTLSRejectsUntrustedCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	address := srv.Listener.Addr().(*net.TCPAddr)
	result := Send(context.Background(), Config{Host: "127.0.0.1", Port: address.Port, Security: "tls", Timeout: time.Second}, Envelope{}, nil)
	if result.Err == nil || result.Outcome != Indeterminate {
		t.Fatalf("untrusted server accepted: %#v", result)
	}
}

// Refuse invalid authentication before even attempting a network connection.
func TestAuthenticationConfigurationFailsBeforeDial(t *testing.T) {
	for _, cfg := range []Config{
		{Host: "127.0.0.1", Port: 1, Security: "tls", Username: "u", Timeout: time.Second},
		{Host: "127.0.0.1", Port: 1, Security: "starttls", Password: "p", Timeout: time.Second},
		{Host: "127.0.0.1", Port: 1, Security: "none", Username: "u", Password: "p", Timeout: time.Second},
	} {
		r := Send(context.Background(), cfg, Envelope{}, nil)
		if r.Err == nil || strings.Contains(r.Err.Error(), "connect") {
			t.Fatalf("configuration reached network: %#v", r)
		}
	}
}

func TestCancelDuringDATAOrQUIT(t *testing.T) {
	for _, phase := range []string{"DATA", "QUIT"} {
		t.Run(phase, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			reached := make(chan struct{})
			done := make(chan struct{})
			go func() {
				defer close(done)
				c, e := ln.Accept()
				if e != nil {
					return
				}
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				r := bufio.NewReader(c)
				_, _ = fmt.Fprint(c, "220 relay\r\n")
				for {
					line, e := r.ReadString('\n')
					if e != nil {
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"):
						_, _ = fmt.Fprint(c, "250 relay\r\n")
					case strings.HasPrefix(line, "MAIL"), strings.HasPrefix(line, "RCPT"):
						_, _ = fmt.Fprint(c, "250 ok\r\n")
					case strings.HasPrefix(line, "DATA"):
						_, _ = fmt.Fprint(c, "354 send\r\n")
						for {
							v, e := r.ReadString('\n')
							if e != nil {
								return
							}
							if v == ".\r\n" {
								break
							}
						}
						if phase == "DATA" {
							close(reached)
							_, _ = r.ReadByte()
							return
						}
						_, _ = fmt.Fprint(c, "250 accepted\r\n")
					case strings.HasPrefix(line, "QUIT"):
						close(reached)
						_, _ = r.ReadByte()
						return
					}
				}
			}()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			out := make(chan Result, 1)
			go func() {
				out <- Send(ctx, Config{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "none", Timeout: 2 * time.Second}, Envelope{From: "a@example.test", To: "b@example.test"}, []byte("body"))
			}()
			select {
			case <-reached:
			case <-time.After(time.Second):
				t.Fatal("phase not reached")
			}
			cancel()
			select {
			case result := <-out:
				if phase == "DATA" && (result.Outcome != Indeterminate || result.Err == nil) {
					t.Fatalf("DATA result %#v", result)
				}
				if phase == "QUIT" && (result.Outcome != Accepted || result.QuitErr == nil) {
					t.Fatalf("QUIT result %#v", result)
				}
			case <-time.After(time.Second):
				t.Fatal("cancellation did not join")
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("connection not closed")
			}
		})
	}
}

func TestSingleAttemptDoesNotRetry(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	tcp := listener.(*net.TCPListener)
	done := make(chan int, 1)
	go func() {
		count := 0
		_ = tcp.SetDeadline(time.Now().Add(time.Second))
		for {
			c, e := tcp.Accept()
			if e != nil {
				done <- count
				return
			}
			count++
			_ = c.SetDeadline(time.Now().Add(time.Second))
			r := bufio.NewReader(c)
			_, _ = fmt.Fprint(c, "220 relay\r\n")
			for {
				line, e := r.ReadString('\n')
				if e != nil {
					break
				}
				switch {
				case strings.HasPrefix(line, "EHLO"):
					_, _ = fmt.Fprint(c, "250 relay\r\n")
				case strings.HasPrefix(line, "MAIL"):
					_, _ = fmt.Fprint(c, "451 later\r\n")
				}
			}
			_ = c.Close()
		}
	}()
	r := Send(context.Background(), Config{Host: "127.0.0.1", Port: tcp.Addr().(*net.TCPAddr).Port, Security: "none", Timeout: time.Second}, Envelope{From: "a@example.test", To: "b@example.test"}, nil)
	if r.Outcome != TransientNotAccepted {
		t.Fatalf("unexpected outcome %#v", r)
	}
	select {
	case count := <-done:
		if count != 1 {
			t.Fatalf("got %d attempts, want one", count)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("relay did not exit")
	}
}

// Hold the greeting after a real TCP connection. A later competing timeout must
// not mask failure to enforce the earlier caller/configured deadline.
func TestEarlierCallerOrConfiguredDeadline(t *testing.T) {
	for _, tc := range []struct {
		name               string
		caller, configured time.Duration
	}{
		{"caller_earlier", 75 * time.Millisecond, 5 * time.Second},
		{"configured_earlier", 5 * time.Second, 75 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			accepted, closed := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(closed)
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				close(accepted)
				_ = conn.SetReadDeadline(time.Now().Add(6 * time.Second))
				_, _ = conn.Read(make([]byte, 1))
			}()
			ctx, cancel := context.WithTimeout(context.Background(), tc.caller)
			defer cancel()
			started := time.Now()
			result := Send(ctx, Config{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Security: "none", Timeout: tc.configured}, Envelope{}, nil)
			if result.Err == nil || result.Outcome != Indeterminate {
				t.Fatalf("unexpected result: %#v", result)
			}
			if time.Since(started) >= time.Second {
				t.Fatal("attempt used the later deadline")
			}
			select {
			case <-accepted:
			default:
				t.Fatal("test did not establish a connection")
			}
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("attempt left the connection open")
			}
		})
	}
}
