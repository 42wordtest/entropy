"""Measure synthetic payments in named windows. No redirects or write retries."""

import argparse
import concurrent.futures
import http.client
import json
import math
import time
import uuid
from collections import Counter
from datetime import datetime, timezone
from pathlib import Path


def payment(port, trace, start):
    sent = time.monotonic()
    client = http.client.HTTPConnection("127.0.0.1", port, timeout=6)
    result = "transport"
    try:
        body = json.dumps(dict(accountId="demo", amountCents=100, currency="GBP",
                               idempotencyKey=trace))
        client.request("POST", "/payments", body, {
            "Content-Type": "application/json", "X-Correlation-ID": trace})
        response = client.getresponse()
        result = str(response.status)
        if response.status == 200:
            result = "invalid"
            data = json.loads(response.read(4097))
            if (isinstance(data, dict) and data.get("status") == "accepted"
                    and data.get("entryId")):
                result = "accepted"
    except (OSError, http.client.HTTPException, ValueError):
        pass
    finally:
        client.close()
    return dict(trace=trace, sent=sent-start, completed=time.monotonic()-start,
                result=result)


def summarize(rows, seconds):
    durations = sorted((r["completed"]-r["sent"])*1000 for r in rows)
    accepted = sum(r["result"] == "accepted" for r in rows)
    outcomes = Counter(r["result"] for r in rows)
    # Require five consecutive successful completions after the final error.
    successful_tail = []
    for row in sorted(rows, key=lambda r: r["completed"], reverse=True):
        if row["result"] != "accepted":
            break
        successful_tail.append(row["completed"])
    return dict(seconds=seconds, outcomes=outcomes, requests=len(rows),
                skipped=seconds*10-len(rows), accepted_per_second=accepted/seconds,
                error_pct=100*(len(rows)-accepted)/len(rows) if rows else None,
                p95_ms=durations[math.ceil(.95*len(rows))-1] if rows else None,
                recovered_at_s=successful_tail[-1] if len(successful_tail)>=5 else None)


def measure(out, phase, seconds, port):
    started = datetime.now(timezone.utc).isoformat()
    futures = []
    prefix = uuid.uuid4().hex
    with concurrent.futures.ThreadPoolExecutor(max_workers=32) as pool:
        start = time.monotonic()
        for i in range(seconds*10):
            due = start+i/10
            time.sleep(max(0, due-time.monotonic()))
            if time.monotonic()-due >= .1 or sum(not f.done() for f in futures) == 32:
                continue
            futures.append(pool.submit(payment, port, f"{prefix}-{i}", start))
        time.sleep(max(0, start+seconds-time.monotonic()))
    rows = [f.result() for f in futures]
    summary = summarize(rows, seconds)
    summary["started_utc"] = started
    (out/f"{phase}.json").write_text(json.dumps(dict(summary=summary, rows=rows), indent=2))
    print(phase, summary, flush=True)
    return summary


def report(out):
    lines = ["| Window | Requests | Skipped | Errors % | Accepted/s | p95 ms |",
             "|---|---:|---:|---:|---:|---:|"]
    for phase in ("before", "during", "after"):
        summary = json.loads((out/f"{phase}.json").read_text())["summary"]
        values = [summary[k] for k in ("requests", "skipped", "error_pct",
                                       "accepted_per_second", "p95_ms")]
        lines.append("| " + phase + " | " + " | ".join(
            str(round(v, 3)) if v is not None else "unknown" for v in values) + " |")
    recovery = summary["recovered_at_s"]
    lines += ["", "Start of sustained success in the after window: " +
              (f"{recovery:.3f} s" if recovery is not None else "unconfirmed")]
    (out/"comparison.md").write_text("\n".join(lines)+"\n")
    print("\n".join(lines))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("out", type=Path)
    parser.add_argument("phase", choices=["before", "during", "after"])
    args = parser.parse_args()
    stats = measure(args.out, args.phase, 55 if args.phase == "during" else 30, 8081)
    if args.phase == "after":
        report(args.out)
    if stats["skipped"] or (args.phase == "before" and stats["error_pct"]) or (
            args.phase == "after" and stats["recovered_at_s"] is None):
        raise SystemExit(1)
