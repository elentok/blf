package top

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// The constants and struct layouts below come from the macOS headers and XNU;
// see docs/research/top-process-data.md on branch research/top-process-data.
const (
	rusageInfoV0      = 0
	kernProcArgs2     = 49
	pidPathSize       = 4096
	pidVnodePathInfo  = 9
	vnodePathInfoSize = 2352
	cwdOffset         = 152
	pathMax           = 1024
	statZombie        = 5
)

type rusageV0 struct {
	UUID             [16]byte
	User             uint64 // Mach ticks
	System           uint64 // Mach ticks
	PkgIdleWakeups   uint64
	InterruptWakeups uint64
	Pageins          uint64
	Wired            uint64
	Resident         uint64
	Footprint        uint64
	StartAbstime     uint64
	ExitAbstime      uint64
}

// staticKey holds the short name too: a process that replaced its program keeps
// its identity and must be read again. It holds yours because a process that
// changes user without a new program has details only while it is yours.
type staticKey struct {
	id    Identity
	name  string
	yours bool
}

// staticInfo is what does not change while a process runs one program.
type staticInfo struct {
	path        string
	args        []string
	responsible int
}

type darwinReader struct {
	euid         uint32
	numer, denom uint64 // Mach ticks to nanoseconds
	host         uint32 // Mach port of this Mac
	cache        map[staticKey]staticInfo
	argBuf       []byte

	list             func() ([]unix.KinfoProc, error)
	ps               func() *exec.Cmd
	sysctlRaw        func(name string, args ...int) ([]byte, error)
	rusage           func(pid, flavor int32, buf unsafe.Pointer) int32
	pidpath          func(pid int32, buf unsafe.Pointer, size uint32) int32
	pidinfo          func(pid, flavor int32, arg uint64, buf unsafe.Pointer, size int32) int32
	sysctl           func(mib unsafe.Pointer, miblen uint32, old, oldlen, new unsafe.Pointer, newlen uintptr) int32
	hostStatistics   func(host uint32, flavor int32, out, count unsafe.Pointer) int32
	hostStatistics64 func(host uint32, flavor int32, out, count unsafe.Pointer) int32
	responsible      func(pid int32) int32 // nil if this macOS lacks the symbol
}

type symbolLookup func(name string) (uintptr, error)

func openLibSystem() (symbolLookup, error) {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("process reader: %w", err)
	}
	return func(name string) (uintptr, error) { return purego.Dlsym(lib, name) }, nil
}

