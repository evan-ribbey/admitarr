"""Read-only, local pre-publication review. Never print emails, SHAs or raw metadata."""
import argparse
from collections import Counter
import json
import re
import subprocess


def pages(repo, path, key=None):
    sep = "&" if "?" in path else "?"
    output = subprocess.check_output([
        "gh", "api", "--hostname", "github.com", "--paginate", "--slurp",
        f"repos/{repo}/{path}{sep}per_page=100",
    ])
    batches = json.loads(output)
    if not isinstance(batches, list) or not batches:
        raise ValueError("Missing API response")
    rows = []
    for page in batches:
        batch = page[key] if key else page
        if not isinstance(batch, list):
            raise ValueError("Unexpected API response")
        rows.extend(batch)
    if key and len(rows) != batches[0]["total_count"]:
        raise ValueError("Incomplete or changing results")
    return rows


def review(commits, runs, artifacts, releases, pulls):
    findings = Counter()
    for run in runs:
        commit = run.get("head_commit") or {}
        if run.get("head_sha") not in commits:
            findings["Runs outside reviewed history"] += 1
        addresses = [(commit.get(role) or {}).get("email") for role in ("author", "committer")]
        if any(email and not email.lower().endswith("@users.noreply.github.com")
               and email.lower() != "noreply@github.com" for email in addresses):
            findings["Runs with email outside GitHub noreply"] += 1
        if not all(addresses):
            findings["Runs with incomplete identity metadata"] += 1
    for artifact in artifacts:
        if artifact["expired"]:
            continue
        if (artifact.get("workflow_run") or {}).get("head_sha") not in commits:
            findings["Retained artifacts outside reviewed history"] += 1
        if re.search(r"backup|rollback|bundle|mirror", artifact["name"], re.I):
            findings["Possible history or backup artifacts"] += 1
    for release in releases:
        if release["target_commitish"] not in commits:
            findings["Release targets outside reviewed history or named by branch"] += 1
    for pr in pulls:
        refs = [pr["base"]["sha"], pr["head"]["sha"]]
        if pr.get("merge_commit_sha"):
            refs.append(pr["merge_commit_sha"])
        if any(sha not in commits for sha in refs):
            findings["Pull requests referencing other history"] += 1
    return findings


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repo", help="GitHub owner/repository to inspect")
    repo = parser.parse_args().repo
    if not re.fullmatch(r"[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+", repo):
        parser.error("Expected owner/repository")
    if subprocess.check_output(["git", "rev-parse", "--is-shallow-repository"]).strip() != b"false":
        raise SystemExit("Use a complete checkout with the reviewed tags.")
    commits = set(subprocess.check_output(["git", "rev-list", "HEAD", "--tags"], text=True).splitlines())
    try:
        findings = review(commits, pages(repo, "actions/runs", "workflow_runs"),
                          pages(repo, "actions/artifacts", "artifacts"), pages(repo, "releases"),
                          pages(repo, "pulls?state=all"))
    except (OSError, subprocess.CalledProcessError, KeyError, TypeError, ValueError, AttributeError):
        raise SystemExit("Incomplete review. Check GitHub CLI access and retry.") from None
    for label, count in sorted(findings.items()):
        print(f"{label}: {count}")
    if findings:
        raise SystemExit("Review flagged records privately before changing visibility.")
    print("No metadata flags. Still inspect logs, artifact contents, comments and package history.")


if __name__ == "__main__":
    main()
