package top

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const darwinWait = 10 * time.Second

func newTestDarwinReader(t *testing.T) *darwinReader {
	t.Helper()
	r, err := newDarwinReader(libSystemSymbol(t))
	if err != nil {
		t.Fatalf("newDarwinReader: %v", err)
	}
	return r
}

// libSystemSymbol returns the real lookup, with the named symbols hidden.
func libSystemSymbol(t *testing.T, missing ...string) func(string) (uintptr, error) {
	t.Helper()
	lookup, err := openLibSystem()
	if err != nil {
		t.Fatalf("openLibSystem: %v", err)
	}
	return func(name string) (uintptr, error) {
		if slices.Contains(missing, name) {
			return 0, errors.New("symbol not found")
		}
		return lookup(name)
	}
}

func readSnapshot(t *testing.T, r Reader) Snapshot {
	t.Helper()
	snap, err := r.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return snap
}

func findPID(snap Snapshot, pid int) (Process, bool) {
	for _, p := range snap.Processes {
		if p.ID.PID == pid {
			return p, true
		}
	}
	return Process{}, false
}

func readPID(t *testing.T, r Reader, pid int) Process {
	t.Helper()
	p, ok := findPID(readSnapshot(t, r), pid)
	if !ok {
		t.Fatalf("pid %d is not in the snapshot", pid)
	}
	return p
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.After(darwinWait)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !done() {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		case <-tick.C:
		}
	}
}

// startChild starts cmd and kills it when the test ends.
func startChild(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %v: %v", cmd.Args, err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
}

// startShell starts a shell script and returns once it has printed its first
// line, so the shell has replaced the forked test binary.
func startShell(t *testing.T, dir, script string) (*exec.Cmd, io.Writer) {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", "echo ready; "+script)
	cmd.Dir = dir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	startChild(t, cmd)
	if _, err := bufio.NewReader(stdout).ReadString('\n'); err != nil {
		t.Fatalf("shell did not start: %v", err)
	}
	return cmd, stdin
}

func realPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestDarwinReaderSelf(t *testing.T) {
	before := time.Now()
	r := newTestDarwinReader(t)
	snap := readSnapshot(t, r)
	p, ok := findPID(snap, os.Getpid())
	if !ok {
		t.Fatal("the test process is not in the snapshot")
	}

	if age := before.Sub(time.UnixMicro(p.ID.Start)); age < 0 || age > time.Hour {
		t.Errorf("start time is %v before the test, want a recent start", age)
	}
	if p.PPID != os.Getppid() {
		t.Errorf("PPID = %d, want %d", p.PPID, os.Getppid())
	}
	if p.UID != uint32(os.Geteuid()) || !p.Yours {
		t.Errorf("UID = %d, Yours = %v", p.UID, p.Yours)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if p.Name == "" || !strings.HasPrefix(filepath.Base(exe), p.Name) {
		t.Errorf("Name = %q, want a prefix of %q", p.Name, filepath.Base(exe))
	}
	if realPath(t, p.Path) != realPath(t, exe) {
		t.Errorf("Path = %q, want %q", p.Path, exe)
	}
	if !slices.Equal(p.Args, os.Args) {
		t.Errorf("Args = %q, want %q", p.Args, os.Args)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if p.Cwd != realPath(t, wd) {
		t.Errorf("Cwd = %q, want %q", p.Cwd, wd)
	}
	if p.ResponsiblePID <= 0 {
		t.Errorf("ResponsiblePID = %d, want a pid", p.ResponsiblePID)
	}
	if snap.Totals != (Totals{}) {
		t.Errorf("Totals = %+v, want empty", snap.Totals)
	}
}

func TestDarwinReaderOnlyYourProcesses(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("launchd is yours when the test runs as root")
	}
	snap := readSnapshot(t, newTestDarwinReader(t))
	if _, ok := findPID(snap, 1); ok {
		t.Error("launchd, a root process, is in the snapshot")
	}
	for _, p := range snap.Processes {
		if p.UID != uint32(os.Geteuid()) || !p.Yours || p.ID.PID == 0 {
			t.Errorf("unexpected process: %+v", p)
		}
	}
}

func TestDarwinReaderChild(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("/bin/sleep", "60")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "BLF_TOP_SECRET=hidden")
	startChild(t, cmd)

	p := readPID(t, newTestDarwinReader(t), cmd.Process.Pid)
	if p.PPID != os.Getpid() {
		t.Errorf("PPID = %d, want %d", p.PPID, os.Getpid())
	}
	if want := []string{"/bin/sleep", "60"}; !slices.Equal(p.Args, want) {
		t.Errorf("Args = %q, want %q", p.Args, want)
	}
	if p.Name != "sleep" || p.Path != "/bin/sleep" {
		t.Errorf("Name = %q, Path = %q", p.Name, p.Path)
	}
	if p.Cwd != realPath(t, dir) {
		t.Errorf("Cwd = %q, want %q", p.Cwd, dir)
	}
}

