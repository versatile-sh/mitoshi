#!/usr/bin/env python3
"""Prints what failed in a job of the CI: the names of the tests, and the first lines of their errors.

Usage: failures.py <most lines>, with the log of the job on the standard input. A log without a known failure gives the end of the step.
"""

import re
import sys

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
    re.compile(r"^([\w./-]+\.tsx?\(\d+,\d+\): error .+)$"),
    re.compile(r"^([\w./-]+\.css:\d+  \S.+)$"),
]
END = re.compile(r"^(##\[|=====|⎯⎯⎯|FAIL$|FAIL\t|ok +\t|=== |Assertion failed| *--- (PASS|SKIP)| +\d+ (passed|failed|flaky|skipped|interrupted|did not run))")
NO_HELP = re.compile(r"^\s*(\d+ \||\||attachment #|─{5}|Error Context:|Usage:|(npx|pnpm exec) playwright|layout-report/|testing[./]|runtime/|panic\(|created by testing|goroutine \d+ \[running)")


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
        if END.match(line) or first((GO, PLAYWRIGHT, LIGHTHOUSE, *WITH_ERROR, *ON_ONE_LINE), line.removeprefix(MARK)):
            break
        if line.strip() and not NO_HELP.match(line):
            body.append(line)
    return body


def told_before(lines, at, test):
    """Returns what go test -v printed for a test, which stands above its result."""
    start = max((n for n in range(at) if lines[n].startswith("=== RUN") and lines[n].split()[-1] == test), default=at)
    body, told_by = [], test
    for line in lines[start:at]:
        if marker := GO_TEST.match(line):
            told_by = marker[1]
        elif told_by == test and re.match(r"^ {4}(\S| {4})", line):
            body.append(line)
    return body


def failures(lines):
    """Returns the failures of a log as pairs of a name and the lines of its error, each name once."""
    found, sizes, page, preset = {}, {}, "", ""
    for at, line in enumerate(lines):
        marked, line = line.startswith(MARK), line.removeprefix(MARK)
        if seen := re.match(r"^\d+ result\(s\) for (\S+)", line):
            page = seen[1]
        elif seen := re.match(r"^== (mobile|desktop)$", line):
            preset = seen[1]
        elif seen := GO.match(line):
            body = error(lines, at) or told_before(lines, at, seen[1])
            if body or not GO.match("".join(lines[at + 1 : at + 2])):
                found.setdefault(seen[1], body)
        elif seen := PLAYWRIGHT.match(line):
            found.setdefault(seen[2], error(lines, at))
            sizes.setdefault(seen[2], {})[seen[1]] = True
        elif seen := LIGHTHOUSE.match(line):
            found.setdefault(f"{page} on {preset}: {seen[1]}", error(lines, at))
        elif seen := first(WITH_ERROR, line):
            found.setdefault(seen[1], error(lines, at))
        elif seen := first(ON_ONE_LINE, line):
            found.setdefault(seen[1], [more for more in error(lines, at)[:3] if more[0].isspace()])
        elif marked and line[:1].strip() and not (MARK + line).startswith(EXIT):
            if not any(line in (known.strip() for known in body) for body in found.values()):
                found.setdefault(line, [])
    return [(f"{name}  [{', '.join(sizes[name])}]" if name in sizes else name, body) for name, body in found.items()]


def end_of_step(lines, most):
    """Returns the last lines of the step that failed."""
    stop = next((at for at, line in enumerate(lines) if line.startswith(EXIT)), len(lines))
    start = max((at for at, line in enumerate(lines[:stop]) if line == "##[step]"), default=-1)
    return [line for line in lines[start + 1 : stop] if line.strip()][-most:]


def main():
    most = int(sys.argv[1])
    lines = output(sys.stdin.read())
    found = failures(lines)
    if not found:
        shown = ["  " + line for line in end_of_step(lines, most)]
    elif len(found) > most:
        shown = ["  " + name for name, _ in found[: most - 1]] + [f"  and {len(found) - most + 1} more"]
    else:
        each = max(n for n in range(13) if len(found) + sum(min(len(body), n) for _, body in found) <= most)
        shown = [line for name, body in found for line in ("  " + name, *("    " + line.strip() for line in body[:each]))]
    for line in shown:
        print(line if len(line) <= 240 else line[:239] + "…")


if __name__ == "__main__":
    main()
