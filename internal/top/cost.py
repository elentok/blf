"""Measure what `blf top` costs while it runs untouched (macOS only).

Usage: python3 internal/top/cost.py

Builds the binary, runs `blf top` in a pseudo-terminal, and fails when it is
over the CPU or memory limit. The terminal's own drawing cost is not counted.
"""

import fcntl
import os
import pty
import select
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

COLS, ROWS = 96, 30
RUN_SECONDS = 60
QUIT_SECONDS = 5
CPU_LIMIT_PERCENT = 3.5
MEMORY_LIMIT_MB = 50


def drain(fd, seconds):
    """Read and discard the terminal output, so the program never blocks.

    Returns False when the program closed its terminal before the time was up.
    """
    deadline = time.monotonic() + seconds
    while (left := deadline - time.monotonic()) > 0:
        if select.select([fd], [], [], left)[0]:
            try:
                if not os.read(fd, 65536):
                    return False
            except OSError:
                return False
    return True


def run(binary):
    """Run `binary top` and return (cpu percent, peak memory in MB, error)."""
    start = time.monotonic()
    pid, primary = pty.fork()
    if pid == 0:
        # The size is set before the exec, so the first frame already has it.
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
        env = dict(os.environ, TERM="xterm-256color", COLORTERM="truecolor")
        os.execve(binary, [binary, "top"], env)

    error = None
    if drain(primary, RUN_SECONDS):
        os.write(primary, b"q")
    else:
        error = "blf top exited early"

    deadline = time.monotonic() + QUIT_SECONDS
    while True:
        done, status, usage = os.wait4(pid, os.WNOHANG)
        if done:
            break
        if time.monotonic() > deadline:
            error = error or f"blf top did not exit within {QUIT_SECONDS}s after q"
            os.kill(pid, signal.SIGKILL)
            _, status, usage = os.wait4(pid, 0)
            break
        # After the program closes its terminal, drain returns at once.
        if not drain(primary, 0.1):
            time.sleep(0.05)
    elapsed = time.monotonic() - start
    os.close(primary)

    code = os.waitstatus_to_exitcode(status)
    if code != 0:
        error = error or f"blf top failed with exit code {code}"

    # On macOS the usage includes the reaped `ps` children, and ru_maxrss is the
    # largest single process of the tree, in bytes.
    cpu = (usage.ru_utime + usage.ru_stime) / elapsed * 100
    memory = usage.ru_maxrss / 1_000_000
    return cpu, memory, error


def main():
    if sys.platform != "darwin":
        sys.exit("cost.py works on macOS only")

    with tempfile.TemporaryDirectory(prefix="blf-top-cost-") as work:
        binary = os.path.join(work, "blf")
        env = dict(os.environ, CGO_ENABLED="0")
        subprocess.run(["go", "build", "-o", binary, "."], cwd=ROOT, env=env, check=True)
        print(f"running blf top for {RUN_SECONDS}s in a {COLS}x{ROWS} terminal", flush=True)
        cpu, memory, error = run(binary)

    print(f"CPU:    {cpu:.2f}% of one core (limit: under {CPU_LIMIT_PERCENT}%)")
    print(f"Memory: {memory:.1f} MB peak (limit: under {MEMORY_LIMIT_MB} MB)")

    failures = [error] if error else []
    if cpu >= CPU_LIMIT_PERCENT:
        failures.append("CPU is over the limit")
    if memory >= MEMORY_LIMIT_MB:
        failures.append("memory is over the limit")
    for failure in failures:
        print(f"FAIL: {failure}")
    sys.exit(1 if failures else 0)


if __name__ == "__main__":
    main()