func TestDarwinReaderFootprint(t *testing.T) {
	const size, atLeast = 128 << 20, 96 << 20
	r := newTestDarwinReader(t)
	before := readPID(t, r, os.Getpid()).Memory

	// Mapped outside the Go heap, so the pages are new to the process.
	mem, err := unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Munmap(mem) })
	for i := 0; i < size; i += os.Getpagesize() {
		mem[i] = 1
	}

	after := readPID(t, r, os.Getpid()).Memory
	runtime.KeepAlive(mem)
	if before == 0 || after < before+atLeast {
		t.Errorf("Memory went from %d to %d, want %d more", before, after, atLeast)
	}
}

// The lower bound fails if Mach ticks are taken for nanoseconds on Apple Silicon.
func TestDarwinReaderBusyChildCores(t *testing.T) {
	cmd := exec.Command("/usr/bin/yes")
	startChild(t, cmd)
	r := newTestDarwinReader(t)

	first, start := readPID(t, r, cmd.Process.Pid), time.Now()
	var used, elapsed time.Duration
	waitFor(t, "the child to use CPU time", func() bool {
		used = readPID(t, r, cmd.Process.Pid).CPUTime - first.CPUTime
		elapsed = time.Since(start)
		return used >= 200*time.Millisecond
	})
	if cores := float64(used) / float64(elapsed); cores < 0.2 || cores > 1.2 {
		t.Errorf("a busy child uses %.3f cores (%v in %v), want about 1", cores, used, elapsed)
	}
}

func TestDarwinReaderCwdReadEveryTime(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	cmd, stdin := startShell(t, from, `read x; cd "`+to+`"; read y`)
	r := newTestDarwinReader(t)
	if got := readPID(t, r, cmd.Process.Pid).Cwd; got != realPath(t, from) {
		t.Fatalf("Cwd = %q, want %q", got, from)
	}

	if _, err := io.WriteString(stdin, "\n"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new working folder", func() bool {
		return readPID(t, r, cmd.Process.Pid).Cwd == realPath(t, to)
	})
}

func TestDarwinReaderReplacedProgram(t *testing.T) {
	cmd, stdin := startShell(t, t.TempDir(), "read x; exec /bin/sleep 60")
	r := newTestDarwinReader(t)
	shell := readPID(t, r, cmd.Process.Pid)

	if _, err := io.WriteString(stdin, "\n"); err != nil {
		t.Fatal(err)
	}
	var p Process
	waitFor(t, "the new program", func() bool {
		p = readPID(t, r, cmd.Process.Pid)
		return p.Name == "sleep" && p.Path == "/bin/sleep"
	})
	if p.ID != shell.ID {
		t.Errorf("ID = %+v, want %+v", p.ID, shell.ID)
	}
	if want := []string{"/bin/sleep", "60"}; !slices.Equal(p.Args, want) {
		t.Errorf("Args = %q, want %q", p.Args, want)
	}
}

