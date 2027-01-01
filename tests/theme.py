"""Check the shared theme in the disposable HTTPS pilot."""
from playwright.sync_api import expect


def check_theme(panel, guest, welcome, seerr):
    def check(tab, choice, scheme):
        expect(tab.get_by_role("combobox", name="Color theme")).to_have_value(choice)
        expect(tab.locator("html")).to_have_css("color-scheme", scheme)
        assert tab.evaluate("document.documentElement.scrollWidth <= innerWidth")

    # Existing signed-in panel and guest tab share an origin, but their
    # invitation and session state must never enter preference storage.
    panel.emulate_media(color_scheme="dark")
    check(panel, "system", "dark")
    panel.emulate_media(color_scheme="light")
    check(panel, "system", "light")
    guest.emulate_media(color_scheme="light")
    guest.goto(welcome)
    check(guest, "system", "light")
    panel.select_option("#theme", "dark")
    check(guest, "dark", "dark")
    guest.reload()
    check(guest, "dark", "dark")
    assert guest.evaluate("({...localStorage})") == {"admitarr.theme": "dark"}
    guest.select_option("#theme", "light")
    panel.emulate_media(color_scheme="dark")
    check(panel, "light", "light")
    guest.goto(seerr + "/onboard/")
    check(guest, "system", "light")
    guest.select_option("#theme", "dark")
    check(guest, "dark", "dark")
    check(panel, "light", "light")
    panel.select_option("#theme", "system")
    check(panel, "system", "dark")
    assert panel.evaluate("localStorage.length") == 0

    # A browser that blocks storage still allows a per-page override.
    private = panel.context.new_page()
    private.add_init_script("""Object.defineProperty(window, 'localStorage', {
        get() { throw new DOMException('Unavailable', 'SecurityError'); }
    })""")
    private.emulate_media(color_scheme="light")
    for url in (welcome + "/admin/", welcome):
        private.goto(url)
        check(private, "system", "light")
        private.select_option("#theme", "dark")
        check(private, "dark", "dark")
    private.close()
    print("Guest, admin and Seerr theme checks passed")


def check_large_labels(page, selector):
    # Double text independently of the viewport. The guest card hides
    # overflow, so checking only document width would miss clipped steps.
    assert page.locator(selector).evaluate("""bar => {
        const items = [...bar.querySelectorAll('*')];
        const sizes = items.map(item => parseFloat(getComputedStyle(item).fontSize));
        const original = items.map(item => item.style.fontSize);
        try {
            items.forEach((item, i) => item.style.fontSize = 2*sizes[i] + 'px');
            return bar.scrollWidth <= bar.clientWidth &&
                document.documentElement.scrollWidth <= innerWidth &&
                items.every(item => item.scrollWidth <= item.clientWidth + 1);
        } finally {
            items.forEach((item, i) => item.style.fontSize = original[i]);
        }
    }""")
