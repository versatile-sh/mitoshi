import json
import os
import re
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

OWN = "versatile-sh/mitoshi"


def github(path):
    request = urllib.request.Request(f"https://api.github.com/repos/{path}")
    if token := os.environ.get("GITHUB_TOKEN"):
        request.add_header("Authorization", f"Bearer {token}")
    for wait in (1, 4, None):
        try:
            with urllib.request.urlopen(request, timeout=20) as response:
                return json.load(response)
        except urllib.error.HTTPError as error:
            if error.code < 500 or wait is None:
                raise SystemExit(f"{path}: GitHub answered {error.code}") from None
        except OSError as error:
            if wait is None:
                raise SystemExit(f"{path}: {error}") from None
        time.sleep(wait)


def tag_commit(repo, tag):
    target = github(f"{repo}/git/ref/tags/{tag}")["object"]
    if target["type"] == "tag":
        target = github(f"{repo}/git/tags/{target['sha']}")["object"]
    return target


pins = set()
own = set()
files = [*Path(".github/workflows").glob("*.y*ml"), *Path("action").rglob("action.y*ml")]
for path in files:
    for number, line in enumerate(path.read_text().splitlines(), 1):
        step = re.match(r"^\s*(?:-\s*)?uses:\s*(.*)$", line)
        if not step or step[1].startswith("./"):
            continue
        pin = re.fullmatch(r"([\w.-]+/[\w.-]+)(?:/[\w./-]+)?@([a-f0-9]{40})(?: # (v[\d.]+))?", step[1])
        if not pin or (pin[1] != OWN and not pin[3]):
            raise SystemExit(f"{path}:{number} requires a full action SHA and version tag")
        if pin[3]:
            pins.add(pin.groups())
        else:
            own.add(pin[2])

if not pins:
    raise SystemExit("No action pins found")
if "--form" in sys.argv[1:]:
    print(f"{len(pins)} actions pinned by commit and version")
    raise SystemExit(0)
for repo, expected, tag in sorted(pins):
    target = tag_commit(repo, tag)
    if target["type"] != "commit" or target["sha"] != expected:
        raise SystemExit(f"{repo} {tag} resolves to {target}, expected commit {expected}")
    print(repo, tag, expected)
for commit in sorted(own):
    state = github(f"{OWN}/compare/{commit}...main")["status"]
    if state not in ("ahead", "identical"):
        raise SystemExit(f"{OWN} {commit} is not in the history of main: {state}")
    print(OWN, "main", commit)