func TestDarwinReaderCache(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "60")
	startChild(t, cmd)
	pid := cmd.Process.Pid
	r := newTestDarwinReader(t)
	reads := 0
	pidpath := r.pidpath
	r.pidpath = func(p int32, buf unsafe.Pointer, size uint32) int32 {
		if int(p) == pid {
			reads++
		}
		return pidpath(p, buf, size)
	}
	cached := func() bool {
		for key := range r.cache {
			if key.id.PID == pid {
				return true
			}
		}
		return false
	}

	first := readPID(t, r, pid)
	second := readPID(t, r, pid)
	if reads != 1 {
		t.Errorf("path was read %d times, want once", reads)
	}
	if second.Path != first.Path || !slices.Equal(second.Args, first.Args) || second.ResponsiblePID != first.ResponsiblePID {
		t.Errorf("cached read differs: %+v and %+v", first, second)
	}
	if !cached() {
		t.Fatal("the child is not cached")
	}

	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	readSnapshot(t, r)
	if cached() {
		t.Error("the gone child is still cached")
	}
}

func TestDarwinReaderFailedRusageLeavesProcessOut(t *testing.T) {
	r := newTestDarwinReader(t)
	self := int32(os.Getpid())
	rusage := r.rusage
	r.rusage = func(pid, flavor int32, buf unsafe.Pointer) int32 {
		if pid == self {
			return -1
		}
		return rusage(pid, flavor, buf)
	}
	snap := readSnapshot(t, r)
	if _, ok := findPID(snap, int(self)); ok {
		t.Error("a process with a failed rusage read is in the snapshot")
	}
}

func TestDarwinReaderEmptyDetails(t *testing.T) {
	r := newTestDarwinReader(t)
	r.pidpath = func(int32, unsafe.Pointer, uint32) int32 { return 0 }
	r.pidinfo = func(int32, int32, uint64, unsafe.Pointer, int32) int32 { return 0 }
	r.sysctl = func(unsafe.Pointer, uint32, unsafe.Pointer, unsafe.Pointer, unsafe.Pointer, uintptr) int32 {
		return -1
	}
	p := readPID(t, r, os.Getpid())
	if p.Path != "" || len(p.Args) != 0 || p.Cwd != "" || p.Memory == 0 {
		t.Errorf("unexpected process: %+v", p)
	}
}

func TestDarwinReaderMissingResponsibleSymbol(t *testing.T) {
	r, err := newDarwinReader(libSystemSymbol(t, "responsibility_get_pid_responsible_for_pid"))
	if err != nil {
		t.Fatalf("newDarwinReader: %v", err)
	}
	p := readPID(t, r, os.Getpid())
	if p.ResponsiblePID != 0 || p.Path == "" {
		t.Errorf("ResponsiblePID = %d, Path = %q", p.ResponsiblePID, p.Path)
	}
}

func TestDarwinReaderMissingSymbol(t *testing.T) {
	for _, name := range []string{"proc_pid_rusage", "proc_pidpath", "proc_pidinfo", "sysctl", "mach_timebase_info"} {
		t.Run(name, func(t *testing.T) {
			_, err := newDarwinReader(libSystemSymbol(t, name))
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("error = %v, want one that names %s", err, name)
			}
		})
	}
}

func TestDarwinReaderProcessListFails(t *testing.T) {
	r := newTestDarwinReader(t)
	failure := errors.New("no list")
	r.list = func() ([]unix.KinfoProc, error) { return nil, failure }
	if _, err := r.Read(); !errors.Is(err, failure) {
		t.Errorf("error = %v, want %v", err, failure)
	}
}

func TestDarwinReaderAlive(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "60")
	startChild(t, cmd)
	r, err := NewReader()
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	id := readPID(t, r, cmd.Process.Pid).ID

	if !r.Alive(id) {
		t.Error("a running child is not alive")
	}
	if r.Alive(Identity{PID: id.PID, Start: id.Start + 1}) {
		t.Error("another start time is alive")
	}

	// Not waited for yet, so the killed child stays a zombie.
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the zombie to count as gone", func() bool { return !r.Alive(id) })
	if _, err := unix.SysctlKinfoProc("kern.proc.pid", id.PID); err != nil {
		t.Errorf("the child is not a zombie: %v", err)
	}

	_ = cmd.Wait()
	if r.Alive(id) {
		t.Error("a gone child is alive")
	}
}
