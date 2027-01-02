"use strict";
const $ = id => document.getElementById(id);
const modal = $("modal");
let oidc = false, expires = 0, generation = 0;
const idle = 15 * 60 * 1000;
const throttled = new Error("Too many requests. Wait a moment and try again.");
let key = "", rows = [], filter = "All", timer, deadline, task, working = false;
const dates = new Intl.DateTimeFormat(undefined, {dateStyle:"medium", timeStyle:"short"});
const pageSize = 25;
let matches = [], offset = 0;
function node(tag, text, cls) {
  const element = document.createElement(tag);
  element.textContent = text;
  if (cls) element.className = cls;
  return element;
}
async function lock(signOut = false) {
  // A slow response must never restore guest data after this tab locks.
  generation++;
  clearTimeout(timer);
  key = "";
  rows = matches = [];
  $("link").value = $("key").value = $("search").value = "";
  $("revoke").onclick = task = null;
  for (const id of ["heading","description","steps","warning","problem","notice","filters","range","server","stamp"]) {
    $(id).replaceChildren();
  }
  $("dashboard").hidden = true;
  editor.close();
  modal.close();
  $("rows").replaceChildren();
  $("new").reset();
  if (!oidc) return location.reload();
  $("sso").hidden = false;
  // An expiring or restored tab may now share a cookie with a newer login.
  // Only an explicit sign-out should revoke the browser's current session.
  $("signin").disabled = signOut;
  $("autherror").textContent = "Console locked. Pocket ID may still be signed in.";
  if (!signOut) { $("signin").focus(); return; }
  try {
    await api("oidc/logout");
  } catch {
    $("autherror").textContent = "Couldn’t confirm sign-out. Clear this site’s cookies before leaving the device.";
  } finally { $("signin").disabled = false; $("signin").focus(); }
}
function touch() {
  if (!key) return;
  if (Date.now() >= deadline) return lock();
  clearTimeout(timer);
  deadline = oidc ? expires : Date.now() + idle;
  timer = setTimeout(lock, Math.max(0, deadline - Date.now()));
}
for (const event of ["pointerdown", "keydown", "input"]) document.addEventListener(event, touch);
document.addEventListener("visibilitychange", () => {
  if (key && Date.now() >= deadline) lock();
});
window.addEventListener("pageshow", event => { if (event.persisted) lock(); });
$("signout").onclick = () => lock(true);

