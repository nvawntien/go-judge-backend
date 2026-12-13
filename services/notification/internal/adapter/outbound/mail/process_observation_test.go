package mail

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestSMTPProcessStatusGone(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		gone bool
	}{
		{"present", nil, false},
		{"not_exist", os.ErrNotExist, true},
		{"proc_removed", syscall.ENOENT, true},
		{"process_disappeared_during_read", syscall.ESRCH, true},
		{"permission_denied", syscall.EACCES, false},
		{"operation_not_permitted", syscall.EPERM, false},
		{"io_failure", syscall.EIO, false},
		{"closed_file", os.ErrClosed, false},
		{"matching_text_is_not_evidence", errors.New("no such process"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// os.ReadFile wraps Linux open/read errors with their exact path.
			err := tc.err
			if err != nil {
				err = &os.PathError{Op: "read", Path: "/proc/42/status", Err: err}
			}
			if got := smtpProcessStatusGone(err); got != tc.gone {
				t.Fatalf("process disappearance = %v, want %v", got, tc.gone)
			}
		})
	}
}
