#!/usr/bin/env python3
"""Runs the Go tests with vxtest and the race detector, and fails when a test that the sources hold did not run.

vxtest keeps the result of a package that passed, and takes it again while the program, its tests, and the files and variables
that they read are the same. When FRESH is true, or when there are fewer tests than before, go test runs every test as well:
both must say the same about each, else the kept results are thrown away.
"""

import datetime
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
KEPT = ROOT / ".shinsoku/go-tests"
COUNT = KEPT / "count"
MOST_FILES = 3000
TEST = re.compile(r"^func ((?:Test|Fuzz)(?![a-z])\w*)\(\w+ \*testing\.[TF]\)", re.M)
FILES = "{{range .%s}}{{$.ImportPath}}\t{{$.Dir}}/{{.}}\n{{end}}"


def forget_results(but=None):
    """Removes what vxtest kept, or all but one folder of it."""
    for folder in KEPT.iterdir():
        if folder.is_dir() and folder != but:
            shutil.rmtree(folder)


def results_of_this_week():
    """Returns the folder for the results of this image and week. Removes those of another one, so that no result lives longer than a week, and the oldest files when there are too many: their packages run again."""
    machine = subprocess.check_output(["tools/gate/machine.sh"], text=True)
    week = datetime.datetime.now(datetime.timezone.utc).strftime("%G-%V")
    folder = KEPT / hashlib.sha256(f"{machine}{week}".encode()).hexdigest()[:16]
    forget_results(but=folder)
    files = sorted((file for file in folder.rglob("*") if file.is_file()), key=lambda file: file.stat().st_mtime)
    for file in files[:-MOST_FILES]:
        file.unlink()
    return folder


def vxtest(report):
    """Runs all tests and returns the exit code. The kernel refuses an io_uring: vxtest cannot see what Node reads through one, and would run its test every time."""
    without_ring = ["enosys", "--syscall", "io_uring_setup"] if shutil.which("enosys") else []
    return subprocess.call([*without_ring, "vxtest", "-all", "-race", "-ignore-env", "TMPDIR", "-report", report, "./..."])


def in_sources():
    """Returns the package and the name of each test in the files that Go compiles on this system."""
    forms = FILES % "TestGoFiles" + FILES % "XTestGoFiles"
    files = subprocess.check_output(["go", "list", "-race", "-f", forms, "./..."], text=True).split("\n")
    named = [line.split("\t") for line in files if line]
    return {(package, name) for package, file in named for name in TEST.findall(Path(file).read_text(encoding="utf-8"))}


def go_test():
    """Returns what go test says about each package with tests and each test, and prints what those that failed wrote."""
    said, printed = {}, {}
    with subprocess.Popen(["go", "test", "-race", "-count=1", "-json", "./..."], stdout=subprocess.PIPE, text=True) as run:
        for line in run.stdout:
            event = json.loads(line)
            one = event.get("Package", ""), event.get("Test", "")
            if event["Action"] == "output":
                printed.setdefault(one, []).append(event["Output"])
            elif event["Action"] in ("pass", "fail", "skip"):
                said[one] = event["Action"]
                written = printed.pop(one, [])
                if event["Action"] == "fail":
                    print("".join(written), end="")
    return {one: outcome for one, outcome in said.items() if one[1] or outcome != "skip"}


def differences(vxtest, go):
    """Returns a line for each package and test about which the two do not say the same."""
    return [
        f"{name or 'the package'} of {package}: vxtest says {vxtest.get((package, name), 'nothing')}, go test says {go.get((package, name), 'nothing')}"
        for package, name in sorted(vxtest.keys() | go.keys())
        if vxtest.get((package, name)) != go.get((package, name))
    ]


def refuse(lines):
    """Ends the step with an error for each line and without the kept results, or goes on when there is no line."""
    if not lines:
        return
    for line in lines:
        print(f"::error::{line}")
    forget_results()
    sys.exit(1)


def main():
    os.chdir(ROOT)
    KEPT.mkdir(parents=True, exist_ok=True)
    before = int(COUNT.read_text()) if COUNT.exists() else 0
    COUNT.write_text(str(before))
    if os.environ.get("GITHUB_ACTIONS"):
        os.environ["VXTEST_CACHE"] = str(results_of_this_week())
    with tempfile.TemporaryDirectory() as work:
        report = Path(work, "report.json")
        if code := vxtest(report):
            sys.exit(code)
        packages = [one for one in json.loads(report.read_text(encoding="utf-8"))["packages"] if one["outcome"] != "no-tests"]

    said = {(one["package"], test["name"]): test["outcome"] for one in packages for test in one.get("tests", [])}
    refuse([f"{name} of {package} did not run" for package, name in sorted(in_sources() - said.keys())])
    kept = sum(one["cached"] for one in packages)
    line = f"{len(said):,} tests passed or were skipped in {len(packages)} packages; {kept} packages had passed in an earlier run and read the same now"

    if len(said) < before:
        print(f"The run before had {before:,} tests, this one has {len(said):,}: go test runs them as well", flush=True)
    if len(said) < before or os.environ.get("FRESH") == "true":
        refuse(differences(said | {(one["package"], ""): one["outcome"] for one in packages}, go_test()))
        line += "; go test says the same about each"
    print(line)
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a", encoding="utf-8") as file:
            file.write(f"- **test** {line}\n")
    COUNT.write_text(str(len(said)))


if __name__ == "__main__":
    main()
