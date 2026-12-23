#!/usr/bin/env python3
"""Publish the pushed main commit via GitHub Actions, without local Docker or registry credentials."""
import argparse
import json
import re
import secrets
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
REPO = "tongyichu/track_server"
WORKFLOW = "server-image.yml"
API = f"https://api.github.com/repos/{REPO}/actions"


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def api(path):
    # The public runs API needs no local GitHub token or access to workflow logs.
    result = subprocess.check_output([
        "curl", "-fsS", "--max-time", "20", "--retry", "2", f"{API}/{path}"
    ])
    return json.loads(result)


def check_main(sha):
    remote = git("remote", "get-url", "--push", "origin").removesuffix(".git")
    if remote not in (f"git@github.com:{REPO}", f"https://github.com/{REPO}", f"ssh://git@github.com/{REPO}"):
        sys.exit("Unexpected origin for Track Server.")
    if git("branch", "--show-current") != "main" or git("status", "--porcelain"):
        sys.exit("Publish only from a clean main checkout.")
    if git("ls-remote", "origin", "refs/heads/main").split()[0] != sha:
        sys.exit("The release commit must match remote main.")


def wait_for_image(sha, run_id, tag):
    deadline = time.monotonic() + 1800
    last = None
    while time.monotonic() < deadline:
        if run_id is None:
            runs = api(f"workflows/{WORKFLOW}/runs?head_sha={sha}&event=push&per_page=30")
            run = next((r for r in runs["workflow_runs"] if r["display_title"] == f"Track Server · {tag}"), None)
            if not run:
                time.sleep(10)
                continue
            run_id = run["id"]
        else:
            run = api(f"runs/{run_id}")
        if (run["head_sha"] != sha or run["path"] != f".github/workflows/{WORKFLOW}"
                or run["head_repository"]["full_name"] != REPO or run["event"] not in ("push", "workflow_dispatch")):
            sys.exit("Unexpected build source. Production update blocked.")
        if last != run["status"]:
            print(run["html_url"], run["status"], flush=True)
            last = run["status"]
        if last == "completed":
            jobs = api(f"runs/{run_id}/attempts/{run['run_attempt']}/jobs")["jobs"]
            if run["conclusion"] != "success":
                failed = [step["name"] for job in jobs for step in job.get("steps", []) if step["conclusion"] == "failure"]
                sys.exit(f"Image build {run['conclusion']}. Failed steps: {', '.join(failed)}. Production unchanged.")
            for job in jobs:
                match = re.fullmatch(r"Manifest (sha256:[0-9a-f]{64})", job["name"])
                if job["conclusion"] == "success" and match:
                    check_main(sha)
                    print(f"commit={sha}\ndigest={match[1]}")
                    return
            sys.exit("No verified image digest. Production update blocked.")
        time.sleep(35)
    sys.exit("Timed out. Inspect the existing run before retrying.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-id", type=int, help="Check an existing build without pushing a new tag")
    args = parser.parse_args()
    sha = git("rev-parse", "HEAD")
    check_main(sha)
    tag = None
    if args.run_id is None:
        tag = f"server-image-{sha[:12]}-{secrets.token_hex(4)}"
        print(f"Requesting image for {sha} via {tag}", flush=True)
        git("push", "origin", f"{sha}:refs/tags/{tag}")
    wait_for_image(sha, args.run_id, tag)


if __name__ == "__main__":
    try:
        main()
    except (subprocess.CalledProcessError, ValueError, KeyError, TypeError, IndexError) as error:
        sys.exit(f"Cloud image verification stopped: {error}")
