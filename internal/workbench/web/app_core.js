// Samuel Finance Workbench Core: State, API, SSE, Theme, i18n, Modals, Markets & Settings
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
    el.dataset.msg = text;
    el.dataset.kind = kind;
    el.textContent = text;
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
    }
  }

  function openModal(html, opts = {}) {
    const backdrop = document.getElementById('modal-backdrop');
    const dialog = document.getElementById('modal-dialog');
    dialog.className = 'modal-dialog' + (opts.wide ? ' wide' : '');
    dialog.innerHTML = html;
    backdrop.classList.remove('hidden');
    if (opts.onMount) opts.onMount(dialog);
  }

  function closeModal() {
    document.getElementById('modal-backdrop').classList.add('hidden');
    document.getElementById('modal-dialog').innerHTML = '';
  }

  document.getElementById('modal-backdrop').addEventListener('click', (e) => {
    if (e.target.id === 'modal-backdrop') closeModal();
  });
  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !document.getElementById('modal-backdrop').classList.contains('hidden')) {
      closeModal();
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
    const verEl = document.getElementById('brand-version');
    if (verEl.textContent !== 'v' + f.version) verEl.textContent = 'v' + f.version;
    const nextTitle = 'Samuel Finance v' + f.version;
    if (document.title !== nextTitle) document.title = nextTitle;

    // Update sidebar labels
    document.querySelectorAll('.nav-item').forEach((btn) => {
      const v = btn.getAttribute('data-view');
      btn.classList.toggle('active', v === S.view);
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
          <span><span class="dot ${esc(f.status || 'unknown')}"></span><strong>${esc(f.country || '--')}</strong> · ${esc(statusText)}</span>
          <span class="num">${esc(f.latency || '--')}</span>
        </div>
        <div class="net-row num">
          <span class="up-color">↑ ${esc(f.up)}</span>
          <span class="down-color">↓ ${esc(f.down)}</span>
        </div>
        ${f.ip ? `<div class="subtle mono" style="font-size:10.5px;overflow:hidden;text-overflow:ellipsis">${esc(f.ip)}</div>` : ''}
      `;
    }

    // Topbar mini quotes (patch in-place so hover state never flickers)
    const tq = document.getElementById('topbar-quotes');
    const quotes = f.quotes || [];
    const symsKey = quotes.map((q) => q.symbol).join('|');
    if (symsKey !== S.lastTopSyms || tq.children.length !== quotes.length) {
      S.lastTopSyms = symsKey;
      tq.innerHTML = quotes.map((q) => `
        <button class="mini-quote" data-sym="${esc(q.symbol)}">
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

    const langBtn = document.getElementById('btn-quick-lang');
    langBtn.textContent = en() ? '中文' : 'EN';
    const themeBtn = document.getElementById('btn-quick-theme');
    themeBtn.textContent = f.theme === 'dark' ? '🌙' : f.theme === 'light' ? '☀️' : '◐';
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
      theme: f.theme,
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
    return `${chart.symbol}|${chart.base}|${chart.digits}|${pts.length}|${last ? (last.Time ?? last.time) + ':' + (last.Price ?? last.price) : ''}|${active.percent}|${S.frame ? S.frame.theme + ':' + S.frame.upIsRed + ':' + S.frame.language : ''}`;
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
          <button class="btn btn-sm" id="btn-add-pair">+ ${tr('自定义组合', 'Custom pair')}</button>
          ${currentGroup && currentGroup.custom ? `<button class="btn btn-sm btn-danger" id="btn-remove-pair">${tr('删除此组合', 'Remove pair')}</button>` : ''}
          <button class="btn btn-sm" id="btn-mkt-refresh">↻ ${tr('刷新', 'Refresh')}</button>
        </div>
      </div>

      ${f.notice ? `<div class="banner banner-warn"><span>${esc(f.notice)}</span></div>` : ''}

      <div class="quote-pair-grid">
        ${quotes.map((q) => `
          <div class="quote-card ${active && q.symbol === active.symbol ? 'selected' : ''}" data-sym="${esc(q.symbol)}">
            <div>
              <div class="qc-title" style="font-weight:700;font-size:15px">${esc(q.badge)} ${esc(q.name)} <span class="subtle">${esc(q.ticker)}</span></div>
              <div class="subtle qc-session">${esc(q.session)} · ${esc(q.time || '')}</div>
            </div>
            <div style="text-align:right">
              <div class="num qc-price" style="font-size:20px;font-weight:700">${esc(q.price)} <span class="subtle">${esc(q.currency || '')}</span></div>
              <div class="num qc-move ${pnlClass(q.percent)}" style="font-weight:600">${esc(q.move || '')} (${fmtPct(q.percent, true)})</div>
            </div>
          </div>
        `).join('')}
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
      rmBtn.addEventListener('click', () => {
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
    if (canvas && f.chart && f.chart.symbol === active.symbol) {
      canvas._latestChart = f.chart;
      canvas._latestActive = active;
      S.lastMarketChartKey = marketChartSignature(f.chart, active);
      drawIntradayCanvas(canvas, f.chart, active);
      let rafId = 0;
      const scheduleDraw = () => {
        if (rafId) return;
        rafId = requestAnimationFrame(() => {
          rafId = 0;
          if (canvas._latestChart && canvas._latestActive) {
            drawIntradayCanvas(canvas, canvas._latestChart, canvas._latestActive);
          }
        });
      };
      canvas.onmousemove = (ev) => {
        if (!canvas._hitTest) return;
        const nextIdx = canvas._hitTest(ev.clientX);
        if (nextIdx === S.intradayHover) return;
        S.intradayHover = nextIdx;
        scheduleDraw();
      };
      canvas.onmouseleave = () => {
        if (S.intradayHover === null) return;
        S.intradayHover = null;
        scheduleDraw();
      };
      canvas.onclick = (ev) => {
        if (!canvas._hitTest) return;
        const idx = canvas._hitTest(ev.clientX);
        S.intradayPinned = S.intradayPinned === idx ? null : idx;
        scheduleDraw();
      };
    }
  }

  function drawIntradayCanvas(canvas, chart, active) {
    const idx = S.intradayHover !== null ? S.intradayHover : S.intradayPinned;
    const readout = document.getElementById('intraday-readout');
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
      readout.innerHTML = `
        <span>${tr('北京时间', 'Beijing')} ${esc(t)}${pinTag} · <strong>${fmtAmt(ptPrice)}</strong> <span class="${pnlClass(pct)}">${fmtPct(pct, true)}</span></span>
        <span class="subtle">${tr('10:00 至次日 09:00 · 悬停取点，单击固定', '10:00 → next 09:00 BJT · Hover inspect, click to pin')}</span>
      `;
    }
    window.SamuelCharts.renderIntradayChart(canvas, chart, {
      tint: pnlHex(active.percent),
      activeIndex: idx,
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
          ${detail && detail.closeDate ? `<div class="num" style="font-size:12.5px">${tr('上次常规盘收盘', 'Last regular close')} (${esc(detail.closeDate)}): <strong class="${pnlClass(detail.closeChange)}">${fmtPct(detail.closeChange, true)}</strong></div>` : ''}
        </div>
        ${!active.healthy && active.notice ? `<div class="banner banner-warn"><span>${esc(active.notice)}</span></div>` : ''}
        <div class="chart-readout" id="intraday-readout">
          <span>${tr('正在打开分时详情…', 'Opening intraday chart…')}</span>
        </div>
        <div class="chart-box"><canvas id="intraday-canvas"></canvas></div>
      </div>

      ${detail ? `
        <div class="card">
          <div class="card-header">
            <h3 class="card-title">${tr('盘口与基本面 / 估值分位', 'Market Data, Fundamentals & Valuation')}</h3>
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
            <div class="card-header"><h3 class="card-title">${tr('关键宏观与议息节点', 'Macro & Rate Decisions')}</h3></div>
            ${(detail.milestones && detail.milestones.length) ? detail.milestones.map((m) => `
              <div style="padding:7px 0;border-bottom:1px solid var(--border)">
                <div style="font-weight:600">${esc(m.title)} ${m.marker ? `<span class="badge badge-orange">${esc(m.marker)}</span>` : ''}</div>
                <div class="subtle">${esc(m.when)}</div>
                ${m.values ? `<div class="${m.published ? 'teal-color' : 'muted'}" style="font-size:12px">${esc(m.values)}</div>` : ''}
              </div>
            `).join('') : `<div class="muted">${esc(detail.macroStatus || '')}</div>`}
          </div>

          <div class="card">
            <div class="card-header"><h3 class="card-title">${tr('财报与关联资讯', 'Earnings & Related News')}</h3></div>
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
        <button class="btn btn-ghost btn-sm" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <p class="muted" style="margin-top:0">${tr('支持沪深北 6 位股票/场内 ETF 代码（如 600519、159632）或美股股票/ETF 代码（如 NVDA、AAPL、VOO、BRK.B），可中美混合配对。', 'Supports 6-digit China stocks/ETFs (e.g. 600519, 159632) and US tickers (e.g. NVDA, AAPL, VOO, BRK.B), including cross-market pairs.')}</p>
        <div class="form-grid">
          <div class="form-field">
            <label>${tr('标的 1', 'Symbol 1')}</label>
            <input type="text" id="pair-1" placeholder="NVDA">
          </div>
          <div class="form-field">
            <label>${tr('标的 2', 'Symbol 2')}</label>
            <input type="text" id="pair-2" placeholder="600519">
          </div>
        </div>
        <div id="pair-err" class="down-color" style="margin-top:8px;font-size:12.5px"></div>
      </div>
      <div class="modal-foot">
        <button class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button class="btn btn-primary" id="m-save">${tr('联网验证并添加', 'Verify & Add')}</button>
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
        <div class="card-header"><h3 class="card-title">${tr('通用与外观', 'General & Appearance')}</h3></div>
        <div class="form-grid">
          <div class="form-field">
            <label>${tr('界面语言', 'Language')}</label>
            <div class="segmented" id="set-lang">
              <button class="seg-btn ${f.language === 'zh-CN' ? 'active' : ''}" data-val="zh-CN">简体中文</button>
              <button class="seg-btn ${f.language === 'en' ? 'active' : ''}" data-val="en">English</button>
            </div>
          </div>

          <div class="form-field">
            <label>${tr('主题外观', 'Appearance')}</label>
            <div class="segmented" id="set-theme">
              <button class="seg-btn ${f.theme === 'system' ? 'active' : ''}" data-val="system">${tr('跟随系统', 'System')}</button>
              <button class="seg-btn ${f.theme === 'light' ? 'active' : ''}" data-val="light">${tr('浅色', 'Light')}</button>
              <button class="seg-btn ${f.theme === 'dark' ? 'active' : ''}" data-val="dark">${tr('深色', 'Dark')}</button>
            </div>
          </div>

          <div class="form-field">
            <label>${tr('行情刷新间隔', 'Quote Refresh Interval')}</label>
            <div class="segmented" id="set-interval">
              ${[1, 2, 5].map((n) => `<button class="seg-btn ${f.interval === n ? 'active' : ''}" data-val="${n}">${n}${tr(' 秒', 's')}</button>`).join('')}
            </div>
          </div>

          <div class="form-field">
            <label>${tr('涨跌配色', 'Price Move Polarity')}</label>
            <div class="segmented" id="set-color">
              <button class="seg-btn ${!f.upIsRed ? 'active' : ''}" data-val="false">${tr('绿涨红跌', 'Green Up / Red Down')}</button>
              <button class="seg-btn ${f.upIsRed ? 'active' : ''}" data-val="true">${tr('红涨绿跌', 'Red Up / Green Down')}</button>
            </div>
          </div>

          <div class="form-field">
            <label><input type="checkbox" id="set-net" ${f.showNet ? 'checked' : ''}> ${tr('任务栏显示实时网速与延迟', 'Show network speeds & latency on taskbar')}</label>
          </div>
          <div class="form-field">
            <label><input type="checkbox" id="set-autostart" ${f.autostart ? 'checked' : ''}> ${tr('登录系统时自动启动', 'Launch at login')}</label>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">${tr('AI 模型与宏观数据源设置', 'AI Model & Macro Data Settings')}</h3>
          <button class="btn btn-primary btn-sm" id="btn-open-model-settings">${tr('配置 FRED / API / CLI 模型…', 'Configure FRED / API / CLI…')}</button>
        </div>
        <p class="muted" style="margin:0">${tr('支持配置 FRED 免费 API 密钥（留空自动读取公开 CSV）、OpenAI 兼容 HTTPS API，或已登录的本机 Antigravity / OpenCode / Codex / Claude CLI。', 'Configure optional FRED API key (falls back to public CSV), OpenAI-compatible HTTPS API, or signed-in local Antigravity / OpenCode / Codex / Claude CLI.')}</p>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">${tr('自定义行情组合', 'Custom Market Pairs')}</h3>
          <button class="btn btn-sm" id="btn-set-add-pair">+ ${tr('新增组合', 'Add pair')}</button>
        </div>
        ${customPairs.length ? customPairs.map((g) => `
          <div style="display:flex;justify-content:space-between;align-items:center;padding:7px 0;border-bottom:1px solid var(--border)">
            <span><strong>${esc(g.name)}</strong> <span class="badge">${esc(g.shortName)}</span></span>
            <button class="btn btn-xs btn-danger" data-rm-pair="${esc(g.id)}">${tr('删除', 'Remove')}</button>
          </div>
        `).join('') : `<div class="muted">${tr('尚未添加自定义股票/ETF 组合。', 'No custom pairs saved yet.')}</div>`}
      </div>

      <div class="card">
        <div class="card-header"><h3 class="card-title">${tr('本机存储与隐私', 'Local Storage & Privacy')}</h3></div>
        <p class="muted" style="margin-top:0">${tr('所有配置、持仓账本、收益历史、生活记账与 AI 研判快照均仅保存在本机磁盘，不上传任何第三方统计平台。', 'All settings, ledgers, return curves, bookkeeping files, and AI reports stay strictly on your local machine.')}</p>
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
                <td class="mono" style="font-size:12px;word-break:break-all">${esc(v || '')}</td>
                <td class="r" style="width:90px"><button class="btn btn-xs" data-reveal="${esc(v || '')}">${tr('打开位置', 'Reveal')}</button></td>
              </tr>
            `).join('')}
          </tbody>
        </table>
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
      b.onclick = () => api('/api/custom-pairs/remove', { body: { id: b.dataset.rmPair } })
        .then((res) => { S.frame = res.frame; renderView(); toast(tr('已删除组合', 'Removed'), 'ok'); })
        .catch((e) => toast(e.message, 'err'));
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
    esc, en, tr, upIsRed,
    fmtAmt, fmtFen, fmtPct, pVal, pnlClass, pnlHex,
    beijingDateStr, beijingDateTimeStr,
    toast, api, openModal, closeModal, setView, renderView,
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
