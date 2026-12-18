import json
import re
import subprocess
from pathlib import Path


def github_object(repo, path):
    url = f"https://api.github.com/repos/{repo}/git/{path}"
    response = subprocess.check_output(["curl", "-q", "-fsS", "--retry", "2", "--max-time", "20", url])
    return json.loads(response)["object"]


pins = set()
files = [*Path(".github/workflows").glob("*.y*ml"), *Path("action").rglob("action.y*ml")]
for path in files:
    for number, line in enumerate(path.read_text().splitlines(), 1):
        step = re.match(r"^\s*(?:-\s*)?uses:\s*(.*)$", line)
        if not step or step[1].startswith("./"):
            continue
        pin = re.fullmatch(r"([\w.-]+/[\w.-]+)(?:/[\w./-]+)?@([a-f0-9]{40}) # (v[\d.]+)", step[1])
        if not pin:
            raise SystemExit(f"{path}:{number} requires a full action SHA and version tag")
        pins.add(pin.groups())

if not pins:
    raise SystemExit("No action pins found")
for repo, expected, tag in sorted(pins):
    target = github_object(repo, f"ref/tags/{tag}")
    if target["type"] == "tag":
        target = github_object(repo, "tags/" + target["sha"])
    if target["type"] != "commit" or target["sha"] != expected:
        raise SystemExit(f"{repo} {tag} resolves to {target}, expected commit {expected}")
    print(repo, tag, expected)
