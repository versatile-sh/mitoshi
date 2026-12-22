#!/usr/bin/env python3
import json
import re
import sys

LINE = re.compile(r"^(PASS|FAIL|SKIP)\s+(\S+)\s+(.+?)\s+\((\d+)ms\)$")
WORDS = {"PASS": "passed", "FAIL": "failed", "SKIP": "skipped"}

for text in sys.stdin:
    found = LINE.match(text.strip())
    if found:
        word, suite, name, took = found.groups()
        print(json.dumps({"name": name, "suite": suite, "status": WORDS[word], "duration_s": int(took) / 1000}))