async function api(action, data = {}) {
  const started = generation;
  const response = await fetch("./" + action, {
    method:"POST", headers:oidc ? {"Content-Type":"application/json"} :
      {"Authorization":"Bearer " + key, "Content-Type":"application/json"},
    credentials:oidc ? "same-origin" : "omit", redirect:"error", body:JSON.stringify(data), cache:"no-store",
    signal:AbortSignal.timeout(action === "branding/save" ? 190000 : 20000)
  });
  const body = await response.text();
  // A sleeping tab can resume a pending response before its timer fires.
  if (started === generation && key && Date.now() >= deadline) lock();
  if (started !== generation) throw Error("Console locked.");
  if (response.status === 429) throw throttled;
  if (response.status === 401) {
    if (!$("dashboard").hidden) lock();
    throw Error(oidc ? "Sign in again with Pocket ID." : "Admin key not recognized.");
  }
  const type = response.headers.get("Content-Type") || "";
  if (!response.ok && type.startsWith("text/plain") && body.trim() && body.length <= 512) {
    throw Error(body.trim());
  }
  if (!response.ok || !type.startsWith("application/json")) {
    throw Error("Unexpected response. Check the dashboard URL and proxy settings.");
  }
  return JSON.parse(body);
}
async function run(output, fn) {
  if (working) return;
  if (!key && output !== $("error")) return;
  const started = generation;
  const focused = document.activeElement;
  working = true;
  output.textContent = "";
  const controls = [...document.querySelectorAll("button:enabled:not(#signout):not(nav button)")];
  controls.forEach(b => b.disabled = true);
  try { await fn(); }
  catch (error) {
    if (started !== generation) return;
    const disconnected = error instanceof TypeError || error.name === "TimeoutError" || error instanceof SyntaxError;
    output.textContent = disconnected
      ? (output === $("problem") ? "Couldn’t confirm the change. Check the invitation list and Pocket ID before trying again."
          : "Couldn’t reach the dashboard. Check your connection and try again.")
      : error.message;
  } finally {
    working = false;
    if (started === generation) controls.forEach(b => b.disabled = false);
    $("prune").disabled = !rows.some(row => row.Status === "Expired");
    // Disabling a focused button drops keyboard focus. Restore it only if
    // the session is unchanged and the user hasn't moved to another control.
    if (started === generation && document.activeElement === document.body &&
        controls.includes(focused)) focused.focus();
  }
}
function display() {
  const query = $("search").value.trim().toLowerCase();
  matches = filter === "All" && !query ? rows : rows.filter(r =>
    (r.Status === filter || filter === "All") &&
    (!query || r.Name.toLowerCase().includes(query) || r.ID.toLowerCase().includes(query)));
  renderPage(0);
}
function renderPage(start) {
  offset = start;
  const end = Math.min(start + pageSize, matches.length);
  $("pages").hidden = matches.length <= pageSize;
  $("prev").disabled = start === 0;
  $("next").disabled = end === matches.length;
  $("range").textContent = matches.length ? (start + 1) + "–" + end + " of " + matches.length : "";
  $("rows").replaceChildren();
  if (!matches.length) $("rows").append(node("p", rows.length ? "No matches. Try another name, ID or status." : "No invitations yet. Choose New invitation to invite your first guest."));
  for (const r of matches.slice(start, end)) {
    const button = node("button", "", "row");
    const guest = node("span", "");
    guest.append(node("strong", r.Name), node("small", r.NewAccount ? "New account" : "Existing account"));
    const stage = ["Passkey setup", "Jellyfin sign-in", "TV setup", "Seerr sign-in", "Guide complete"][r.Step];
    const progress = r.Status === "Unused" ? "Not opened" :
      r.Status === "Expired" && r.Step < 4 ? "Stopped at " + stage : stage;
    const step = node("span", progress);
    step.append(node("span", " · " + r.Step + " of 4 steps", "sr-only"));
    const bar = node("progress", "");
    bar.setAttribute("aria-hidden", "true");
    bar.max = 4;
    bar.value = r.Step;
    step.append(bar);
    const expiry = node("time", r.Status === "Expired" ? "Expired" : "Expires");
    expiry.dateTime = r.Expires;
    expiry.append(node("small", dates.format(new Date(r.Expires))));
    button.append(guest, node("span", r.Status, "pill " + r.Status), step, expiry, node("i", "›"));
    button.onclick = () => details(r);
    $("rows").append(button);
  }
}
function move(delta) {
  if (working) return;
  renderPage(offset + delta);
  $("rows").firstElementChild.focus();
}
$("prev").onclick = () => move(-pageSize);
$("next").onclick = () => move(pageSize);
function select(status) {
  filter = status;
  for (const b of $("filters").children) b.setAttribute("aria-pressed", String(b.dataset.status === filter));
  display();
}
async function refresh() {
  const data = await api("list");
  rows = data.rows;
  $("server").textContent = data.welcome;
  $("version").textContent = "Admitarr · " + data.version;
  $("stamp").textContent = "Updated " + new Date().toLocaleTimeString();
  $("mode").options[1].disabled = !data.provision;
  $("disabled").hidden = data.provision;
  $("filters").replaceChildren();
  const counts = {All:rows.length, Unused:0, Started:0, Finished:0, Expired:0};
  for (const row of rows) counts[row.Status]++;
  for (const status of Object.keys(counts)) {
    const b = node("button", status);
    b.append(node("b", counts[status]));
    b.dataset.status = status;
    b.onclick = () => select(status);
    $("filters").append(b);
  }
  select(filter);
}
$("login").onsubmit = e => {
  e.preventDefault();
  run($("error"), async () => {
    key = $("key").value.trim();
    $("key").value = "";
    deadline = Date.now() + idle;
    try { await refresh(); } catch (error) { key = ""; throw error; }
    touch();
    $("login").hidden = true;
    $("dashboard").hidden = false;
    $("search").focus();
  });
};
$("refresh").onclick = () => run($("notice"), refresh);
$("search").oninput = display;
function show(panel, title) {
  $("heading").textContent = title;
  $("problem").textContent = "";
  for (const id of ["new","detail","result","confirm"]) $(id).hidden = id !== panel;
  if (!modal.open) modal.showModal();
}
modal.oncancel = event => { if (working) event.preventDefault(); };
$("close").onclick = $("cancel").onclick = () => modal.close();
modal.onclose = () => {
  const issued = !!$("link").value;
  $("link").value = "";
  $("new").reset();
  task = null;
  if (issued) {
    $("search").value = "";
    filter = "All";
    run($("notice"), refresh).then(() => {
      if (key && document.activeElement === document.body) $("create").focus();
    });
  }
};
function switchMode() {
  const fresh = $("mode").value === "provision";
  $("fresh").disabled = $("fresh").hidden = !fresh;
  $("existing").disabled = $("existing").hidden = fresh;
  $("issue").textContent = fresh ? "Create account and invitation" : "Create invitation";
}
$("mode").onchange = switchMode;
$("create").onclick = () => {
  switchMode();
  show("new", "New invitation");
  $("mode").focus();
};
$("new").onsubmit = e => {
  e.preventDefault();
  const mode = $("mode").value;
  const data = Object.fromEntries([...new FormData(e.target)].map(([name, value]) => [name, value.trim()]));
  if (mode === "provision") data.Minutes = Number(data.Minutes);
  run($("problem"), async () => {
    const result = await api(mode, data);
    $("link").value = result.link;
    $("copy").textContent = "Copy link";
    show("result", "Invitation ready");
    $("link").select();
  });
};
$("copy").onclick = async () => {
  $("link").select();
  try {
    await navigator.clipboard.writeText($("link").value);
    $("copy").textContent = "Copied";
  } catch { $("problem").textContent = "Copy the selected link manually."; }
};
function confirmRemoval(row) {
  $("notice").textContent = "";
  const action = row ? "revoke" : "prune";
  $("warning").textContent = (row
    ? "This permanently removes the link and ends the setup session for " + row.Name + " (" + row.ID + ")."
    : "This permanently removes all expired invitations, including those hidden by filters.") +
    " Accounts, sign-in codes and sessions in Pocket ID, Jellyfin and Seerr are unchanged.";
  $("apply").textContent = row ? "Revoke" : "Clear expired";
  task = () => api(action, row ? {ID:row.ID} : {});
  show("confirm", row ? "Revoke invitation?" : "Clear expired invitations?");
  $("cancel").focus();
}
$("prune").onclick = () => confirmRemoval(null);
$("invalidate").onclick = () => {
  $("warning").textContent = "This ends all Admitarr dashboard sessions and pending sign-ins, including yours. Guests and Pocket ID sessions are unaffected.";
  $("apply").textContent = "Sign out everyone";
  task = async () => {
    await api("oidc/invalidate");
    await lock();
  };
  show("confirm", "Sign out all admins?");
  $("cancel").focus();
};
$("apply").onclick = () => run($("problem"), async () => {
  const result = await task();
  if (!key) return;
  modal.close();
  // The invitation row is about to disappear.
  $("search").focus();
  await refresh().catch(() => { $("notice").textContent = "Removed. Refresh to update the list."; });
  if (!$("notice").textContent) $("notice").textContent = "Invitations removed · " + result.removed;
});
function details(row) {
  const devices = row.TVs === 1 ? "1 TV" : row.TVs + " TVs";
  $("description").textContent = row.ID + " · " + row.Status + " · " + devices + ". Manual steps don’t confirm sign-in.";
  $("steps").replaceChildren();
  const labels = {guest:"Guest confirmed", manual:"Advanced manually", skipped:"Skipped",
    "credential-present":"Passkey found", "oidc-session":"Sign-in detected", "quickconnect-activity":"TV activity detected", "seerr-browser":"Account matched in browser"};
  ["Pocket ID","Jellyfin","TV","Seerr"].forEach((name, i) => {
    const value = row.Evidence[i];
    $("steps").append(node("li", name + " — " + (labels[value] || value || "Pending")));
  });
  $("revoke").onclick = () => confirmRemoval(row);
  show("detail", row.Name);
}

