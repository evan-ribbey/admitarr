"""Use a scratch directory and the real loopback console, with no upstream writes."""
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
import time
from urllib.request import urlopen

from playwright.sync_api import sync_playwright, expect
from theme import check_large_labels


def check(browser, width):
    page = browser.new_page(viewport={"width": width, "height": 800})
    errors = []
    page.on("pageerror", lambda error: errors.append(error))
    page.emulate_media(color_scheme="dark" if width < 600 else "light")
    page.goto(origin)
    page.fill("#key", key)
    page.click("#login button")
    expect(page.locator("#invalidate")).to_be_hidden()
    expect(page.locator("#search")).to_be_focused()
    check_large_labels(page, "#filters")
    page.focus("#refresh")
    page.keyboard.press("Enter")
    expect(page.locator("#refresh")).to_be_focused()
    page.focus("#customize")
    page.keyboard.press("Enter")
    page.locator("#branding summary").last.click()
    assert page.locator("#editor").evaluate("el => el.scrollWidth <= el.clientWidth")
    page.fill("#branding [name=Site]", "Test cinema")
    expect(page.locator("#sample-title")).to_contain_text("Test cinema")
    page.keyboard.press("Escape")
    expect(page.locator("#customize")).to_be_focused()
    page.click("#create")
    assert page.locator("#mode option").nth(1).evaluate("(option) => option.disabled")
    page.fill("[name=Name]", "<b>Test</b>")
    page.click("#issue")
    expect(page.locator("#result")).to_be_visible()
    assert page.input_value("#link").startswith(env["ADMITARR_URL"] + "/#")
    page.click("#close")
    expect(page.locator(".row strong")).to_have_text("<b>Test</b>")
    expect(page.locator("#create")).to_be_focused()
    assert not page.input_value("#link")
    assert not page.evaluate("document.documentElement.scrollWidth > window.innerWidth")
    if os.environ.get("RUNNER_TEMP"):
        page.screenshot(path=str(Path(os.environ["RUNNER_TEMP"]) / f"console-{width}.png"))
    page.click(".row")
    page.click("#revoke")
    page.click("#cancel")
    page.click(".row")
    page.click("#revoke")
    page.click("#apply")
    expect(page.locator(".row")).to_have_count(0)
    expect(page.locator("#search")).to_be_focused()
    expect(page.locator("#lock")).to_have_count(0)
    expect(page.locator("#signout")).to_be_hidden()
    page.evaluate("deadline = Date.now() - 1000")
    page.evaluate("document.dispatchEvent(new Event('visibilitychange'))")
    expect(page.locator("#login")).to_be_visible()
    assert not page.input_value("#key")
    assert not errors
    page.close()


def check_artwork(browser):
    page = browser.new_page()
    page.goto(origin)
    page.fill("#key", key)
    page.click("#login button")

    def open_editor(uploaded):
        with page.expect_response(origin + "/branding") as response:
            page.click("#customize")
        assert len(response.value.body()) < 2048
        assert response.value.json()["Images"]["Logo"] == uploaded
        expect(page.locator("#editor")).to_be_visible()
        details = page.locator("#branding details").last
        if not details.evaluate("d => d.open"):
            details.locator("summary").click()
        expect(page.get_by_text("Use default logo")).to_be_visible(visible=uploaded)

    def save():
        with page.expect_response(origin + "/branding/save") as response:
            page.click("#branding button.primary")
        expect(page.locator("#editor")).to_be_hidden()
        expect(page.locator("#customize")).to_be_focused()
        assert response.value.json() is True
        return response.value.request.post_data_json

    open_editor(False)
    logo = Path(__file__).resolve().parents[1] / "docs/assets/social-preview.png"
    page.set_input_files("#branding [name=Logo]", str(logo))
    assert save()["Overrides"]["Logo"]
    open_editor(True)
    page.fill("#branding [name=Site]", "Just text")
    text = save()
    assert "Logo" not in text["Overrides"] and not text["Clear"]
    open_editor(True)
    page.get_by_text("Use default logo").click()
    assert save()["Clear"] == {"Logo": True}
    open_editor(False)
    page.click("#dismiss")
    page.close()


def check_pagination(browser):
    # Simulate a large list without doing thousands of snapshot writes.
    page = browser.new_page(viewport={"width": 360, "height": 800})
    requests = []
    traffic = []
    page.on("request", lambda r: traffic.append(r.url))

    def listing(route):
        requests.append(route.request.url)
        rows = [dict(ID=str(i), Name=f"Guest {i}", Status="Started" if i else "Unused",
                     Step=i % 5, Expires="2031-01-01T12:00:00Z") for i in range(1001)]
        route.fulfill(json=dict(rows=rows, provision=False, welcome="https://example.org", version="test"))

    page.route(origin + "/list", listing)
    page.goto(origin)
    page.fill("#key", "fixture")
    page.click("#login button")
    expect(page.locator(".row")).to_have_count(25)
    expect(page.locator(".row").first).to_contain_text("Not opened")
    expect(page.locator(".row").nth(2)).to_contain_text("TV setup")
    assert page.locator(".row").first.bounding_box()["y"] < 420
    traffic.clear()
    page.click("#next")
    expect(page.locator("#range")).to_have_text("26–50 of 1001")
    page.click("#prev")
    expect(page.locator(".row strong").first).to_have_text("Guest 0")
    page.fill("#search", "Guest 1000")
    expect(page.locator(".row")).to_have_count(1)
    expect(page.locator("#pages")).to_be_hidden()
    page.fill("#search", "")
    page.click('[data-status="Unused"]')
    expect(page.locator(".row")).to_have_count(1)
    assert len(requests) == 1 and not traffic
    page.close()


