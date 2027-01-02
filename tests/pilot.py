"""Disposable HTTPS household rehearsal. No installed services or real credentials."""
import datetime
import http.client
import http.server
import json
import os
from pathlib import Path
import ssl
import secrets
import subprocess as sp
import sys
import tempfile
import threading
import time
from contextlib import ExitStack, closing

from playwright.sync_api import sync_playwright
from theme import check_large_labels, check_theme

BINARY = str(Path(sys.argv[1]).resolve())
UID = "12345678123412341234123456789abc"
GROUP = "10000000-0000-0000-0000-000000000001"
LOGIN = "Aa99Bb88Cc77"
SECRET = "abcdef001234"
events, sessions, leaks = [], [], []
users = [dict(Id="a"*32, Name="host", Policy=dict(IsAdministrator=True, IsDisabled=False))]
account = {}
enrolled = False
approved = False


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def body(self):
        return self.rfile.read(int(self.headers.get("Content-Length", 0)))

    def reply(self, data, status=200, cookies=()):
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        for cookie in cookies:
            self.send_header("Set-Cookie", cookie + "; Secure; SameSite=Strict; Path=/")
        self.end_headers()
        self.wfile.write(json.dumps(data).encode())

    def proxy(self, port):
        body = self.body()
        if any(v in self.path + str(self.headers) + body.decode()
               for v in (SECRET, LOGIN, "654321", "523147", "159753", "fixture-session")):
            leaks.append("sensitive fixture sent to " + ("wizard" if port == 8484 else "helper"))
        with closing(http.client.HTTPConnection("127.0.0.1", port, timeout=10)) as conn:
            conn.request(self.command, self.path, body, dict(self.headers))
            response = conn.getresponse()
            payload = response.read()
            if self.path == getattr(self.server, "lose_response", None):
                self.server.lose_response = False
                self.send_error(502)
                return
            self.send_response(response.status)
            for k, v in response.getheaders():
                if k.lower() not in ("transfer-encoding", "connection", "content-length"):
                    self.send_header(k, v)
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)


class Wizard(Handler):
    def do_GET(self):
        path = self.path.split("?", 1)[0]
        self.proxy(8487 if path == "/admin" or path.startswith("/admin/") else 8484)

    do_POST = do_GET


class Pocket(Handler):
    def do_POST(self):
        assert self.headers["X-API-Key"] == "operator-fixture"
        body = json.loads(self.body())
        if self.path == "/api/admin/users":
            assert not account and body["userGroupIds"] == [GROUP] and not body["isAdmin"]
            account.update(body, disabled=False, userGroups=[dict(id=GROUP)])
            self.reply(account, 201)
        else:
            assert self.path == f"/api/admin/users/{account['id']}/one-time-access-token"
            self.reply(dict(token=LOGIN), 201)

    def do_GET(self):
        if self.path.startswith("/api/application-"):
            if any(self.headers.get(k) for k in ("X-API-Key", "Cookie", "Authorization")):
                leaks.append("credential sent to public branding endpoint")
            if self.path == "/api/application-configuration":
                self.reply([dict(key="appName", value="Household Login")])
            elif self.path in ("/api/application-assets/square-logo?default=false",
                               "/api/application-assets/background?default=false"):
                self.send_response(200)
                if "background" in self.path:
                    self.send_header("Content-Type", "image/svg+xml")
                    self.end_headers()
                    self.wfile.write(b'<svg xmlns="http://www.w3.org/2000/svg" width="3840" height="2160"><rect width="100%" height="100%" fill="#123456"/><script>document.title="ran"</script></svg>')
                else:
                    self.send_header("Content-Type", "image/png")
                    self.end_headers()
                    self.wfile.write((Path(__file__).resolve().parents[1] / "docs/assets/social-preview.png").read_bytes())
            else:
                self.send_error(404)
            return
        if self.path == "/lc/" + LOGIN:
            self.reply({})
            return
        assert self.headers["X-API-Key"] == "reader-fixture"
        assert self.path == f"/api/admin/users/{account['id']}/webauthn-credentials"
        if getattr(self.server, "unavailable", False):
            self.reply({}, 503)
            return
        self.reply([dict(id="passkey")] if enrolled else [])


