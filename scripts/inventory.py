"""Build the release inventory from the actual Go executables, including scratch layers."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

out = Path("dist")
version = Path("VERSION").read_text().strip()
rev = os.environ["GITHUB_SHA"]
repo = "https://github.com/evan-ribbey/admitarr"
run = f"{repo}/actions/runs/{os.environ['GITHUB_RUN_ID']}/attempts/{os.environ['GITHUB_RUN_ATTEMPT']}"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write(name, obj):
    (out / name).write_text(json.dumps(obj, indent=2, sort_keys=True) + "\n")


def inventory(work):
    components = {}
    deps = []
    roots = work / "roots.pem"
    ca_hash = sha(roots)
    components["roots"] = dict(type="file", name="ca-certificates.crt",
                              hashes=[{"alg": "SHA-256", "content": ca_hash}])
    binaries = [work / ("admitarr-linux-" + arch) for arch in ("amd64", "arm64")]
    binaries += [out / f"admitarr-relay-{system}-{arch}{ext}"
                 for system, ext in [("linux", ""), ("windows", ".exe")] for arch in ("amd64", "arm64")]
    for path in binaries:
        info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", path]))
        settings = {v["Key"]: v["Value"] for v in info["Settings"]}
        relay = path.parent == out
        command = "admitarr-relay" if relay else "admitarr"
        target = f"{settings['GOOS']}-{settings['GOARCH']}"
        if (info["Path"] != f"github.com/evan-ribbey/admitarr/cmd/{command}"
                or settings["CGO_ENABLED"] != "0" or info.get("Deps")
                or path.stem != f"{command}-{target}"):
            raise SystemExit(f"Unexpected build or dependency in {path.name}. Review the inventory.")
        go = info["GoVersion"]
        components[go] = dict(type="library", name="Go standard library", version=go,
                              purl=f"pkg:golang/stdlib@{go}")
        components[path.name] = dict(type="application", name=path.name, version=version,
                                     licenses=[{"license": {"id": "MIT"}}],
                                     hashes=[{"alg": "SHA-256", "content": sha(path)}])
        if not relay and roots.read_bytes() not in path.read_bytes():
            raise SystemExit("Embedded CA bundle differs from builder")
        deps.append({"ref": path.name, "dependsOn": [go] if relay else [go, "roots"]})
    write("admitarr.cdx.json", {"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
          "components": [{"bom-ref": key, **value} for key, value in components.items()],
          "dependencies": deps})


def provenance():
    image = json.loads((out / "image.json").read_text())
    if image["revision"] != rev or image["version"] != version:
        raise SystemExit("Unexpected image metadata")
    subjects = [{"name": image["image"], "digest": {"sha256": image["digest"].split(":")[1]}}]
    subjects.extend({"name": p.name, "digest": {"sha256": sha(p)}} for p in sorted(out.iterdir())
                    if p.name not in ("provenance.json", "SHA256SUMS"))
    write("provenance.json", {
        "_type": "https://in-toto.io/Statement/v1", "subject": subjects,
        "predicateType": "https://slsa.dev/provenance/v1",
        "predicate": {"buildDefinition": {
            "buildType": f"{repo}/blob/{rev}/.github/workflows/release.yml",
            "externalParameters": {"version": version, "ref": os.environ["GITHUB_REF"]},
            "resolvedDependencies": [
                {"uri": "git+" + repo, "digest": {"gitCommit": rev}},
                {"uri": "docker://" + image["builder"].split("@")[0],
                 "digest": {"sha256": image["builder"].split("@sha256:")[1]}}]},
            "runDetails": {"builder": {"id": f"{repo}/actions/workflows/release.yml"},
                           "metadata": {"invocationId": run}}}})


if __name__ == "__main__":
    if len(sys.argv) == 2:
        inventory(Path(sys.argv[1]))
    else:
        provenance()
