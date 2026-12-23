#!/usr/bin/env python3
"""Prints what failed in the machines of a job of the CI: the names of the tests, and the first lines of their errors.

Usage: failures.py <most lines> <log of a machine...>. Many failures are counted by the error that they share.
"""

import re
import sys
from pathlib import Path

STAMP = re.compile(r"^\ufeff?\d{4}-\d\d-\d\dT[\d:.]+Z ?|\x1b\[[0-9;]*[A-Za-z]|/home/runner/work/mitoshi/mitoshi/")
MARK = "##[error]"
EXIT = MARK + "Process completed with exit code"

GO = re.compile(r"^ *--- FAIL: (\S+)")
GO_TEST = re.compile(r"^=== (?:RUN|NAME|CONT) +(\S+)$")
PLAYWRIGHT = re.compile(r"^ +\d+\) \[([^\]]+)\] › (.+?)[ ─]*$")
LIGHTHOUSE = re.compile(r"^ +✘ +(\S+ failure for .+)$")
WITH_ERROR = [
    re.compile(r"^(panic: .+|fatal error: .+|WARNING: DATA RACE)$"),
    re.compile(r"^ FAIL +(\S+\.test\.tsx?.*)$"),
    re.compile(r"^(Vulnerability #\d+: .+)$"),
    re.compile(r"^ +[×✕] (\S+\(.+\): .+)$"),
]
ON_ONE_LINE = [
    re.compile(r"^((?:vet: )?[\w./-]+\.go:\d+(?::\d+)?: .+)$"),
    re.compile(r"^([\w./-]+\.tsx?(?:\(\d+,\d+\)|:\d+:\d+): error .+)$"),
    re.compile(r"^([\w./-]+\.css:\d+  \S.+)$"),
]
END = re.compile(r"^(##\[|=====|⎯⎯⎯|FAIL$|FAIL\t|ok +\t|=== |Assertion failed| *--- | +\d+ (passed|failed|flaky|skipped|interrupted|did not run))")
NO_HELP = re.compile(r"^\s*(\d+ \||\||attachment #|─{5}|Error Context:|Usage:|(npx|pnpm exec) playwright|layout-report/|testing[./]|runtime/|panic\(|created by testing|goroutine \d+ \[running|expect\(received\)\.to\w+\(expected\) // |- Expected(?: +- \d.*)?$|\+ Received(?: +\+ \d.*)?$|- Array \[\]$|\+ (Array \[|\])$)")
RECEIVED = re.compile(r'^\s*\+ +"(.+)",?$')
PLACE = re.compile(r"^((?:vet: )?[\w./-]+(?::\d+(?::\d+)?:|\(\d+,\d+\):|:\d+)) +(.+)$")
CHANGING = re.compile(r"_r_\w+_|\d+(?:\.\d+)?")


def output(raw):
    """Returns the lines that the steps printed, without times, colours, and the commands that GitHub repeats."""
    lines, command = [], False
    for line in raw.splitlines():
        line = STAMP.sub("", line)
        if line.startswith("##[group]Run "):
            command = True
            lines.append("##[step]")
        elif line.startswith("##[endgroup]"):
            command = False
        elif not command:
            lines.append(line.rstrip())
    return lines


def first(forms, line):
    return next(filter(None, (form.match(line) for form in forms)), None)


def error(lines, at):
    """Returns the lines of the error that starts at a line, up to the next one."""
    body = []
    for line in lines[at + 1 :]:
        if END.match(line) or first((PLAYWRIGHT, LIGHTHOUSE, *WITH_ERROR, *ON_ONE_LINE), line.removeprefix(MARK)):
            break
        if line.strip() and not NO_HELP.match(line):
            body.append(line.strip())
    return body


