#!/usr/bin/env python3
"""Runs a command of a step, then fails when it read a file of the repository that the inputs of the step do not name.

Usage: reads.py <step> <command...>, checked in the CI only. A file without a name would leave an old result in place.
"""

import fnmatch
import json
import os
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
CONFIG = "shinsoku.yml"
LONG_AGO = 10**18
EVENT = ("GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH", "GITHUB_BASE_REF", "GITHUB_HEAD_REF")


def matches(glob, path):
    """Says whether the parts of a path fit the parts of a glob as shinsoku reads it: * stays in a folder, ** does not."""
    if not glob:
        return not path
    if glob[0] == "**":
        return any(matches(glob[1:], path[skip:]) for skip in range(len(path) + 1))
    return bool(path) and fnmatch.fnmatchcase(path[0], glob[0]) and matches(glob[1:], path[1:])


def names(globs, path):
    """Says whether a list of globs names a path: the last glob that fits decides, and one with ! leaves the path out."""
    named = False
    for glob in globs:
        if matches(glob.removeprefix("!").split("/"), path.split("/")):
            named = not glob.startswith("!")
    return named


def inputs(step):
    """Returns the lists of globs that the key of a step is made of: those of every step, its own, those of the steps it needs."""
    gate = json.loads(subprocess.check_output(["yq", "-o=json", "explode(.)", CONFIG]))["gates"]["ci"]
    steps = {one["id"]: one for one in gate["steps"]}
    lists, todo = [[CONFIG, "mise.toml", *gate["always"]]], [step]
    while todo:
        one = steps[todo.pop()]
        lists.append(one["inputs"])
        todo += one.get("needs", [])
    return lists


def tracked():
    """Returns the files of the repository, with a fresh index, so that git reads none of them while the command runs."""
    subprocess.check_call(["git", "read-tree", "HEAD"])
    give_times()
    subprocess.check_call(["git", "update-index", "-q", "--refresh"])
    return subprocess.check_output(["git", "ls-files", "-z"], text=True).split("\0")[:-1]


def give_times():
    """Gives each file and folder of the repository a time made of its content: a test that asks for one gets the same in every checkout."""
    for entry in subprocess.check_output(["git", "ls-tree", "-rtz", "HEAD"], text=True).split("\0")[:-1]:
        kept, path = entry.split("\t")
        os.utime(path, ns=(LONG_AGO, LONG_AGO + int(kept.split()[2][:14], 16)), follow_symlinks=False)


def forget_reads(files):
    """Sets the last read of every file far back, and fails on a disk that does not keep the next one."""
    for file in files:
        os.utime(file, ns=(LONG_AGO, os.lstat(file).st_mtime_ns), follow_symlinks=False)
    with open(CONFIG, "rb") as probe:
        probe.read()
    if not was_read(CONFIG):
        sys.exit("reads.py: this disk does not keep when a file was read, so the inputs cannot be checked")


def was_read(file):
    return os.path.lexists(file) and os.lstat(file).st_atime_ns != LONG_AGO


def run(command, folder):
    """Runs a command in a folder, the same way in a pull request and by hand, with a git that takes no new read time for a change."""
    known = {name: value for name, value in os.environ.items() if name not in EVENT}
    quiet = {"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "core.trustctime", "GIT_CONFIG_VALUE_0": "false"}
    return subprocess.run(command, cwd=folder, env={**known, **quiet}, check=False).returncode


def is_go_test(file):
    """Go opens the tests of a package also when it builds the program, to see that they are no part of it."""
    return file.endswith("_test.go")


def main():
    step, command = sys.argv[1], sys.argv[2:]
    if not os.environ.get("GITHUB_ACTIONS"):
        os.execvp(command[0], command)

    folder = os.getcwd()
    os.chdir(ROOT)
    lists = inputs(step)
    files = tracked()
    forget_reads(files)
    if code := run(command, folder):
        sys.exit(code)

    read = [file for file in files if was_read(file)]
    unnamed = [file for file in read if not is_go_test(file) and not any(names(globs, file) for globs in lists)]
    for file in unnamed:
        print(f"::error file={CONFIG}::{step} read {file}, which its inputs do not name")
    if unnamed:
        sys.exit(1)
    print(f"{step} read {len(read)} files of the repository, all named by its inputs")


if __name__ == "__main__":
    main()
