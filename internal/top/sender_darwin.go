package top

import (
	"errors"
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	// Wait for the reply, and never prompt for consent.
	quitSendMode = 0x3 | 0x20000
	quitTimeout  = 5 * 60 // ticks of 1/60 s
)

// aeDesc is AEDesc and AppleEvent. The system header packs it to 2 bytes, so
// the handle is not an 8 byte field.
type aeDesc struct {
	typ    uint32
	handle [2]uint32
}

type darwinSender struct {
	createDesc  func(typ uint32, data unsafe.Pointer, size int, out *aeDesc) int16
	createEvent func(class, id uint32, target *aeDesc, returnID int16, txn int32, out *aeDesc) int16
	send        func(event, reply *aeDesc, mode int32, timeoutTicks int) int32
	getParam    func(event *aeDesc, key, want uint32, got *uint32, buf unsafe.Pointer, max int, size *int) int16
	dispose     func(d *aeDesc) int16
}

func openCoreServices() (symbolLookup, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("quit sender: %w", err)
	}
	return func(name string) (uintptr, error) { return purego.Dlsym(lib, name) }, nil
}

// NewSender returns the macOS quit sender.
func NewSender() (Sender, error) {
	lookup, err := openCoreServices()
	if err != nil {
		return nil, err
	}
	s, err := newDarwinSender(lookup)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func newDarwinSender(lookup symbolLookup) (*darwinSender, error) {
	s := &darwinSender{}
	symbols := []struct {
		name string
		fn   any
	}{
		{"AECreateDesc", &s.createDesc},
		{"AECreateAppleEvent", &s.createEvent},
		{"AESendMessage", &s.send},
		{"AEGetParamPtr", &s.getParam},
		{"AEDisposeDesc", &s.dispose},
	}
	// Each symbol is looked up first: registering a missing one panics.
	for _, sym := range symbols {
		addr, err := lookup(sym.name)
		if err != nil {
			return nil, fmt.Errorf("quit sender: missing symbol %s: %w", sym.name, err)
		}
		purego.RegisterFunc(sym.fn, addr)
	}
	return s, nil
}

// checkPID refuses the pids that kill treats as groups. A pid above the pid_t
// range would be cut down to some other pid.
func checkPID(pid int) error {
	if pid <= 1 || pid > math.MaxInt32 {
		return fmt.Errorf("quit sender: refusing pid %d", pid)
	}
	return nil
}

func (*darwinSender) Signal(pid int, sig syscall.Signal) error {
	if err := checkPID(pid); err != nil {
		return err
	}
	err := syscall.Kill(pid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return ErrProcessGone
	}
	return err
}

// Quit sends the quit Apple event and blocks until the reply or the timeout. It
// does not check permission first: that check refuses a quit that would work.
func (s *darwinSender) Quit(pid int) (int, error) {
	if err := checkPID(pid); err != nil {
		return 0, err
	}
	var target, event, reply aeDesc
	target32 := int32(pid)
	if status := s.createDesc(fourCC("kpid"), unsafe.Pointer(&target32), int(unsafe.Sizeof(target32)), &target); status != 0 {
		return 0, fmt.Errorf("quit sender: AECreateDesc failed (%d)", status)
	}
	defer s.dispose(&target)
	if status := s.createEvent(fourCC("aevt"), fourCC("quit"), &target, -1, 0, &event); status != 0 {
		return 0, fmt.Errorf("quit sender: AECreateAppleEvent failed (%d)", status)
	}
	defer s.dispose(&event)

	defer s.dispose(&reply)
	if status := s.send(&event, &reply, quitSendMode, quitTimeout); status != 0 {
		return int(status), nil
	}
	var errn int32
	var gotType uint32
	var size int
	if s.getParam(&reply, fourCC("errn"), fourCC("long"), &gotType, unsafe.Pointer(&errn), int(unsafe.Sizeof(errn)), &size) != 0 {
		return QuitAccepted, nil
	}
	return int(errn), nil
}

// fourCC packs a four character Apple code.
func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}