def check_oidc(browser):
    page = browser.new_page()
    session = {"oidc": True, "expires": 0}
    page.route(origin + "/auth", lambda r: r.fulfill(json=session))
    page.goto(origin + "/#denied")
    expect(page.locator("#autherror")).to_contain_text("Access denied")
    expect(page.locator("#login")).to_be_hidden()
    expect(page.locator("#signin")).to_be_visible()
    session["expires"] = int(time.time()) + 300
    page.route(origin + "/list", lambda r: r.fulfill(json=dict(
        rows=[], provision=True, welcome="https://example.org", version="test")))
    logouts = []
    def logout(route):
        logouts.append(route.request.url)
        route.fulfill(json=True)
    page.route(origin + "/oidc/logout", logout)
    page.reload()
    expect(page.locator("#dashboard")).to_be_visible()
    page.route(origin + "/oidc/invalidate", lambda r: r.fulfill(json=True))
    page.click("#invalidate")
    page.click("#cancel")
    page.click("#invalidate")
    with page.expect_request(origin + "/oidc/invalidate"):
        page.click("#apply")
    expect(page.locator("#autherror")).to_contain_text("Console locked")
    page.reload()
    expect(page.locator("#dashboard")).to_be_visible()
    # A locked dashboard must discard a link returned by an in-flight request.
    pending = []
    page.route(origin + "/invite", lambda r: pending.append(r))
    page.fill("#search", "Private search")
    page.route(origin + "/branding", lambda r: r.fulfill(json=dict(
        Defaults=dict(Site="Admitarr", Title="Welcome", Welcome="Join us"), Overrides={}, Revision="")))
    page.click("#customize")
    page.locator("#branding summary").last.click()
    assert page.locator("#editor").evaluate("el => el.scrollWidth <= el.clientWidth")
    page.fill("#branding [name=Site]", "Test cinema")
    expect(page.locator("#sample-title")).to_contain_text("Test cinema")
    page.click("#dismiss")
    page.click("#create")
    page.select_option("#mode", "provision")
    username = page.locator("[name=Username]")
    for value, valid in [("_alex", False), ("sam!", False), ("a+b", False),
                         ("a", True), ("alex.smith-2", True), ("a_b@example.net", True)]:
        username.fill(value)
        assert username.evaluate("e => e.checkValidity()") == valid
    page.select_option("#mode", "invite")
    page.fill("[name=Name]", "Private guest")
    with page.expect_request(origin + "/invite"):
        page.click("#issue")
    page.wait_for_function("() => working")
    page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow', {persisted:true}))")
    expect(page.locator("#autherror")).to_contain_text("Console locked")
    pending[0].fulfill(json={"link": "https://example.org/#late-reply"})
    page.wait_for_function("() => !working")
    expect(page.locator("#dashboard")).to_be_hidden()
    expect(page.locator("#modal")).to_be_hidden()
    for selector in ("#search", "#link", "[name=Name]"):
        expect(page.locator(selector)).to_have_value("")
    expect(page.locator("#signin")).to_be_enabled()
    assert not logouts
    expect(page.locator("#signin")).to_be_focused()
    # The network may resume before a suspended tab runs its expiry timer.
    page.reload()
    expect(page.locator("#dashboard")).to_be_visible()
    delayed = []
    page.route(origin + "/list", lambda route: delayed.append(route), times=1)
    with page.expect_request(origin + "/list"):
        page.click("#refresh")
    page.evaluate("deadline = Date.now() - 1")
    delayed[0].fulfill(json=dict(rows=[], welcome="Late response", version="late"))
    expect(page.locator("#signin")).to_be_focused()
    expect(page.locator("#server")).to_be_empty()
    assert not logouts
    # An old tab expiring must not sign out a freshly authenticated tab.
    page.reload()
    expect(page.locator("#dashboard")).to_be_visible()
    page.evaluate("deadline = Date.now() - 1000")
    page.evaluate("document.dispatchEvent(new Event('visibilitychange'))")
    expect(page.locator("#dashboard")).to_be_hidden()
    page.reload()
    expect(page.locator("#dashboard")).to_be_visible()
    assert not logouts
    with page.expect_request(origin + "/oidc/logout"):
        page.click("#signout")
    expect(page.locator("#signin")).to_be_enabled()
    assert len(logouts) == 1
    page.close()


origin = "http://127.0.0.1:8487"
with tempfile.TemporaryDirectory() as root, sync_playwright() as pw:
    key = secrets.token_hex(32)
    path = Path(root) / "key"
    path.write_text(key)
    env = dict(ADMITARR_DATA=root, ADMITARR_URL="https://welcome.example.org",
               ADMITARR_ADMIN_KEY_FILE=str(path), ADMITARR_LOOPBACK_ONLY="true")
    server = subprocess.Popen([sys.argv[1], "admin"], env=env)
    try:
        for _ in range(50):
            if server.poll() is not None:
                raise RuntimeError("Admin failed to start")
            try:
                with urlopen(origin, timeout=2):
                    break
            except OSError:
                time.sleep(.1)
        else:
            raise RuntimeError("Admin unavailable")
        subprocess.run([sys.argv[1], "admin-healthcheck"], env=env, check=True)
        wrong = dict(env, ADMITARR_ADMIN_BASE_PATH="/wrong")
        assert subprocess.call([sys.argv[1], "admin-healthcheck"], env=wrong) != 0
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
        for width in (360, 1200):
            check(browser, width)
        check_artwork(browser)
        check_pagination(browser)
        check_oidc(browser)
        browser.close()
    finally:
        server.terminate()
        server.wait(timeout=12)
