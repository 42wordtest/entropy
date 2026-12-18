"""Run a real PostgreSQL outage on an isolated local payment stack."""
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import time
from contextlib import ExitStack
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[2]
IMAGE = next(line.split()[1] for line in
             (ROOT / "infrastructure/postgres/postgres.yaml").read_text().splitlines()
             if line.strip().startswith("image:"))


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True, timeout=90).strip()


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def wait_ready(probe, name):
    deadline = time.monotonic() + 40
    while time.monotonic() < deadline:
        try:
            if probe():
                return
        except (URLError, TimeoutError):
            pass
        time.sleep(0.25)
    raise RuntimeError(f"{name} never became ready")


def start(stack, binary, **env):
    addr = f"127.0.0.1:{free_port()}"
    proc = stack.enter_context(subprocess.Popen(
        [binary], env={**os.environ, **env, "HTTP_ADDR": addr},
        stdout=subprocess.DEVNULL))
    stack.callback(proc.terminate)

    def ready():
        if proc.poll() is not None:
            raise RuntimeError(f"{binary.name} exited during startup")
        with urlopen(f"http://{addr}/health/ready", timeout=1) as response:
            return response.status == 200

    wait_ready(ready, binary.name)
    return f"http://{addr}"


def request(url, expected, payload=None):
    data = json.dumps(payload).encode() if payload else None
    req = Request(url, data=data, headers={"Content-Type": "application/json"})
    try:
        response = urlopen(req, timeout=6)
    except HTTPError as error:
        response = error
    with response:
        body = response.read()
        if response.status != expected:
            raise AssertionError(f"{url} expected {expected}, got {response.status} {body!r}")
        if expected == 200 and body:
            return json.loads(body)


def run():
    with ExitStack() as stack:
        bins = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        subprocess.run(["go", "build", "-o", str(bins), "./services/..."],
                       cwd=ROOT, check=True)
        password = secrets.token_hex(16)
        # Bind a fixed loopback port for both starts of this one container.
        port = free_port()
        db = docker("run", "-d", "-p", f"127.0.0.1:{port}:5432",
                    "-e", f"POSTGRES_PASSWORD={password}", IMAGE)
        stack.callback(docker, "rm", "-fv", db)

        def db_ready():
            return subprocess.run(
                ["docker", "exec", db, "pg_isready", "-h", "127.0.0.1", "-U", "postgres"],
                stdout=subprocess.DEVNULL, timeout=5).returncode == 0

        def check_count(expected):
            count = docker("exec", db, "psql", "-U", "postgres", "-Atc",
                           "SELECT count(*) FROM entries")
            if count != str(expected):
                raise AssertionError(f"expected {expected} entries, found {count}")

        wait_ready(db_ready, "PostgreSQL")
        dsn = f"postgres://postgres:{password}@127.0.0.1:{port}/postgres?sslmode=disable&connect_timeout=2"
        ledger = start(stack, bins / "ledger-service", DATABASE_URL=dsn)
        account = start(stack, bins / "account-service")
        payment = start(stack, bins / "payment-service", ACCOUNT_SERVICE_URL=account,
                        LEDGER_SERVICE_URL=ledger)
        gateway = start(stack, bins / "gateway", PAYMENT_SERVICE_URL=payment)
        url = gateway + "/payments"
        original = dict(accountId="demo", amountCents=100, currency="GBP", idempotencyKey="original")
        second = dict(original, idempotencyKey="second")
        accepted = request(url, 200, original)
        if accepted["status"] != "accepted" or not accepted["entryId"]:
            raise AssertionError(accepted)
        entry_url = ledger + "/entries/" + accepted["entryId"]
        check_count(1)
        print("Before outage: payment accepted and one row persisted", flush=True)

        docker("stop", "-t", "10", db)
        request(ledger + "/health/live", 200)
        request(ledger + "/health/ready", 503)
        request(entry_url, 503)
        request(url, 502, second)
        print("During outage: ledger returned 503 and gateway returned 502", flush=True)

        started = time.monotonic()
        docker("start", db)
        wait_ready(db_ready, "PostgreSQL recovery")
        request(ledger + "/health/ready", 200)
        check_count(1)
        if request(entry_url, 200) != dict(original, id=accepted["entryId"]):
            raise AssertionError("original entry changed")
        print(f"Restored ledger read after {time.monotonic() - started:.2f}s including database startup")
        if request(url, 200, original) != accepted:
            raise AssertionError("replay did not preserve the original entry ID")
        request(url, 409, dict(original, amountCents=101))
        check_count(1)
        if request(url, 200, second)["entryId"] == accepted["entryId"]:
            raise AssertionError("second payment reused the first ID")
        check_count(2)
        print("After recovery: stable replay ID, conflict rejected, second payment stored once")


if __name__ == "__main__":
    run()
