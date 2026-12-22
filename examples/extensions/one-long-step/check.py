#!/usr/bin/env python3
import json
import sys
from datetime import datetime

LONG_JOB_S = 300
NEARLY_ALL = 0.8


def seconds(thing):
    if not thing.get("started_at") or not thing.get("completed_at"):
        return 0
    start, end = (datetime.fromisoformat(thing[k].replace("Z", "+00:00")) for k in ("started_at", "completed_at"))
    return (end - start).total_seconds()


run = json.loads(sys.stdin.readline())["run"]
for job in run.get("jobs") or []:
    whole = seconds(job)
    for step in job.get("steps") or []:
        took = seconds(step)
        if whole >= LONG_JOB_S and took >= NEARLY_ALL * whole:
            print(json.dumps({
                "title": f"{step['name']} is {100 * took / whole:.0f}% of the job {job['name']}",
                "target": f"{job['name']} / {step['name']}",
                "job_id": job["id"],
                "step": step["number"],
                "severity": "low",
                "evidence": {"step": {"v": took, "u": "s"}, "job": {"v": whole, "u": "s"}},
                "action": {"kind": "split_step", "text": "Split this step over several jobs, or keep what it makes in a cache."},
            }))
