package top

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

const (
	hostCPULoadInfo = 3
	hostVMInfo64    = 4
)

// vmStatistics64 is the oldest revision of vm_statistics64, so every macOS
// fills all of it.
type vmStatistics64 struct {
	Free, Active, Inactive, Wire                            uint32
	ZeroFill, Reactivations, Pageins, Pageouts, Faults, Cow uint64
	Lookups, Hits, Purges                                   uint64
	Purgeable, Speculative                                  uint32
	Decompressions, Compressions, Swapins, Swapouts         uint64
	Compressor, Throttled, External, Internal               uint32
	TotalUncompressedInCompressor                           uint64
}

// psEntry holds what the kernel only tells ps about another user's process.
type psEntry struct {
	cpuTime time.Duration
	memory  uint64
	command string
}

// totals leaves each total that fails to read empty and returns why.
func (r *darwinReader) totals() (t Totals, failures []error) {
	// number returns the unsigned integer at offset of a sysctl's value.
	number := func(name string, offset, size int) (uint64, bool) {
		b, err := r.sysctlRaw(name)
		if err == nil && len(b) < offset+size {
			err = fmt.Errorf("got %d bytes", len(b))
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, err))
			return 0, false
		}
		if size == 4 {
			return uint64(binary.NativeEndian.Uint32(b[offset:])), true
		}
		return binary.NativeEndian.Uint64(b[offset:]), true
	}

	if v, ok := number("hw.logicalcpu", 0, 4); ok {
		t.Cores = int(v)
	}
	if v, ok := number("hw.memsize", 0, 8); ok {
		t.MemoryTotal = &v
	}
	// vm.swapusage is a struct xsw_usage: total, available, used.
	if v, ok := number("vm.swapusage", 16, 8); ok {
		t.Swap = &v
	}
	if v, ok := number("kern.memorystatus_vm_pressure_level", 0, 4); ok {
		p := Pressure(v)
		t.Pressure = &p
	}

	var ticks struct{ User, System, Idle, Nice uint32 }
	count := uint32(unsafe.Sizeof(ticks) / 4)
	if ret := r.hostStatistics(r.host, hostCPULoadInfo, unsafe.Pointer(&ticks), unsafe.Pointer(&count)); ret != 0 {
		failures = append(failures, fmt.Errorf("host_statistics failed (%d)", ret))
	} else {
		t.CPU = &CPUTicks{Busy: ticks.User + ticks.System + ticks.Nice, Idle: ticks.Idle}
	}

	var vm vmStatistics64
	count = uint32(unsafe.Sizeof(vm) / 4)
	if ret := r.hostStatistics64(r.host, hostVMInfo64, unsafe.Pointer(&vm), unsafe.Pointer(&count)); ret != 0 {
		failures = append(failures, fmt.Errorf("host_statistics64 failed (%d)", ret))
	} else {
		pages := uint64(vm.Internal) - uint64(vm.Purgeable) + uint64(vm.Wire) + uint64(vm.Compressor)
		used := pages * uint64(os.Getpagesize())
		t.MemoryUsed = &used
	}
	return t, failures
}

func psCommand() *exec.Cmd {
	return exec.Command("/bin/ps", "-ww", "-axo", "pid=,uid=,time=,rss=,command=")
}

// runPS returns every process ps lists by pid, except ps itself, and the pid ps
// ran as.
func (r *darwinReader) runPS() (entries map[int]psEntry, psPID int, err error) {
	cmd := r.ps()
	out, err := cmd.Output()
	if cmd.Process != nil {
		psPID = cmd.Process.Pid
	}
	if err != nil {
		return nil, psPID, fmt.Errorf("ps: %w", err)
	}
	entries = map[int]psEntry{}
	for line := range strings.Lines(string(out)) {
		if pid, e, ok := parsePSLine(strings.TrimSuffix(line, "\n")); ok {
			entries[pid] = e
		}
	}
	delete(entries, psPID)
	return entries, psPID, nil
}

// parsePSLine reads "pid uid time rss command". The command is the rest of the
// line, spaces included.
func parsePSLine(line string) (pid int, e psEntry, ok bool) {
	var fields [4]string
	for i := range fields {
		fields[i], line, _ = strings.Cut(strings.TrimLeft(line, " "), " ")
	}
	pid, pidErr := strconv.Atoi(fields[0])
	cpuTime, timeOK := parsePSTime(fields[2])
	rss, rssErr := strconv.ParseUint(fields[3], 10, 64)
	if pidErr != nil || !timeOK || rssErr != nil {
		return 0, psEntry{}, false
	}
	return pid, psEntry{cpuTime: cpuTime, memory: rss * 1024, command: strings.TrimLeft(line, " ")}, true
}

// parsePSTime reads "[hh:]mm:ss.ss", where the minutes may pass 59.
func parsePSTime(s string) (time.Duration, bool) {
	parts := strings.Split(s, ":")
	last := len(parts) - 1
	minutes := 0
	for _, part := range parts[:last] {
		n, err := strconv.Atoi(part)
		if err != nil {
			return 0, false
		}
		minutes = minutes*60 + n
	}
	seconds, err := time.ParseDuration(parts[last] + "s")
	return time.Duration(minutes)*time.Minute + seconds, err == nil
}
