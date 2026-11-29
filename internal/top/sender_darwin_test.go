package top

import (
	"errors"
	"math"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func newTestDarwinSender(t *testing.T) *darwinSender {
	t.Helper()
	lookup, err := openCoreServices()
	if err != nil {
		t.Fatalf("openCoreServices: %v", err)
	}
	s, err := newDarwinSender(lookup)
	if err != nil {
		t.Fatalf("newDarwinSender: %v", err)
	}
	return s
}

func startSleep(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("/bin/sleep", "60")
	startChild(t, cmd)
	return cmd
}

func assertRunning(t *testing.T, pid int) {
	t.Helper()
	var status syscall.WaitStatus
	got, err := syscall.Wait4(pid, &status, syscall.WNOHANG, nil)
	if got != 0 || err != nil {
		t.Errorf("child %d is not running: wait4 = %d, %v", pid, got, err)
	}
}

func TestDarwinSenderSignal(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		t.Run(sig.String(), func(t *testing.T) {
			cmd := startSleep(t)
			if err := newTestDarwinSender(t).Signal(cmd.Process.Pid, sig); err != nil {
				t.Fatalf("Signal: %v", err)
			}

			exited := make(chan struct{})
			go func() {
				defer close(exited)
				_ = cmd.Wait()
			}()
			select {
			case <-exited:
			case <-time.After(darwinWait):
				t.Fatal("the child did not exit")
			}
			status := cmd.ProcessState.Sys().(syscall.WaitStatus)
			if !status.Signaled() || status.Signal() != sig {
				t.Errorf("child ended with %v, want signal %v", cmd.ProcessState, sig)
			}
		})
	}
}

func TestDarwinSenderSignalErrors(t *testing.T) {
	s := newTestDarwinSender(t)

	gone := exec.Command("/usr/bin/true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	if err := s.Signal(gone.Process.Pid, syscall.SIGTERM); !errors.Is(err, ErrProcessGone) {
		t.Errorf("Signal to a dead process = %v, want ErrProcessGone", err)
	}

	cmd := startSleep(t)
	if err := s.Signal(cmd.Process.Pid, syscall.Signal(1000)); err != syscall.EINVAL {
		t.Errorf("Signal with a bad number = %v, want EINVAL", err)
	}
	assertRunning(t, cmd.Process.Pid)
}

// Signal 0 delivers nothing, so a missing guard cannot hurt any process.
func TestDarwinSenderRefusesGroupPIDs(t *testing.T) {
	s := newTestDarwinSender(t)
	s.createDesc = func(uint32, unsafe.Pointer, int, *aeDesc) int16 {
		t.Error("Quit built an event")
		return -1
	}
	for _, pid := range []int{1, 0, -1, math.MaxInt32 + 1} {
		if err := s.Signal(pid, 0); err == nil || errors.Is(err, ErrProcessGone) {
			t.Errorf("Signal(%d) = %v, want a refusal", pid, err)
		}
		if _, err := s.Quit(pid); err == nil {
			t.Errorf("Quit(%d) returned no error", pid)
		}
	}
}

func TestDarwinSenderQuitNotAnApp(t *testing.T) {
	cmd := startSleep(t)
	reply, err := newTestDarwinSender(t).Quit(cmd.Process.Pid)
	if reply != QuitNotAnApp || err != nil {
		t.Errorf("Quit = %d, %v, want %d", reply, err, QuitNotAnApp)
	}
	assertRunning(t, cmd.Process.Pid)
}

func TestDarwinSenderQuitConcurrent(t *testing.T) {
	s := newTestDarwinSender(t)
	var wg sync.WaitGroup
	for range 8 {
		cmd := startSleep(t)
		wg.Go(func() {
			if reply, err := s.Quit(cmd.Process.Pid); reply != QuitNotAnApp || err != nil {
				t.Errorf("Quit = %d, %v, want %d", reply, err, QuitNotAnApp)
			}
		})
	}
	wg.Wait()
}