class PublicJellyfin(Handler):
    def do_GET(self):
        # Some Chromium builds fetch the site icon automatically.
        if any(k in self.headers for k in ("Authorization", "X-Emby-Token", "X-API-Key")) or any(
                marker in str(self.headers) for marker in ("jf-fixture", "operator-fixture", "reader-fixture", LOGIN, SECRET)):
            leaks.append("credential header on public Jellyfin")
        elif self.path not in ("/web/", "/favicon.ico"):
            leaks.append("unexpected public Jellyfin path")
        else:
            self.reply({})
            return
        self.send_error(403)


class Jellyfin(Handler):
    def do_GET(self):
        assert self.headers["Authorization"] == 'MediaBrowser Token="jf-fixture"'
        if getattr(self.server, "unavailable", False):
            self.reply({}, 503)
            return
        self.reply({"/Users": users, "/Sessions": sessions,
                    "/TwoFactorAuth/AuditLog?limit=100": events}[self.path])


class Seerr(Handler):
    def do_GET(self):
        assert "__Host-admitarr" not in self.headers.get("Cookie", "")
        if self.path.startswith("/onboard/"):
            self.proxy(8485)
            return
        route = self.path.removeprefix("/api/v1/auth/")
        cookies = ["XSRF-TOKEN=csrf"]
        if route == "me":
            if "connect.sid=fixture-session" not in self.headers.get("Cookie", ""):
                self.reply(dict(status=403), 403, cookies)
                return
            data = dict(id=88, jellyfinUserId=UID)
        else:
            verb = route.removeprefix("jellyfin/quickconnect/")
            if self.command == "POST":
                assert self.headers["X-XSRF-TOKEN"] == "csrf"
            if verb == "initiate":
                data = dict(secret=SECRET, code="654321")
            elif verb == "check?secret=" + SECRET:
                data = dict(authenticated=approved)
            else:
                assert verb == "authenticate" and approved
                assert json.loads(self.body()) == dict(secret=SECRET)
                cookies.append("connect.sid=fixture-session; HttpOnly")
                data = dict(id=88)
        self.reply(data, cookies=cookies)

    do_POST = do_GET


def connect(device, client, method):
    stamp = now()
    events.append(dict(UserId=UID, Username="guest", DeviceId=device, Timestamp=stamp,
                       Method=method, Result=2))
    sessions.append(dict(UserId=UID, UserName="guest", DeviceId=device, Id="session-"+device,
                         Client=client, LastActivityDate=stamp))


