package top

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func kinfo(pid, ppid int, uid uint32, name string) unix.KinfoProc {
	var k unix.KinfoProc
	k.Proc.P_pid = int32(pid)
	k.Proc.P_starttime.Sec = int64(pid)
	copy(k.Proc.P_comm[:], name)
	k.Eproc.Ppid = int32(ppid)
	k.Eproc.Ucred.Uid = uid
	return k
}

// fakePS makes the reader's ps print the given lines.
func fakePS(t *testing.T, r *darwinReader, lines ...string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ps.txt")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.ps = func() *exec.Cmd { return exec.Command("/bin/cat", path) }
}

func TestDarwinSystemTotals(t *testing.T) {
	r := newTestDarwinReader(t)
	snap := readSnapshot(t, r)
	got := snap.Totals
	if len(snap.Failures) != 0 {
		t.Errorf("Failures = %v", snap.Failures)
	}
	cores, err := unix.SysctlUint32("hw.logicalcpu")
	if err != nil {
		t.Fatal(err)
	}
	if got.Cores != int(cores) {
		t.Errorf("Cores = %d, want %d", got.Cores, cores)
	}
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		t.Fatal(err)
	}
	if got.MemoryTotal == nil || *got.MemoryTotal != total {
		t.Fatalf("MemoryTotal = %v, want %d", got.MemoryTotal, total)
	}
	if got.MemoryUsed == nil || *got.MemoryUsed == 0 || *got.MemoryUsed > total {
		t.Errorf("MemoryUsed = %v, want part of %d", got.MemoryUsed, total)
	}
	if got.Swap == nil {
		t.Error("Swap is missing")
	}
	if got.Pressure == nil || !slices.Contains([]Pressure{pressureNormal, pressureWarning, pressureCritical}, *got.Pressure) {
		t.Errorf("Pressure = %v", got.Pressure)
	}
	if got.CPU == nil {
		t.Fatal("CPU is missing")
	}
	waitFor(t, "the CPU ticks to move", func() bool {
		next := readSnapshot(t, r).Totals.CPU
		return next != nil && *next != *got.CPU
	})
}

// fakeTotals answers every system call behind the totals with known values.
func fakeTotals(t *testing.T, r *darwinReader) {
	t.Helper()
	r.hostStatistics = func(_ uint32, flavor int32, out, count unsafe.Pointer) int32 {
		if flavor != 3 || *(*uint32)(count) != 4 {
			t.Errorf("host_statistics flavor %d, count %d", flavor, *(*uint32)(count))
		}
		// user, system, idle, nice; the busy sum passes the uint32 limit.
		*(*[4]uint32)(out) = [4]uint32{math.MaxUint32, 3, 70, 5}
		return 0
	}
	r.hostStatistics64 = func(_ uint32, flavor int32, out, count unsafe.Pointer) int32 {
		if flavor != 4 || *(*uint32)(count) != 38 {
			t.Errorf("host_statistics64 flavor %d, count %d", flavor, *(*uint32)(count))
		}
		// Offsets in natural_t of vm_statistics64.
		vm := (*[38]uint32)(out)
		vm[3] = 20   // wire
		vm[22] = 10  // purgeable
		vm[32] = 5   // compressor
		vm[34] = 999 // external
		vm[35] = 100 // internal
		return 0
	}
	r.sysctlRaw = func(name string, _ ...int) ([]byte, error) {
		le := binary.NativeEndian
		switch name {
		case "hw.logicalcpu":
			return le.AppendUint32(nil, 12), nil
		case "hw.memsize":
			return le.AppendUint64(nil, 1<<34), nil
		case "vm.swapusage":
			b := make([]byte, 32)
			le.PutUint64(b[16:], 4096)
			return b, nil
		case "kern.memorystatus_vm_pressure_level":
			return le.AppendUint32(nil, 4), nil
		}
		return nil, errors.New("unknown sysctl")
	}
}

func TestDarwinSystemTotalsValues(t *testing.T) {
	r := newTestDarwinReader(t)
	fakeTotals(t, r)
	got := readSnapshot(t, r).Totals

	if got.Cores != 12 {
		t.Errorf("Cores = %d", got.Cores)
	}
	if want := (CPUTicks{Busy: 7, Idle: 70}); got.CPU == nil || *got.CPU != want {
		t.Errorf("CPU = %v, want %v", got.CPU, want)
	}
	if got.MemoryTotal == nil || *got.MemoryTotal != 1<<34 {
		t.Errorf("MemoryTotal = %v", got.MemoryTotal)
	}
	if want := uint64(100-10+20+5) * uint64(os.Getpagesize()); got.MemoryUsed == nil || *got.MemoryUsed != want {
		t.Errorf("MemoryUsed = %v, want %d", got.MemoryUsed, want)
	}
	if got.Swap == nil || *got.Swap != 4096 {
		t.Errorf("Swap = %v", got.Swap)
	}
	if got.Pressure == nil || *got.Pressure != pressureCritical {
		t.Errorf("Pressure = %v", got.Pressure)
	}
}

