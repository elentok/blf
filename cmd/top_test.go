package cmd

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/elentok/blf/internal/top"
)

func TestTopRefuses(t *testing.T) {
	tests := []struct {
		name string
		goos string
		euid int
		want string
	}{
		{"linux", "linux", 501, "blf top works on macOS only\n"},
		{"linux as root checks the platform first", "linux", 0, "blf top works on macOS only\n"},
		{"root", "darwin", 0, "run blf top without sudo\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stderr := &strings.Builder{}
			// userHomeDir stays nil: a refusal must come before anything is built.
			err := topForOS(deps{stderr: stderr}, tt.goos, tt.euid, func(top.Config) error {
				t.Fatal("run must not be called")
				return nil
			})
			if err == nil || err.Error() != "" {
				t.Fatalf("err = %#v, want an error with an empty message", err)
			}
			if got := stderr.String(); got != tt.want {
				t.Fatalf("stderr = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTopRunsModel(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the reader and sender are built on macOS only")
	}
	stderr := &strings.Builder{}
	d := deps{stderr: stderr, userHomeDir: func() (string, error) { return "/Users/test", nil }}
	var got top.Config
	err := topForOS(d, "darwin", 501, func(cfg top.Config) error {
		got = cfg
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Home != "/Users/test" || got.SelfPID != os.Getpid() || got.Reader == nil || got.Sender == nil {
		t.Fatalf("config = %+v", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
}
