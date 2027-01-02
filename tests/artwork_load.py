"""Exercise the two services with three full-size uploads and concurrent guests.

Use an isolated Linux runner with free loopback ports 8484 and 8487.
"""
import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
import http.client
import json
import os
from pathlib import Path
import secrets
import subprocess
import tempfile
import time


def request(path, body=None, key=None):
    port = 8487 if key else 8484
    headers = {}
    if key:
        headers = {"Content-Type": "application/json", "Origin": "http://127.0.0.1:8487",
                   "Authorization": "Bearer " + key}
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=45)
    try:
        conn.request("POST" if key else "GET", path, body, headers)
        result = conn.getresponse()
        assert result.status in (200, 204), (path, result.status)
        return result.read()
    finally:
        conn.close()


def start(stack, args, root, mode, key):
    env = dict(ADMITARR_LOOPBACK_ONLY="true", ADMITARR_URL="https://welcome.example.org",
               ADMITARR_POCKET="https://id.example.org", ADMITARR_JELLYFIN="https://media.example.org",
               ADMITARR_SEERR="https://requests.example.org", ADMITARR_BRAND_NAME="Load fixture",
               ADMITARR_BRAND_LOGO="sample.svg", ADMITARR_BRAND_BACKGROUND="sample.svg",
               ADMITARR_BRAND_PREVIEW="sample.svg", GOMEMLIMIT="360MiB" if key else "176MiB")
    env["ADMITARR_DATA"] = "/data" if args.image else str(root)
    if key:
        env["ADMITARR_ADMIN_KEY_FILE"] = env["ADMITARR_DATA"] + "/key"
    if args.image:
        limit = "512m" if key else "256m"
        cmd = ["docker", "run", "--detach", "--network", "host", "--read-only", "--cap-drop", "ALL",
               "--no-healthcheck", "--memory", limit, "--memory-swap", limit,
               "--user", f"{os.getuid()}:{os.getgid()}", "-v", f"{root}:/data"]
        if not key:
            cmd += ["-v", f"{root}/branding:/data/branding:ro"]
        for name, value in env.items():
            cmd += ["-e", name + "=" + value]
        container = subprocess.check_output(cmd + [args.image, mode], text=True).strip()
        stack.callback(subprocess.run, ["docker", "rm", "-f", container], check=True)
    else:
        proc = stack.enter_context(subprocess.Popen([args.binary, mode], env=env))
        stack.callback(proc.terminate)
    for _ in range(150):
        try:
            if key:
                assert json.loads(request("/branding", b"{}", key))["Defaults"]["Site"] == "Load fixture"
            else:
                assert b"Load fixture" in request("/")
            return
        except OSError:
            time.sleep(.1)
    raise RuntimeError(mode + " did not start")


def run(args, root, stack):
    key = secrets.token_hex(32)
    (root / "key").write_text(key)
    art = root / "branding"
    art.mkdir()
    # Keep individual XML tokens small while filling the full Pocket ID allowance.
    head = b'<svg xmlns="http://www.w3.org/2000/svg" width="50" height="50"><rect width="50" height="50"/>'
    block = b"<!--" + b"x" * 1000 + b"-->"
    size = 10 * 1024 * 1024
    svg = (head + block * ((size - len(head) - 6) // len(block))).ljust(size - 6) + b"</svg>"
    assert len(svg) == size
    (art / "sample.svg").write_bytes(svg)
    start(stack, args, root, "admin", key)
    start(stack, args, root, "serve", None)
    fields = ("Logo", "Background", "Preview")
    images = dict.fromkeys(fields, base64.b64encode(svg).decode())

    def guest(field):
        assert site.encode() in request("/")
        assert request("/assets/" + field.lower()) == svg

    with ThreadPoolExecutor(max_workers=8) as pool:
        for i in range(3):
            site = f"Fixture cinema {i}"
            revision = json.loads(request("/branding", b"{}", key))["Revision"]
            body = json.dumps(dict(Revision=revision, Overrides=dict(Site=site, **images))).encode()
            assert json.loads(request("/branding/save", body, key)) is True
            assert json.loads(request("/branding", b"{}", key))["Overrides"]["Site"] == site
            list(pool.map(guest, fields * 4))
            print(f"Round {i+1} passed with three 10 MiB images and 12 guest reads", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--binary")
    source.add_argument("--image")
    with tempfile.TemporaryDirectory() as directory, ExitStack() as cleanup:
        run(parser.parse_args(), Path(directory), cleanup)
