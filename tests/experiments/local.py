"""Start isolated Go processes, remove account service, then restore it."""

import http.client
import json
import os
import socket
import subprocess
import tempfile
import time
from contextlib import ExitStack
from pathlib import Path

from measure import measure, report


def stop(proc):
    proc.terminate()
    proc.wait(timeout=5)


def run(out):
    services = ["account-service", "ledger-service", "payment-service", "gateway"]
    with ExitStack() as stack:
        binary = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        subprocess.run(["go", "build", "-o", str(binary)+"/", "./services/..."], check=True)
        ports = {}
        with ExitStack() as reservations:
            for name in services:
                sock = reservations.enter_context(socket.socket())
                sock.bind(("127.0.0.1", 0))
                ports[name] = sock.getsockname()[1]
        env = dict(os.environ, DATABASE_URL="")
        for name, port in ports.items():
            env[name.upper().replace("-", "_")+"_URL"] = f"http://127.0.0.1:{port}"

        def start(name):
            port = ports[name]
            log = stack.enter_context((out/f"{name}.log").open("a"))
            proc = subprocess.Popen([binary/name], stdout=log, stderr=log,
                                    env=dict(env, HTTP_ADDR=f"127.0.0.1:{port}"))
            stack.callback(stop, proc)
            for _ in range(50):
                if proc.poll() is not None:
                    break
                client = http.client.HTTPConnection("127.0.0.1", port, timeout=1)
                try:
                    client.request("GET", "/health/ready")
                    if client.getresponse().status == 200:
                        return proc
                except OSError:
                    pass
                finally:
                    client.close()
                time.sleep(.1)
            raise RuntimeError(f"{name} failed to start, see {log.name}")

        processes = {name: start(name) for name in services}
        before = measure(out, "before", 5, ports["gateway"])
        stop(processes["account-service"])
        during = measure(out, "during", 7, ports["gateway"])
        start("account-service")
        after = measure(out, "after", 10, ports["gateway"])
        report(out)
        traces = {r["trace"] for r in json.loads((out/"during.json").read_text())["rows"]}
        with (out/"ledger-service.log").open() as logs:
            if any(json.loads(line).get("correlation_id") in traces for line in logs):
                raise RuntimeError("Ledger contacted during account outage")
        if (before["error_pct"] or during["outcomes"] != {"503": 70} or
                after["recovered_at_s"] is None or any(
                    s["skipped"] for s in (before, during, after))):
            raise RuntimeError("Unexpected results, inspect measurements")


if __name__ == "__main__":
    results = Path("results")
    results.mkdir(exist_ok=True)
    directory = Path(tempfile.mkdtemp(prefix="local-account-outage-", dir=results))
    print(directory, flush=True)
    run(directory)
