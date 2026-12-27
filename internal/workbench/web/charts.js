// HiDPI Canvas chart renderers for Samuel Finance Workbench
// Covers: Market Intraday, Portfolio Return Curve (1.1.1 continuous + pending gaps),
// Bookkeeping Monthly Daily Curve, and Bookkeeping Annual 12-Month & Cash Trend.

(function () {
  function setupCanvas(canvas) {
    const rect = canvas.getBoundingClientRect();
    const dpr = Math.max(1, window.devicePixelRatio || 1);
    const w = Math.max(200, Math.floor(rect.width));
    const h = Math.max(120, Math.floor(rect.height));
    if (canvas.width !== Math.floor(w * dpr) || canvas.height !== Math.floor(h * dpr)) {
      canvas.width = Math.floor(w * dpr);
      canvas.height = Math.floor(h * dpr);
    }
    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    return { ctx, w, h };
  }

  let cachedThemeKey = null;
  let cachedThemeColors = null;
  function themeColors() {
    const key = document.documentElement.getAttribute('data-theme') || 'light';
    if (cachedThemeColors && cachedThemeKey === key) return cachedThemeColors;
    const cs = getComputedStyle(document.documentElement);
    cachedThemeKey = key;
    cachedThemeColors = {
      text: cs.getPropertyValue('--text').trim() || '#161c26',
      text2: cs.getPropertyValue('--text-2').trim() || '#5b6778',
      text3: cs.getPropertyValue('--text-3').trim() || '#8794a7',
      border: cs.getPropertyValue('--border').trim() || '#dde3ec',
      accent: cs.getPropertyValue('--accent').trim() || '#0067c0',
      green: cs.getPropertyValue('--green').trim() || '#0f9d58',
      red: cs.getPropertyValue('--red').trim() || '#d93025',
      orange: cs.getPropertyValue('--orange').trim() || '#e37400',
      purple: cs.getPropertyValue('--purple').trim() || '#7c4dff',
      teal: cs.getPropertyValue('--teal').trim() || '#00897b',
      surface: cs.getPropertyValue('--surface').trim() || '#ffffff',
    };
    return cachedThemeColors;
  }

  function fmtNum(v, digits = 2) {
    if (v === null || v === undefined || !Number.isFinite(v)) return '—';
    return v.toLocaleString('en-US', { minimumFractionDigits: digits, maximumFractionDigits: digits });
  }

  function fmtSigned(v, suffix = '', digits = 2) {
    if (v === null || v === undefined || !Number.isFinite(v)) return '—';
    const norm = Math.abs(v) < 0.005 ? 0 : v;
    const sign = norm > 0 ? '+' : norm < 0 ? '−' : '';
    return sign + fmtNum(Math.abs(norm), digits) + suffix;
  }

  function drawGridY(ctx, padL, padR, padT, padB, w, h, minV, maxV, steps, fmtFn, colors) {
    const plotH = h - padT - padB;
    ctx.font = '11px "Segoe UI", sans-serif';
    ctx.textAlign = 'right';
    ctx.textBaseline = 'middle';
    for (let i = 0; i <= steps; i++) {
      const frac = i / steps;
      const y = padT + frac * plotH;
      const val = maxV - frac * (maxV - minV);
      ctx.strokeStyle = colors.border;
      ctx.lineWidth = 1;
      ctx.setLineDash([2, 3]);
      ctx.beginPath();
      ctx.moveTo(padL, y);
      ctx.lineTo(w - padR, y);
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.fillStyle = colors.text3;
      ctx.fillText(fmtFn(val), padL - 6, y);
    }
  }

  // 1. Market Intraday Chart (Beijing 10:00 -> next 09:00)
  function renderIntradayChart(canvas, chartData, opts) {
    const colors = themeColors();
    const { ctx, w, h } = setupCanvas(canvas);
    const points = (chartData && chartData.points) || [];
    const win = chartData && chartData.window;
    const base = chartData && chartData.base ? chartData.base : 0;
    const digits = (chartData && chartData.digits) || 2;
    const lineColor = opts.tint || colors.accent;

    const padL = 62, padR = 16, padT = 16, padB = 28;
    const plotW = w - padL - padR;
    const plotH = h - padT - padB;

    if (!points.length || !win || !win.end || win.end <= win.start) {
      ctx.fillStyle = colors.text3;
      ctx.font = '13px "Segoe UI", sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(opts.emptyText || '暂无分时数据 / No intraday data', w / 2, h / 2);
      return;
    }

    const ptTime = (p) => p.Time !== undefined ? p.Time : p.time;
    const ptPrice = (p) => p.Price !== undefined ? p.Price : p.price;

    let minV = Infinity, maxV = -Infinity;
    for (const p of points) {
      const pr = ptPrice(p);
      if (pr < minV) minV = pr;
      if (pr > maxV) maxV = pr;
    }
    if (base > 0) {
      minV = Math.min(minV, base);
      maxV = Math.max(maxV, base);
    }
    if (minV === maxV) {
      const d = Math.max(Math.abs(minV) * 0.005, 0.01);
      minV -= d;
      maxV += d;
    } else {
      const pad = (maxV - minV) * 0.08;
      minV -= pad;
      maxV += pad;
    }

    const xOf = (ts) => padL + ((ts - win.start) / (win.end - win.start)) * plotW;
    const yOf = (v) => padT + ((maxV - v) / (maxV - minV)) * plotH;

    drawGridY(ctx, padL, padR, padT, padB, w, h, minV, maxV, 4, (v) => fmtNum(v, digits), colors);

    // Previous close dashed baseline
    if (base > 0 && base >= minV && base <= maxV) {
      const by = yOf(base);
      ctx.strokeStyle = colors.text3;
      ctx.lineWidth = 1;
      ctx.setLineDash([4, 4]);
      ctx.beginPath();
      ctx.moveTo(padL, by);
      ctx.lineTo(w - padR, by);
      ctx.stroke();
      ctx.setLineDash([]);
    }

    // Segments split by breaks or > 45m gaps
    const breaksSet = new Set(chartData.breaks || []);
    const segments = [];
    let seg = [];
    for (let i = 0; i < points.length; i++) {
      if (i > 0 && (breaksSet.has(i) || ptTime(points[i]) - ptTime(points[i - 1]) > 2700)) {
        if (seg.length) segments.push(seg);
        seg = [];
      }
      seg.push(points[i]);
    }
    if (seg.length) segments.push(seg);

    // Fill area + draw lines
    for (const s of segments) {
      if (s.length === 1) {
        ctx.fillStyle = lineColor;
        ctx.beginPath();
        ctx.arc(xOf(ptTime(s[0])), yOf(ptPrice(s[0])), 3, 0, Math.PI * 2);
        ctx.fill();
        continue;
      }
      const grad = ctx.createLinearGradient(0, padT, 0, h - padB);
      grad.addColorStop(0, lineColor + '33');
      grad.addColorStop(1, lineColor + '03');
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.moveTo(xOf(ptTime(s[0])), h - padB);
      for (const p of s) ctx.lineTo(xOf(ptTime(p)), yOf(ptPrice(p)));
      ctx.lineTo(xOf(ptTime(s[s.length - 1])), h - padB);
      ctx.closePath();
      ctx.fill();

      ctx.strokeStyle = lineColor;
      ctx.lineWidth = 2;
      ctx.beginPath();
      s.forEach((p, idx) => {
        const x = xOf(ptTime(p)), y = yOf(ptPrice(p));
        if (idx === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
      });
      ctx.stroke();
    }

    // X-axis Beijing time ticks
    ctx.fillStyle = colors.text3;
    ctx.font = '11px "Segoe UI", sans-serif';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'top';
    const span = win.end - win.start;
    for (let i = 0; i <= 4; i++) {
      const ts = win.start + (span * i) / 4;
      const d = new Date(ts * 1000);
      const label = d.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'Asia/Shanghai' });
      const x = xOf(ts);
      ctx.fillText(label, Math.min(Math.max(x, padL + 18), w - padR - 18), h - padB + 7);
    }

    // Macro milestone anchors on X axis
    const milestones = (chartData.detail && chartData.detail.milestones) || [];
    for (const m of milestones) {
      if (m.time >= win.start && m.time <= win.end && m.marker) {
        const mx = xOf(m.time);
        ctx.strokeStyle = colors.orange;
        ctx.lineWidth = 1;
        ctx.setLineDash([2, 2]);
        ctx.beginPath();
        ctx.moveTo(mx, padT);
        ctx.lineTo(mx, h - padB);
        ctx.stroke();
        ctx.setLineDash([]);
        ctx.fillStyle = colors.orange;
        ctx.font = '10px "Segoe UI", sans-serif';
        ctx.fillText(m.marker, mx, padT + 2);
      }
    }

    // Crosshair for active/pinned point
    const activeIdx = opts.activeIndex;
    if (activeIdx !== null && activeIdx !== undefined && points[activeIdx]) {
      const pt = points[activeIdx];
      const cx = xOf(ptTime(pt)), cy = yOf(ptPrice(pt));
      ctx.strokeStyle = colors.text2;
      ctx.lineWidth = 1;
      ctx.setLineDash([3, 3]);
      ctx.beginPath();
      ctx.moveTo(cx, padT);
      ctx.lineTo(cx, h - padB);
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.fillStyle = colors.surface;
      ctx.strokeStyle = lineColor;
      ctx.lineWidth = 2.5;
      ctx.beginPath();
      ctx.arc(cx, cy, 4.5, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
    }

    canvas._hitTest = (clientX) => {
      const rect = canvas.getBoundingClientRect();
      const x = clientX - rect.left;
      const frac = Math.min(1, Math.max(0, (x - padL) / plotW));
      const targetTs = win.start + frac * (win.end - win.start);
      let best = -1, bestDist = Infinity;
      for (let i = 0; i < points.length; i++) {
        const d = Math.abs(ptTime(points[i]) - targetTs);
        if (d < bestDist) { bestDist = d; best = i; }
      }
      return best;
    };
  }

  // 2. Portfolio Return Curve (1.1.1 continuous solid line + pending orange dots + crosshair)
  function renderPortfolioCurve(canvas, series, opts) {
    const colors = themeColors();
    const { ctx, w, h } = setupCanvas(canvas);
    const padL = 70, padR = 18, padT = 18, padB = 30;
    const plotW = w - padL - padR;
    const plotH = h - padT - padB;

    if (!series || !series.length) {
      ctx.fillStyle = colors.text3;
      ctx.font = '13px "Segoe UI", sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(opts.emptyText || '暂无收益曲线数据 / No return curve data yet', w / 2, h / 2);
      return;
    }

    const validVals = series.filter((p) => p.value !== null && p.value !== undefined && Number.isFinite(p.value));
    if (!validVals.length) {
      ctx.fillStyle = colors.text3;
      ctx.font = '13px "Segoe UI", sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(opts.emptyText || '所选区间估值待补 / Valuation pending', w / 2, h / 2);
      return;
    }

    let minV = Infinity, maxV = -Infinity;
    for (const p of validVals) {
      if (p.value < minV) minV = p.value;
      if (p.value > maxV) maxV = p.value;
    }
    if (opts.metric !== 'total_assets_cny') {
      minV = Math.min(minV, 0);
      maxV = Math.max(maxV, 0);
    }
    if (minV === maxV) {
      const d = Math.max(Math.abs(minV) * 0.1, opts.metric === 'return_pct' ? 1 : 100);
      minV -= d;
      maxV += d;
    } else {
      const pad = (maxV - minV) * 0.12;
      minV -= pad;
      maxV += pad;
    }

    const xOf = (idx) => series.length === 1 ? padL + plotW * 0.5 : padL + (idx / (series.length - 1)) * plotW;
    const yOf = (v) => padT + ((maxV - v) / (maxV - minV)) * plotH;

    const yFmt = (v) => {
      if (opts.hideAmounts && opts.metric !== 'return_pct') return '****';
      if (opts.metric === 'return_pct') return fmtSigned(v, '%', 2);
      if (Math.abs(v) >= 10000) return (v / 10000).toFixed(1) + '万';
      return fmtNum(v, 0);
    };
    drawGridY(ctx, padL, padR, padT, padB, w, h, minV, maxV, 4, yFmt, colors);

    // Zero line
    if (opts.metric !== 'total_assets_cny' && minV <= 0 && maxV >= 0) {
      const zy = yOf(0);
      ctx.strokeStyle = colors.text3;
      ctx.lineWidth = 1;
      ctx.setLineDash([4, 4]);
      ctx.beginPath();
      ctx.moveTo(padL, zy);
      ctx.lineTo(w - padR, zy);
      ctx.stroke();
      ctx.setLineDash([]);
    }

    const lastValid = validVals[validVals.length - 1];
    let stroke = colors.accent;
    if (opts.metric !== 'total_assets_cny') {
      if (Math.abs(lastValid.value) < 0.005) stroke = colors.text2;
      else stroke = (lastValid.value > 0) === !!opts.upIsRed ? colors.red : colors.green;
    }

    // 1.1.1 rule: solid continuous line from 2nd valid valuation, spanning pending gaps cleanly
    const validIndices = [];
    series.forEach((p, idx) => {
      if (p.value !== null && p.value !== undefined && Number.isFinite(p.value)) validIndices.push(idx);
    });

    if (validIndices.length >= 2) {
      // Soft gradient fill beneath continuous line
      const grad = ctx.createLinearGradient(0, padT, 0, h - padB);
      grad.addColorStop(0, stroke + '2e');
      grad.addColorStop(1, stroke + '03');
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.moveTo(xOf(validIndices[0]), h - padB);
      for (const idx of validIndices) ctx.lineTo(xOf(idx), yOf(series[idx].value));
      ctx.lineTo(xOf(validIndices[validIndices.length - 1]), h - padB);
      ctx.closePath();
      ctx.fill();

      ctx.strokeStyle = stroke;
      ctx.lineWidth = 2.2;
      ctx.beginPath();
      validIndices.forEach((idx, k) => {
        const x = xOf(idx), y = yOf(series[idx].value);
        if (k === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
      });
      ctx.stroke();
    } else if (validIndices.length === 1) {
      const idx = validIndices[0];
      ctx.fillStyle = stroke;
      ctx.beginPath();
      ctx.arc(xOf(idx), yOf(series[idx].value), 5, 0, Math.PI * 2);
      ctx.fill();
    }

    // Pending date orange indicators along baseline & in-progress hollow circle on last point
    series.forEach((p, idx) => {
      if (p.pending) {
        ctx.fillStyle = colors.orange;
        ctx.beginPath();
        ctx.arc(xOf(idx), h - padB - 4, 3.2, 0, Math.PI * 2);
        ctx.fill();
      }
    });
    if (validIndices.length >= 1) {
      const li = validIndices[validIndices.length - 1];
      const lp = series[li];
      if (lp.inProgress) {
        ctx.fillStyle = colors.surface;
        ctx.strokeStyle = stroke;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(xOf(li), yOf(lp.value), 4.2, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
      }
    }

    // X-axis ticks (up to 6 evenly spaced labels)
    ctx.fillStyle = colors.text3;
    ctx.font = '11px "Segoe UI", sans-serif';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'top';
    const tickCount = Math.min(6, series.length);
    for (let t = 0; t < tickCount; t++) {
      const idx = tickCount === 1 ? 0 : Math.round((t * (series.length - 1)) / (tickCount - 1));
      const x = xOf(idx);
      ctx.fillText(series[idx].axisLabel || series[idx].label, Math.min(Math.max(x, padL + 22), w - padR - 22), h - padB + 8);
    }

    // Crosshair
    const activeIdx = opts.activeIndex;
    if (activeIdx !== null && activeIdx !== undefined && series[activeIdx]) {
      const p = series[activeIdx];
      const cx = xOf(activeIdx);
      ctx.strokeStyle = colors.text2;
      ctx.lineWidth = 1;
      ctx.setLineDash([3, 3]);
      ctx.beginPath();
      ctx.moveTo(cx, padT);
      ctx.lineTo(cx, h - padB);
      ctx.stroke();
      ctx.setLineDash([]);
      if (p.value !== null && p.value !== undefined && Number.isFinite(p.value)) {
        const cy = yOf(p.value);
        ctx.fillStyle = colors.surface;
        ctx.strokeStyle = stroke;
        ctx.lineWidth = 2.5;
        ctx.beginPath();
        ctx.arc(cx, cy, 4.8, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
      }
    }

    canvas._hitTest = (clientX) => {
      const rect = canvas.getBoundingClientRect();
      const x = clientX - rect.left;
      if (series.length === 1) return 0;
      const frac = Math.min(1, Math.max(0, (x - padL) / plotW));
      return Math.round(frac * (series.length - 1));
    };
  }

  // 3. Bookkeeping Monthly / Annual Chart (Bars + Net/Cash Line accommodating negative values)
  function renderBookkeepingChart(canvas, points, opts) {
    const colors = themeColors();
    const { ctx, w, h } = setupCanvas(canvas);
    const padL = 68, padR = 18, padT = 18, padB = 30;
    const plotW = w - padL - padR;
    const plotH = h - padT - padB;

    if (!points || !points.length) {
      ctx.fillStyle = colors.text3;
      ctx.font = '13px "Segoe UI", sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(opts.emptyText || '暂无数据 / No data', w / 2, h / 2);
      return;
    }

    const mode = opts.mode || 'flow'; // 'flow' | 'cash'
    const isFuture = (p) => !p.totals;
    const axisLabelOf = (p) => {
      const d = p.date || '';
      if (d.length === 10) return String(Number(d.slice(8, 10)));
      if (d.length === 7) return Number(d.slice(5, 7)) + '月';
      return d;
    };
    let minV = 0, maxV = 0;
    if (mode === 'cash') {
      const vals = points.filter((p) => !isFuture(p) && p.cashFen !== null && p.cashFen !== undefined).map((p) => p.cashFen / 100);
      if (!vals.length) {
        ctx.fillStyle = colors.text3;
        ctx.font = '13px "Segoe UI", sans-serif';
        ctx.textAlign = 'center';
        ctx.fillText(opts.emptyText || '设置期初现金后显示走势 / Set opening cash to view trend', w / 2, h / 2);
        return;
      }
      minV = Math.min(...vals);
      maxV = Math.max(...vals);
    } else {
      for (const p of points) {
        if (isFuture(p)) continue;
        const inc = (p.totals.incomeFen || 0) / 100;
        const exp = (p.totals.expenseFen || 0) / 100;
        const net = (p.totals.netFen || 0) / 100;
        maxV = Math.max(maxV, inc, exp, net);
        minV = Math.min(minV, net, 0);
      }
    }
    if (minV === maxV) {
      minV -= 100;
      maxV += 100;
    } else {
      const pad = (maxV - minV) * 0.12;
      maxV += pad;
      if (minV < 0 || mode === 'cash') minV -= pad;
    }

    const yOf = (v) => padT + ((maxV - v) / (maxV - minV)) * plotH;
    const step = plotW / points.length;
    const xCenter = (i) => padL + step * (i + 0.5);

    const yFmt = (v) => Math.abs(v) >= 10000 ? (v / 10000).toFixed(1) + '万' : fmtNum(v, 0);
    drawGridY(ctx, padL, padR, padT, padB, w, h, minV, maxV, 4, yFmt, colors);

    // Zero baseline
    if (minV <= 0 && maxV >= 0) {
      const zy = yOf(0);
      ctx.strokeStyle = colors.text3;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(padL, zy);
      ctx.lineTo(w - padR, zy);
      ctx.stroke();
    }

    if (mode === 'cash') {
      const valid = [];
      points.forEach((p, idx) => {
        if (!isFuture(p) && p.cashFen !== null && p.cashFen !== undefined) valid.push({ idx, val: p.cashFen / 100 });
      });
      if (valid.length >= 2) {
        ctx.strokeStyle = colors.accent;
        ctx.lineWidth = 2.2;
        ctx.beginPath();
        valid.forEach((pt, k) => {
          const x = xCenter(pt.idx), y = yOf(pt.val);
          if (k === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
        });
        ctx.stroke();
      }
      for (const pt of valid) {
        ctx.fillStyle = colors.accent;
        ctx.beginPath();
        ctx.arc(xCenter(pt.idx), yOf(pt.val), 3.2, 0, Math.PI * 2);
        ctx.fill();
      }
    } else {
      const barW = Math.max(2, Math.min(14, step * 0.34));
      const zy = yOf(0);
      points.forEach((p, i) => {
        if (isFuture(p)) return;
        const cx = xCenter(i);
        const inc = (p.totals.incomeFen || 0) / 100;
        const exp = (p.totals.expenseFen || 0) / 100;
        if (inc > 0) {
          const y = yOf(inc);
          ctx.fillStyle = colors.teal;
          ctx.fillRect(cx - barW - 1, y, barW, Math.max(1.5, zy - y));
        }
        if (exp > 0) {
          const y = yOf(exp);
          ctx.fillStyle = colors.orange;
          ctx.fillRect(cx + 1, y, barW, Math.max(1.5, zy - y));
        }
      });
      // Net cashflow line (supports negative values!)
      const active = points.map((p, idx) => ({ p, idx })).filter((x) => !isFuture(x.p));
      if (active.length >= 2) {
        ctx.strokeStyle = colors.accent;
        ctx.lineWidth = 2;
        ctx.beginPath();
        active.forEach(({ p, idx }, k) => {
          const x = xCenter(idx), y = yOf((p.totals.netFen || 0) / 100);
          if (k === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
        });
        ctx.stroke();
      }
    }

    // X-axis labels
    ctx.fillStyle = colors.text3;
    ctx.font = '11px "Segoe UI", sans-serif';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'top';
    const labelStride = points.length > 15 ? 5 : 1;
    points.forEach((p, i) => {
      if (i % labelStride === 0 || i === points.length - 1) {
        ctx.fillText(axisLabelOf(p), xCenter(i), h - padB + 8);
      }
    });

    // Crosshair
    if (opts.activeIndex !== null && opts.activeIndex !== undefined && points[opts.activeIndex]) {
      const cx = xCenter(opts.activeIndex);
      ctx.strokeStyle = colors.text2;
      ctx.lineWidth = 1;
      ctx.setLineDash([3, 3]);
      ctx.beginPath();
      ctx.moveTo(cx, padT);
      ctx.lineTo(cx, h - padB);
      ctx.stroke();
      ctx.setLineDash([]);
    }

    canvas._hitTest = (clientX) => {
      const rect = canvas.getBoundingClientRect();
      const x = clientX - rect.left;
      const idx = Math.floor((x - padL) / step);
      return Math.min(points.length - 1, Math.max(0, idx));
    };
  }

  window.SamuelCharts = {
    renderIntradayChart,
    renderPortfolioCurve,
    renderBookkeepingChart,
  };
})();