// A real app is needed for these replies, so the event calls are faked.
func TestDarwinSenderQuitReply(t *testing.T) {
	const noParam = -1701
	tests := []struct {
		name                           string
		targetErr, eventErr, paramErr  int16
		send, errn                     int32
		wantReply, wantSends, disposed int
		wantErr                        bool
	}{
		{name: "accepted", wantReply: QuitAccepted, wantSends: 1, disposed: 3},
		{name: "refused", errn: QuitRefused, wantReply: QuitRefused, wantSends: 1, disposed: 3},
		{name: "reply without errn", errn: QuitRefused, paramErr: noParam, wantReply: QuitAccepted, wantSends: 1, disposed: 3},
		{name: "send status wins", send: QuitNoAnswer, errn: QuitRefused, wantReply: QuitNoAnswer, wantSends: 1, disposed: 3},
		{name: "no target", targetErr: -50, wantErr: true},
		{name: "no event", eventErr: -50, wantErr: true, disposed: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sends, disposed int
			s := &darwinSender{
				createDesc: func(typ uint32, data unsafe.Pointer, size int, _ *aeDesc) int16 {
					if typ != fourCC("kpid") || *(*int32)(data) != 42 || size != 4 {
						t.Errorf("target: type %#x, size %d", typ, size)
					}
					return tt.targetErr
				},
				createEvent: func(class, id uint32, _ *aeDesc, returnID int16, txn int32, _ *aeDesc) int16 {
					if class != fourCC("aevt") || id != fourCC("quit") || returnID != -1 || txn != 0 {
						t.Errorf("event: %#x %#x %d %d", class, id, returnID, txn)
					}
					return tt.eventErr
				},
				send: func(_, _ *aeDesc, mode int32, ticks int) int32 {
					sends++
					if mode != 0x20003 || ticks != 300 {
						t.Errorf("send: mode %#x, ticks %d", mode, ticks)
					}
					return tt.send
				},
				getParam: func(_ *aeDesc, key, want uint32, _ *uint32, buf unsafe.Pointer, _ int, _ *int) int16 {
					if key != fourCC("errn") || want != fourCC("long") {
						t.Errorf("param: key %#x, type %#x", key, want)
					}
					*(*int32)(buf) = tt.errn
					return tt.paramErr
				},
				dispose: func(*aeDesc) int16 { disposed++; return 0 },
			}

			reply, err := s.Quit(42)
			if reply != tt.wantReply || (err != nil) != tt.wantErr {
				t.Errorf("Quit = %d, %v, want %d, error %v", reply, err, tt.wantReply, tt.wantErr)
			}
			if sends != tt.wantSends || disposed != tt.disposed {
				t.Errorf("sends = %d, disposed = %d, want %d and %d", sends, disposed, tt.wantSends, tt.disposed)
			}
		})
	}
}

func TestDarwinSenderLayout(t *testing.T) {
	if got := unsafe.Sizeof(aeDesc{}); got != 12 {
		t.Errorf("aeDesc is %d bytes, want 12", got)
	}
	if got := fourCC("aevt"); got != 0x61657674 {
		t.Errorf("fourCC = %#x", got)
	}
}

func TestDarwinSenderMissingSymbol(t *testing.T) {
	lookup, err := openCoreServices()
	if err != nil {
		t.Fatalf("openCoreServices: %v", err)
	}
	for _, name := range []string{
		"AECreateDesc", "AECreateAppleEvent", "AESendMessage", "AEGetParamPtr", "AEDisposeDesc",
	} {
		_, err := newDarwinSender(func(symbol string) (uintptr, error) {
			if symbol == name {
				return 0, errors.New("symbol not found")
			}
			return lookup(symbol)
		})
		if err == nil {
			t.Errorf("newDarwinSender without %s returned no error", name)
		}
	}
}
