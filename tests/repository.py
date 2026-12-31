"""Offline publication checks. Never print raw Git identities or file contents."""
from pathlib import Path
from runpy import run_path
import re
import subprocess
from urllib.parse import unquote


def git(*args):
    return subprocess.check_output(["git", *args]).decode()


files = set(git("ls-files", "-z").split("\0")) - {""}
forbidden = re.compile(
    r"^(?:data/|secrets/|dist/|(?:docker-)?compose(?:\.override)?\.ya?ml$)|"
    r"(?:^|/)(?:\.env(?:\..+)?|state\.json|relay\.token|[^/]+\.(?:key|pem|tgz|log|tar\.gz))$"
)
if any(forbidden.search(name) for name in files - {".env.example"}):
    raise SystemExit("Local configuration, private data or build output is tracked")

links = 0
for name in sorted(files):
    path = Path(name)
    if path.suffix != ".md":
        continue
    source = path.read_text()
    # The project uses inline Markdown links and a small HTML README header.
    prose = re.sub(r"^```.*?^```", "", source, flags=re.M | re.S)
    for link in re.findall(r'\]\(([^) ]+)\)|(?:href|src)="([^"]+)"', prose):
        target = unquote(link[0] or link[1])
        if target.startswith("https://"):
            continue
        file, _, anchor = target.partition("#")
        dest = (path.parent / file if file else path).resolve()
        if not dest.is_relative_to(Path.cwd()) or str(dest.relative_to(Path.cwd())) not in files:
            raise SystemExit(f"Missing or untracked local link in {name}")
        if anchor:
            titles = re.findall(r"^#+ (.+)$", dest.read_text(), re.M)
            if anchor not in [re.sub(r"[^\w -]", "", t.lower()).replace(" ", "-") for t in titles]:
                raise SystemExit(f"Missing local heading in {name}")
        links += 1
print(f"Checked {links} local documentation links")

# Identify records for private review without disclosing addresses or names.
# Public contributors may intentionally use a public email address.
addresses = set()
examples = {}
for record in git("log", "--all", "--format=%H%x00%ae%x00%ce").splitlines():
    sha, author, committer = record.split("\0")
    for role, email in (("author", author), ("committer", committer)):
        if email.lower().endswith("@users.noreply.github.com") or email.lower() == "noreply@github.com":
            continue
        addresses.add(email)
        examples.setdefault(role, []).append(sha[:12])
for role, revisions in examples.items():
    print(f"Review {role} on {len(revisions)} commits. Examples include {', '.join(revisions[:5])}")
print(f"Git identity review across fetched refs: {len(addresses)} distinct addresses outside GitHub noreply")

# Exercise the operator-only privacy check offline. No GitHub access in PR jobs.

review = run_path("scripts/publication.py")["review"]
user = {"email": "123+tester@users.noreply.github.com"}
run = {"head_sha": "current", "head_commit": {"author": user, "committer": {"email": "noreply@github.com"}}}
artifact = {"expired": False, "name": "release", "workflow_run": {"head_sha": "current"}}
release = {"target_commitish": "current"}
pr = {"base": {"sha": "current"}, "head": {"sha": "current"}}
assert not review({"current"}, [run], [artifact], [release], [pr])
run.update(head_sha="old", head_commit={"author": user, "committer": {"email": "pilot@example.org"}})
artifact.update(name="rollback", workflow_run={"head_sha": "old"})
release.update(target_commitish="old")
pr.update(merge_commit_sha="old")
flags = review({"current"}, [run], [artifact, dict(artifact, expired=True)], [release], [pr])
assert len(flags) == 6 and set(flags.values()) == {1}
assert "pilot@example.org" not in str(flags)
assert review({"current"}, [{}], [], [], [])["Runs with incomplete identity metadata"] == 1
