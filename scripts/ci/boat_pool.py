import argparse
import ipaddress
import json
import os
from pathlib import Path
import re
import secrets
import signal
import subprocess
import sys
import tempfile
import time

from schedule import TASKS


COMMAND_TIMEOUT = 180
FORK_TIMEOUT = 600
# Leave five minutes of the 55-minute job for coordinator setup and pool cleanup.
WORK_BUDGET = 50 * 60


def failure_detail(result):
    for stream in (result.stdout, result.stderr):
        for line in reversed(stream.splitlines()):
            try:
                event = json.loads(line)
            except ValueError:
                continue
            if not isinstance(event, dict) or event.get("event") != "error":
                continue
            code = event.get("code")
            status = event.get("status")
            fields = []
            if isinstance(code, str) and re.fullmatch(r"[a-z][a-z0-9_]{0,62}", code):
                fields.append(code)
            if isinstance(status, int) and 400 <= status <= 599:
                fields.append(f"HTTP {status}")
            if fields:
                return ", ".join(fields)
    return "no structured error code"


def boat(*args, timeout=COMMAND_TIMEOUT):
    try:
        result = subprocess.run(
            ["boat", "--no-update", "--json", *args],
            capture_output=True, text=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        raise RuntimeError(f"boat {args[0]} timed out after {timeout}s") from None
    if result.returncode:
        raise RuntimeError(f"boat {args[0]} failed (exit {result.returncode}, {failure_detail(result)})")
    lines = result.stdout.strip().splitlines()
    if not lines:
        raise RuntimeError(f"empty Boat response to {args[0]}")
    return json.loads(lines[-1])


def fork(template, label):
    event = boat("fork", template, "--no-env", "--no-snapshots", "--wait",
                 "--ttl", "3600", "--label", label, timeout=FORK_TIMEOUT)
    sandbox = event.get("id", "")
    if event.get("event") != "ready" or sandbox == template or not re.fullmatch("bx_[a-z0-9]+", sandbox):
        raise RuntimeError("unexpected Boat fork response")
    return sandbox


def configure_host(root, alias, sandbox):
    details = boat("info", sandbox)["sandbox"]
    host, _, port = (details.get("sshEndpoint") or "").rpartition(":")
    host = ipaddress.ip_address(host.strip("[]") or details["ip"])
    port = int(port or 22)
    key = root / alias
    subprocess.run(["ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key],
                   check=True)
    public = key.with_suffix(".pub").read_text().strip()
    setup = boat("exec", sandbox, "--", "sh", "-ec", """
        test -f "$HOME/.local/share/entropy-ci/v1/env"
        command -v git >/dev/null
        command -v rsync >/dev/null
        umask 077
        mkdir -p "$HOME/.ssh"
        printf '%s\\n' "$1" >> "$HOME/.ssh/authorized_keys"
        cat /etc/ssh/ssh_host_ed25519_key.pub
    """, "sh", public)
    if not setup["success"]:
        raise RuntimeError("builder setup failed, check template tools and SSH")
    kind, data, *_ = setup["stdout"].split()
    if kind != "ssh-ed25519" or not re.fullmatch(r"[a-zA-Z0-9+/]+=*", data):
        raise RuntimeError("invalid SSH host key")
    with (root / "known_hosts").open("a") as hosts:
        print(alias, kind, data, file=hosts)
    with (root / "config").open("a") as config:
        config.write(f"""Host {alias}
  HostName {host}
  Port {port}
  HostKeyAlias {alias}
  User user
  IdentityFile "{key}"
  IdentitiesOnly yes
  BatchMode yes
  StrictHostKeyChecking yes
  UserKnownHostsFile "{root}/known_hosts"
""")


def environment(root):
    wrapper = root / "ssh"
    wrapper.write_text('#!/bin/sh\nexec /usr/bin/ssh -F "$HOME/config" "$@"\n')
    wrapper.chmod(0o700)
    return dict(PATH=str(root) + os.pathsep + os.environ["PATH"], HOME=str(root),
                XDG_CONFIG_HOME=str(root / ".config"), GIT_TERMINAL_PROMPT="0")


def dispatch(root, aliases, tasks, *, deadline):
    env = environment(root)
    for alias in aliases:
        subprocess.run(["nova", "builders", "add", alias, "--max-jobs", "1"],
                       env=env, check=True, timeout=30)
    remaining = deadline - time.monotonic()
    if remaining <= 0:
        raise RuntimeError("builder setup exhausted the batch time budget")
    script = Path(__file__).with_name("schedule.py")
    subprocess.run([sys.executable, "-B", script, "--builders", ",".join(aliases),
                    "--state", root / "state", "--", *tasks], env=env,
                   check=True, timeout=min(2700, remaining))


def batch(template, count, tasks):
    deadline = time.monotonic() + WORK_BUDGET
    if not re.fullmatch("bx_[a-z0-9]+", template):
        raise ValueError("provide a Boat template ID")
    if "resilience" in tasks and not Path("scripts/ci/resilience.sh").is_file():
        raise ValueError("resilience.sh is missing in this revision")
    if subprocess.check_output(["git", "status", "--porcelain"]).strip():
        raise ValueError("use a clean checkout before syncing code to builders")
    if boat("info", template).get("sandbox", {}).get("id") != template:
        raise RuntimeError("Boat returned an unexpected template ID")
    print("Boat template accessible", flush=True)
    label = "entropy-ci=" + secrets.token_hex(16)
    print(f"Temporary pool {label}", flush=True)
    with tempfile.TemporaryDirectory() as tmp:
        aliases = []
        completed = False
        try:
            for i in range(min(count, len(tasks))):
                alias = f"entropy-{i+1}"
                print(f"Waiting up to {FORK_TIMEOUT}s for {alias} to start", flush=True)
                sandbox = fork(template, label)
                configure_host(Path(tmp), alias, sandbox)
                aliases.append(alias)
                print(f"{alias} configured", flush=True)
            dispatch(Path(tmp), aliases, tasks, deadline=deadline)
            completed = True
        finally:
            try:
                result = boat("delete", "--yes", "--label", label)
                if result.get("failures"):
                    raise RuntimeError("Boat reported sandbox deletion failures")
            except Exception as error:
                message = f"Check cleanup for {label}: {error}"
                if completed:
                    raise RuntimeError(message) from error
                print(message, file=sys.stderr)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--template", required=True)
    parser.add_argument("--count", type=int, choices=[1, 2, 3], default=2)
    parser.add_argument("tasks", nargs="+", choices=TASKS)
    args = parser.parse_args()
    batch(args.template, args.count, args.tasks)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        sys.exit(str(error))
