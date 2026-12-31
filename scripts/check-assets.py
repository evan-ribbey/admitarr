"""Only distribute the expected release files. Run before checksumming or upload."""
from pathlib import Path
import sys

assets = {"LICENSE", "THIRD_PARTY_NOTICES.md", "ca-certificates.txt",
          "admitarr.cdx.json", "image.json", "provenance.json"}
for arch in ("amd64", "arm64"):
    assets.update({f"admitarr-relay-linux-{arch}", f"admitarr-relay-windows-{arch}.exe"})
if sys.argv[1:] == ["--sealed"]:
    assets.add("SHA256SUMS")
elif sys.argv[1:]:
    raise SystemExit("Expected --sealed or no arguments")

files = list(Path("dist").iterdir())
if {p.name for p in files} != assets or any(
        p.is_symlink() or not p.is_file() or not p.stat().st_size for p in files):
    raise SystemExit("Unexpected, missing or empty release asset")
for name in ("LICENSE", "THIRD_PARTY_NOTICES.md"):
    if (Path("dist") / name).read_bytes() != Path(name).read_bytes():
        raise SystemExit("Distribution notices differ from the source revision")
if "Mozilla Contributors" not in Path("dist/ca-certificates.txt").read_text():
    raise SystemExit("Review the builder CA notices before releasing")
