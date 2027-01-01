'use strict';
(() => {
  const {welcome, jellyfin, seerr} = document.body.dataset;
  const parentTab = window.opener;
  const controls = document.querySelector('#controls');
  const text = document.querySelector('#body');
  const route = '/api/v1/auth/';
  const quick = 'jellyfin/quickconnect/';
  let nonce, secret, timer, deadline, checking = false, ended = false;

  function link(label, href, external = false) {
    const item = document.createElement('a');
    item.textContent = label;
    if (!controls.childElementCount) item.className = 'primary';
    item.href = href;
    if (external) {
      item.target = '_blank';
      item.dataset.external = 'true';
      item.textContent = label.replace(/ ↗$/, '');
      item.setAttribute('aria-label', item.textContent + ' (opens in a new tab)');
    }
    item.rel = 'noopener noreferrer';
    controls.append(item);
  }

  function finish(message, notify = true) {
    if (ended) return;
    ended = true;
    clearTimeout(timer);
    secret = undefined;
    if (notify && nonce && !parentTab.closed) send('seerr-ended');
    controls.replaceChildren();
    text.textContent = message;
    window.opener = null;
    link('Open Seerr', seerr + '/');
    if (parentTab && !parentTab.closed) {
      const close = document.createElement('button');
      close.textContent = 'Return to setup';
      close.onclick = () => {
        parentTab.focus();
        window.close();
        text.textContent = 'Switch back to the tab with your invitation.';
      };
      controls.append(close);
    }
  }

  function send(type, fields = {}) {
    parentTab.postMessage({type, nonce, ...fields}, welcome);
  }

  async function api(path, payload) {
    const options = {credentials:'same-origin', cache:'no-store', redirect:'error',
      signal:AbortSignal.timeout(10000), headers:{Accept:'application/json'}};
    if (payload) {
      options.method = 'POST';
      options.headers['Content-Type'] = 'application/json';
      const csrf = document.cookie.split('; ').find(v => v.startsWith('XSRF-TOKEN='));
      if (csrf) options.headers['X-XSRF-TOKEN'] = decodeURIComponent(csrf.slice('XSRF-TOKEN='.length));
      options.body = JSON.stringify(payload);
    }
    const response = await fetch(route + path, options);
    if (!response.headers.get('Content-Type')?.includes('application/json')) throw Error();
    const data = await response.json();
    if (path === 'me' && (response.status === 401 || response.status === 403)
        && data?.status === response.status) return null;
    if (!response.ok || !data) throw Error();
    return data;
  }

  function report(user) {
    if (ended) return;
    if (!Number.isSafeInteger(user?.id) || user.id <= 0 || !user.jellyfinUserId) {
      finish('This Seerr account isn’t linked to Jellyfin. Check your account in Seerr, then try again from your invitation.');
      return;
    }
    secret = undefined;
    clearTimeout(timer);
    controls.replaceChildren();
    text.textContent = 'Matching your Seerr account…';
    send('seerr-result', {seerrID:user.id, jellyfinID:user.jellyfinUserId});
    timer = setTimeout(() => finish('Return to your invitation. If you’re signed in to Seerr, choose Finish.'), 12000);
  }

  const failed = () => finish('Quick Connect didn’t finish. Open Seerr to sign in manually, or try again from your invitation.');

  async function poll() {
    if (ended || !secret || checking) return;
    clearTimeout(timer);
    if (Date.now() >= deadline || parentTab.closed) {
      finish('This attempt has ended. Start again from your invitation.');
      return;
    }
    if (document.hidden) return;
    checking = true;
    try {
      const status = await api(quick + 'check?secret=' + encodeURIComponent(secret));
      if (status.authenticated === false) {
        timer = setTimeout(poll, 2500);
        return;
      }
      if (status.authenticated !== true) throw Error();
      // Never replace a session established in another tab while waiting.
      const current = await api('me');
      if (current) return report(current);
      if (ended || parentTab.closed || Date.now() >= deadline) throw Error();
      await api(quick + 'authenticate', {secret});
      report(await api('me'));
    } catch { failed(); }
    finally { checking = false; }
  }

  async function begin() {
    try {
      const current = await api('me');
      if (ended) return;
      if (current) return report(current);
      const data = await api(quick + 'initiate', {});
      if (ended) return;
      if (!/^[a-z0-9]{6}$/i.test(data.code) || !/^[a-f0-9]{8,128}$/i.test(data.secret)) throw Error();
      secret = data.secret;
      text.textContent = 'Approve this request in Jellyfin, then return here. If the code is missing, enter ' + data.code + ' under Settings → Quick Connect.';
      link('Approve in Jellyfin ↗', jellyfin + '/web/#/quickconnect?code=' + encodeURIComponent(data.code), true);
      timer = setTimeout(poll, 2500);
    } catch { failed(); }
  }

  if (location.origin !== seerr) {
    text.textContent = 'This link opened on the wrong site. Return to your invitation and tell your host.';
    return;
  }
  if (!parentTab) return finish('Open this page from your invitation, or sign in manually.');
  window.addEventListener('message', event => {
    if (ended || event.origin !== welcome || event.source !== parentTab) return;
    const data = event.data;
    if (nonce && data?.nonce === nonce && data.type === 'seerr-cancel') return finish('This setup attempt has ended.', false);
    if (data?.type === 'seerr-start' && !nonce && typeof data.nonce === 'string' && data.nonce) {
      clearTimeout(timer);
      nonce = data.nonce;
      deadline = Date.now() + 280000;
      text.textContent = 'Checking your Seerr session…';
      begin();
    } else if (nonce && data?.nonce === nonce && data.type === 'seerr-ack') {
      if (data.status === 204) finish('Your Seerr account matches. You can now request movies and shows.', false);
      else if (data.status === 422) finish('You’re signed in to a different Seerr account. Switch to the account linked to your Jellyfin profile, then try again from setup.', false);
      else finish('Return to setup and retry the connection.', false);
    }
  });
  document.addEventListener('visibilitychange', () => { if (!document.hidden) poll(); });
  timer = setTimeout(() => finish('The setup tab didn’t respond. Go back to your invitation and choose Sign in manually.'), 12000);
  send('seerr-ready');
})();
