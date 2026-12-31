"""Inspect the regular files in a single-platform Docker save archive."""
import json
import shutil
import sys
import tarfile
import tempfile

with tempfile.TemporaryFile() as stream:
    shutil.copyfileobj(sys.stdin.buffer, stream)
    stream.seek(0)
    with tarfile.open(fileobj=stream) as archive:
        image, = json.load(archive.extractfile("manifest.json"))
        layer, = image["Layers"]
        with tarfile.open(fileobj=archive.extractfile(layer), mode="r|*") as root:
            files = []
            for item in root:
                if item.isdir():
                    continue
                files.append(item)
                if item.isfile():
                    header = root.extractfile(item).read(20)
                    arch = sys.argv[1] if len(sys.argv) > 1 else "amd64"
                    machine = {"amd64": 62, "arm64": 183}[arch]
                    if header[:6] != b"\x7fELF\x02\x01" or int.from_bytes(header[18:20], "little") != machine:
                        raise SystemExit("Unexpected executable architecture")
            if (len(files) != 1 or files[0].name.removeprefix("./") != "admitarr"
                    or not files[0].isfile() or not files[0].mode & 0o001):
                raise SystemExit("Expected only the executable in the scratch layer")