func TestDarwinSystemFailedTotal(t *testing.T) {
	failedCall := func(uint32, int32, unsafe.Pointer, unsafe.Pointer) int32 { return 5 }
	brokenSysctl := func(broken string, reply []byte, err error) func(*darwinReader) {
		return func(r *darwinReader) {
			real := r.sysctlRaw
			r.sysctlRaw = func(name string, args ...int) ([]byte, error) {
				if name == broken {
					return reply, err
				}
				return real(name, args...)
			}
		}
	}
	noSysctl := errors.New("no sysctl")
	tests := []struct {
		name    string
		fail    func(*darwinReader)
		missing func(Totals) bool
	}{
		{"cpu", func(r *darwinReader) { r.hostStatistics = failedCall }, func(t Totals) bool { return t.CPU == nil }},
		{"memory used", func(r *darwinReader) { r.hostStatistics64 = failedCall }, func(t Totals) bool { return t.MemoryUsed == nil }},
		{"cores", brokenSysctl("hw.logicalcpu", nil, noSysctl), func(t Totals) bool { return t.Cores == 0 }},
		{"memory total", brokenSysctl("hw.memsize", nil, noSysctl), func(t Totals) bool { return t.MemoryTotal == nil }},
		{"swap", brokenSysctl("vm.swapusage", nil, noSysctl), func(t Totals) bool { return t.Swap == nil }},
		{"short swap", brokenSysctl("vm.swapusage", make([]byte, 16), nil), func(t Totals) bool { return t.Swap == nil }},
		{"pressure", brokenSysctl("kern.memorystatus_vm_pressure_level", nil, noSysctl), func(t Totals) bool { return t.Pressure == nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestDarwinReader(t)
			tt.fail(r)
			snap := readSnapshot(t, r)
			if !tt.missing(snap.Totals) {
				t.Errorf("the failed total is set: %+v", snap.Totals)
			}
			if len(snap.Failures) != 1 {
				t.Errorf("Failures = %v, want one", snap.Failures)
			}
			set := 0
			for _, ok := range []bool{
				snap.Totals.Cores != 0, snap.Totals.CPU != nil, snap.Totals.MemoryTotal != nil,
				snap.Totals.MemoryUsed != nil, snap.Totals.Swap != nil, snap.Totals.Pressure != nil,
			} {
				if ok {
					set++
				}
			}
			if set != 5 {
				t.Errorf("%d totals are set, want the other 5: %+v", set, snap.Totals)
			}
			if _, ok := findPID(snap, os.Getpid()); !ok {
				t.Error("the processes are missing")
			}
		})
	}
}

func TestDarwinSystemMissingSymbol(t *testing.T) {
	for _, name := range []string{"mach_host_self", "host_statistics", "host_statistics64"} {
		t.Run(name, func(t *testing.T) {
			_, err := newDarwinReader(libSystemSymbol(t, name))
			if err == nil || !strings.Contains(err.Error(), "missing symbol "+name+":") {
				t.Errorf("error = %v, want one that names %s", err, name)
			}
		})
	}
}

func TestDarwinSystemLaunchd(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("launchd is yours when the test runs as root")
	}
	snap := readSnapshot(t, newTestDarwinReader(t))
	p, ok := findPID(snap, 1)
	if !ok {
		t.Fatal("launchd is not in the snapshot")
	}
	if p.Yours || p.UID != 0 || p.PPID != 0 || p.ID.Start == 0 {
		t.Errorf("unexpected identity: %+v", p)
	}
	if p.Name != "launchd" || p.Path != "/sbin/launchd" || !strings.HasPrefix(p.Command, "/sbin/launchd") {
		t.Errorf("Name = %q, Path = %q, Command = %q", p.Name, p.Path, p.Command)
	}
	if p.CPUTime <= 0 || p.Memory == 0 {
		t.Errorf("CPUTime = %v, Memory = %d", p.CPUTime, p.Memory)
	}
	if p.Args != nil || p.Cwd != "" || p.ResponsiblePID != 0 {
		t.Errorf("a system process has your details: %+v", p)
	}
	for _, p := range snap.Processes {
		if p.ID.PID == 0 || p.Yours != (p.UID == uint32(os.Geteuid())) {
			t.Errorf("unexpected process: %+v", p)
		}
	}
}