def run(tmp, stack):
    global enrolled, approved
    cert, key = tmp/"cert.pem", tmp/"key.pem"
    sp.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
            "-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1",
            "-keyout", key, "-out", cert], check=True, stderr=sp.DEVNULL)
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(cert, key)
    env = {k: v for k, v in os.environ.items() if not k.startswith("ADMITARR_")}
    for name, cls in [("URL", Wizard), ("POCKET", Pocket), ("JELLYFIN", PublicJellyfin),
                      ("JELLYFIN_API", Jellyfin), ("SEERR", Seerr)]:
        service = stack.enter_context(http.server.ThreadingHTTPServer(("127.0.0.1", 0), cls))
        service.socket = tls.wrap_socket(service.socket, server_side=True)
        threading.Thread(target=service.serve_forever, daemon=True).start()
        stack.callback(service.shutdown)
        host = "localhost" if cls == Wizard else "127.0.0.1"
        env["ADMITARR_"+name] = f"https://{host}:{service.server_port}"
        if cls == Wizard:
            wizard = service
        elif cls == Pocket:
            reader = service
        elif cls == Jellyfin:
            observer = service

    def fixture(name):
        path = tmp/name
        path.write_text(name+"-fixture")
        return str(path)

    env.update(ADMITARR_DATA=str(tmp), ADMITARR_CA_FILE=str(cert), ADMITARR_SEERR_BRIDGE="true",
               ADMITARR_JELLYFIN_PROVIDER="home", ADMITARR_JELLYFIN_KEY_FILE=fixture("jf"),
               ADMITARR_POCKET_KEY_FILE=fixture("reader"), ADMITARR_LOOPBACK_ONLY="true")
    logs = stack.enter_context((tmp/"log").open("wb"))

    def cli(*args, binary=BINARY, **extra):
        return sp.check_output([binary, *args], env={**env, **extra}, stderr=logs).decode().strip()

    def start(command, health, **extra):
        proc = sp.Popen([BINARY, command], env={**env, **extra}, stdout=logs, stderr=logs)
        def stop():
            if proc.poll() is None:
                proc.terminate()
                proc.wait(timeout=12)
        stack.callback(stop)
        for _ in range(60):
            assert proc.poll() is None
            try:
                cli(health, **extra)
                return stop
            except (sp.CalledProcessError, ConnectionRefusedError):
                time.sleep(.1)
        raise RuntimeError("Health check timed out")

    # Exercise an encrypted invitation issued by an older build before
    # booting the candidate. Never run old and new writers together.
    issuer = str(Path(sys.argv[2]).resolve()) if len(sys.argv) == 3 else BINARY
    url = cli("provision", "-username", "guest", "-first", "Alex", ADMITARR_OPERATOR_KEY_FILE=fixture("operator"),
              ADMITARR_POCKET_GROUP_ID=GROUP, binary=issuer)
    stop = start("serve", "healthcheck", ADMITARR_BRAND_FROM_POCKET_ID="true")
    start("seerr-bridge", "bridge-healthcheck")
    assert "credential present: false" in cli("doctor", account["id"])
    browser = stack.enter_context(sync_playwright()).chromium.launch(
        executable_path=os.getenv("CHROMIUM_BIN"))
    stack.callback(browser.close)
    # Same HTTPS host, two loopback services. Preserve the prefix at the proxy.
    console_key = secrets.token_hex(32)
    (tmp / "admin-key").write_text(console_key)
    welcome = env["ADMITARR_URL"]
    stop_admin = start("admin", "admin-healthcheck", ADMITARR_BRAND_FROM_POCKET_ID="true", ADMITARR_ADMIN_ORIGIN=welcome,
                       ADMITARR_ADMIN_BASE_PATH="/admin", ADMITARR_ADMIN_KEY_FILE=str(tmp / "admin-key"))
    shared = browser.new_context(ignore_https_errors=True)
    panel = shared.new_page()
    panel.set_default_timeout(10000)
    panel.goto(welcome + "/admin")
    assert panel.url == welcome + "/admin/"
    panel.fill("#key", console_key)
    panel.click("#login button")
    panel.click("#create")
    panel.fill("[name=Name]", "Shared host")
    panel.click("#issue")
    panel.wait_for_selector("#link")
    sample = panel.input_value("#link")
    assert sample.startswith(welcome + "/#")
    panel.click("#close")
    guest = shared.new_page()
    check_theme(panel, guest, welcome, env["ADMITARR_SEERR"])
    guest.goto(welcome)
    guest.get_by_text("Have an invitation?", exact=True).wait_for()
    assert guest.locator(".brand span").inner_text() == "Household Login"
    assert guest.locator("body").get_attribute("data-provider") == "Household Login"
    for selector in [".brand img", "img.landscape"]:
        assert guest.locator(selector).evaluate("img => img.naturalWidth > 0 && img.src.startsWith(location.origin + '/assets/')")
    assert guest.locator("img.landscape").evaluate("img => img.naturalWidth") == 3840
    asset = guest.goto(welcome + "/assets/background")
    assert "sandbox" in asset.headers["content-security-policy"] and guest.title() != "ran"
    guest.goto(welcome + "/#incomplete")
    guest.get_by_text("Check your invitation link", exact=True).wait_for()
    assert "#" not in guest.url
    panel.click("#customize")
    panel.locator("#editor").wait_for(state="visible")
    assert panel.locator("#branding [name=Provider]").get_attribute("placeholder") == "Household Login"
    panel.fill("#branding [name=Provider]", "Family Login")
    panel.fill("#branding [name=Title]", "Family cinema")
    panel.locator("#branding summary").filter(has_text="Logo").click()
    panel.set_input_files("#branding input[name=Preview]", str(Path(__file__).resolve().parents[1] / "internal/web/assets/preview.jpg"))
    panel.click("#branding button.primary")
    panel.locator("#editor").wait_for(state="hidden")
    guest.goto(sample)
    guest.get_by_text("Family cinema", exact=True).wait_for()
    assert "Family Login" in guest.locator("#controls").inner_text()
    assert "Family cinema" in guest.locator('meta[property="og:title"]').get_attribute("content")
    with guest.expect_response(welcome + "/api/redeem") as redemption:
        guest.get_by_text("Continue setup", exact=True).click()
    assert redemption.value.ok
    guest.get_by_text("Use your Family Login account").wait_for()
    assert "Pocket ID" not in guest.locator("body").inner_text()
    assert r"\n" not in guest.locator("#body").inner_text()
    guest.get_by_text("Next", exact=True).click()
    guest.get_by_text("I see a password box", exact=True).click()
    guest.get_by_text("Look for the “Family Login”").wait_for()
    guest.get_by_text("Jellyfin says I don’t have access", exact=True).click()
    guest.get_by_text("I signed in to Family Login").wait_for()
    guest.get_by_text("Back", exact=True).click()
    panel.click("#customize")
    panel.click("#defaults")
    panel.click("#branding button.primary")
    panel.locator("#editor").wait_for(state="hidden")
    panel.click("#refresh")
    panel.locator(".row").filter(has_text="Shared host").filter(has_text="Started").click()
    panel.click("#revoke")
    panel.click("#apply")
    panel.locator(".row").filter(has_text="Shared host").wait_for(state="detached")
    guest.reload()
    assert guest.locator("body").get_attribute("data-provider") == "Household Login"
    shared.close()
    stop_admin()
    stop()
    stop = start("serve", "healthcheck")
    print("Shared HTTPS admin, guest invite and revoke passed")
    ctx = browser.new_context(ignore_https_errors=True, viewport={"width": 375, "height": 812},
                              is_mobile=True, has_touch=True, device_scale_factor=2)
    ctx.set_default_timeout(14000)
    page = ctx.new_page()
    errors = []
    ctx.on("page", lambda tab: tab.on("pageerror", lambda e: errors.append(str(e))))
    page.on("pageerror", lambda e: errors.append(str(e)))
    ctx.on("request", lambda req: leaks.append("browser used private API")
           if req.url.startswith(env["ADMITARR_JELLYFIN_API"] + "/") else None)
    text = page.get_by_text

    def layout(step=None):
        if step is not None:
            page.locator('[aria-current="step"]').filter(has_text=step).wait_for()
        for width in (320, 375, 768, 1280, 375):
            page.set_viewport_size(dict(width=width, height=812))
            if step and width == 320:
                check_large_labels(page, "#steps")
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            assert page.evaluate("""Array.from(document.querySelectorAll('button,a,input,summary'))
                .every(el => !el.getClientRects().length || el.getBoundingClientRect().height >= 44)""")

    def capture(name, scheme):
        # Only the disposable pilot produces documentation screenshots.
        if not os.getenv("RUNNER_TEMP"):
            return
        page.emulate_media(color_scheme=scheme)
        page.wait_for_function("value => document.documentElement.dataset.theme === value", arg=scheme)
        page.locator("main").screenshot(path=str(Path(os.environ["RUNNER_TEMP"]) / f"guest-{name}.png"))

    page.goto(url)
    text("Continue setup", exact=True).wait_for()
    assert "#" not in page.url and "progress=0/4" in cli("list") and "link=unused" in cli("list")
    layout()
    text("Continue setup", exact=True).click()
    layout("Passkey")
    assert page.locator("#controls .primary").count() == 1
    capture("passkey", "light")
    # A blocked first popup must not consume the only copy of the handoff.
    page.evaluate("window.savedOpen = window.open; window.open = () => null")
    text("Set up Pocket ID", exact=True).press("Enter")
    text("Try opening setup again", exact=True).wait_for()
    assert page.locator("h1").evaluate("el => el === document.activeElement")
    page.keyboard.press("Tab")
    assert text("Try opening setup again", exact=True).evaluate("el => el === document.activeElement")
    assert LOGIN not in page.content() + page.evaluate("JSON.stringify([history.state,localStorage,sessionStorage])")
    page.evaluate("window.open = window.savedOpen; delete window.savedOpen")
    with ctx.expect_page() as pocket:
        text("Try opening setup again", exact=True).click()
    pocket.value.wait_for_load_state()
    assert pocket.value.url == env["ADMITARR_POCKET"]+"/lc/"+LOGIN
    pocket.value.close()
    reader.unavailable = True
    text("Check passkey", exact=True).click()
    text("We couldn’t check your passkey.").wait_for()
    assert text("Next", exact=True).is_enabled() and "progress=0/4" in cli("list")
    reader.unavailable = False
    wizard.lose_response = "/api/advance"
    enrolled = True
    text("Check passkey", exact=True).click()
    text("Connection interrupted").wait_for()
    text("Check sign-in").wait_for()
    layout("Jellyfin")
    observer.unavailable = True
    text("Check sign-in", exact=True).click()
    text("We couldn’t check your sign-in.").wait_for()
    assert text("I see my library", exact=True).is_enabled() and "progress=1/4" in cli("list")
    observer.unavailable = False
    assert "credential-present" in cli("list")
    stop()
    stop = start("serve", "healthcheck")
    page.reload()
    text("Check sign-in").wait_for()
    users.append(dict(Id=UID, Name="guest", Policy=dict(IsAdministrator=False, IsDisabled=False)))
    connect("phone", "Jellyfin Web", "oidc:home")
    print("Provisioning, lost response and restart passed", flush=True)

    def approval(tab, label, code):
        with ctx.expect_page() as popup:
            tab.get_by_text(label, exact=True).click()
        popup.value.wait_for_load_state()
        assert popup.value.url == env["ADMITARR_JELLYFIN"]+"/web/#/quickconnect?code="+code
        popup.value.close()
        tab.bring_to_front()

    layout("TV")
    text("Can’t open Quick Connect?", exact=True).click()
    text("approve only your own device").wait_for()
    text("Can’t open Quick Connect?", exact=True).click()
    assert page.locator(".server span").inner_text() == env["ADMITARR_JELLYFIN"]
    page.locator(".server span").evaluate("el => el.textContent = 'https://media.example.com'")
    text("My TV is connected", exact=True).wait_for()
    text("Skip TV setup", exact=True).wait_for()
    capture("tv", "dark")
    field = page.get_by_label("Code from your TV")
    field.fill("123")
    field.press("Enter")
    text("Enter the six characters shown on your TV.", exact=True).wait_for()
    assert field.get_attribute("aria-invalid") == "true"
    assert "progress=2/4" in cli("list")
    for device, code in [("Android TV", "523147"), ("Roku", "159753")]:
        page.get_by_placeholder("TV code").fill(code)
        if device == "Android TV":
            page.evaluate("window.savedOpen = window.open; window.open = () => null")
            text("Review in Jellyfin", exact=True).click()
            text("Waiting for Quick Connect approval").wait_for()
            assert field.input_value() == code
            page.evaluate("window.open = window.savedOpen; delete window.savedOpen")
        with page.expect_response(lambda r: r.url == welcome + "/api/advance" and
                                  r.request.post_data_json["action"] == "tv-start"):
            approval(page, "Review in Jellyfin", code)
        text("Waiting for Quick Connect approval").wait_for()
        if device == "Android TV":
            # Hold a poll in a second tab. Intercept its Skip so the real
            # session stays on step 2 for the rest of the rehearsal.
            second = ctx.new_page()
            attempts = []

            def skip_during_check(route):
                attempts.append(route.request.post_data_json)
                if len(attempts) == 1:
                    second.get_by_text("Skip TV setup", exact=True).click()
                    route.fulfill(status=202)
                else:
                    route.fulfill(status=424)

            second.route(welcome + "/api/advance", skip_during_check)
            second.goto(welcome)
            second.get_by_text("We couldn’t check your TV.").wait_for()
            assert attempts == [{"step": 2, "action": "tv-check"}, {"step": 2, "action": "skip"}]
            second.close()
            page.bring_to_front()
        field.fill("333444")
        connect(device, "Jellyfin "+device, "quickconnect")
        text("Approved in Jellyfin.").wait_for()
        assert field.input_value() == "333444" and field.evaluate("el => el === document.activeElement")
        page.reload()
        text("Approved in Jellyfin.").wait_for()
        assert not field.input_value()
        assert "progress=2/4" in cli("list")
        sessions[-1]["LastActivityDate"] = now()
        text("Connect another TV").wait_for()
        if device == "Android TV":
            text("Connect another TV").click()
        print(device, "passed", flush=True)

    layout("Seerr")
    text("Sign in manually").click()
    text("Open Seerr", exact=True).wait_for()
    text("Sign in manually").click()
    # Losing the helper after its handshake must leave a usable retry.
    def open_helper():
        with ctx.expect_page() as popup:
            page.get_by_role("button", name="Connect Seerr").click()
        return popup.value

    interrupted = text("Seerr setup didn’t finish.")
    closed = open_helper()
    closed.get_by_text("Approve in Jellyfin", exact=True).wait_for()
    closed.close()
    interrupted.wait_for()
    me = env["ADMITARR_SEERR"] + "/api/v1/auth/me"
    ctx.route(me, lambda route: route.fulfill(status=503, json={"status": 503}))
    failed = open_helper()
    failed.get_by_text("Quick Connect didn’t finish.").wait_for()
    interrupted.wait_for()
    failed.close()
    ctx.unroute(me)
    timed_out = open_helper()
    timed_out.get_by_text("Approve in Jellyfin", exact=True).wait_for()
    page.evaluate("""() => {
      const now = Date.now;
      Date.now = () => now() + 301000;
      window.dispatchEvent(new Event('focus'));
      Date.now = now;
    }""")
    interrupted.wait_for()
    timed_out.get_by_text("This setup attempt has ended.").wait_for()
    timed_out.close()
    assert "progress=3/4" in cli("list")
    with ctx.expect_page() as helper:
        page.get_by_role("button", name="Connect Seerr").click()
    approval(helper.value, "Approve in Jellyfin", "654321")
    approved = True
    helper.value.get_by_text("Your Seerr account matches").wait_for()
    text("Enjoy the show").wait_for()
    layout()
    page.locator("article.complete").wait_for()
    capture("finish", "light")
    result = cli("list")
    assert "[credential-present oidc-session quickconnect-activity seerr-browser]" in result
    assert 'tv=["Android TV" "Roku"] seerr=88' in result
    snapshot = (tmp/"state.json").read_text()
    session = next(c["value"] for c in ctx.cookies() if c["name"] == "__Host-admitarr")
    for secret in (console_key, url.split(".")[-1], session.split(".")[-1], LOGIN, SECRET, "fixture-session",
                   "operator-fixture", "reader-fixture", "jf-fixture", "523147", "159753", "654321"):
        assert secret not in snapshot + result + (tmp/"log").read_text()
    assert not leaks, sorted(set(leaks))
    cli("revoke", result.split()[0])
    page.reload()
    text("Invitation unavailable").wait_for()
    # Reopening the original link resumes only the matching browser session.
    enrolled = False
    original = cli("invite", "Returning", account["id"])
    page.goto(original)
    text("Continue setup", exact=True).click()
    text("No passkey or sign-in code?", exact=True).click()
    text("Email me a login code").wait_for()
    assert any(c["name"] == "__Host-admitarr" and c["expires"] > 0 for c in ctx.cookies())
    text("Next", exact=True).click()
    text("Back", exact=True).wait_for()
    assert "link=accepted" in cli("list")
    resumed = ctx.new_page()
    resumed.goto(original)
    resumed.get_by_text("Back", exact=True).wait_for()
    assert "#" not in resumed.url
    resumed.close()
    without_cookie = browser.new_context(ignore_https_errors=True)
    fresh = without_cookie.new_page()
    fresh.emulate_media(reduced_motion="reduce")
    fresh.goto(original)
    fresh.evaluate("""() => {
        window.transitions = 0;
        document.querySelector("article").animate = () => window.transitions++;
    }""")
    fresh.get_by_text("Continue setup", exact=True).click()
    fresh.locator("#footer").filter(has_text="Progress not saved").wait_for()
    for label in ("Next", "Next", "Next", "Finish", "Back"):
        fresh.get_by_text(label, exact=True).click()
    fresh.get_by_text("Open Seerr", exact=True).wait_for()
    assert fresh.evaluate("window.transitions") == 0
    assert not without_cookie.cookies()
    assert "progress=1/4" in cli("list")
    assert "Returning" not in fresh.locator("body").inner_text()
    without_cookie.close()
    cli("revoke", original.split("#")[1].split(".")[0])
    other = ctx.new_page()
    for tab, name in [(page, "First"), (other, "Second")]:
        tab.goto(cli("invite", name))
        tab.get_by_text("Continue setup", exact=True).click()
        tab.get_by_text("Use your Pocket ID account").wait_for()
        tab.get_by_text("Next", exact=True).wait_for()
    # Back reviews earlier instructions without erasing saved progress.
    other.get_by_text("Next", exact=True).click()
    other.get_by_text("Back", exact=True).click()
    other.get_by_text("Open Pocket ID", exact=True).wait_for()
    other.reload()
    other.get_by_text("Back", exact=True).wait_for()
    assert cli("list").count("progress=0/4") == 1
    for label in ("I see my library", "My TV is connected", "Finish"):
        other.get_by_text(label, exact=True).click()
    other.get_by_text("Enjoy the show").wait_for()
    other.get_by_text("Back", exact=True).click()
    other.get_by_text("Finish", exact=True).click()
    assert "[manual manual manual manual]" in cli("list")
    text("Next", exact=True).click()
    text("Setup changed in another tab").wait_for()
    assert cli("list").count("progress=0/4") == 1
    # Drop Set-Cookie and the body after a successful server commit.
    # A previous profile cookie must never resume the other guest here.
    account.clear()
    lost = cli("provision", "-username", "lost", ADMITARR_OPERATOR_KEY_FILE=fixture("operator"),
               ADMITARR_POCKET_GROUP_ID=GROUP)
    page.goto(lost)
    wizard.lose_response = "/api/redeem"
    text("Continue setup", exact=True).click()
    text("Resume setup", exact=True).click()
    text("Reopen your invitation").wait_for()
    page.reload()
    text("Reopen your invitation").wait_for()
    assert lost.split(".")[-1] not in page.evaluate("JSON.stringify(history.state)")
    page.goto(lost)
    text("Continue setup", exact=True).click()
    text("Next", exact=True).wait_for()
    assert not text("Set up Pocket ID", exact=True).count()
    assert not text("Resume setup").count()
    assert not leaks, sorted(set(leaks))
    # Provisioning without a reader also uses manual confirmation.
    stop()
    env.pop("ADMITARR_POCKET_KEY_FILE")
    start("serve", "healthcheck")
    account.clear()
    guided = cli("provision", "-username", "guided", ADMITARR_OPERATOR_KEY_FILE=fixture("operator"),
                 ADMITARR_POCKET_GROUP_ID=GROUP)
    page.goto(guided)
    text("Continue setup", exact=True).click()
    text("Next", exact=True).click()
    layout("Jellyfin")
    text("Back", exact=True).click()
    layout("Passkey")
    with ctx.expect_page() as unopened:
        text("Set up Pocket ID").click()
    unopened.value.wait_for_load_state()
    assert unopened.value.url == env["ADMITARR_POCKET"]+"/lc/"+LOGIN
    unopened.value.close()
    text("Next", exact=True).click()
    text("Back", exact=True).click()
    text("Open Pocket ID", exact=True).wait_for()
    assert not text("Set up Pocket ID", exact=True).count()
    assert not text("Try opening setup again", exact=True).count()
    assert not leaks, sorted(set(leaks))
    assert not errors, errors
    print("Seerr, secret checks, revocation and shared browser passed")


if __name__ == "__main__":
    if not __debug__:
        raise RuntimeError("Run without -O so assertions are enabled")
    with tempfile.TemporaryDirectory() as directory, ExitStack() as stack:
        run(Path(directory), stack)