$("signin").onclick = async () => {
  $("signin").disabled = true;
  try {
    const result = await api("oidc/login");
    location.assign(result.url);
  } catch (error) {
    $("autherror").textContent = error === throttled ? error.message :
      "Couldn’t start sign-in. Check the Pocket ID connection and try again.";
    $("signin").disabled = false;
  }
};
async function start() {
  const started = generation;
  try {
    const response = await fetch("./auth", {cache:"no-store", redirect:"error", signal:AbortSignal.timeout(20000)});
    if (!response.ok) throw Error();
    const mode = await response.json();
    if (started !== generation) return;
    oidc = mode.oidc;
    $("signout").hidden = $("invalidate").hidden = !oidc;
    $("loading").hidden = true;
    if (!oidc) {
      $("login").hidden = false;
      return;
    }
    if (location.hash === "#denied") {
      history.replaceState(null, "", location.pathname);
      $("autherror").textContent = "Access denied. Use an account in the admin group and allow Pocket ID to share your groups.";
    }
    expires = mode.expires * 1000;
    if (expires > Date.now()) {
      await refresh();
      if (Date.now() < expires) {
        key = "session";
        deadline = expires;
        touch();
        $("dashboard").hidden = false;
        return;
      }
    }
    $("sso").hidden = false;
  } catch {
    if (started !== generation) return;
    $("loading").hidden = false;
    $("loading").textContent = "Couldn’t open the dashboard. Check the admin URL and reload this page.";
  }
}
const editor = $("editor");
const form = $("branding");
const artworkTypes = ".png,.jpg,.jpeg,.svg,.webp,.gif,.avif,.ico,.heic";
const images = {Logo:"Logo", Background:"Background", Preview:"Link preview"};
let draft;
function sample() {
  const value = name => form.elements[name].value.trim() || draft.Defaults[name];
  $("sample-title").textContent = value("Title") + " · " + value("Site");
  $("sample-body").textContent = value("Welcome");
}
function populate() {
  for (const [name, fallback] of Object.entries(draft.Defaults)) {
    const input = form.elements[name];
    input.placeholder = fallback;
    input.value = draft.Overrides[name] || "";
  }
  $("uploads").replaceChildren();
  for (const [name, label] of Object.entries(images)) {
    const row = node("label", label);
    const input = document.createElement("input");
    input.type = "file";
    input.accept = artworkTypes;
    input.name = name;
    const state = node("small", draft.Images?.[name] ? "Uploaded image" : "Using server default");
    row.append(input, state);
    $("uploads").append(row);
    const remove = node("button", "Use default " + label.toLowerCase());
    remove.type = "button";
    remove.hidden = !draft.Images?.[name];
    remove.onclick = () => {
      input.value = "";
      draft.Clear[name] = true;
      state.textContent = "Using server default";
      remove.hidden = true;
    };
    input.onchange = () => {
      if (input.files.length) {
        state.textContent = "Ready to upload";
        remove.hidden = false;
      }
    };
    $("uploads").append(remove);
  }
  sample();
}
$("customize").onclick = () => run($("notice"), async () => {
  draft = await api("branding");
  draft.Clear = {};
  populate();
  $("brand-error").textContent = "";
  editor.showModal();
});
editor.oncancel = e => { if (working) e.preventDefault(); };
$("dismiss").onclick = () => editor.close();
editor.onclose = () => {
  if (key && !editor.open && (document.activeElement === document.body || editor.contains(document.activeElement))) {
    $("customize").focus();
  }
  draft = null;
  form.reset();
  $("uploads").replaceChildren();
};
form.oninput = sample;
$("defaults").onclick = () => {
  draft.Overrides = {};
  draft.Images = {};
  draft.Clear = {Logo:true, Background:true, Preview:true};
  populate();
  $("brand-error").textContent = "Save to restore server defaults, or close to cancel.";
};
function readImage(file) {
  if (!file.size || file.size > 10 * 1024 * 1024)
    throw Error("Choose a nonempty image up to 10 MiB.");
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result.split(",")[1]);
    reader.onerror = () => reject(Error("Could not read that image."));
    reader.readAsDataURL(file);
  });
}
form.onsubmit = event => {
  event.preventDefault();
  run($("brand-error"), async () => {
    const current = draft;
    const Overrides = {};
    const Clear = {...current.Clear};
    for (const name of Object.keys(current.Defaults)) Overrides[name] = form.elements[name].value.trim();
    for (const name of Object.keys(images)) {
      const file = form.elements[name].files[0];
      if (file) {
        Overrides[name] = await readImage(file);
        delete Clear[name];
      }
      if (!key || current !== draft || !editor.open) return;
    }
    $("brand-error").textContent = "Saving guest settings…";
    await api("branding/save", {Revision:current.Revision, Overrides, Clear});
    editor.close();
    $("stamp").textContent = "Saved. Guests see changes the next time they open setup.";
  });
};
start();
