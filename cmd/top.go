package cmd

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/elentok/blf/internal/top"
	"github.com/spf13/cobra"
)

func newTopCmd(d deps) *cobra.Command {
	return &cobra.Command{
		Use:   "top",
		Short: "Show what uses your Mac",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return topForOS(d, runtime.GOOS, os.Geteuid(), top.Run)
		},
	}
}

// topForOS takes goos and euid as arguments so that both refusals can be tested
// on any machine.
func topForOS(d deps, goos string, euid int, run func(top.Config) error) error {
	if goos != "darwin" {
		return refuseTop(d, "blf top works on macOS only")
	}
	if euid == 0 {
		return refuseTop(d, "run blf top without sudo")
	}

	home, err := d.userHomeDir()
	if err != nil {
		return fmt.Errorf("top: %w", err)
	}
	reader, err := top.NewReader()
	if err != nil {
		return fmt.Errorf("top: %w", err)
	}
	sender, err := top.NewSender()
	if err != nil {
		return fmt.Errorf("top: %w", err)
	}
	return run(top.Config{Reader: reader, Sender: sender, SelfPID: os.Getpid(), Home: home})
}

// refuseTop prints the line itself and returns an empty error, so main exits 1
// without adding an "Error:" prefix.
func refuseTop(d deps, line string) error {
	fmt.Fprintln(d.stderr, line)
	return errors.New("")
}