func TestDarwinSystemPSValues(t *testing.T) {
	r := newTestDarwinReader(t)
	other := r.euid + 1
	r.list = func() ([]unix.KinfoProc, error) {
		return []unix.KinfoProc{
			kinfo(0, 0, other, "kernel_task"),
			kinfo(10, 1, other, "short"),
			kinfo(11, 10, other, "hours"),
			kinfo(12, 1, other, "not-in-ps"),
		}, nil
	}
	long := "/opt/x y/tool  --flag " + strings.Repeat("a", 8000)
	fakePS(t, r,
		"    0     0   0:01.00     16 kernel_task",
		"   10   501 124:47.95  19872 "+long,
		"   11     0 1:02:03.50      3 /usr/libexec/thing (System)",
		"   13     0   0:00.01      1 /not/in/the/list",
	)
	snap := readSnapshot(t, r)

	if len(snap.Processes) != 2 {
		t.Fatalf("Processes = %+v, want pids 10 and 11", snap.Processes)
	}
	p, _ := findPID(snap, 10)
	if p.ID != (Identity{PID: 10, Start: 10_000_000}) || p.PPID != 1 || p.UID != other || p.Name != "short" {
		t.Errorf("identity, parent, user or name is not from the process list: %+v", p)
	}
	if want := 124*time.Minute + 47950*time.Millisecond; p.CPUTime != want {
		t.Errorf("CPUTime = %v, want %v", p.CPUTime, want)
	}
	if p.Memory != 19872*1024 || p.Command != long {
		t.Errorf("Memory = %d, Command = %.60q (%d bytes)", p.Memory, p.Command, len(p.Command))
	}
	p, _ = findPID(snap, 11)
	if want := time.Hour + 2*time.Minute + 3500*time.Millisecond; p.CPUTime != want {
		t.Errorf("CPUTime = %v, want %v", p.CPUTime, want)
	}
	if p.Command != "/usr/libexec/thing (System)" {
		t.Errorf("Command = %q", p.Command)
	}
}

func TestDarwinSystemRunsPSOnce(t *testing.T) {
	r := newTestDarwinReader(t)
	command := r.ps
	var started []*exec.Cmd
	r.ps = func() *exec.Cmd {
		cmd := command()
		started = append(started, cmd)
		return cmd
	}
	list := r.list
	// The list is made to hold the reader's own ps, which has exited by now.
	r.list = func() ([]unix.KinfoProc, error) {
		all, err := list()
		return append(all, kinfo(started[len(started)-1].Process.Pid, os.Getpid(), r.euid+1, "ps")), err
	}
	snap := readSnapshot(t, r)

	if len(started) != 1 {
		t.Fatalf("ps ran %d times, want once", len(started))
	}
	want := []string{"/bin/ps", "-ww", "-axo", "pid=,uid=,time=,rss=,command="}
	if !slices.Equal(started[0].Args, want) {
		t.Errorf("ps ran as %q, want %q", started[0].Args, want)
	}
	if p, ok := findPID(snap, started[0].Process.Pid); ok {
		t.Errorf("the reader's ps is in the snapshot: %+v", p)
	}
}

func TestDarwinSystemPathCache(t *testing.T) {
	r := newTestDarwinReader(t)
	name := "first"
	r.list = func() ([]unix.KinfoProc, error) {
		return []unix.KinfoProc{kinfo(10, 1, r.euid+1, name)}, nil
	}
	fakePS(t, r, "10 0 0:00.00 1 cmd")
	reads := 0
	r.pidpath = func(_ int32, buf unsafe.Pointer, _ uint32) int32 {
		reads++
		*(*byte)(buf) = byte('0' + reads)
		return 1
	}
	for _, want := range []struct{ name, path string }{{"first", "1"}, {"first", "1"}, {"second", "2"}} {
		name = want.name
		if p := readPID(t, r, 10); p.Path != want.path {
			t.Errorf("Path of %s = %q, want %q", name, p.Path, want.path)
		}
	}
}

func TestDarwinSystemPSFails(t *testing.T) {
	for _, command := range []string{"/usr/bin/false", "/no/such/ps"} {
		t.Run(command, func(t *testing.T) {
			r := newTestDarwinReader(t)
			r.ps = func() *exec.Cmd { return exec.Command(command) }
			snap := readSnapshot(t, r)
			if len(snap.Failures) != 1 || !strings.HasPrefix(snap.Failures[0].Error(), "ps: ") {
				t.Errorf("Failures = %v, want the ps error", snap.Failures)
			}
			if _, ok := findPID(snap, os.Getpid()); !ok {
				t.Error("your processes are missing")
			}
			for _, p := range snap.Processes {
				if !p.Yours {
					t.Errorf("a system process without ps: %+v", p)
				}
			}
			if snap.Totals.MemoryUsed == nil {
				t.Error("the totals are missing")
			}
		})
	}
}
