import argparse
import concurrent.futures
import fcntl
import os
from pathlib import Path
import re
import subprocess
import sys
import time


TASKS = {
    "check": "make check",
    "charts": "make verify-charts",
    "coverage": "make coverage",
    "database": "make database-recovery",
    "outage": "python3 -B tests/experiments/local.py",
    "resilience": "bash scripts/ci/resilience.sh",
}
ENV = "source ~/.local/share/entropy-ci/v1/env"
PROBE = """set -eu
nproc
awk '{print $1}' /proc/loadavg
awk '/^MemAvailable:/ {print $2}' /proc/meminfo
free_space() { df -Pk "$1" | awk 'END {print $4}'; }
free_space "$HOME"
"""


def capacity(builder, task):
    script = PROBE
    if task in ("database", "resilience"):
        script += """root=$(docker info --format '{{.DockerRootDir}}')
test -n "$root"
free_space "$root"
"""
    try:
        result = subprocess.run(
            ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", builder, "bash -s"],
            input=script, capture_output=True, text=True, timeout=10, check=True)
        cores, load, ram, *disks = result.stdout.split()
        if len(disks) != (2 if task in ("database", "resilience") else 1):
            raise ValueError("missing disk capacity")
        disk = min(map(int, disks))
        cpu, memory, space = (4, 6, 25) if task == "resilience" else (2, 4, 25)
        if int(cores) >= cpu and 0 <= float(load) < int(cores) and (
                int(ram) >= memory * 2**20 and disk >= space * 2**20):
            return True
        print(f"{builder}: insufficient capacity for {task} "
              f"(cpu={cores} load={load} ramKiB={ram} diskKiB={disk})", flush=True)
    except (OSError, ValueError, subprocess.SubprocessError) as err:
        print(f"{builder}: probe failed for {task}: {err}", file=sys.stderr)
    return False


def reserve(state, builders, task, deadline):
    with (state / "allocation.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return None
        return select_builder(state, builders, task, deadline)


def select_builder(state, builders, task, deadline):
    cursor = state / "cursor"
    last = cursor.read_text().strip() if cursor.exists() else ""
    start = builders.index(last) + 1 if last in builders else 0
    for builder in builders[start:] + builders[:start]:
        if time.monotonic() >= deadline:
            break
        slot = (state / f"{builder}.lock").open("a")
        try:
            fcntl.flock(slot, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            slot.close()
            continue
        if not capacity(builder, task):
            slot.close()
            continue
        temporary = state / f"cursor.{os.getpid()}"
        temporary.write_text(builder)
        temporary.replace(cursor)
        return builder, slot
    return None


def run(task, builder, slot):
    with slot:
        print(f"{task} -> {builder}", flush=True)
        try:
            result = subprocess.run(
                ["nova", "run", "-b", builder, "--no-artifacts", "--", "bash", "-c",
                 f"set -e; {ENV}; {TASKS[task]}"],
                pass_fds=(slot.fileno(),), timeout=1800)
            print(f"{task} on {builder}: exit {result.returncode}", flush=True)
            return result.returncode == 0
        except (OSError, subprocess.TimeoutExpired) as err:
            print(f"{task} on {builder}: {err}", file=sys.stderr)
            return False


def schedule(state, builders, tasks, wait):
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    pending = list(tasks)
    jobs = []
    deadline = time.monotonic() + wait
    with concurrent.futures.ThreadPoolExecutor(max_workers=len(builders)) as pool:
        while pending:
            if time.monotonic() >= deadline:
                print(f"No eligible builder before timeout for {pending}", file=sys.stderr)
                return False
            for task in pending.copy():
                reservation = reserve(state, builders, task, deadline)
                if reservation:
                    jobs.append(pool.submit(run, task, *reservation))
                    pending.remove(task)
            if pending:
                time.sleep(min(5, max(0, deadline - time.monotonic())))
    return all(job.result() for job in jobs)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--builders", required=True)
    parser.add_argument("--state", type=Path, required=True)
    parser.add_argument("--wait", type=int, default=900)
    parser.add_argument("tasks", nargs="+", choices=TASKS)
    args = parser.parse_args()
    builders = args.builders.split(",")
    if len(set(builders)) != len(builders) or any(
            not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}", b) for b in builders):
        parser.error("provide unique comma-separated SSH builder aliases")
    if args.wait <= 0:
        parser.error("--wait must be positive")
    return 0 if schedule(args.state, builders, args.tasks, args.wait) else 1


if __name__ == "__main__":
    sys.exit(main())