// NewReader returns the macOS process reader.
func NewReader() (Reader, error) {
	lookup, err := openLibSystem()
	if err != nil {
		return nil, err
	}
	r, err := newDarwinReader(lookup)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func newDarwinReader(lookup symbolLookup) (*darwinReader, error) {
	r := &darwinReader{
		euid:      uint32(os.Geteuid()),
		list:      func() ([]unix.KinfoProc, error) { return unix.SysctlKinfoProcSlice("kern.proc.all") },
		ps:        psCommand,
		sysctlRaw: unix.SysctlRaw,
	}

	var timebase func(info unsafe.Pointer) int32
	var hostSelf func() uint32
	required := []struct {
		name string
		fn   any
	}{
		{"proc_pid_rusage", &r.rusage},
		{"proc_pidpath", &r.pidpath},
		{"proc_pidinfo", &r.pidinfo},
		{"sysctl", &r.sysctl},
		{"mach_timebase_info", &timebase},
		{"mach_host_self", &hostSelf},
		{"host_statistics", &r.hostStatistics},
		{"host_statistics64", &r.hostStatistics64},
	}
	// Each symbol is looked up first: registering a missing one panics.
	for _, s := range required {
		addr, err := lookup(s.name)
		if err != nil {
			return nil, fmt.Errorf("process reader: missing symbol %s: %w", s.name, err)
		}
		purego.RegisterFunc(s.fn, addr)
	}
	// Private symbol, so the reader works without it.
	if addr, err := lookup("responsibility_get_pid_responsible_for_pid"); err == nil {
		purego.RegisterFunc(&r.responsible, addr)
	}

	var info struct{ Numer, Denom uint32 }
	if ret := timebase(unsafe.Pointer(&info)); ret != 0 || info.Denom == 0 {
		return nil, fmt.Errorf("process reader: mach_timebase_info failed (%d)", ret)
	}
	r.numer, r.denom = uint64(info.Numer), uint64(info.Denom)
	// Asked once: every call adds a reference to the port.
	r.host = hostSelf()

	// A smaller buffer than the kernel's limit would cut long argument lists.
	argMax, err := unix.SysctlUint32("kern.argmax")
	if err != nil {
		return nil, fmt.Errorf("process reader: kern.argmax: %w", err)
	}
	r.argBuf = make([]byte, argMax)
	return r, nil
}

func (r *darwinReader) Read() (Snapshot, error) {
	// ps ends before the list is read, so the list never holds it.
	system, psPID, psErr := r.runPS()
	list, err := r.list()
	if err != nil {
		return Snapshot{}, fmt.Errorf("process list: %w", err)
	}

	var snap Snapshot
	snap.Totals, snap.Failures = r.totals()
	if psErr != nil {
		snap.Failures = append(snap.Failures, psErr)
	}
	cache := make(map[staticKey]staticInfo, len(r.cache))
	for i := range list {
		k := &list[i]
		pid := k.Proc.P_pid
		// The pid of the ended ps may already belong to another process.
		if pid == 0 || int(pid) == psPID {
			continue
		}
		p := Process{
			ID:   identity(k),
			PPID: int(k.Eproc.Ppid),
			UID:  k.Eproc.Ucred.Uid,
			Name: unix.ByteSliceToString(k.Proc.P_comm[:]),
		}
		p.Yours = p.UID == r.euid
		if p.Yours {
			var usage rusageV0
			if r.rusage(pid, rusageInfoV0, unsafe.Pointer(&usage)) != 0 {
				continue
			}
			p.CPUTime = time.Duration((usage.User + usage.System) * r.numer / r.denom)
			p.Memory = usage.Footprint
			p.Cwd = r.cwd(pid)
		} else {
			e, ok := system[p.ID.PID]
			if !ok {
				continue
			}
			p.CPUTime, p.Memory, p.Command = e.cpuTime, e.memory, e.command
		}
		key := staticKey{id: p.ID, name: p.Name, yours: p.Yours}
		info, ok := r.cache[key]
		if !ok {
			info = r.readStatic(pid, p.Yours)
		}
		cache[key] = info
		p.Path, p.Args, p.ResponsiblePID = info.path, info.args, info.responsible
		snap.Processes = append(snap.Processes, p)
	}
	r.cache = cache
	return snap, nil
}

// Alive uses none of the reader's state, so it is safe while Read runs.
func (r *darwinReader) Alive(id Identity) bool {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", id.PID)
	return err == nil && identity(k) == id && k.Proc.P_stat != statZombie
}

func identity(k *unix.KinfoProc) Identity {
	start := k.Proc.P_starttime
	return Identity{PID: int(k.Proc.P_pid), Start: start.Sec*1_000_000 + int64(start.Usec)}
}

// readStatic reads only the path of a system process: macOS refuses the rest.
func (r *darwinReader) readStatic(pid int32, yours bool) staticInfo {
	info := staticInfo{path: r.path(pid)}
	if !yours {
		return info
	}
	info.args = r.args(pid)
	if r.responsible != nil {
		info.responsible = max(0, int(r.responsible(pid)))
	}
	return info
}

func (r *darwinReader) path(pid int32) string {
	var buf [pidPathSize]byte
	n := r.pidpath(pid, unsafe.Pointer(&buf), pidPathSize)
	if n <= 0 {
		return ""
	}
	return string(buf[:n])
}

func (r *darwinReader) cwd(pid int32) string {
	var buf [vnodePathInfoSize]byte
	if r.pidinfo(pid, pidVnodePathInfo, 0, unsafe.Pointer(&buf), vnodePathInfoSize) <= 0 {
		return ""
	}
	return unix.ByteSliceToString(buf[cwdOffset : cwdOffset+pathMax])
}

func (r *darwinReader) args(pid int32) []string {
	mib := [3]int32{unix.CTL_KERN, kernProcArgs2, pid}
	size := uintptr(len(r.argBuf))
	if r.sysctl(unsafe.Pointer(&mib), uint32(len(mib)), unsafe.Pointer(&r.argBuf[0]), unsafe.Pointer(&size), nil, 0) != 0 {
		return nil
	}
	return parseProcArgs(r.argBuf[:size])
}

// parseProcArgs reads a KERN_PROCARGS2 buffer: argc, the executable path, NUL
// padding, argc strings, then the environment, which is never returned.
func parseProcArgs(buf []byte) []string {
	if len(buf) < 4 {
		return nil
	}
	argc := int(int32(binary.NativeEndian.Uint32(buf)))
	_, rest, _ := bytes.Cut(buf[4:], []byte{0})
	rest = bytes.TrimLeft(rest, "\x00")
	var args []string
	for len(args) < argc && len(rest) > 0 {
		var arg []byte
		arg, rest, _ = bytes.Cut(rest, []byte{0})
		args = append(args, string(arg))
	}
	return args
}