def told_before(lines, at, test):
    """Returns what go test -v printed for a test, which stands above its result."""
    start = max((n for n in range(at) if lines[n].startswith("=== RUN") and lines[n].split()[-1] == test), default=at)
    body, told_by = [], test
    for line in lines[start:at]:
        if marker := GO_TEST.match(line):
            told_by = marker[1]
        elif told_by == test and re.match(r"^ {4}(\S| {4})", line) and not END.match(line):
            body.append(line.strip())
    return body


def end_of_step(lines):
    """Returns the last lines of the step that failed."""
    stop = next((at for at, line in enumerate(lines) if line.startswith(EXIT)), len(lines))
    start = max((at for at, line in enumerate(lines[:stop]) if line == "##[step]"), default=-1)
    return [line.strip() for line in lines[start + 1 : stop] if line.strip() not in ("", MARK)][-12:]


def add_failures(lines, found, sizes):
    """Adds the failures of a log to those found before: the lines of the error by the name, and the sizes a layout test failed in."""
    before, page, preset = len(found), "", ""
    for at, line in enumerate(lines):
        marked, line = line.startswith(MARK), line.removeprefix(MARK)
        if seen := re.match(r"^\d+ result\(s\) for (\S+)", line):
            page = seen[1]
        elif seen := re.match(r"^== (mobile|desktop)$", line):
            preset = seen[1]
        elif seen := GO.match(line):
            found.setdefault(seen[1], error(lines, at) or told_before(lines, at, seen[1]))
        elif seen := PLAYWRIGHT.match(line):
            found.setdefault(seen[2], error(lines, at))
            sizes.setdefault(seen[2], {})[seen[1]] = True
        elif seen := LIGHTHOUSE.match(line):
            found.setdefault(f"{page} on {preset}: {seen[1]}", error(lines, at))
        elif seen := first(WITH_ERROR, line):
            found.setdefault(seen[1], error(lines, at))
        elif seen := first(ON_ONE_LINE, line):
            following = lines[at + 1 : at + 2]
            found.setdefault(seen[1], [more.strip() for more in following if more[:1].isspace()])
        elif marked and line[:1].strip() and not (MARK + line).startswith(EXIT):
            if not any(line in body for body in found.values()):
                found.setdefault(line, [])
    if len(found) == before:
        found.setdefault("the step ends with", end_of_step(lines))


def by_error(found, most):
    """Returns the errors that the most failures share, each with the first of their names."""
    shared = {}
    for name, body in found.items():
        place = PLACE.match(name)
        told = [seen[1] for seen in map(RECEIVED.match, body) if seen] or body[:1] or [place[2] if place else name]
        for line in told:
            shared.setdefault(CHANGING.sub("0", line), (line, {}))[1][place[1].strip(":") if place else name] = True
    ranked = sorted(shared.values(), key=lambda one: -len(one[1]))
    lines = [f"  {len(found)} failures with {len(ranked)} errors" + (", the most frequent first" if len(ranked) > 1 else "")]
    for line, names in ranked:
        lines += [f"  {len(names)} × {line}"] + ([] if line in names else ["      " + ", ".join(names)])
    return lines[:most]


def main():
    most, logs = int(sys.argv[1]), sys.argv[2:]
    found, sizes = {}, {}
    for log in logs:
        add_failures(output(Path(log).read_text(encoding="utf-8", errors="replace")), found, sizes)
    parents = {name for name, body in found.items() if not body and any(other.startswith(name + "/") for other in found)}
    found = {f"{name}  [{', '.join(sizes[name])}]" if name in sizes else name: body for name, body in found.items() if name not in parents}
    if len(found) + sum(bool(body) for body in found.values()) > most:
        shown = by_error(found, most)
    else:
        each = max(n for n in range(13) if len(found) + sum(min(len(body), n) for body in found.values()) <= most)
        shown = [line for name, body in found.items() for line in ("  " + name, *("    " + line for line in body[:each]))]
    for line in shown:
        print(line if len(line) <= 240 else line[:239] + "…")


if __name__ == "__main__":
    main()
