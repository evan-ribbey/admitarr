'use strict';
(() => {
  const key = 'admitarr.theme';
  const picker = document.getElementById('theme');
  const system = matchMedia('(prefers-color-scheme: dark)');
  function apply() {
    const current = picker.value;
    document.documentElement.dataset.theme = current === 'system'
      ? (system.matches ? 'dark' : 'light') : current;
  }
  function restore() {
    let value;
    try { value = localStorage.getItem(key); } catch { /* Storage can be disabled. */ }
    picker.value = value === 'light' || value === 'dark' ? value : 'system';
    apply();
  }
  picker.addEventListener('change', () => {
    apply();
    try {
      if (picker.value === 'system') localStorage.removeItem(key);
      else localStorage.setItem(key, picker.value);
    } catch { /* Keep the choice in this page. */ }
  });
  system.addEventListener('change', apply);
  window.addEventListener('storage', event => {
    if (event.key === key || event.key === null) restore();
  });
  window.addEventListener('pageshow', event => { if (event.persisted) restore(); });
  restore();
})();
