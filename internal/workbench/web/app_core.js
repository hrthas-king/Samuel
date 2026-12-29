// Samuel Finance Workbench Core: State, API, SSE, Theme, i18n, Accessible Modals, Icons, Markets & Settings
(function () {
  const S = {
    view: (location.hash || '#portfolio').replace('#', '') || 'portfolio',
    frame: null,
    selectedSymbol: null,
    intradayHover: null,
    intradayPinned: null,

    // Portfolio state
    hideAmounts: localStorage.getItem('samuel_hide_amounts') === '1',
    portAccount: '',
    portSearch: '',
    curveInterval: 'm1', // today | w1 | m1 | m3 | ytd | all
    curveMetric: 'return_pct', // return_pct | pnl_cny | total_assets_cny
    curveScope: 'period', // period | cumulative | account
    curveHover: null,
    curvePinned: null,
    curveSeriesCache: [],
    aiReport: null,
    aiTask: null,

    // Bookkeeping state
    bookTab: 'entries', // entries | month | year
    bookQuery: { timeZone: 'Asia/Shanghai', month: '', year: 0, type: '', categoryId: '', search: '', offset: 0 },
    bookView: null,
    bookLoading: false,
    bookError: null,
    bookChartHover: null,
    bookChartPinned: null,

    // Online Beijing time & incremental DOM state
    bjOffsetMs: 0,
    lastNetKey: '',
    lastTopSyms: '',
    lastMarketStructKey: '',
    lastMarketChartKey: '',

    // Sentinel state
    sentinelStyle: 'left_dca',
    sentinelForce: false,
    sentinelReport: null,
    sentinelCal: null,
    sentinelTask: null,
    sentinelShowHeadlines: false,
  };

  // Fluent-aligned monochrome SVG icon library (zero external dependencies)
  const ICONS = {
    refresh: '<path d="M21 12a9 9 0 1 1-2.64-6.36"/><polyline points="21 3 21 9 15 9"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.93 4.93l1.41 1.41m11.32 11.32l1.41 1.41M2 12h2m16 0h2M4.93 19.07l1.41-1.41m11.32-11.32l1.41-1.41"/>',
    moon: '<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>',
    contrast: '<circle cx="12" cy="12" r="9"/><path d="M12 3v18"/><path d="M12 3a9 9 0 0 1 0 18" fill="currentColor" stroke="none"/>',
    sparkles: '<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3z"/><path d="M19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8L19 16z"/>',
    plus: '<line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>',
    list: '<line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/>',
    download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>',
    upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/>',
    table: '<rect x="3" y="4" width="18" height="16" rx="2"/><line x1="3" y1="10" x2="21" y2="10"/><line x1="9" y1="4" x2="9" y2="20"/>',
    eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/>',
    eyeOff: '<path d="M17.94 17.94A10.94 10.94 0 0 1 12 19c-6.5 0-10-7-10-7a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 5c6.5 0 10 7 10 7a18.5 18.5 0 0 1-2.16 3.19"/><line x1="1" y1="1" x2="23" y2="23"/>',
    book: '<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/><line x1="9" y1="7" x2="16" y2="7"/><line x1="9" y1="11" x2="14" y2="11"/>',
    briefcase: '<rect x="3" y="7" width="18" height="13" rx="2"/><path d="M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><path d="M3 13h18"/>',
    terminal: '<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>',
    settings: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>',
    play: '<polygon points="6 4 20 12 6 20 6 4"/>',
    ruler: '<path d="M21.3 8.7l-6-6a1 1 0 0 0-1.4 0L2.7 13.9a1 1 0 0 0 0 1.4l6 6a1 1 0 0 0 1.4 0l11.2-11.2a1 1 0 0 0 0-1.4z"/><line x1="7.5" y1="10.5" x2="9.5" y2="12.5"/><line x1="10.5" y1="7.5" x2="12.5" y2="9.5"/><line x1="13.5" y1="4.5" x2="15.5" y2="6.5"/>',
    edit: '<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/>',
    close: '<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>',
    chevronLeft: '<polyline points="15 18 9 12 15 6"/>',
    chevronRight: '<polyline points="9 18 15 12 9 6"/>',
    info: '<circle cx="12" cy="12" r="9"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>',
    alert: '<path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/>',
    stop: '<polygon points="7.86 2 16.14 2 22 7.86 22 16.14 16.14 22 7.86 22 2 16.14 2 7.86 7.86 2"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/>',
    arrowUpRight: '<line x1="7" y1="17" x2="17" y2="7"/><polyline points="7 7 17 7 17 17"/>',
  };

  function icon(name, extraClass = '') {
    const body = ICONS[name] || '';
    const cls = extraClass ? `icon ${extraClass}` : 'icon';
    return `<svg class="${cls}" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${body}</svg>`;
  }

  function esc(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function en() {
    return S.frame && S.frame.language === 'en';
  }
  function tr(zh, eng) {
    return en() ? eng : zh;
  }
  function upIsRed() {
    return !!(S.frame && S.frame.upIsRed);
  }

  function prefersReducedMotion() {
    return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  }

  function scrollIntoViewSafe(el) {
    if (!el) return;
    el.scrollIntoView({ behavior: prefersReducedMotion() ? 'auto' : 'smooth', block: 'start' });
  }

  function fmtAmt(v, signed = false) {
    if (v === null || v === undefined || !Number.isFinite(v)) return '—';
    const norm = Math.abs(v) < 0.0005 ? 0 : v;
    const body = Math.abs(norm).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
    if (norm < 0) return '−' + body;
    if (signed && norm > 0) return '+' + body;
    return body;
  }

  function fmtFen(fen, signed = false) {
    if (fen === null || fen === undefined || !Number.isFinite(fen)) return '—';
    return '¥' + fmtAmt(fen / 100, signed);
  }

  function fmtPct(v, signed = true) {
    if (v === null || v === undefined || !Number.isFinite(v)) return '—';
    const norm = Math.abs(v) < 0.005 ? 0 : v;
    if (norm < 0) return '−' + Math.abs(norm).toFixed(2) + '%';
    if (signed && norm > 0) return '+' + norm.toFixed(2) + '%';
    return norm.toFixed(2) + '%';
  }

  function pVal(text) {
    return S.hideAmounts ? '****' : text;
  }

  function pnlClass(v) {
    if (v === null || v === undefined || !Number.isFinite(v) || Math.abs(v) < 0.005) return 'muted';
    return (v > 0) === upIsRed() ? 'down-color' : 'up-color';
  }

  function pnlHex(v) {
    const cs = getComputedStyle(document.documentElement);
    if (v === null || v === undefined || !Number.isFinite(v) || Math.abs(v) < 0.005) {
      return cs.getPropertyValue('--accent').trim();
    }
    return (v > 0) === upIsRed() ? cs.getPropertyValue('--red').trim() : cs.getPropertyValue('--green').trim();
  }

  function syncBeijingClock(frame) {
    if (frame && Number.isFinite(frame.beijingNowMs) && frame.beijingNowMs > 0) {
      S.bjOffsetMs = frame.beijingNowMs - Date.now();
    }
  }

  function beijingNowParts() {
    const ms = Date.now() + (S.bjOffsetMs || 0) + 8 * 3600 * 1000;
    const d = new Date(ms);
    const pad = (n) => String(n).padStart(2, '0');
    return {
      year: d.getUTCFullYear(),
      month: pad(d.getUTCMonth() + 1),
      day: pad(d.getUTCDate()),
      hour: pad(d.getUTCHours()),
      minute: pad(d.getUTCMinutes()),
      second: pad(d.getUTCSeconds()),
    };
  }

  function beijingDateStr() {
    const p = beijingNowParts();
    return `${p.year}-${p.month}-${p.day}`;
  }

  function beijingDateTimeStr() {
    const p = beijingNowParts();
    return `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}`;
  }

  function toast(msg, kind = 'info') {
    const host = document.getElementById('toast-host');
    const text = String(msg || '');
    for (const existing of host.children) {
      if (existing.dataset.msg === text && existing.dataset.kind === kind) {
        return;
      }
    }
    while (host.children.length >= 4) {
      host.firstElementChild.remove();
    }
    const el = document.createElement('div');
    el.className = 'toast ' + kind;
    el.setAttribute('role', kind === 'err' ? 'alert' : 'status');
    el.dataset.msg = text;
    el.dataset.kind = kind;
    const dot = document.createElement('span');
    dot.className = 'toast-dot';
    dot.setAttribute('aria-hidden', 'true');
    const span = document.createElement('span');
    span.textContent = text;
    el.appendChild(dot);
    el.appendChild(span);
    host.appendChild(el);
    setTimeout(() => { el.remove(); }, 4200);
  }

  async function api(path, opts = {}) {
    const init = {
      method: opts.method || (opts.body !== undefined ? 'POST' : 'GET'),
      headers: {},
      credentials: 'same-origin',
    };
    if (opts.body !== undefined) {
      init.headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(opts.body);
    }
    const res = await fetch(path, init);
    if (opts.blob) {
      if (!res.ok) {
        let errText = 'HTTP ' + res.status;
        try { const j = await res.json(); errText = j.error || errText; } catch (_) {}
        throw new Error(errText);
      }
      return res;
    }
    const data = await res.json().catch(() => ({}));
    if (!res.ok || data.ok === false) {
      throw new Error(data.error || 'HTTP ' + res.status);
    }
    return data;
  }

  function resolvedTheme() {
    return document.documentElement.getAttribute('data-theme') || 'light';
  }

  function applyTheme(theme) {
    const t = theme || 'system';
    let resolved = 'light';
    if (t === 'dark') {
      resolved = 'dark';
    } else if (t === 'light') {
      resolved = 'light';
    } else {
      const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
      resolved = prefersDark ? 'dark' : 'light';
    }
    if (document.documentElement.getAttribute('data-theme') !== resolved) {
      document.documentElement.setAttribute('data-theme', resolved);
      if (window.SamuelCharts && window.SamuelCharts.invalidateThemeCache) {
        window.SamuelCharts.invalidateThemeCache();
      }
      return true;
    }
    return false;
  }

  // Listen to live OS light/dark changes when theme is set to "system"
  if (window.matchMedia) {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onSystemThemeChange = () => {
      if (!S.frame || !S.frame.theme || S.frame.theme === 'system') {
        if (applyTheme('system')) {
          S.lastMarketChartKey = '';
          renderView();
        }
      }
    };
    if (mq.addEventListener) mq.addEventListener('change', onSystemThemeChange);
    else if (mq.addListener) mq.addListener(onSystemThemeChange);
  }

  // --- Accessible Modal & Stacked Confirm/Prompt Management ---
  const FOCUSABLE_SEL = 'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
  let modalOpener = null;
  let activeModalOnClose = null;
  let activeSubModal = null;

  function getFocusable(root) {
    if (!root) return [];
    return [...root.querySelectorAll(FOCUSABLE_SEL)].filter((el) => {
      const style = getComputedStyle(el);
      return style.display !== 'none' && style.visibility !== 'hidden' && el.offsetParent !== null;
    });
  }

  function focusInitial(root) {
    const auto = root.querySelector('[autofocus]');
    if (auto && !auto.disabled) { auto.focus(); return; }
    const bodyFocus = getFocusable(root.querySelector('.modal-body'));
    if (bodyFocus.length) { bodyFocus[0].focus(); return; }
    const all = getFocusable(root);
    if (all.length) { all[0].focus(); return; }
    root.focus();
  }

  function trapTab(ev, root) {
    if (ev.key !== 'Tab') return;
    const list = getFocusable(root);
    if (!list.length) {
      ev.preventDefault();
      root.focus();
      return;
    }
    const first = list[0];
    const last = list[list.length - 1];
    if (ev.shiftKey) {
      if (document.activeElement === first || !root.contains(document.activeElement)) {
        ev.preventDefault();
        last.focus();
      }
    } else if (document.activeElement === last || !root.contains(document.activeElement)) {
      ev.preventDefault();
      first.focus();
    }
  }

  function enhanceDialogA11y(dialog) {
    const titleEl = dialog.querySelector('.modal-head h3');
    if (titleEl) {
      if (!titleEl.id) titleEl.id = 'modal-title';
      dialog.setAttribute('aria-labelledby', titleEl.id);
    } else {
      dialog.removeAttribute('aria-labelledby');
    }
    const closeBtn = dialog.querySelector('#m-close');
    if (closeBtn) {
      closeBtn.setAttribute('type', 'button');
      if (!closeBtn.getAttribute('aria-label')) {
        closeBtn.setAttribute('aria-label', tr('关闭对话框', 'Close dialog'));
      }
      if (closeBtn.textContent.trim() === '✕') {
        closeBtn.innerHTML = icon('close');
      }
    }
    dialog.querySelectorAll('button:not([type])').forEach((b) => b.setAttribute('type', 'button'));
  }

  function openModal(html, opts = {}) {
    const backdrop = document.getElementById('modal-backdrop');
    const dialog = document.getElementById('modal-dialog');
    const wasHidden = backdrop.classList.contains('hidden');
    if (wasHidden) {
      modalOpener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    } else if (activeModalOnClose) {
      try { activeModalOnClose(); } catch (_) {}
      activeModalOnClose = null;
    }
    activeModalOnClose = typeof opts.onClose === 'function' ? opts.onClose : null;
    dialog.className = 'modal-dialog' + (opts.wide ? ' wide' : '') + (opts.compact ? ' compact' : '');
    dialog.innerHTML = html;
    enhanceDialogA11y(dialog);
    backdrop.classList.remove('hidden');
    if (opts.onMount) opts.onMount(dialog);
    focusInitial(dialog);
  }

  function closeModal() {
    if (activeModalOnClose) {
      const fn = activeModalOnClose;
      activeModalOnClose = null;
      try { fn(); } catch (_) {}
    }
    document.getElementById('modal-backdrop').classList.add('hidden');
    const dialog = document.getElementById('modal-dialog');
    dialog.innerHTML = '';
    dialog.removeAttribute('aria-labelledby');
    const opener = modalOpener;
    modalOpener = null;
    if (opener && opener.isConnected && typeof opener.focus === 'function') {
      opener.focus();
    }
  }

  function confirmModal(opts = {}) {
    return new Promise((resolve) => {
      const prevFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      const backdrop = document.createElement('div');
      backdrop.className = 'modal-backdrop';
      backdrop.style.zIndex = '1200';
      const titleId = 'submodal-title-' + Date.now();
      backdrop.innerHTML = `
        <div class="modal-dialog compact" role="alertdialog" aria-modal="true" aria-labelledby="${titleId}" tabindex="-1">
          <div class="modal-head">
            <h3 id="${titleId}">${esc(opts.title || tr('请确认', 'Confirm'))}</h3>
            <button type="button" class="btn btn-ghost btn-sm btn-icon" data-sub-cancel aria-label="${esc(tr('关闭', 'Close'))}">${icon('close')}</button>
          </div>
          <div class="modal-body">
            <p style="margin:0">${esc(opts.message || '')}</p>
          </div>
          <div class="modal-foot">
            <button type="button" class="btn" data-sub-cancel>${esc(opts.cancelText || tr('取消', 'Cancel'))}</button>
            <button type="button" class="btn ${opts.danger ? 'btn-danger' : 'btn-primary'}" data-sub-ok autofocus>${esc(opts.confirmText || tr('确认', 'Confirm'))}</button>
          </div>
        </div>
      `;
      const dlg = backdrop.querySelector('.modal-dialog');
      const finish = (val) => {
        activeSubModal = null;
        backdrop.remove();
        if (prevFocus && prevFocus.isConnected) prevFocus.focus();
        resolve(val);
      };
      activeSubModal = { dialog: dlg, cancel: () => finish(false) };
      backdrop.addEventListener('click', (e) => { if (e.target === backdrop) finish(false); });
      backdrop.querySelectorAll('[data-sub-cancel]').forEach((b) => b.addEventListener('click', () => finish(false)));
      backdrop.querySelector('[data-sub-ok]').addEventListener('click', () => finish(true));
      document.body.appendChild(backdrop);
      focusInitial(dlg);
    });
  }

  function promptModal(opts = {}) {
    return new Promise((resolve) => {
      const prevFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      const backdrop = document.createElement('div');
      backdrop.className = 'modal-backdrop';
      backdrop.style.zIndex = '1200';
      const titleId = 'submodal-prompt-' + Date.now();
      const inputId = 'submodal-input-' + Date.now();
      backdrop.innerHTML = `
        <div class="modal-dialog compact" role="dialog" aria-modal="true" aria-labelledby="${titleId}" tabindex="-1">
          <div class="modal-head">
            <h3 id="${titleId}">${esc(opts.title || tr('请输入', 'Input'))}</h3>
            <button type="button" class="btn btn-ghost btn-sm btn-icon" data-sub-cancel aria-label="${esc(tr('关闭', 'Close'))}">${icon('close')}</button>
          </div>
          <div class="modal-body">
            <div class="form-field">
              <label for="${inputId}">${esc(opts.label || '')}</label>
              <input type="text" id="${inputId}" value="${esc(opts.initialValue || '')}" placeholder="${esc(opts.placeholder || '')}" autofocus>
            </div>
          </div>
          <div class="modal-foot">
            <button type="button" class="btn" data-sub-cancel>${esc(opts.cancelText || tr('取消', 'Cancel'))}</button>
            <button type="button" class="btn btn-primary" data-sub-ok>${esc(opts.confirmText || tr('确定', 'OK'))}</button>
          </div>
        </div>
      `;
      const dlg = backdrop.querySelector('.modal-dialog');
      const input = backdrop.querySelector('#' + inputId);
      const finish = (val) => {
        activeSubModal = null;
        backdrop.remove();
        if (prevFocus && prevFocus.isConnected) prevFocus.focus();
        resolve(val);
      };
      activeSubModal = { dialog: dlg, cancel: () => finish(null) };
      backdrop.addEventListener('click', (e) => { if (e.target === backdrop) finish(null); });
      backdrop.querySelectorAll('[data-sub-cancel]').forEach((b) => b.addEventListener('click', () => finish(null)));
      backdrop.querySelector('[data-sub-ok]').addEventListener('click', () => finish(input.value));
      input.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.isComposing) {
          e.preventDefault();
          finish(input.value);
        }
      });
      document.body.appendChild(backdrop);
      focusInitial(dlg);
      input.select();
    });
  }

  document.getElementById('modal-backdrop').addEventListener('click', (e) => {
    if (e.target.id === 'modal-backdrop') closeModal();
  });
  window.addEventListener('keydown', (e) => {
    if (activeSubModal) {
      if (e.key === 'Escape') {
        e.preventDefault();
        activeSubModal.cancel();
        return;
      }
      trapTab(e, activeSubModal.dialog);
      return;
    }
    const backdrop = document.getElementById('modal-backdrop');
    const modalOpen = !backdrop.classList.contains('hidden');
    if (modalOpen) {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeModal();
        return;
      }
      trapTab(e, document.getElementById('modal-dialog'));
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'n' && S.view === 'bookkeeping') {
      e.preventDefault();
      if (window.SamuelBookkeeping) window.SamuelBookkeeping.openEntryModal(null);
    }
  });

  function updateChrome() {
    const f = S.frame;
    if (!f) return;
    syncBeijingClock(f);
    applyTheme(f.theme);

    const nextLang = en() ? 'en' : 'zh-CN';
    if (document.documentElement.lang !== nextLang) document.documentElement.lang = nextLang;

    const verEl = document.getElementById('brand-version');
    if (verEl.textContent !== 'v' + f.version) verEl.textContent = 'v' + f.version;
    const nextTitle = 'Samuel Finance v' + f.version;
    if (document.title !== nextTitle) document.title = nextTitle;

    // Update sidebar labels and aria-current
    document.querySelectorAll('.nav-item').forEach((btn) => {
      const v = btn.getAttribute('data-view');
      const active = v === S.view;
      btn.classList.toggle('active', active);
      if (active) btn.setAttribute('aria-current', 'page');
      else btn.removeAttribute('aria-current');
      const lbl = btn.querySelector('.nav-label');
      if (lbl) {
        const text = tr(lbl.dataset.zh, lbl.dataset.en);
        if (lbl.textContent !== text) lbl.textContent = text;
      }
    });

    // Sidebar network card (only update DOM when network stats actually change)
    const netKey = `${f.language}|${f.status}|${f.country}|${f.latency}|${f.up}|${f.down}|${f.ip}`;
    if (netKey !== S.lastNetKey) {
      S.lastNetKey = netKey;
      const netEl = document.getElementById('sidebar-net');
      const statusText = { online: tr('在线', 'Online'), degraded: tr('待确认', 'Degraded'), offline: tr('离线', 'Offline') }[f.status] || tr('探测中', 'Checking');
      netEl.innerHTML = `
        <div class="net-row">
          <span><span class="dot ${esc(f.status || 'unknown')}" aria-hidden="true"></span><strong>${esc(f.country || '--')}</strong> · ${esc(statusText)}</span>
          <span class="num">${esc(f.latency || '--')}</span>
        </div>
        <div class="net-row num">
          <span class="up-color">↑ ${esc(f.up)}</span>
          <span class="down-color">↓ ${esc(f.down)}</span>
        </div>
        ${f.ip ? `<div class="subtle mono net-ip">${esc(f.ip)}</div>` : ''}
      `;
    }

    // Topbar mini quotes (patch in-place so hover/focus state never flickers)
    const tq = document.getElementById('topbar-quotes');
    const quotes = f.quotes || [];
    const symsKey = quotes.map((q) => q.symbol).join('|');
    if (symsKey !== S.lastTopSyms || tq.children.length !== quotes.length) {
      S.lastTopSyms = symsKey;
      tq.innerHTML = quotes.map((q) => `
        <button type="button" class="mini-quote" data-sym="${esc(q.symbol)}">
          <span class="mq-badge">${esc(q.badge || '')}</span>
          <strong class="mq-name">${esc(q.name)}</strong>
          <span class="num mq-price">${esc(q.price)}</span>
          <span class="mq-pct ${pnlClass(q.percent)}">${fmtPct(q.percent, true)}</span>
        </button>
      `).join('');
      tq.querySelectorAll('.mini-quote').forEach((el) => {
        el.addEventListener('click', () => {
          S.selectedSymbol = el.dataset.sym;
          setView('market');
          api('/api/market/open', { body: { symbol: S.selectedSymbol } }).then((nf) => {
            S.frame = nf;
            renderView();
          }).catch(() => {});
        });
      });
    } else {
      quotes.forEach((q, idx) => {
        const el = tq.children[idx];
        if (!el) return;
        const b = el.querySelector('.mq-badge');
        const n = el.querySelector('.mq-name');
        const p = el.querySelector('.mq-price');
        const pct = el.querySelector('.mq-pct');
        if (b && b.textContent !== (q.badge || '')) b.textContent = q.badge || '';
        if (n && n.textContent !== q.name) n.textContent = q.name;
        if (p && p.textContent !== q.price) p.textContent = q.price;
        if (pct) {
          const nextCls = 'mq-pct ' + pnlClass(q.percent);
          const nextTxt = fmtPct(q.percent, true);
          if (pct.className !== nextCls) pct.className = nextCls;
          if (pct.textContent !== nextTxt) pct.textContent = nextTxt;
        }
      });
    }

    // Online Beijing clock pill in topbar
    const bjtEl = document.getElementById('topbar-bjt');
    if (bjtEl) {
      const p = beijingNowParts();
      const clockText = `${tr('北京', 'BJT')} ${p.hour}:${p.minute}:${p.second}`;
      if (bjtEl.textContent !== clockText) bjtEl.textContent = clockText;
      bjtEl.title = f.timeSynced
        ? `${tr('已联网同步北京时间', 'Online Beijing time synced')} (${f.timeSource || ''})`
        : tr('北京时间 (UTC+8)', 'Beijing time (UTC+8)');
    }

    const refreshBtn = document.getElementById('btn-global-refresh');
    if (refreshBtn) {
      const lbl = tr('刷新行情与数据', 'Refresh market & data');
      refreshBtn.title = lbl;
      refreshBtn.setAttribute('aria-label', lbl);
    }

    const langBtn = document.getElementById('btn-quick-lang');
    langBtn.textContent = en() ? '中文' : 'EN';
    langBtn.setAttribute('aria-label', en() ? 'Switch to Chinese' : '切换到英文');

    const themeBtn = document.getElementById('btn-quick-theme');
    const themeIcon = f.theme === 'dark' ? 'moon' : f.theme === 'light' ? 'sun' : 'contrast';
    const themeLabel = f.theme === 'dark'
      ? tr('主题：深色（点击切换）', 'Theme: Dark (click to switch)')
      : f.theme === 'light'
        ? tr('主题：浅色（点击切换）', 'Theme: Light (click to switch)')
        : tr('主题：跟随系统（点击切换）', 'Theme: System (click to switch)');
    if (themeBtn.dataset.icon !== themeIcon) {
      themeBtn.dataset.icon = themeIcon;
      themeBtn.innerHTML = icon(themeIcon);
    }
    themeBtn.title = themeLabel;
    themeBtn.setAttribute('aria-label', themeLabel);
  }

  function setView(view) {
    if (!['market', 'portfolio', 'bookkeeping', 'sentinel', 'settings'].includes(view)) view = 'portfolio';
    S.view = view;
    if (location.hash !== '#' + view) history.replaceState(null, '', '#' + view);
    updateChrome();
    if (view === 'portfolio') {
      api('/api/portfolio/visible', { body: { visible: true } }).then((res) => {
        if (res.snapshot && S.frame) S.frame.portfolio = res.snapshot;
        renderView();
      }).catch(() => renderView());
    } else if (view === 'bookkeeping') {
      if (window.SamuelBookkeeping) window.SamuelBookkeeping.load();
    } else if (view === 'sentinel') {
      if (window.SamuelSentinel) window.SamuelSentinel.load();
    } else if (view === 'market') {
      if (S.frame && S.frame.quotes && S.frame.quotes.length) {
        const sym = S.selectedSymbol && S.frame.quotes.some((q) => q.symbol === S.selectedSymbol)
          ? S.selectedSymbol : S.frame.quotes[0].symbol;
        S.selectedSymbol = sym;
        api('/api/market/open', { body: { symbol: sym } }).then((nf) => {
          S.frame = nf;
          renderView();
        }).catch(() => renderView());
      } else {
        renderView();
      }
    } else {
      renderView();
    }
  }

  function renderView() {
    updateChrome();
    const container = document.getElementById('view-container');
    if (!S.frame) {
      container.innerHTML = `<div class="loading-center">${tr('正在连接本地引擎…', 'Connecting to local engine…')}</div>`;
      return;
    }
    if (S.view === 'market') renderMarketView(container);
    else if (S.view === 'portfolio' && window.SamuelPortfolio) window.SamuelPortfolio.render(container);
    else if (S.view === 'bookkeeping' && window.SamuelBookkeeping) window.SamuelBookkeeping.render(container);
    else if (S.view === 'sentinel' && window.SamuelSentinel) window.SamuelSentinel.render(container);
    else if (S.view === 'settings') renderSettingsView(container);
  }

  function marketStructSignature(f, active) {
    const chart = f.chart && active && f.chart.symbol === active.symbol ? f.chart : null;
    const detail = chart ? chart.detail : null;
    return JSON.stringify({
      lang: f.language,
      theme: resolvedTheme(),
      upIsRed: f.upIsRed,
      group: f.group,
      groups: (f.groups || []).map((g) => g.id + ':' + g.name),
      notice: f.notice || '',
      selected: active ? active.symbol : '',
      syms: (f.quotes || []).map((q) => q.symbol),
      healthy: active ? active.healthy : true,
      activeNotice: active ? (active.notice || '') : '',
      detail,
    });
  }

  function marketChartSignature(chart, active) {
    if (!chart || !active) return '';
    const pts = chart.points || [];
    const last = pts.length ? pts[pts.length - 1] : null;
    return `${chart.symbol}|${chart.base}|${chart.digits}|${pts.length}|${last ? (last.Time ?? last.time) + ':' + (last.Price ?? last.price) : ''}|${active.percent}|${resolvedTheme()}:${S.frame ? S.frame.upIsRed + ':' + S.frame.language : ''}`;
  }

  function patchMarketView() {
    const container = document.getElementById('view-container');
    const f = S.frame;
    if (!f) return;
    const quotes = f.quotes || [];
    if (!S.selectedSymbol || !quotes.some((q) => q.symbol === S.selectedSymbol)) {
      S.selectedSymbol = quotes.length ? quotes[0].symbol : null;
    }
    const active = quotes.find((q) => q.symbol === S.selectedSymbol) || quotes[0];
    const structKey = marketStructSignature(f, active);
    if (!container.querySelector('.quote-pair-grid') || structKey !== S.lastMarketStructKey) {
      const prevScroll = container.scrollTop;
      renderMarketView(container);
      container.scrollTop = prevScroll;
      return;
    }
    // Patch live quote card numbers in-place without rebuilding DOM or canvas
    quotes.forEach((q) => {
      const card = container.querySelector(`.quote-card[data-sym="${CSS.escape(q.symbol)}"]`);
      if (!card) return;
      const sess = card.querySelector('.qc-session');
      const price = card.querySelector('.qc-price');
      const move = card.querySelector('.qc-move');
      const title = card.querySelector('.qc-title');
      if (title) {
        const html = `${esc(q.badge)} ${esc(q.name)} <span class="subtle">${esc(q.ticker)}</span>`;
        if (title.dataset.h !== html) { title.dataset.h = html; title.innerHTML = html; }
      }
      if (sess) {
        const txt = `${q.session} · ${q.time || ''}`;
        if (sess.textContent !== txt) sess.textContent = txt;
      }
      if (price) {
        const html = `${esc(q.price)} <span class="subtle">${esc(q.currency || '')}</span>`;
        if (price.dataset.h !== html) { price.dataset.h = html; price.innerHTML = html; }
      }
      if (move) {
        const nextCls = `num qc-move ${pnlClass(q.percent)}`;
        const nextTxt = `${q.move || ''} (${fmtPct(q.percent, true)})`;
        if (move.className !== nextCls) move.className = nextCls;
        if (move.textContent !== nextTxt) move.textContent = nextTxt;
      }
    });
    if (active) {
      const srcEl = container.querySelector('#mkt-active-source');
      if (srcEl && srcEl.textContent !== (active.source || '')) srcEl.textContent = active.source || '';
      const canvas = document.getElementById('intraday-canvas');
      if (canvas && f.chart && f.chart.symbol === active.symbol) {
        const cKey = marketChartSignature(f.chart, active);
        canvas._latestChart = f.chart;
        canvas._latestActive = active;
        if (cKey !== S.lastMarketChartKey) {
          S.lastMarketChartKey = cKey;
          drawIntradayCanvas(canvas, f.chart, active);
        }
      }
    }
  }

  // --- Markets & Intraday View ---
  function renderMarketView(container) {
    const f = S.frame;
    const quotes = f.quotes || [];
    if (!S.selectedSymbol || !quotes.some((q) => q.symbol === S.selectedSymbol)) {
      S.selectedSymbol = quotes.length ? quotes[0].symbol : null;
    }
    const active = quotes.find((q) => q.symbol === S.selectedSymbol) || quotes[0];
    const currentGroup = (f.groups || []).find((g) => g.id === f.group);
    S.lastMarketStructKey = marketStructSignature(f, active);

    container.innerHTML = `
      <div class="page-header">
        <div class="page-title-wrap">
          <h1 class="page-title">${tr('行情与分时详情', 'Markets & Intraday')}</h1>
          <span class="badge badge-accent">${esc(currentGroup ? currentGroup.shortName : f.group)}</span>
        </div>
        <div class="toolbar">
          <select id="market-group-select" aria-label="${tr('行情分组', 'Market group')}">
            ${(f.groups || []).map((g) => `<option value="${esc(g.id)}" ${g.id === f.group ? 'selected' : ''}>${esc(g.name)}</option>`).join('')}
          </select>
          <button type="button" class="btn btn-sm" id="btn-add-pair">${icon('plus', 'icon-sm')} ${tr('自定义组合', 'Custom pair')}</button>
          ${currentGroup && currentGroup.custom ? `<button type="button" class="btn btn-sm btn-danger" id="btn-remove-pair">${tr('删除此组合', 'Remove pair')}</button>` : ''}
          <button type="button" class="btn btn-sm" id="btn-mkt-refresh">${icon('refresh', 'icon-sm')} ${tr('刷新', 'Refresh')}</button>
        </div>
      </div>

      ${f.notice ? `<div class="banner banner-warn" role="status"><span>${esc(f.notice)}</span></div>` : ''}

      <div class="quote-pair-grid">
        ${quotes.map((q) => {
          const isSel = !!(active && q.symbol === active.symbol);
          return `
            <button type="button" class="quote-card ${isSel ? 'selected' : ''}" data-sym="${esc(q.symbol)}" aria-pressed="${isSel ? 'true' : 'false'}">
              <div>
                <div class="qc-title" style="font-weight:700;font-size:0.9375rem">${esc(q.badge)} ${esc(q.name)} <span class="subtle">${esc(q.ticker)}</span></div>
                <div class="subtle qc-session">${esc(q.session)} · ${esc(q.time || '')}</div>
              </div>
              <div style="text-align:right">
                <div class="num qc-price" style="font-size:1.25rem;font-weight:700">${esc(q.price)} <span class="subtle">${esc(q.currency || '')}</span></div>
                <div class="num qc-move ${pnlClass(q.percent)}" style="font-weight:600">${esc(q.move || '')} (${fmtPct(q.percent, true)})</div>
              </div>
            </button>
          `;
        }).join('')}
      </div>

      ${active ? renderMarketDetailHTML(active, f) : `<div class="card muted">${tr('等待行情数据…', 'Waiting for quotes…')}</div>`}
    `;

    document.getElementById('market-group-select').addEventListener('change', (e) => {
      S.selectedSymbol = null;
      S.intradayPinned = null;
      S.intradayHover = null;
      api('/api/settings', { body: { group: e.target.value } }).then((nf) => {
        S.frame = nf;
        if (nf.quotes && nf.quotes.length) {
          S.selectedSymbol = nf.quotes[0].symbol;
          return api('/api/market/open', { body: { symbol: S.selectedSymbol } });
        }
        return nf;
      }).then((nf) => { S.frame = nf; renderView(); }).catch((err) => toast(err.message, 'err'));
    });

    document.getElementById('btn-mkt-refresh').addEventListener('click', () => {
      api('/api/market/refresh', { body: {} }).then((nf) => { S.frame = nf; renderView(); toast(tr('已触发刷新', 'Refresh requested'), 'ok'); });
    });

    document.getElementById('btn-add-pair').addEventListener('click', openAddPairModal);
    const rmBtn = document.getElementById('btn-remove-pair');
    if (rmBtn) {
      rmBtn.addEventListener('click', async () => {
        const ok = await confirmModal({
          title: tr('删除自定义组合', 'Remove Custom Pair'),
          message: tr(`确认删除自定义组合「${currentGroup.name}」？`, `Remove custom pair "${currentGroup.name}"?`),
          confirmText: tr('删除', 'Remove'),
          danger: true,
        });
        if (!ok) return;
        api('/api/custom-pairs/remove', { body: { id: f.group } }).then((res) => {
          S.frame = res.frame;
          S.selectedSymbol = null;
          renderView();
          toast(tr('已删除自定义组合', 'Custom pair removed'), 'ok');
        }).catch((err) => toast(err.message, 'err'));
      });
    }

    container.querySelectorAll('.quote-card').forEach((card) => {
      card.addEventListener('click', () => {
        S.selectedSymbol = card.dataset.sym;
        S.intradayPinned = null;
        S.intradayHover = null;
        api('/api/market/open', { body: { symbol: S.selectedSymbol } }).then((nf) => {
          S.frame = nf;
          renderView();
        }).catch(() => {});
      });
    });

    const canvas = document.getElementById('intraday-canvas');
    const box = document.getElementById('intraday-box');
    if (canvas && f.chart && f.chart.symbol === active.symbol) {
      canvas._latestChart = f.chart;
      canvas._latestActive = active;
      S.lastMarketChartKey = marketChartSignature(f.chart, active);
      drawIntradayCanvas(canvas, f.chart, active);
      window.SamuelCharts.bindChartInteraction(canvas, box, {
        getHover: () => S.intradayHover,
        setHover: (v) => { S.intradayHover = v; },
        getPinned: () => S.intradayPinned,
        setPinned: (v) => { S.intradayPinned = v; },
        getCount: () => (canvas._latestChart && canvas._latestChart.points ? canvas._latestChart.points.length : 0),
        onDraw: () => {
          if (canvas._latestChart && canvas._latestActive) {
            drawIntradayCanvas(canvas, canvas._latestChart, canvas._latestActive);
          }
        },
      });
    }
  }

  function drawIntradayCanvas(canvas, chart, active) {
    const idx = S.intradayHover !== null ? S.intradayHover : S.intradayPinned;
    const readout = document.getElementById('intraday-readout');
    let ariaSummary = `${active.name} ${tr('分时走势图', 'intraday chart')}`;
    if (readout && chart.points && chart.points.length) {
      const pt = idx !== null && chart.points[idx] ? chart.points[idx] : chart.points[chart.points.length - 1];
      const ptPrice = pt.Price !== undefined ? pt.Price : pt.price;
      const ptTime = pt.Time !== undefined ? pt.Time : pt.time;
      const base = chart.base || 0;
      const pct = base > 0 ? ((ptPrice - base) / base) * 100 : null;
      const t = new Date(ptTime * 1000).toLocaleString(en() ? 'en-US' : 'zh-CN', {
        month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'Asia/Shanghai',
      });
      const pinTag = S.intradayPinned !== null && S.intradayHover === null ? ` [${tr('已固定', 'Pinned')}]` : '';
      ariaSummary = `${active.name} ${t} ${fmtAmt(ptPrice)} (${fmtPct(pct, true)})`;
      readout.innerHTML = `
        <span>${tr('北京时间', 'Beijing')} ${esc(t)}${pinTag} · <strong>${fmtAmt(ptPrice)}</strong> <span class="${pnlClass(pct)}">${fmtPct(pct, true)}</span></span>
        <span class="subtle">${tr('10:00 至次日 09:00 · 悬停/拖动/方向键查点，单击固定', '10:00 → next 09:00 BJT · Hover, drag or ←/→ keys; click to pin')}</span>
      `;
    }
    window.SamuelCharts.renderIntradayChart(canvas, chart, {
      tint: pnlHex(active.percent),
      activeIndex: idx,
      ariaLabel: ariaSummary,
      emptyText: tr('正在加载分时序列或暂无可核实分时数据…', 'Loading intraday points or unavailable…'),
    });
  }

  function renderMarketDetailHTML(active, f) {
    const chart = f.chart && f.chart.symbol === active.symbol ? f.chart : null;
    const detail = chart ? chart.detail : null;
    return `
      <div class="card">
        <div class="card-header">
          <div>
            <span class="card-title">${esc(active.name)}</span>
            <span class="subtle" id="mkt-active-source" style="margin-left:8px">${esc(active.source || '')}</span>
          </div>
          ${detail && detail.closeDate ? `<div class="num" style="font-size:0.8125rem">${tr('上次常规盘收盘', 'Last regular close')} (${esc(detail.closeDate)}): <strong class="${pnlClass(detail.closeChange)}">${fmtPct(detail.closeChange, true)}</strong></div>` : ''}
        </div>
        ${!active.healthy && active.notice ? `<div class="banner banner-warn" role="status"><span>${esc(active.notice)}</span></div>` : ''}
        <div class="chart-readout" id="intraday-readout">
          <span>${tr('正在打开分时详情…', 'Opening intraday chart…')}</span>
        </div>
        <div class="chart-box" tabindex="0" id="intraday-box" aria-label="${esc(active.name)} ${tr('分时图，使用左右方向键巡检数据点', 'intraday chart, use left and right arrow keys to inspect points')}"><canvas id="intraday-canvas"></canvas></div>
      </div>

      ${detail ? `
        <div class="card">
          <div class="card-header">
            <h2 class="card-title">${tr('盘口与基本面 / 估值分位', 'Market Data, Fundamentals & Valuation')}</h2>
            <span class="subtle">${esc(detail.metricNote || '')}</span>
          </div>
          <div class="metrics-grid">
            ${(detail.metrics || []).map((m) => `
              <div class="metric-tile">
                <div class="k">${esc(m.label)}</div>
                <div class="v">${esc(m.value)}</div>
              </div>
            `).join('')}
          </div>
        </div>

        <div class="split-cols">
          <div class="card">
            <div class="card-header"><h2 class="card-title">${tr('关键宏观与议息节点', 'Macro & Rate Decisions')}</h2></div>
            ${(detail.milestones && detail.milestones.length) ? detail.milestones.map((m) => `
              <div style="padding:7px 0;border-bottom:1px solid var(--border)">
                <div style="font-weight:600">${esc(m.title)} ${m.marker ? `<span class="badge badge-orange">${esc(m.marker)}</span>` : ''}</div>
                <div class="subtle">${esc(m.when)}</div>
                ${m.values ? `<div class="${m.published ? 'teal-color' : 'muted'}" style="font-size:0.75rem">${esc(m.values)}</div>` : ''}
              </div>
            `).join('') : `<div class="muted">${esc(detail.macroStatus || '')}</div>`}
          </div>

          <div class="card">
            <div class="card-header"><h2 class="card-title">${tr('财报与关联资讯', 'Earnings & Related News')}</h2></div>
            ${(detail.news && detail.news.length) ? detail.news.map((a) => `
              ${a.url ? `<a class="news-item" href="${esc(a.url)}" target="_blank" rel="noopener noreferrer">` : `<div class="news-item">`}
                <div><span class="badge badge-accent">${esc(a.tag)}</span> <span>${esc(a.title)}</span></div>
                <div class="subtle" style="margin-top:2px">${esc(a.byline)}</div>
              ${a.url ? `</a>` : `</div>`}
            `).join('') : `<div class="muted">${esc(detail.newsStatus || '')}</div>`}
          </div>
        </div>
      ` : ''}
    `;
  }

  function openAddPairModal() {
    openModal(`
      <div class="modal-head">
        <h3>${tr('添加自定义行情组合', 'Add Custom Market Pair')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <p class="muted" style="margin-top:0">${tr('支持沪深北 6 位股票/场内 ETF 代码（如 600519、159632）或美股股票/ETF 代码（如 NVDA、AAPL、VOO、BRK.B），可中美混合配对。', 'Supports 6-digit China stocks/ETFs (e.g. 600519, 159632) and US tickers (e.g. NVDA, AAPL, VOO, BRK.B), including cross-market pairs.')}</p>
        <div class="form-grid">
          <div class="form-field">
            <label for="pair-1">${tr('标的 1', 'Symbol 1')}</label>
            <input type="text" id="pair-1" placeholder="NVDA" autofocus>
          </div>
          <div class="form-field">
            <label for="pair-2">${tr('标的 2', 'Symbol 2')}</label>
            <input type="text" id="pair-2" placeholder="600519">
          </div>
        </div>
        <div id="pair-err" class="field-err" role="alert"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('联网验证并添加', 'Verify & Add')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = closeModal;
        dlg.querySelector('#m-cancel').onclick = closeModal;
        dlg.querySelector('#m-save').onclick = async () => {
          const first = dlg.querySelector('#pair-1').value.trim();
          const second = dlg.querySelector('#pair-2').value.trim();
          const errEl = dlg.querySelector('#pair-err');
          const btn = dlg.querySelector('#m-save');
          errEl.textContent = '';
          btn.disabled = true;
          btn.textContent = tr('正在验证…', 'Verifying…');
          try {
            const res = await api('/api/custom-pairs/add', { body: { first, second } });
            S.frame = res.frame;
            S.selectedSymbol = null;
            closeModal();
            renderView();
            toast(tr('已添加并切换至自定义组合', 'Custom pair added'), 'ok');
          } catch (e) {
            errEl.textContent = e.message;
            btn.disabled = false;
            btn.textContent = tr('联网验证并添加', 'Verify & Add');
          }
        };
      },
    });
  }

  // --- Settings View ---
  function renderSettingsView(container) {
    const f = S.frame;
    const customPairs = (f.groups || []).filter((g) => g.custom);
    const paths = f.storagePaths || {};
    container.innerHTML = `
      <div class="page-header">
        <div class="page-title-wrap">
          <h1 class="page-title">${tr('应用设置', 'Settings')}</h1>
          <span class="badge badge-accent">Samuel Finance v${esc(f.version)} (${esc(f.platform)})</span>
        </div>
      </div>

      <div class="card">
        <div class="card-header"><h2 class="card-title">${tr('通用与外观', 'General & Appearance')}</h2></div>
        <div class="form-grid">
          <div class="form-field">
            <label id="lbl-set-lang">${tr('界面语言', 'Language')}</label>
            <div class="segmented" id="set-lang" role="group" aria-labelledby="lbl-set-lang">
              <button type="button" class="seg-btn ${f.language === 'zh-CN' ? 'active' : ''}" aria-pressed="${f.language === 'zh-CN'}" data-val="zh-CN">简体中文</button>
              <button type="button" class="seg-btn ${f.language === 'en' ? 'active' : ''}" aria-pressed="${f.language === 'en'}" data-val="en">English</button>
            </div>
          </div>

          <div class="form-field">
            <label id="lbl-set-theme">${tr('主题外观', 'Appearance')}</label>
            <div class="segmented" id="set-theme" role="group" aria-labelledby="lbl-set-theme">
              <button type="button" class="seg-btn ${f.theme === 'system' ? 'active' : ''}" aria-pressed="${f.theme === 'system'}" data-val="system">${tr('跟随系统', 'System')}</button>
              <button type="button" class="seg-btn ${f.theme === 'light' ? 'active' : ''}" aria-pressed="${f.theme === 'light'}" data-val="light">${tr('浅色', 'Light')}</button>
              <button type="button" class="seg-btn ${f.theme === 'dark' ? 'active' : ''}" aria-pressed="${f.theme === 'dark'}" data-val="dark">${tr('深色', 'Dark')}</button>
            </div>
          </div>

          <div class="form-field">
            <label id="lbl-set-interval">${tr('行情刷新间隔', 'Quote Refresh Interval')}</label>
            <div class="segmented" id="set-interval" role="group" aria-labelledby="lbl-set-interval">
              ${[1, 2, 5].map((n) => `<button type="button" class="seg-btn ${f.interval === n ? 'active' : ''}" aria-pressed="${f.interval === n}" data-val="${n}">${n}${tr(' 秒', 's')}</button>`).join('')}
            </div>
          </div>

          <div class="form-field">
            <label id="lbl-set-color">${tr('涨跌配色', 'Price Move Polarity')}</label>
            <div class="segmented" id="set-color" role="group" aria-labelledby="lbl-set-color">
              <button type="button" class="seg-btn ${!f.upIsRed ? 'active' : ''}" aria-pressed="${!f.upIsRed}" data-val="false">${tr('绿涨红跌', 'Green Up / Red Down')}</button>
              <button type="button" class="seg-btn ${f.upIsRed ? 'active' : ''}" aria-pressed="${!!f.upIsRed}" data-val="true">${tr('红涨绿跌', 'Red Up / Green Down')}</button>
            </div>
          </div>

          <div class="form-field">
            <label for="set-net" class="row-gap"><input type="checkbox" id="set-net" ${f.showNet ? 'checked' : ''}> ${tr('任务栏显示实时网速与延迟', 'Show network speeds & latency on taskbar')}</label>
          </div>
          <div class="form-field">
            <label for="set-autostart" class="row-gap"><input type="checkbox" id="set-autostart" ${f.autostart ? 'checked' : ''}> ${tr('登录系统时自动启动', 'Launch at login')}</label>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h2 class="card-title">${tr('AI 模型与宏观数据源设置', 'AI Model & Macro Data Settings')}</h2>
          <button type="button" class="btn btn-primary btn-sm" id="btn-open-model-settings">${icon('settings', 'icon-sm')} ${tr('配置 FRED / API / CLI 模型…', 'Configure FRED / API / CLI…')}</button>
        </div>
        <p class="muted" style="margin:0">${tr('支持配置 FRED 免费 API 密钥（留空自动读取公开 CSV）、OpenAI 兼容 HTTPS API，或已登录的本机 Antigravity / OpenCode / Codex / Claude CLI。', 'Configure optional FRED API key (falls back to public CSV), OpenAI-compatible HTTPS API, or signed-in local Antigravity / OpenCode / Codex / Claude CLI.')}</p>
      </div>

      <div class="card">
        <div class="card-header">
          <h2 class="card-title">${tr('自定义行情组合', 'Custom Market Pairs')}</h2>
          <button type="button" class="btn btn-sm" id="btn-set-add-pair">${icon('plus', 'icon-sm')} ${tr('新增组合', 'Add pair')}</button>
        </div>
        ${customPairs.length ? customPairs.map((g) => `
          <div class="row-between" style="padding:7px 0;border-bottom:1px solid var(--border)">
            <span><strong>${esc(g.name)}</strong> <span class="badge">${esc(g.shortName)}</span></span>
            <button type="button" class="btn btn-xs btn-danger" data-rm-pair="${esc(g.id)}" data-rm-name="${esc(g.name)}">${tr('删除', 'Remove')}</button>
          </div>
        `).join('') : `<div class="muted">${tr('尚未添加自定义股票/ETF 组合。', 'No custom pairs saved yet.')}</div>`}
      </div>

      <div class="card">
        <div class="card-header"><h2 class="card-title">${tr('本机存储与隐私', 'Local Storage & Privacy')}</h2></div>
        <p class="muted" style="margin-top:0">${tr('所有配置、持仓账本、收益历史、生活记账与 AI 研判快照均仅保存在本机磁盘，不上传任何第三方统计平台。', 'All settings, ledgers, return curves, bookkeeping files, and AI reports stay strictly on your local machine.')}</p>
        <div class="table-wrap">
          <table>
            <tbody>
              ${[
                [tr('主配置文件', 'Main config'), paths.config],
                [tr('持仓账本', 'Portfolio ledger'), paths.portfolio],
                [tr('收益曲线历史', 'Return curve history'), paths.portfolioHistory],
                [tr('生活记账账本', 'Bookkeeping ledger'), paths.bookkeeping],
                [tr('宏观与 AI 研判目录', 'Sentinel & AI directory'), paths.sentinel],
              ].map(([k, v]) => `
                <tr>
                  <td style="width:180px"><strong>${esc(k)}</strong></td>
                  <td class="mono" style="font-size:0.75rem;word-break:break-all">${esc(v || '')}</td>
                  <td class="r" style="width:96px"><button type="button" class="btn btn-xs" data-reveal="${esc(v || '')}">${tr('打开位置', 'Reveal')}</button></td>
                </tr>
              `).join('')}
            </tbody>
          </table>
        </div>
      </div>
    `;

    const patchSetting = (body) => api('/api/settings', { body }).then((nf) => { S.frame = nf; renderView(); }).catch((e) => toast(e.message, 'err'));
    container.querySelectorAll('#set-lang .seg-btn').forEach((b) => { b.onclick = () => patchSetting({ language: b.dataset.val }); });
    container.querySelectorAll('#set-theme .seg-btn').forEach((b) => { b.onclick = () => patchSetting({ theme: b.dataset.val }); });
    container.querySelectorAll('#set-interval .seg-btn').forEach((b) => { b.onclick = () => patchSetting({ interval: Number(b.dataset.val) }); });
    container.querySelectorAll('#set-color .seg-btn').forEach((b) => { b.onclick = () => patchSetting({ upIsRed: b.dataset.val === 'true' }); });
    document.getElementById('set-net').onchange = (e) => patchSetting({ showNet: e.target.checked });
    document.getElementById('set-autostart').onchange = (e) => patchSetting({ autostart: e.target.checked });
    document.getElementById('btn-open-model-settings').onclick = () => {
      if (window.SamuelSentinel) window.SamuelSentinel.openSettingsModal();
    };
    document.getElementById('btn-set-add-pair').onclick = openAddPairModal;
    container.querySelectorAll('[data-rm-pair]').forEach((b) => {
      b.onclick = async () => {
        const ok = await confirmModal({
          title: tr('删除自定义组合', 'Remove Custom Pair'),
          message: tr(`确认删除「${b.dataset.rmName || b.dataset.rmPair}」？`, `Remove "${b.dataset.rmName || b.dataset.rmPair}"?`),
          confirmText: tr('删除', 'Remove'),
          danger: true,
        });
        if (!ok) return;
        api('/api/custom-pairs/remove', { body: { id: b.dataset.rmPair } })
          .then((res) => { S.frame = res.frame; renderView(); toast(tr('已删除组合', 'Removed'), 'ok'); })
          .catch((e) => toast(e.message, 'err'));
      };
    });
    container.querySelectorAll('[data-reveal]').forEach((b) => {
      b.onclick = () => api('/api/system/reveal', { body: { path: b.dataset.reveal } }).catch((e) => toast(e.message, 'err'));
    });
  }

  // Global wiring
  document.querySelectorAll('.nav-item').forEach((btn) => {
    btn.addEventListener('click', () => setView(btn.dataset.view));
  });
  document.getElementById('btn-global-refresh').addEventListener('click', () => {
    api('/api/market/refresh', { body: {} }).then((nf) => {
      S.frame = nf;
      if (S.view === 'bookkeeping' && window.SamuelBookkeeping) window.SamuelBookkeeping.load();
      else renderView();
      toast(tr('已刷新', 'Refreshed'), 'ok');
    }).catch((e) => toast(e.message, 'err'));
  });
  document.getElementById('btn-quick-theme').addEventListener('click', () => {
    const order = ['system', 'light', 'dark'];
    const cur = (S.frame && S.frame.theme) || 'system';
    const next = order[(order.indexOf(cur) + 1) % order.length];
    api('/api/settings', { body: { theme: next } }).then((nf) => { S.frame = nf; renderView(); });
  });
  document.getElementById('btn-quick-lang').addEventListener('click', () => {
    const next = en() ? 'zh-CN' : 'en';
    api('/api/settings', { body: { language: next } }).then((nf) => { S.frame = nf; renderView(); });
  });

  window.addEventListener('hashchange', () => {
    const v = (location.hash || '#portfolio').replace('#', '');
    if (v && v !== S.view) setView(v);
  });

  function connectSSE() {
    const es = new EventSource('/api/events');
    es.addEventListener('frame', (ev) => {
      try {
        S.frame = JSON.parse(ev.data);
        updateChrome();
        // Patch active view incrementally without nuking DOM/canvas on every 1s network tick
        if (document.getElementById('modal-backdrop').classList.contains('hidden')) {
          if (S.view === 'market') {
            patchMarketView();
          } else if (S.view === 'portfolio' && window.SamuelPortfolio && window.SamuelPortfolio.onFrame) {
            window.SamuelPortfolio.onFrame();
          }
        }
      } catch (_) {}
    });
    es.onerror = () => {
      es.close();
      setTimeout(connectSSE, 3000);
    };
  }

  window.SamuelApp = {
    state: S,
    icon, esc, en, tr, upIsRed,
    resolvedTheme, prefersReducedMotion, scrollIntoViewSafe,
    fmtAmt, fmtFen, fmtPct, pVal, pnlClass, pnlHex,
    beijingDateStr, beijingDateTimeStr,
    toast, api, openModal, closeModal, confirmModal, promptModal, setView, renderView,
  };

  window.addEventListener('DOMContentLoaded', async () => {
    try {
      S.frame = await api('/api/frame');
    } catch (e) {
      toast(e.message, 'err');
    }
    setView(S.view);
    connectSSE();
  });
})();
