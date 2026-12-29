// Samuel Finance Workbench: My Portfolio, Return Curve (1.1.1), Sheets & Portfolio AI (1.1.2)
(function () {
  const A = () => window.SamuelApp;
  let lastRenderSig = '';
  let searchTimer = null;

  function portfolioSignature(snap, S, app) {
    if (!snap) return 'null';
    const lastToday = snap.performance && snap.performance.today && snap.performance.today.length
      ? snap.performance.today[snap.performance.today.length - 1]
      : null;
    return JSON.stringify({
      rev: snap.revision,
      isEmpty: snap.isEmpty,
      loadError: snap.loadError,
      historyError: snap.historyError,
      fxRate: snap.fx ? (snap.fx.rateText || snap.fx.rate) : null,
      summary: snap.summary,
      positions: snap.positions,
      cashRows: snap.cashRows,
      perfTodayLen: snap.performance && snap.performance.today ? snap.performance.today.length : 0,
      perfTodayClosing: lastToday ? lastToday.closingAssetsCny : null,
      perfTodayPnl: lastToday ? lastToday.periodPnlCny : null,
      perfDailyLen: snap.performance && snap.performance.daily ? snap.performance.daily.length : 0,
      lang: S.frame ? S.frame.language : '',
      theme: app.resolvedTheme(),
      upIsRed: app.upIsRed(),
      hideAmounts: S.hideAmounts,
      portAccount: S.portAccount,
      portSearch: S.portSearch,
      curveInterval: S.curveInterval,
      curveMetric: S.curveMetric,
      curveScope: S.curveScope,
    });
  }

  function filterPositions(snap, S) {
    return (snap.positions || []).filter((p) => {
      if (S.portAccount && p.account !== S.portAccount) return false;
      if (S.portSearch) {
        const q = S.portSearch.toLowerCase();
        const hay = `${p.name} ${p.code} ${p.symbol} ${p.account} ${p.benchmarkSymbol || ''}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }

  function renderHoldingsRowsHTML(positions, app) {
    const { esc, tr, fmtAmt, fmtPct, pVal, pnlClass, icon } = app;
    if (!positions.length) {
      return `<tr><td colspan="10" class="muted" style="text-align:center;padding:18px 10px">${tr('没有匹配的持仓记录', 'No matching holdings')}</td></tr>`;
    }
    return positions.map((p) => `
      <tr>
        <td>
          <div style="font-weight:600">${esc(p.name)} <span class="subtle">${esc(p.code || p.symbol || '')}</span></div>
          <div class="subtle">${esc(p.account)} · ${esc(p.market)} ${p.benchmarkSymbol ? `· <span class="accent-color">24×5 → ${esc(p.benchmarkSymbol)}</span>` : ''}</div>
        </td>
        <td><span class="badge ${p.valuationMode === 'benchmark' ? 'badge-purple' : p.valuationMode === 'snapshot' ? 'badge-orange' : 'badge-accent'}">${esc(p.valuationLabel || p.valuationMode)}</span></td>
        <td class="r">${p.sharesKnown ? pVal(esc(p.sharesText)) : '<span class="orange-color">' + tr('待补', 'Pending') + '</span>'}</td>
        <td class="r">
          <div>${esc(p.latestPriceText || '—')}</div>
          <div class="subtle ${pnlClass(p.quoteChangePct)}">${fmtPct(p.quoteChangePct, true)}</div>
        </td>
        <td class="r"><strong>${pVal(fmtAmt(p.marketValueCny))}</strong></td>
        <td class="r">${pVal(fmtAmt(p.costCny))}</td>
        <td class="r ${pnlClass(p.unrealizedCny)}">
          <div><strong>${pVal(fmtAmt(p.unrealizedCny, true))}</strong></div>
          <div class="subtle ${pnlClass(p.unrealizedPct)}">${fmtPct(p.unrealizedPct, true)}</div>
        </td>
        <td class="r ${pnlClass(p.dailyUnrealizedCny)}">${pVal(fmtAmt(p.dailyUnrealizedCny, true))}</td>
        <td class="r">${p.weightPct !== undefined && p.weightPct !== null ? p.weightPct.toFixed(1) + '%' : '—'}</td>
        <td class="r">
          <div class="actions-cell">
            <button type="button" class="btn btn-xs" data-act="supp" data-id="${esc(p.id)}">${tr('补录/基准', 'Edit/Track')}</button>
            ${p.canSplit ? `<button type="button" class="btn btn-xs" data-act="split" data-id="${esc(p.id)}">${tr('拆分', 'Split')}</button>` : ''}
            <button type="button" class="btn btn-xs" data-act="trade" data-id="${esc(p.id)}">${tr('交易', 'Trade')}</button>
            <button type="button" class="btn btn-xs btn-danger" data-act="del" data-id="${esc(p.id)}" aria-label="${esc(tr('删除持仓 ', 'Delete holding ') + p.name)}">${icon('close', 'icon-sm')}</button>
          </div>
        </td>
      </tr>
    `).join('');
  }

  function bindHoldingsRowActions(scopeEl, snap) {
    if (!scopeEl) return;
    scopeEl.querySelectorAll('[data-act]').forEach((b) => {
      const pos = (snap.positions || []).find((x) => x.id === b.dataset.id);
      if (!pos) return;
      b.onclick = () => {
        const act = b.dataset.act;
        if (act === 'supp') openSupplementModal(pos);
        else if (act === 'split') openSplitModal(pos);
        else if (act === 'trade') openTransactionModal({ account: pos.account, market: pos.market, code: pos.code, name: pos.name, type: 'buy' });
        else if (act === 'del') openDeletePositionModal(pos, snap);
      };
    });
  }

  function patchHoldingsTable(snap) {
    const app = A();
    const { state: S } = app;
    const tbody = document.getElementById('port-holdings-tbody');
    const countEl = document.getElementById('port-holdings-count');
    if (!tbody || !snap) return false;
    const positions = filterPositions(snap, S);
    if (countEl) countEl.textContent = String(positions.length);
    tbody.innerHTML = renderHoldingsRowsHTML(positions, app);
    bindHoldingsRowActions(tbody, snap);
    lastRenderSig = portfolioSignature(snap, S, app);
    return true;
  }

  function onFrame() {
    const app = A();
    const { state: S, tr } = app;
    const container = document.getElementById('view-container');
    const snap = S.frame && S.frame.portfolio;
    const valEl = document.getElementById('port-valued-at');
    if (valEl && snap) {
      const nextValText = `${tr('估值时点', 'Valued')} ${snap.valuedAt || ''}`;
      if (valEl.textContent !== nextValText) valEl.textContent = nextValText;
    }
    const sig = portfolioSignature(snap, S, app);
    if (container && container.querySelector('#port-page-root') && sig === lastRenderSig) {
      return;
    }
    const prevScroll = container ? container.scrollTop : 0;
    const activeEl = document.activeElement;
    const searchFocused = activeEl && activeEl.id === 'port-search';
    const selStart = searchFocused ? activeEl.selectionStart : null;
    const selEnd = searchFocused ? activeEl.selectionEnd : null;
    render(container);
    if (container) container.scrollTop = prevScroll;
    if (searchFocused) {
      const nextSearch = document.getElementById('port-search');
      if (nextSearch) {
        nextSearch.focus();
        if (selStart !== null && selEnd !== null) {
          try { nextSearch.setSelectionRange(selStart, selEnd); } catch (_) {}
        }
      }
    }
  }

  function buildCurveSeries(perf, interval, metric, scope) {
    if (!perf) return [];
    const pickDailyVal = (pt, winPt) => {
      if (metric === 'total_assets_cny') return pt.closingAssetsCny;
      if (interval === 'today') {
        return metric === 'return_pct' ? pt.periodReturnPct : pt.periodPnlCny;
      }
      if (scope === 'account') {
        return metric === 'return_pct' ? pt.accountReturnPct : pt.accountPnlCny;
      }
      if (scope === 'cumulative') {
        return metric === 'return_pct' ? pt.cumReturnPct : pt.cumPnlCny;
      }
      if (winPt) {
        return metric === 'return_pct' ? winPt.returnPct : winPt.pnlCny;
      }
      return metric === 'return_pct' ? pt.cumReturnPct : pt.cumPnlCny;
    };

    if (interval === 'today') {
      const list = perf.today || [];
      return list.map((pt) => ({
        point: pt,
        label: pt.label || pt.key,
        axisLabel: (pt.valuedAt && pt.valuedAt.length >= 16) ? pt.valuedAt.slice(11, 16) : (pt.label || ''),
        value: pickDailyVal(pt, null),
        pnlCny: pt.periodPnlCny,
        returnPct: pt.periodReturnPct,
        openingCny: pt.openingAssetsCny,
        closingCny: pt.closingAssetsCny,
        netFlowCny: pt.externalInflowCny,
        pending: pt.quality === 'pending' || pt.valuationQuality === 'pending',
        inProgress: !!pt.inProgress,
      }));
    }

    const winMap = perf.windows || {};
    const win = (scope === 'period' && interval !== 'all') ? winMap[interval] : null;
    let daily = perf.daily || [];
    if (win && win.requestedStartDate) {
      daily = daily.filter((d) => d.key >= win.requestedStartDate);
    }
    return daily.map((pt) => {
      const wp = win && win.points ? win.points[pt.key] : null;
      const val = pickDailyVal(pt, wp);
      const pnl = scope === 'account' ? pt.accountPnlCny : (wp ? wp.pnlCny : pt.cumPnlCny);
      const pct = scope === 'account' ? pt.accountReturnPct : (wp ? wp.returnPct : pt.cumReturnPct);
      const openCny = scope === 'account' ? pt.netInvestedCny : (win ? win.openingAssetsCny : pt.cumOpeningAssetsCny);
      const flowCny = wp ? wp.netFlowCny : pt.cumInflowCny;
      return {
        point: pt,
        label: pt.key,
        axisLabel: pt.key.slice(5),
        value: val,
        pnlCny: pnl,
        returnPct: pct,
        openingCny: openCny,
        closingCny: pt.closingAssetsCny,
        netFlowCny: flowCny,
        pending: pt.quality === 'pending' || pt.valuationQuality === 'pending' || !!pt.hasGap,
        inProgress: !!pt.inProgress,
      };
    });
  }

  function render(container) {
    const app = A();
    const { state: S, esc, tr, fmtAmt, fmtPct, pVal, pnlClass, icon } = app;
    const snap = S.frame && S.frame.portfolio;
    lastRenderSig = portfolioSignature(snap, S, app);
    if (!snap) {
      container.innerHTML = `<div class="loading-center">${tr('正在读取持仓账本…', 'Loading portfolio ledger…')}</div>`;
      return;
    }

    const sum = snap.summary || {};
    const accounts = snap.accounts || [];
    const positions = filterPositions(snap, S);
    const cashRows = (snap.cashRows || []).filter((c) => !S.portAccount || c.account === S.portAccount);

    // Reconcile today's account return with today's intraday end point (1.6.6 + 1.1.1)
    let todayAccPnl = null, todayAccPct = null;
    if (snap.performance && snap.performance.today && snap.performance.today.length) {
      const lastToday = [...snap.performance.today].reverse().find((p) => p.periodPnlCny !== undefined && p.periodPnlCny !== null);
      if (lastToday) {
        todayAccPnl = lastToday.periodPnlCny;
        todayAccPct = lastToday.periodReturnPct;
      }
    }

    container.innerHTML = `
      <div class="page-header" id="port-page-root">
        <div class="page-title-wrap">
          <h1 class="page-title">${tr('我的持仓', 'My Portfolio')}</h1>
          <span class="badge">#${snap.revision}</span>
          <span class="subtle num" id="port-valued-at">${tr('估值时点', 'Valued')} ${esc(snap.valuedAt || '')}</span>
          ${snap.fx ? `<span class="badge badge-accent num">USD/CNY ${esc(snap.fx.rateText || fmtAmt(snap.fx.rate))}</span>` : ''}
        </div>
        <div class="toolbar">
          <button type="button" class="btn btn-primary btn-sm" id="btn-port-ai">${icon('sparkles', 'icon-sm')} ${tr('AI 总结', 'AI Summary')}</button>
          <button type="button" class="btn btn-sm" id="btn-port-trade">${icon('plus', 'icon-sm')} ${tr('添加持仓 / 记交易', 'Add / Trade')}</button>
          <button type="button" class="btn btn-sm" id="btn-port-ledger">${icon('list', 'icon-sm')} ${tr('资金流水', 'Transactions')}</button>
          <button type="button" class="btn btn-sm" id="btn-port-opening">${icon('upload', 'icon-sm')} ${tr('期初 / 导入', 'Opening / Import')}</button>
          <button type="button" class="btn btn-sm" id="btn-port-export">${icon('table', 'icon-sm')} ${tr('导出 Excel', 'Export Excel')}</button>
          <button type="button" class="btn btn-sm" id="btn-port-privacy" aria-pressed="${S.hideAmounts}" title="${tr('切换隐私金额隐藏', 'Toggle amount privacy')}">${S.hideAmounts ? icon('eyeOff', 'icon-sm') + ' ' + tr('已隐藏', 'Hidden') : icon('eye', 'icon-sm') + ' ' + tr('隐藏金额', 'Hide')}</button>
          <button type="button" class="btn btn-sm" id="btn-port-book">${icon('book', 'icon-sm')} ${tr('记账', 'Bookkeeping')}</button>
          <button type="button" class="btn btn-sm btn-icon" id="btn-port-refresh" title="${tr('刷新持仓与汇率', 'Refresh portfolio & FX')}" aria-label="${tr('刷新持仓与汇率', 'Refresh portfolio & FX')}">${icon('refresh', 'icon-sm')}</button>
        </div>
      </div>

      ${snap.loadError ? `
        <div class="banner banner-err" role="alert">
          <span>${esc(snap.loadError)}</span>
          <button type="button" class="btn btn-xs btn-danger" id="btn-reset-corrupt">${tr('备份原件并重置账本', 'Backup & Reset')}</button>
        </div>` : ''}
      ${snap.historyError ? `
        <div class="banner banner-warn" role="status">
          <span>${esc(snap.historyError)}</span>
          <button type="button" class="btn btn-xs" id="btn-reset-history">${tr('备份并重置收益历史', 'Reset History')}</button>
        </div>` : ''}

      <div class="summary-grid">
        <button type="button" class="stat-card stat-card-btn clickable" id="card-net-invested">
          <div class="stat-label"><span>${tr('总投入资产 (累计净投入)', 'Net Invested')}</span><span class="subtle" aria-hidden="true">${icon('edit', 'icon-sm')}</span></div>
          <div class="stat-value">${sum.netInvestedKnown ? pVal('¥' + fmtAmt(sum.netInvestedCny)) : tr('待补录', 'Not set')}</div>
          <div class="stat-sub">${esc(sum.netInvestedStatus || tr('点击校正期初净投入', 'Click to edit'))}</div>
        </button>
        <div class="stat-card highlight">
          <div class="stat-label"><span>${tr('当前总资产', 'Total Assets')}</span></div>
          <div class="stat-value">${pVal('¥' + fmtAmt(sum.totalAssetsCny ?? sum.valuedTotalAssetsCny))}</div>
          <div class="stat-sub">${tr('持仓', 'Holdings')} ${pVal('¥' + fmtAmt(sum.positionsMvCny ?? sum.valuedPositionsMvCny))}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('可用现金', 'Cash')}</span></div>
          <div class="stat-value">${pVal('¥' + fmtAmt(sum.cashTotalCny ?? sum.valuedCashTotalCny))}</div>
          <div class="stat-sub">${accounts.length} ${tr('个账户折算人民币', 'accounts in CNY')}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('当前持仓盈亏', 'Unrealized P&L')}</span></div>
          <div class="stat-value ${pnlClass(sum.unrealizedPnlCny)}">${pVal(fmtAmt(sum.unrealizedPnlCny, true))}</div>
          <div class="stat-sub ${pnlClass(sum.unrealizedReturnPct)}">${fmtPct(sum.unrealizedReturnPct, true)} · ${tr('成本', 'Cost')} ${pVal('¥' + fmtAmt(sum.positionsCostCny ?? sum.valuedPositionsCostCny))}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('清仓盈亏', 'Closed / Realized')}</span></div>
          <div class="stat-value ${pnlClass(sum.closedLossCny !== undefined && sum.closedLossCny !== null ? -sum.closedLossCny : null)}">${sum.closedLossPending ? tr('待补', 'Pending') : pVal(fmtAmt(sum.closedLossCny !== undefined && sum.closedLossCny !== null ? -sum.closedLossCny : null, true))}</div>
          <div class="stat-sub">${tr('已实现/清仓部分核对', 'Realized & closed positions')}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('总盈亏', 'Total P&L')}</span><span class="badge">${tr('按净投入计算', 'Net-invested')}</span></div>
          <div class="stat-value ${pnlClass(sum.totalLossCny !== undefined && sum.totalLossCny !== null ? -sum.totalLossCny : null)}">${sum.totalLossPending ? tr('待补', 'Pending') : pVal(fmtAmt(sum.totalLossCny !== undefined && sum.totalLossCny !== null ? -sum.totalLossCny : null, true))}</div>
          <div class="stat-sub ${pnlClass(sum.totalReturnPct)}">${fmtPct(sum.totalReturnPct, true)}</div>
        </div>
      </div>

      ${snap.isEmpty ? `
        <div class="card" style="text-align:center;padding:34px 20px">
          <h2 style="margin-top:0;font-size:1.0625rem">${tr('欢迎使用我的持仓账本', 'Welcome to My Portfolio')}</h2>
          <p class="muted">${tr('支持多账户高精度十进制核算、美股/A股实时折算人民币、场外基金 24×5 基准跟踪、时间加权收益曲线与一键导出 Excel。', 'High-precision multi-account ledger with live US/CN valuation, 24×5 OTC benchmark tracking, TWR return curve, and Excel export.')}</p>
          <div class="row-gap" style="justify-content:center;margin-top:14px">
            <button type="button" class="btn btn-primary" id="btn-empty-opening">${tr('录入期初持仓 / 现金', 'Add Opening Position / Cash')}</button>
            <button type="button" class="btn" id="btn-empty-import">${tr('导入 JSON 快照', 'Import JSON Snapshot')}</button>
          </div>
        </div>
      ` : `
        ${renderReturnCurveCardHTML(snap)}

        ${accounts.length >= 2 ? `
          <div class="card" style="padding:10px 14px">
            <div class="row-gap">
              <strong style="font-size:0.8125rem">${tr('账户分布', 'Accounts')}:</strong>
              <button type="button" class="btn btn-xs ${S.portAccount === '' ? 'btn-primary' : ''}" aria-pressed="${S.portAccount === ''}" data-acc="">${tr('全部', 'All')}</button>
              ${accounts.map((a) => `
                <button type="button" class="btn btn-xs ${S.portAccount === a.account ? 'btn-primary' : ''}" aria-pressed="${S.portAccount === a.account}" data-acc="${esc(a.account)}">
                  ${esc(a.account)} · ${pVal('¥' + fmtAmt(a.totalAssetsCny ?? a.valuedTotalAssetsCny))} (${a.weightPct ? a.weightPct.toFixed(1) + '%' : '—'})
                </button>
              `).join('')}
            </div>
          </div>
        ` : ''}

        <div class="card">
          <div class="card-header">
            <div class="row-gap">
              <h2 class="card-title">${tr('持仓明细', 'Holdings')} (<span id="port-holdings-count">${positions.length}</span>)</h2>
              <input type="text" id="port-search" class="search-input" aria-label="${tr('搜索持仓标的、代码、账户或基准', 'Filter holdings')}" placeholder="${tr('搜索标的/代码/账户/基准…', 'Filter holdings…')}" value="${esc(S.portSearch)}">
            </div>
            <div class="row-gap">
              <span class="num" style="font-size:0.8125rem">
                ${tr('今日账户收益', "Today's Account Return")}:
                <strong class="${pnlClass(todayAccPnl)}">${pVal(fmtAmt(todayAccPnl, true))} (${fmtPct(todayAccPct, true)})</strong>
              </span>
              <button type="button" class="btn btn-xs" id="btn-view-today-curve">${tr('查看今日分时', 'View Today Intraday')}</button>
            </div>
          </div>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>${tr('账户 / 标的', 'Account / Asset')}</th>
                  <th>${tr('模式', 'Mode')}</th>
                  <th class="r">${tr('份额', 'Shares')}</th>
                  <th class="r">${tr('最新价', 'Price')}</th>
                  <th class="r">${tr('市值 (CNY)', 'Value (CNY)')}</th>
                  <th class="r">${tr('成本 (CNY)', 'Cost (CNY)')}</th>
                  <th class="r">${tr('持仓盈亏', 'Unrealized')}</th>
                  <th class="r">${tr('按行情浮盈亏', 'Market Move')}</th>
                  <th class="r">${tr('占比', 'Wt')}</th>
                  <th class="r">${tr('操作', 'Actions')}</th>
                </tr>
              </thead>
              <tbody id="port-holdings-tbody">
                ${renderHoldingsRowsHTML(positions, app)}
              </tbody>
            </table>
          </div>
        </div>

        <div class="card">
          <div class="card-header"><h2 class="card-title">${tr('账户现金明细', 'Cash Balances')}</h2></div>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>${tr('账户', 'Account')}</th>
                  <th>${tr('币种', 'Currency')}</th>
                  <th class="r">${tr('原币余额', 'Balance')}</th>
                  <th class="r">${tr('折算人民币', 'CNY Equivalent')}</th>
                  <th class="r">${tr('占比', 'Weight')}</th>
                </tr>
              </thead>
              <tbody>
                ${cashRows.map((c) => `
                  <tr>
                    <td><strong>${esc(c.account)}</strong> <span class="subtle">${esc(c.name || '')}</span></td>
                    <td><span class="badge">${esc(c.currency)}</span></td>
                    <td class="r">${pVal(fmtAmt(c.balanceOrig))}</td>
                    <td class="r">${pVal('¥' + fmtAmt(c.balanceCny))}</td>
                    <td class="r">${c.weightPct !== undefined && c.weightPct !== null ? c.weightPct.toFixed(1) + '%' : '—'}</td>
                  </tr>
                `).join('')}
              </tbody>
            </table>
          </div>
        </div>
      `}
    `;

    // Bind top actions
    document.getElementById('btn-port-ai').onclick = openAISummaryModal;
    document.getElementById('btn-port-trade').onclick = () => openTransactionModal({});
    document.getElementById('btn-port-ledger').onclick = openLedgerModal;
    document.getElementById('btn-port-opening').onclick = openOpeningOrImportModal;
    document.getElementById('btn-port-export').onclick = exportPortfolioExcel;
    document.getElementById('btn-port-privacy').onclick = () => {
      S.hideAmounts = !S.hideAmounts;
      localStorage.setItem('samuel_hide_amounts', S.hideAmounts ? '1' : '0');
      render(container);
    };
    document.getElementById('btn-port-book').onclick = () => app.setView('bookkeeping');
    document.getElementById('btn-port-refresh').onclick = () => {
      app.api('/api/portfolio/refresh', { body: {} }).then((r) => {
        if (r.snapshot) S.frame.portfolio = r.snapshot;
        render(container);
        app.toast(tr('已刷新持仓与汇率', 'Portfolio refreshed'), 'ok');
      }).catch((e) => app.toast(e.message, 'err'));
    };
    document.getElementById('card-net-invested').onclick = () => openNetInvestedModal(sum);

    const rcBtn = document.getElementById('btn-reset-corrupt');
    if (rcBtn) rcBtn.onclick = async () => {
      const ok = await app.confirmModal({
        title: tr('备份并重置持仓账本', 'Backup & Reset Portfolio Ledger'),
        message: tr('将备份损坏原件并创建空账本，确认继续？', 'Backup corrupt file and create a new empty ledger?'),
        confirmText: tr('备份并重置', 'Backup & Reset'),
        danger: true,
      });
      if (!ok) return;
      app.api('/api/portfolio/reset-corrupt', { body: {} }).then((r) => {
        S.frame.portfolio = r.snapshot; render(container); app.toast(tr('已备份并重置', 'Backed up & reset'), 'ok');
      }).catch((e) => app.toast(e.message, 'err'));
    };
    const rhBtn = document.getElementById('btn-reset-history');
    if (rhBtn) rhBtn.onclick = async () => {
      const ok = await app.confirmModal({
        title: tr('备份并重置收益历史', 'Backup & Reset Return History'),
        message: tr('将备份损坏收益历史并重置，确认继续？', 'Backup corrupt history and reset?'),
        confirmText: tr('备份并重置', 'Backup & Reset'),
        danger: true,
      });
      if (!ok) return;
      app.api('/api/portfolio/reset-corrupt-history', { body: {} }).then((r) => {
        S.frame.portfolio = r.snapshot; render(container); app.toast(tr('已重置历史', 'History reset'), 'ok');
      }).catch((e) => app.toast(e.message, 'err'));
    };

    if (snap.isEmpty) {
      document.getElementById('btn-empty-opening').onclick = () => openOpeningModal();
      document.getElementById('btn-empty-import').onclick = () => openImportModal();
      return;
    }

    // Bind return curve controls & canvas
    bindReturnCurve(container, snap);

    container.querySelectorAll('[data-acc]').forEach((b) => {
      b.onclick = () => { S.portAccount = b.dataset.acc; render(container); };
    });
    const searchEl = document.getElementById('port-search');
    if (searchEl) {
      searchEl.oninput = (e) => {
        S.portSearch = e.target.value;
        clearTimeout(searchTimer);
        searchTimer = setTimeout(() => {
          const latestSnap = S.frame && S.frame.portfolio;
          if (!patchHoldingsTable(latestSnap)) render(container);
        }, 180);
      };
    }
    const todayBtn = document.getElementById('btn-view-today-curve');
    if (todayBtn) {
      todayBtn.onclick = () => {
        S.curveInterval = 'today';
        S.curvePinned = null;
        S.curveHover = null;
        render(container);
        app.scrollIntoViewSafe(document.getElementById('curve-card'));
      };
    }

    bindHoldingsRowActions(document.getElementById('port-holdings-tbody'), snap);
  }

  function renderReturnCurveCardHTML(snap) {
    const { state: S, tr, icon } = A();
    const perf = snap.performance;
    const intervals = [
      ['today', tr('分时(今日)', 'Today')],
      ['w1', tr('近1周', '1W')],
      ['m1', tr('近1月', '1M')],
      ['m3', tr('近3月', '3M')],
      ['ytd', tr('今年来', 'YTD')],
      ['all', tr('全部', 'All')],
    ];
    const metrics = [
      ['return_pct', tr('收益率', 'Return %')],
      ['pnl_cny', tr('收益额', 'Return ¥')],
      ['total_assets_cny', tr('总资产', 'Assets')],
    ];
    const scopeLabel = S.curveScope === 'account' ? tr('账户累计', 'Account Cum.') : (S.curveScope === 'cumulative' ? tr('建档以来 (TWR)', 'Inception TWR') : tr('区间时间加权 (TWR)', 'Interval TWR'));
    return `
      <div class="card" id="curve-card">
        <div class="card-header">
          <div class="row-gap">
            <h2 class="card-title">${tr('持仓收益曲线', 'Portfolio Return Curve')}</h2>
            <span class="badge badge-accent">${scopeLabel}</span>
            <button type="button" class="btn btn-xs" id="btn-curve-info" title="${tr('口径切换与周/月明细', 'Scope & Weekly/Monthly drilldown')}">${icon('info', 'icon-sm')} ${tr('口径与明细', 'Scope & Details')}</button>
          </div>
          <div class="toolbar">
            <div class="segmented" id="curve-metric-seg" role="group" aria-label="${tr('收益指标', 'Curve Metric')}">
              ${metrics.map(([k, l]) => `<button type="button" class="seg-btn ${S.curveMetric === k ? 'active' : ''}" aria-pressed="${S.curveMetric === k}" data-m="${k}">${l}</button>`).join('')}
            </div>
            <div class="segmented" id="curve-interval-seg" role="group" aria-label="${tr('时间区间', 'Curve Interval')}">
              ${intervals.map(([k, l]) => `<button type="button" class="seg-btn ${S.curveInterval === k ? 'active' : ''}" aria-pressed="${S.curveInterval === k}" data-i="${k}">${l}</button>`).join('')}
            </div>
          </div>
        </div>
        <div class="chart-readout" id="curve-readout">
          <span>${perf ? tr('悬停、拖动或使用 ←/→ 方向键查数 · 单击固定', 'Hover, drag or use ←/→ keys · Click to pin') : tr('正在生成收益曲线…', 'Loading curve…')}</span>
        </div>
        <div class="chart-box tall" tabindex="0" id="curve-box" aria-label="${tr('持仓收益曲线图，使用左右方向键巡检数据点', 'Portfolio return curve chart, use left and right arrow keys to inspect points')}"><canvas id="portfolio-curve-canvas"></canvas></div>
      </div>
    `;
  }

  function bindReturnCurve(container, snap) {
    const app = A();
    const { state: S, esc, tr, fmtAmt, fmtPct, pVal, pnlClass } = app;
    const perf = snap.performance;
    const series = buildCurveSeries(perf, S.curveInterval, S.curveMetric, S.curveScope);
    S.curveSeriesCache = series;

    container.querySelectorAll('#curve-metric-seg .seg-btn').forEach((b) => {
      b.onclick = () => { S.curveMetric = b.dataset.m; render(container); };
    });
    container.querySelectorAll('#curve-interval-seg .seg-btn').forEach((b) => {
      b.onclick = () => { S.curveInterval = b.dataset.i; S.curvePinned = null; S.curveHover = null; render(container); };
    });
    document.getElementById('btn-curve-info').onclick = () => openCurveInfoModal(perf, container);

    const canvas = document.getElementById('portfolio-curve-canvas');
    const box = document.getElementById('curve-box');
    const draw = () => {
      const idx = S.curveHover !== null ? S.curveHover : S.curvePinned;
      const shownIdx = idx !== null && series[idx] ? idx : (series.length ? series.length - 1 : -1);
      const item = shownIdx >= 0 ? series[shownIdx] : null;
      const readout = document.getElementById('curve-readout');
      let ariaSummary = tr('持仓收益曲线图', 'Portfolio return curve chart');
      if (readout && item) {
        const pt = item.point;
        const ts = pt.valuedAt || item.label;
        ariaSummary = `${ts} ${tr('收益率', 'Return')} ${fmtPct(item.returnPct, true)} ${tr('收益额', 'P&L')} ${pVal('¥' + fmtAmt(item.pnlCny, true))}`;
        readout.innerHTML = `
          <span>
            <strong>${esc(ts)}</strong>
            ${item.pending ? `<span class="badge badge-orange">${tr('待补', 'Pending')}</span>` : ''}
            ${pt.isCarryForward ? `<span class="badge">${tr('休市沿用', 'Market Closed')}</span>` : ''}
            · ${tr('收益率', 'Return')}: <strong class="${pnlClass(item.returnPct)}">${fmtPct(item.returnPct, true)}</strong>
            · ${tr('收益额', 'P&L')}: <strong class="${pnlClass(item.pnlCny)}">${pVal('¥' + fmtAmt(item.pnlCny, true))}</strong>
          </span>
          <span class="subtle">
            ${tr('期初', 'Open')} ${pVal('¥' + fmtAmt(item.openingCny))} ·
            ${tr('期末', 'End')} ${pVal('¥' + fmtAmt(item.closingCny))} ·
            ${tr('净入金', 'Flow')} ${pVal('¥' + fmtAmt(item.netFlowCny, true))}
          </span>
        `;
      }
      window.SamuelCharts.renderPortfolioCurve(canvas, series, {
        metric: S.curveMetric,
        upIsRed: app.upIsRed(),
        hideAmounts: S.hideAmounts,
        activeIndex: idx,
        ariaLabel: ariaSummary,
        emptyText: tr('暂无可核实的历史估值点', 'No verified valuation points yet'),
      });
    };
    draw();

    window.SamuelCharts.bindChartInteraction(canvas, box, {
      getHover: () => S.curveHover,
      setHover: (v) => { S.curveHover = v; },
      getPinned: () => S.curvePinned,
      setPinned: (v) => { S.curvePinned = v; },
      getCount: () => series.length,
      onDraw: draw,
    });
  }

  function openCurveInfoModal(perf, container) {
    const app = A();
    const { state: S, esc, tr, fmtAmt, fmtPct, pVal, pnlClass } = app;
    const weekly = (perf && perf.weekly) || [];
    const monthly = (perf && perf.monthly) || [];
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('收益曲线口径与自然周 / 自然月明细', 'Return Curve Scope & Weekly / Monthly Details')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-field" style="margin-bottom:12px">
          <label id="lbl-scope-seg">${tr('收益率核算口径', 'Return Calculation Basis')}</label>
          <div class="segmented" id="scope-seg" role="group" aria-labelledby="lbl-scope-seg">
            <button type="button" class="seg-btn ${S.curveScope === 'period' ? 'active' : ''}" aria-pressed="${S.curveScope === 'period'}" data-s="period">${tr('所选区间 TWR', 'Interval TWR')}</button>
            <button type="button" class="seg-btn ${S.curveScope === 'cumulative' ? 'active' : ''}" aria-pressed="${S.curveScope === 'cumulative'}" data-s="cumulative">${tr('建档以来 TWR', 'Inception TWR')}</button>
            <button type="button" class="seg-btn ${S.curveScope === 'account' ? 'active' : ''}" aria-pressed="${S.curveScope === 'account'}" data-s="account">${tr('账户累计 (同总盈亏卡)', 'Account Cumulative')}</button>
          </div>
          <p class="subtle" style="margin:6px 0 0">${tr('时间加权收益率 (TWR) 在外部出入金时点分段复合，剔除出入金规模干扰；缺少时点估值时回退 Modified Dietz 并标注估算。休市无流水沿用上一有效估值并标注「休市沿用」。账户累计与顶部「总盈亏」卡片使用同一估值与累计净投入。', 'TWR chains sub-periods across external cashflows (Modified Dietz fallback when intermediate valuation is absent). Account Cumulative matches the Total P&L card.')}</p>
        </div>

        <h4>${tr('自然月收益明细', 'Natural Month Breakdown')}</h4>
        <div class="table-wrap" style="margin-bottom:14px">
          <table>
            <thead><tr><th>${tr('月份', 'Month')}</th><th class="r">${tr('期初资产', 'Open')}</th><th class="r">${tr('期末资产', 'Close')}</th><th class="r">${tr('净入金', 'Flow')}</th><th class="r">${tr('当月收益额', 'P&L')}</th><th class="r">${tr('当月收益率', 'Return')}</th></tr></thead>
            <tbody>
              ${monthly.slice().reverse().map((m) => `
                <tr>
                  <td>${esc(m.label || m.key)}</td>
                  <td class="r">${pVal(fmtAmt(m.openingAssetsCny))}</td>
                  <td class="r">${pVal(fmtAmt(m.closingAssetsCny))}</td>
                  <td class="r">${pVal(fmtAmt(m.externalInflowCny, true))}</td>
                  <td class="r ${pnlClass(m.periodPnlCny)}">${pVal(fmtAmt(m.periodPnlCny, true))}</td>
                  <td class="r ${pnlClass(m.periodReturnPct)}">${fmtPct(m.periodReturnPct, true)}</td>
                </tr>
              `).join('') || `<tr><td colspan="6" class="muted">${tr('暂无月度数据', 'No monthly points')}</td></tr>`}
            </tbody>
          </table>
        </div>

        <h4>${tr('自然周收益明细', 'Natural Week Breakdown')}</h4>
        <div class="table-wrap">
          <table>
            <thead><tr><th>${tr('周区间', 'Week')}</th><th class="r">${tr('期初', 'Open')}</th><th class="r">${tr('期末', 'Close')}</th><th class="r">${tr('净入金', 'Flow')}</th><th class="r">${tr('当周收益额', 'P&L')}</th><th class="r">${tr('当周收益率', 'Return')}</th></tr></thead>
            <tbody>
              ${weekly.slice().reverse().slice(0, 16).map((w) => `
                <tr>
                  <td>${esc(w.startDate)} ~ ${esc(w.endDate)}</td>
                  <td class="r">${pVal(fmtAmt(w.openingAssetsCny))}</td>
                  <td class="r">${pVal(fmtAmt(w.closingAssetsCny))}</td>
                  <td class="r">${pVal(fmtAmt(w.externalInflowCny, true))}</td>
                  <td class="r ${pnlClass(w.periodPnlCny)}">${pVal(fmtAmt(w.periodPnlCny, true))}</td>
                  <td class="r ${pnlClass(w.periodReturnPct)}">${fmtPct(w.periodReturnPct, true)}</td>
                </tr>
              `).join('') || `<tr><td colspan="6" class="muted">${tr('暂无周度数据', 'No weekly points')}</td></tr>`}
            </tbody>
          </table>
        </div>
      </div>
      <div class="modal-foot"><button type="button" class="btn btn-primary" id="m-ok">${tr('完成', 'Done')}</button></div>
    `, {
      wide: true,
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-ok').onclick = app.closeModal;
        dlg.querySelectorAll('#scope-seg .seg-btn').forEach((b) => {
          b.onclick = () => {
            S.curveScope = b.dataset.s;
            dlg.querySelectorAll('#scope-seg .seg-btn').forEach((x) => {
              const active = x === b;
              x.classList.toggle('active', active);
              x.setAttribute('aria-pressed', String(active));
            });
            render(container);
          };
        });
      },
    });
  }

  // --- Transaction Modal (Add / Edit with live Lookup + Mutation Preview) ---
  function openTransactionModal(prefill, editTx = null) {
    const app = A();
    const { state: S, esc, tr } = app;
    const snap = S.frame && S.frame.portfolio;
    const accounts = (snap && snap.accounts || []).map((a) => a.account);
    const defaultAcc = (editTx && editTx.account) || prefill.account || accounts[0] || '默认账户';
    const nowStr = app.beijingDateTimeStr();
    const txType = (editTx && editTx.type) || prefill.type || 'buy';

    app.openModal(`
      <div class="modal-head">
        <h3>${editTx ? tr('编辑交易流水', 'Edit Transaction') : tr('添加持仓 / 记一笔交易', 'Record Portfolio Transaction')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-grid">
          <div class="form-field">
            <label for="tx-type">${tr('交易类型', 'Type')}</label>
            <select id="tx-type" ${editTx ? 'disabled' : ''}>
              <option value="buy" ${txType === 'buy' ? 'selected' : ''}>${tr('买入 (buy)', 'Buy')}</option>
              <option value="sell" ${txType === 'sell' ? 'selected' : ''}>${tr('卖出 (sell)', 'Sell')}</option>
              <option value="deposit" ${txType === 'deposit' ? 'selected' : ''}>${tr('外部入金 (deposit)', 'Deposit')}</option>
              <option value="withdraw" ${txType === 'withdraw' ? 'selected' : ''}>${tr('外部出金 (withdraw)', 'Withdraw')}</option>
              <option value="fx_transfer" ${txType === 'fx_transfer' ? 'selected' : ''}>${tr('内部换汇 (fx_transfer)', 'FX Conversion')}</option>
              <option value="manual_valuation" ${txType === 'manual_valuation' ? 'selected' : ''}>${tr('手工估值更新', 'Manual Valuation')}</option>
            </select>
          </div>
          <div class="form-field">
            <label for="tx-account">${tr('账户名称', 'Account')}</label>
            <input type="text" id="tx-account" list="acc-list" value="${esc(defaultAcc)}">
            <datalist id="acc-list">${accounts.map((a) => `<option value="${esc(a)}">`).join('')}</datalist>
          </div>
          <div class="form-field">
            <label for="tx-time">${tr('发生时间 (YYYY-MM-DD HH:MM)', 'Occurred At')}</label>
            <input type="text" id="tx-time" value="${esc(editTx ? editTx.occurredAt : nowStr)}">
          </div>
          <div class="form-field">
            <label for="tx-currency">${tr('币种', 'Currency')}</label>
            <select id="tx-currency">
              <option value="CNY" ${(editTx?.currency || 'CNY') === 'CNY' ? 'selected' : ''}>CNY</option>
              <option value="USD" ${editTx?.currency === 'USD' ? 'selected' : ''}>USD</option>
            </select>
          </div>

          <div class="form-field tx-sec">
            <label for="tx-market">${tr('市场', 'Market')}</label>
            <select id="tx-market">
              <option value="US" ${(editTx?.market || prefill.market) === 'US' ? 'selected' : ''}>US (美股)</option>
              <option value="CN" ${(editTx?.market || prefill.market) === 'CN' ? 'selected' : ''}>CN (A股/场内ETF)</option>
              <option value="MANUAL" ${(editTx?.market || prefill.market) === 'MANUAL' ? 'selected' : ''}>MANUAL (场外基金/手工)</option>
            </select>
          </div>
          <div class="form-field tx-sec">
            <label for="tx-code">${tr('证券代码', 'Code / Ticker')} <button type="button" class="btn btn-xs" id="btn-tx-lookup" style="margin-left:6px">${tr('查实时价与汇率', 'Lookup Quote & FX')}</button></label>
            <input type="text" id="tx-code" value="${esc(editTx?.code || prefill.code || '')}" placeholder="NVDA / 159632">
          </div>
          <div class="form-field tx-sec full">
            <label for="tx-name">${tr('标的名称', 'Asset Name')}</label>
            <input type="text" id="tx-name" value="${esc(editTx?.name || prefill.name || '')}">
          </div>
          <div class="form-field tx-trade">
            <label for="tx-qty">${tr('数量 (份额)', 'Quantity')}</label>
            <input type="text" id="tx-qty" value="${esc(editTx?.quantity ?? '')}">
          </div>
          <div class="form-field tx-trade">
            <label for="tx-price">${tr('成交单价', 'Price')}</label>
            <input type="text" id="tx-price" value="${esc(editTx?.price ?? '')}">
          </div>
          <div class="form-field tx-trade">
            <label for="tx-fee">${tr('手续费 (可选)', 'Fee (optional)')}</label>
            <input type="text" id="tx-fee" value="${esc(editTx?.fee ?? '0')}">
          </div>
          <div class="form-field tx-cash">
            <label for="tx-amount">${tr('金额 / 新市值', 'Amount / New Value')}</label>
            <input type="text" id="tx-amount" value="${esc(editTx?.amount ?? '')}">
          </div>
          <div class="form-field tx-fx">
            <label for="tx-to-cur">${tr('目标币种', 'To Currency')}</label>
            <select id="tx-to-cur"><option value="USD">USD</option><option value="CNY">CNY</option></select>
          </div>
          <div class="form-field tx-fx">
            <label for="tx-to-amt">${tr('换入金额', 'To Amount')}</label>
            <input type="text" id="tx-to-amt" value="${esc(editTx?.toAmount ?? '')}">
          </div>
          <div class="form-field">
            <label for="tx-fx">${tr('汇率 USD/CNY (美元交易必填)', 'FX Rate USD/CNY')}</label>
            <input type="text" id="tx-fx" value="${esc(editTx?.fxRate ?? (snap?.fx?.rate || ''))}">
          </div>
          <div class="form-field full">
            <label for="tx-note">${tr('备注', 'Note')}</label>
            <input type="text" id="tx-note" value="${esc(editTx?.note || '')}">
          </div>
        </div>
        <div id="tx-preview-box" style="margin-top:10px" role="status" aria-live="polite"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-preview">${tr('核对预览', 'Preview')}</button>
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-submit">${editTx ? tr('保存修改', 'Save Changes') : tr('确认入账', 'Submit')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        const syncVisibility = () => {
          const t = dlg.querySelector('#tx-type').value;
          const isSec = t === 'buy' || t === 'sell' || t === 'manual_valuation';
          const isTrade = t === 'buy' || t === 'sell';
          const isCash = t === 'deposit' || t === 'withdraw' || t === 'fx_transfer' || t === 'manual_valuation';
          const isFX = t === 'fx_transfer';
          dlg.querySelectorAll('.tx-sec').forEach((e) => e.style.display = isSec ? '' : 'none');
          dlg.querySelectorAll('.tx-trade').forEach((e) => e.style.display = isTrade ? '' : 'none');
          dlg.querySelectorAll('.tx-cash').forEach((e) => e.style.display = isCash ? '' : 'none');
          dlg.querySelectorAll('.tx-fx').forEach((e) => e.style.display = isFX ? '' : 'none');
        };
        syncVisibility();
        dlg.querySelector('#tx-type').onchange = syncVisibility;

        dlg.querySelector('#btn-tx-lookup').onclick = async () => {
          try {
            const res = await app.api('/api/portfolio/lookup', {
              body: { market: dlg.querySelector('#tx-market').value, code: dlg.querySelector('#tx-code').value.trim() },
            });
            const l = res.lookup;
            if (l) {
              if (l.name) dlg.querySelector('#tx-name').value = l.name;
              if (l.currency) dlg.querySelector('#tx-currency').value = l.currency;
              if (l.price !== undefined && l.price !== null) dlg.querySelector('#tx-price').value = String(l.price);
              if (l.fxRate !== undefined && l.fxRate !== null) dlg.querySelector('#tx-fx').value = String(l.fxRate);
              app.toast(tr('已填入实时报价与汇率', 'Filled live quote & FX'), 'ok');
            }
          } catch (e) { app.toast(e.message, 'err'); }
        };

        const buildPayload = () => ({
          id: editTx ? editTx.id : ('tx-' + Date.now() + '-' + Math.random().toString(36).slice(2, 7)),
          type: dlg.querySelector('#tx-type').value,
          account: dlg.querySelector('#tx-account').value.trim(),
          occurred_at: dlg.querySelector('#tx-time').value.trim(),
          market: dlg.querySelector('#tx-market').value,
          code: dlg.querySelector('#tx-code').value.trim(),
          name: dlg.querySelector('#tx-name').value.trim(),
          currency: dlg.querySelector('#tx-currency').value,
          quantity: dlg.querySelector('#tx-qty').value.trim(),
          price: dlg.querySelector('#tx-price').value.trim(),
          fee: dlg.querySelector('#tx-fee').value.trim(),
          amount: dlg.querySelector('#tx-amount').value.trim(),
          to_currency: dlg.querySelector('#tx-to-cur').value,
          to_amount: dlg.querySelector('#tx-to-amt').value.trim(),
          fx_rate: dlg.querySelector('#tx-fx').value.trim(),
          note: dlg.querySelector('#tx-note').value.trim(),
        });

        dlg.querySelector('#m-preview').onclick = async () => {
          const box = dlg.querySelector('#tx-preview-box');
          try {
            const path = editTx ? '/api/portfolio/preview-edit-tx' : '/api/portfolio/preview-tx';
            const res = await app.api(path, { body: buildPayload() });
            const p = res.txPreview || {};
            box.innerHTML = `<div class="banner banner-info"><span>${tr('核对通过', 'Valid')} · ${tr('现金变动', 'Cash delta')}: ${app.fmtAmt(p.cashDelta, true)} · ${tr('变更后现金', 'Cash after')}: ${app.fmtAmt(p.cashAfter)} ${p.realizedPnlCny !== undefined && p.realizedPnlCny !== null ? '· ' + tr('已实现盈亏', 'Realized') + ': ¥' + app.fmtAmt(p.realizedPnlCny, true) : ''}</span></div>`;
          } catch (e) {
            box.innerHTML = `<div class="banner banner-err" role="alert"><span>${esc(e.message)}</span></div>`;
          }
        };

        dlg.querySelector('#m-submit').onclick = async () => {
          const box = dlg.querySelector('#tx-preview-box');
          try {
            const path = editTx ? '/api/portfolio/submit-edit-tx' : '/api/portfolio/submit-tx';
            const res = await app.api(path, { body: buildPayload() });
            if (res.snapshot) S.frame.portfolio = res.snapshot;
            app.closeModal();
            app.renderView();
            app.toast(tr('交易已入账', 'Transaction saved'), 'ok');
          } catch (e) {
            box.innerHTML = `<div class="banner banner-err" role="alert"><span>${esc(e.message)}</span></div>`;
          }
        };
      },
    });
  }

  // --- Transactions Ledger Modal ---
  function openLedgerModal() {
    const app = A();
    const { state: S, esc, tr, fmtAmt, pVal } = app;
    const txs = (S.frame && S.frame.portfolio && S.frame.portfolio.transactions) || [];
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('资金与交易流水', 'Transaction Ledger')} (${txs.length})</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>${tr('时间', 'Time')}</th>
                <th>${tr('账户', 'Account')}</th>
                <th>${tr('类型', 'Type')}</th>
                <th>${tr('标的 / 备注', 'Asset / Note')}</th>
                <th class="r">${tr('现金变动 (CNY)', 'Cash Δ (CNY)')}</th>
                <th class="r">${tr('操作', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              ${txs.map((t) => `
                <tr>
                  <td class="num" style="white-space:nowrap">${esc(t.occurredAt || t.recordedAt)}</td>
                  <td>${esc(t.account)}</td>
                  <td><span class="badge">${esc(t.typeLabel || t.type)}</span></td>
                  <td>
                    <div>${esc(t.name || t.symbol || '—')} ${t.quantity ? `<span class="subtle">${t.quantity} × ${t.price ?? ''}</span>` : ''}</div>
                    <div class="subtle">${esc(t.note || '')} ${t.bookkeepingEntryId ? `<span class="badge badge-purple">${tr('联动记账', 'Linked Bookkeeping')}</span>` : ''}</div>
                  </td>
                  <td class="r">${pVal(fmtAmt(t.cashDeltaCny, true))}</td>
                  <td class="r">
                    <div class="actions-cell">
                      ${t.bookkeepingEntryId
                        ? `<button type="button" class="btn btn-xs" data-go-book="1">${tr('去记账编辑', 'Edit in Bookkeeping')}</button>`
                        : `${t.editable ? `<button type="button" class="btn btn-xs" data-ed-tx="${esc(t.id)}">${tr('编辑', 'Edit')}</button>` : ''}
                           ${t.editable ? `<button type="button" class="btn btn-xs btn-danger" data-rm-tx="${esc(t.id)}">${tr('删除', 'Delete')}</button>` : ''}`}
                    </div>
                  </td>
                </tr>
              `).join('') || `<tr><td colspan="6" class="muted">${tr('暂无交易流水', 'No transactions yet')}</td></tr>`}
            </tbody>
          </table>
        </div>
      </div>
      <div class="modal-foot"><button type="button" class="btn" id="m-done">${tr('关闭', 'Close')}</button></div>
    `, {
      wide: true,
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-done').onclick = app.closeModal;
        dlg.querySelectorAll('[data-go-book]').forEach((b) => {
          b.onclick = () => { app.closeModal(); app.setView('bookkeeping'); };
        });
        dlg.querySelectorAll('[data-ed-tx]').forEach((b) => {
          const tx = txs.find((x) => x.id === b.dataset.edTx);
          b.onclick = () => openTransactionModal({}, tx);
        });
        dlg.querySelectorAll('[data-rm-tx]').forEach((b) => {
          b.onclick = async () => {
            const ok = await app.confirmModal({
              title: tr('删除交易流水', 'Delete Transaction'),
              message: tr('确认删除此笔交易流水并重算账本？', 'Delete transaction and recalculate ledger?'),
              confirmText: tr('删除', 'Delete'),
              danger: true,
            });
            if (!ok) return;
            try {
              const res = await app.api('/api/portfolio/delete-tx', { body: { id: b.dataset.rmTx } });
              if (res.snapshot) S.frame.portfolio = res.snapshot;
              openLedgerModal();
              app.renderView();
              app.toast(tr('已删除交易', 'Deleted'), 'ok');
            } catch (e) { app.toast(e.message, 'err'); }
          };
        });
      },
    });
  }

  // --- Opening / JSON Import Modal ---
  function openOpeningOrImportModal() {
    const app = A();
    const { tr } = app;
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('期初建账与快照导入', 'Opening Setup & JSON Import')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body row-gap" style="justify-content:center;padding:24px">
        <button type="button" class="btn btn-primary" id="choose-open">${tr('手工录入期初持仓 / 现金', 'Manual Opening Entry')}</button>
        <button type="button" class="btn" id="choose-import">${tr('导入 JSON 期初快照（含预览核对）', 'Import JSON Snapshot')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#choose-open').onclick = openOpeningModal;
        dlg.querySelector('#choose-import').onclick = openImportModal;
      },
    });
  }

  function openOpeningModal() {
    const app = A();
    const { state: S, esc, tr } = app;
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('录入期初现金 / 持仓', 'Add Opening Cash / Position')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-grid">
          <div class="form-field"><label for="op-acc">${tr('账户名称', 'Account')}</label><input type="text" id="op-acc" value="默认账户"></div>
          <div class="form-field"><label for="op-cash">${tr('期初现金 (可选)', 'Opening Cash (optional)')}</label><input type="text" id="op-cash" placeholder="0.00"></div>
          <div class="form-field"><label for="op-cash-cur">${tr('现金币种', 'Cash Currency')}</label><select id="op-cash-cur"><option value="CNY">CNY</option><option value="USD">USD</option></select></div>
          <div class="form-field"><label for="op-add-pos" class="row-gap"><input type="checkbox" id="op-add-pos" checked> ${tr('同时录入一笔期初持仓', 'Add opening position')}</label></div>

          <div class="form-field op-p"><label for="op-mkt">${tr('市场', 'Market')}</label><select id="op-mkt"><option value="US">US</option><option value="CN">CN</option><option value="MANUAL">MANUAL</option></select></div>
          <div class="form-field op-p"><label for="op-code">${tr('代码 (场外可留空)', 'Code')}</label><input type="text" id="op-code" placeholder="VOO / 159632"></div>
          <div class="form-field op-p"><label for="op-name">${tr('名称', 'Name')}</label><input type="text" id="op-name" placeholder="标普500ETF"></div>
          <div class="form-field op-p"><label for="op-shares">${tr('份额 (未知可留空按快照)', 'Shares (blank for snapshot)')}</label><input type="text" id="op-shares"></div>
          <div class="form-field op-p"><label for="op-cost">${tr('总成本 (原币)', 'Total Cost')}</label><input type="text" id="op-cost"></div>
          <div class="form-field op-p"><label for="op-mv">${tr('快照市值 (份额留空时填)', 'Snapshot MV')}</label><input type="text" id="op-mv"></div>
          <div class="form-field op-p"><label for="op-pnl">${tr('快照浮盈亏 (可选)', 'Snapshot Unrealized P&L')}</label><input type="text" id="op-pnl"></div>
          <div class="form-field op-p"><label for="op-fx">${tr('成本汇率 USD/CNY (美股)', 'Cost FX Rate')}</label><input type="text" id="op-fx" value="${esc(S.frame?.portfolio?.fx?.rate || '')}"></div>
          <div class="form-field full"><label for="op-note">${tr('备注', 'Note')}</label><input type="text" id="op-note"></div>
        </div>
        <div id="op-err" class="field-err" role="alert"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('保存期初', 'Save Opening')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        dlg.querySelector('#m-save').onclick = async () => {
          const errEl = dlg.querySelector('#op-err');
          errEl.textContent = '';
          try {
            const res = await app.api('/api/portfolio/add-opening', {
              body: {
                account: dlg.querySelector('#op-acc').value.trim(),
                cashCurrency: dlg.querySelector('#op-cash-cur').value,
                cashAmount: dlg.querySelector('#op-cash').value.trim(),
                addPosition: dlg.querySelector('#op-add-pos').checked,
                market: dlg.querySelector('#op-mkt').value,
                code: dlg.querySelector('#op-code').value.trim(),
                name: dlg.querySelector('#op-name').value.trim(),
                shares: dlg.querySelector('#op-shares').value.trim(),
                costOrig: dlg.querySelector('#op-cost').value.trim(),
                snapshotMarketValue: dlg.querySelector('#op-mv').value.trim(),
                snapshotUnrealizedPnl: dlg.querySelector('#op-pnl').value.trim(),
                costFxRate: dlg.querySelector('#op-fx').value.trim(),
                note: dlg.querySelector('#op-note').value.trim(),
              },
            });
            if (res.snapshot) S.frame.portfolio = res.snapshot;
            app.closeModal();
            app.renderView();
            app.toast(tr('期初数据已保存', 'Opening saved'), 'ok');
          } catch (e) { errEl.textContent = e.message; }
        };
      },
    });
  }

  function openImportModal() {
    const app = A();
    const { state: S, esc, tr } = app;
    let rawJson = '';
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('导入期初持仓快照 JSON', 'Import Opening Snapshot JSON')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="row-gap" style="margin-bottom:10px">
          ${S.frame?.nativeDialogs ? `<button type="button" class="btn btn-sm" id="btn-native-json">${tr('浏览本机 JSON 文件…', 'Browse JSON File…')}</button>` : ''}
          <input type="file" id="imp-file" accept=".json,application/json" aria-label="${tr('选择 JSON 快照文件', 'Choose JSON snapshot file')}">
        </div>
        <div class="form-field full">
          <label for="imp-text">${tr('或直接粘贴快照 JSON 内容', 'Or paste snapshot JSON')}</label>
          <textarea id="imp-text" rows="7" class="mono" style="font-size:0.75rem"></textarea>
        </div>
        <div id="imp-preview" style="margin-top:10px" role="status" aria-live="polite"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="btn-imp-check">${tr('解析预览核对', 'Preview & Verify')}</button>
        <button type="button" class="btn btn-primary" id="btn-imp-apply" disabled>${tr('确认导入', 'Apply Import')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        const txt = dlg.querySelector('#imp-text');
        const prevBox = dlg.querySelector('#imp-preview');
        const applyBtn = dlg.querySelector('#btn-imp-apply');
        const natBtn = dlg.querySelector('#btn-native-json');
        if (natBtn) {
          natBtn.onclick = async () => {
            try {
              const res = await app.api('/api/system/open-json', { body: {} });
              if (!res.cancelled && res.rawJson) { txt.value = res.rawJson; }
            } catch (e) { app.toast(e.message, 'err'); }
          };
        }
        dlg.querySelector('#imp-file').onchange = async (e) => {
          const f = e.target.files[0];
          if (f) txt.value = await f.text();
        };
        dlg.querySelector('#btn-imp-check').onclick = async () => {
          rawJson = txt.value.trim();
          prevBox.innerHTML = '';
          applyBtn.disabled = true;
          try {
            const res = await app.api('/api/portfolio/preview-import', { body: { rawJson } });
            const p = res.importPreview;
            prevBox.innerHTML = `
              <div class="banner banner-info">
                <span>${tr('核对通过', 'Verified')} · ${tr('总资产', 'Total')} ¥${app.fmtAmt(p.totalAssets)} (${tr('持仓', 'Positions')} ¥${app.fmtAmt(p.positionsMv)} + ${tr('现金', 'Cash')} ¥${app.fmtAmt(p.cashTotal)}) ${p.hasExistingHistory ? '· ' + tr('将更新现有期初', 'Will update existing opening') : ''} ${p.sameBatchAlready ? '· ' + tr('同批次已导入过', 'Same batch already imported') : ''}</span>
              </div>
            `;
            applyBtn.disabled = false;
          } catch (e) {
            prevBox.innerHTML = `<div class="banner banner-err" role="alert"><span>${esc(e.message)}</span></div>`;
          }
        };
        applyBtn.onclick = async () => {
          try {
            const res = await app.api('/api/portfolio/apply-import', { body: { rawJson, confirmIfExisting: true } });
            if (res.snapshot) S.frame.portfolio = res.snapshot;
            app.closeModal();
            app.renderView();
            app.toast(tr('期初快照已导入', 'Snapshot imported'), 'ok');
          } catch (e) {
            prevBox.innerHTML = `<div class="banner banner-err" role="alert"><span>${esc(e.message)}</span></div>`;
          }
        };
      },
    });
  }

  // --- Supplement Shares / Cost / OTC 24x5 Benchmark Tracking Modal ---
  function openSupplementModal(pos) {
    const app = A();
    const { state: S, esc, tr } = app;
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('补录份额 / 校正成本 / 24×5 基准跟踪', 'Supplement / Cost / 24×5 Benchmark Tracking')} · ${esc(pos.name)}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-grid">
          <div class="form-field"><label for="sp-name">${tr('标的名称', 'Name')}</label><input type="text" id="sp-name" value="${esc(pos.name)}"></div>
          <div class="form-field"><label for="sp-shares">${tr('最新实际份额 (补录后开启实时估值)', 'Actual Shares')}</label><input type="text" id="sp-shares" value="${esc(pos.sharesKnown ? pos.sharesText.replace(/,/g, '') : '')}"></div>
          <div class="form-field"><label for="sp-ov-cost" class="row-gap"><input type="checkbox" id="sp-ov-cost"> ${tr('用券商实际总成本校正', 'Override with broker cost')}</label><input type="text" id="sp-cost" aria-label="${tr('券商实际总成本', 'Broker actual cost')}" placeholder="${esc(pos.costOrigText || '')}"></div>
          <div class="form-field"><label for="sp-cost-cny">${tr('人民币成本 (可选)', 'Cost CNY (optional)')}</label><input type="text" id="sp-cost-cny" placeholder="${esc(pos.costCnyText || '')}"></div>
        </div>
        <hr class="section-divider">
        <h4 style="margin:0 0 8px">${tr('场外基金 24×5 基准跟踪 (如 QQQ / VOO)', 'OTC Fund 24×5 Benchmark Tracking')}</h4>
        <div class="form-grid">
          <div class="form-field full">
            <label for="sp-set-bm" class="row-gap"><input type="checkbox" id="sp-set-bm" ${pos.valuationMode === 'benchmark' ? 'checked' : ''}> ${tr('启用 24×5 基准实时比例估算', 'Enable 24×5 benchmark real-time estimation')}</label>
            ${pos.valuationMode === 'benchmark' ? `<label for="sp-clr-bm" class="row-gap" style="margin-top:4px"><input type="checkbox" id="sp-clr-bm"> ${tr('取消基准跟踪（回到快照/手工）', 'Clear benchmark tracking')}</label>` : ''}
          </div>
          <div class="form-field"><label for="sp-bm-sym">${tr('基准代码 (如 QQQ / VOO)', 'Benchmark Symbol')}</label><input type="text" id="sp-bm-sym" value="${esc(pos.benchmarkSymbol || '')}" placeholder="QQQ"></div>
          <div class="form-field"><label for="sp-bm-mv">${tr('基准锚定时点市值 (CNY)', 'Anchor Market Value')}</label><input type="text" id="sp-bm-mv" value="${esc(pos.benchmarkMarketValue || '')}"></div>
          <div class="form-field"><label for="sp-bm-price">${tr('同一时点基准价', 'Anchor Benchmark Price')}</label><input type="text" id="sp-bm-price" value="${esc(pos.benchmarkPrice || '')}"></div>
          <div class="form-field"><label for="sp-bm-time">${tr('锚定时间 (YYYY-MM-DD HH:MM)', 'Anchor Time')}</label><input type="text" id="sp-bm-time" value="${esc(pos.benchmarkTime || app.beijingDateTimeStr())}"></div>
        </div>
        <div id="sp-err" class="field-err" role="alert"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('保存更新', 'Save')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        dlg.querySelector('#m-save').onclick = async () => {
          const errEl = dlg.querySelector('#sp-err');
          errEl.textContent = '';
          const clearBm = dlg.querySelector('#sp-clr-bm')?.checked || false;
          const setBm = !clearBm && dlg.querySelector('#sp-set-bm').checked;
          try {
            const res = await app.api('/api/portfolio/supplement', {
              body: {
                positionId: pos.id,
                name: dlg.querySelector('#sp-name').value.trim(),
                shares: dlg.querySelector('#sp-shares').value.trim(),
                overrideCost: dlg.querySelector('#sp-ov-cost').checked,
                costOrig: dlg.querySelector('#sp-cost').value.trim(),
                costCny: dlg.querySelector('#sp-cost-cny').value.trim(),
                setBenchmark: setBm,
                clearBenchmark: clearBm,
                benchmarkSymbol: dlg.querySelector('#sp-bm-sym').value.trim(),
                benchmarkMarketValue: dlg.querySelector('#sp-bm-mv').value.trim(),
                benchmarkPrice: dlg.querySelector('#sp-bm-price').value.trim(),
                benchmarkTime: dlg.querySelector('#sp-bm-time').value.trim(),
              },
            });
            if (res.snapshot) S.frame.portfolio = res.snapshot;
            app.closeModal();
            app.renderView();
            app.toast(tr('持仓校准已保存', 'Position updated'), 'ok');
          } catch (e) { errEl.textContent = e.message; }
        };
      },
    });
  }

  // --- Split Manual Position Modal ---
  function openSplitModal(pos) {
    const app = A();
    const { state: S, esc, tr, icon } = app;
    let items = [{ name: '', market: 'US', code: '', shares: '', costOrig: '', manualMarketValue: '' },
                 { name: '', market: 'US', code: '', shares: '', costOrig: '', manualMarketValue: '' }];
    const renderRows = (wrap) => {
      wrap.innerHTML = items.map((it, i) => `
        <div class="form-grid" style="padding:8px;background:var(--surface-2);border-radius:7px;margin-bottom:8px">
          <div class="form-field"><label for="spl-name-${i}">#${i + 1} ${tr('名称', 'Name')}</label><input type="text" id="spl-name-${i}" data-i="${i}" data-k="name" value="${esc(it.name)}"></div>
          <div class="form-field"><label for="spl-mkt-${i}">${tr('市场', 'Market')}</label><select id="spl-mkt-${i}" data-i="${i}" data-k="market"><option value="US" ${it.market === 'US' ? 'selected' : ''}>US</option><option value="CN" ${it.market === 'CN' ? 'selected' : ''}>CN</option><option value="MANUAL" ${it.market === 'MANUAL' ? 'selected' : ''}>MANUAL</option></select></div>
          <div class="form-field"><label for="spl-code-${i}">${tr('代码', 'Code')}</label><input type="text" id="spl-code-${i}" data-i="${i}" data-k="code" value="${esc(it.code)}"></div>
          <div class="form-field"><label for="spl-sh-${i}">${tr('份额', 'Shares')}</label><input type="text" id="spl-sh-${i}" data-i="${i}" data-k="shares" value="${esc(it.shares)}"></div>
          <div class="form-field"><label for="spl-cost-${i}">${tr('成本', 'Cost')}</label><input type="text" id="spl-cost-${i}" data-i="${i}" data-k="costOrig" value="${esc(it.costOrig)}"></div>
          <div class="form-field"><label for="spl-mv-${i}">${tr('手工市值 (可选)', 'Manual MV')}</label><input type="text" id="spl-mv-${i}" data-i="${i}" data-k="manualMarketValue" value="${esc(it.manualMarketValue)}"></div>
        </div>
      `).join('');
      wrap.querySelectorAll('[data-i]').forEach((el) => {
        el.oninput = () => { items[Number(el.dataset.i)][el.dataset.k] = el.value; };
      });
    };
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('拆分汇总持仓', 'Split Manual Position')} · ${esc(pos.name)}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div id="split-rows"></div>
        <button type="button" class="btn btn-sm" id="btn-add-split-row">${icon('plus', 'icon-sm')} ${tr('增加一条明细', 'Add row')}</button>
        <div id="sp-err" class="field-err" role="alert"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('确认拆分', 'Confirm Split')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        const wrap = dlg.querySelector('#split-rows');
        renderRows(wrap);
        dlg.querySelector('#btn-add-split-row').onclick = () => {
          items.push({ name: '', market: 'US', code: '', shares: '', costOrig: '', manualMarketValue: '' });
          renderRows(wrap);
        };
        dlg.querySelector('#m-save').onclick = async () => {
          try {
            const res = await app.api('/api/portfolio/split-manual', { body: { positionId: pos.id, items } });
            if (res.snapshot) S.frame.portfolio = res.snapshot;
            app.closeModal();
            app.renderView();
            app.toast(tr('已拆分明细', 'Split completed'), 'ok');
          } catch (e) { dlg.querySelector('#sp-err').textContent = e.message; }
        };
      },
    });
  }

  function openDeletePositionModal(pos, snap) {
    const app = A();
    const { state: S, esc, tr } = app;
    const hasTrades = (snap.transactions || []).some((t) =>
      t.account === pos.account && (t.symbol === pos.symbol || t.name === pos.name) && (t.type === 'buy' || t.type === 'sell'));
    app.openModal(`
      <div class="modal-head">
        <h3>${hasTrades ? tr('确认删除标的及其买卖记录？', 'Delete Holding & Its Trades?') : tr('确认删除该持仓？', 'Delete Holding?')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <p>${hasTrades
          ? tr(`「${pos.name}」包含建账后的买入/卖出记录。若实际已卖出清仓，请取消后使用「卖出」；确认删除将一并撤销其买卖记录并重算账户现金。`,
               `"${pos.name}" has recorded trades. Deleting will reverse those trades and recalculate cash.`)
          : tr(`将从「${pos.account}」安全移除期初标的「${pos.name}」，账户现金与累计净投入保持不变。`,
               `Safely removes opening holding "${pos.name}" from "${pos.account}". Cash and net invested stay unchanged.`)}</p>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-danger" id="m-del">${hasTrades ? tr('连同买卖记录删除', 'Delete Holding & Trades') : tr('确认删除', 'Confirm Delete')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        dlg.querySelector('#m-del').onclick = async () => {
          try {
            const res = await app.api('/api/portfolio/delete-position', {
              body: { positionId: pos.id, account: pos.account, symbolKey: pos.symbolKey, deleteTrades: hasTrades },
            });
            if (res.snapshot) S.frame.portfolio = res.snapshot;
            app.closeModal();
            app.renderView();
            app.toast(tr('已删除持仓', 'Holding deleted'), 'ok');
          } catch (e) { app.toast(e.message, 'err'); }
        };
      },
    });
  }

  function openNetInvestedModal(sum) {
    const app = A();
    const { state: S, esc, tr } = app;
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('设置期初净投入 (总投入资产基准)', 'Set Opening Net Invested')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-field" style="margin-bottom:10px">
          <label for="ni-known" class="row-gap"><input type="checkbox" id="ni-known" ${sum.netInvestedKnown ? 'checked' : ''}> ${tr('已知期初累计净投入金额', 'Opening net invested is known')}</label>
        </div>
        <div class="form-field" style="margin-bottom:10px">
          <label for="ni-amt">${tr('期初净投入金额 (CNY)', 'Opening Net Invested (CNY)')}</label>
          <input type="text" id="ni-amt" value="${esc(sum.netInvestedCny ?? '')}">
        </div>
        <div class="form-field">
          <label for="ni-note">${tr('备注', 'Note')}</label>
          <input type="text" id="ni-note">
        </div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('保存', 'Save')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        dlg.querySelector('#m-save').onclick = async () => {
          try {
            const res = await app.api('/api/portfolio/set-net-invested', {
              body: {
                known: dlg.querySelector('#ni-known').checked,
                amount: dlg.querySelector('#ni-amt').value.trim(),
                note: dlg.querySelector('#ni-note').value.trim(),
              },
            });
            if (res.snapshot) S.frame.portfolio = res.snapshot;
            app.closeModal();
            app.renderView();
            app.toast(tr('已更新期初净投入', 'Net invested updated'), 'ok');
          } catch (e) { app.toast(e.message, 'err'); }
        };
      },
    });
  }

  async function exportPortfolioExcel() {
    const app = A();
    const { state: S, tr } = app;
    const snap = S.frame && S.frame.portfolio;
    if (!snap) return;
    try {
      if (S.frame.nativeDialogs) {
        const res = await app.api('/api/portfolio/export-xlsx', { body: { snapshotId: snap.snapshotId, useNative: true } });
        if (!res.cancelled) {
          app.toast(tr('已导出 Excel: ', 'Exported Excel: ') + res.filename, 'ok');
        }
        return;
      }
      const res = await app.api('/api/portfolio/export-xlsx', { body: { snapshotId: snap.snapshotId, useNative: false }, blob: true });
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `Samuel_Portfolio_${app.beijingDateStr()}.xlsx`;
      a.click();
      URL.revokeObjectURL(url);
      app.toast(tr('已开始下载持仓 Excel', 'Portfolio Excel download started'), 'ok');
    } catch (e) { app.toast(e.message, 'err'); }
  }

  // --- Portfolio AI Summary Modal (full 1.1.2 CLI progress + privacy mode parity!) ---
  let aiPollTimer = null;
  function stopAIPoll() {
    if (aiPollTimer) {
      clearInterval(aiPollTimer);
      aiPollTimer = null;
    }
  }

  function patchAIModalRunningLog(task) {
    const app = A();
    const { tr } = app;
    const logEl = document.getElementById('ai-cli-log');
    if (!logEl) return false;
    const wasAtBottom = logEl.scrollHeight - logEl.scrollTop - logEl.clientHeight < 24;
    const nextText = (task.lines || []).join('\n') || tr('正在采集持仓与宏观数据…', 'Collecting portfolio & macro data…');
    if (logEl.textContent !== nextText) {
      logEl.textContent = nextText;
      if (wasAtBottom) logEl.scrollTop = logEl.scrollHeight;
    }
    const cliBtn = document.getElementById('btn-ai-cli');
    if (task.canOpenCli && !cliBtn) return false;
    return true;
  }

  async function openAISummaryModal() {
    const app = A();
    const { state: S } = app;
    try {
      const res = await app.api('/api/portfolio-ai/latest');
      S.aiReport = res.report;
      S.aiTask = res.task;
    } catch (e) {
      app.toast(e.message, 'err');
    }
    renderAIModal();
  }

  function renderAIModal() {
    const app = A();
    const { state: S, esc, tr, fmtAmt, fmtPct, icon } = app;
    const r = S.aiReport;
    const task = S.aiTask || {};
    const running = !!task.running;

    app.openModal(`
      <div class="modal-head">
        <div class="row-gap">
          <h3>${tr('AI 持仓研判与宏观诊断', 'Portfolio AI Summary & Macro Diagnosis')}</h3>
          ${r ? `<span class="badge ${r.analysis_mode === 'llm' ? 'badge-green' : 'badge-orange'}">${esc(r.analysis_mode === 'llm' ? (r.model_label || 'LLM') : tr('纯量化摘要', 'Quant Summary'))}</span>` : ''}
        </div>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="toolbar" style="margin-bottom:12px">
          <button type="button" class="btn btn-primary btn-sm" id="btn-ai-run" ${running ? 'disabled' : ''}>${icon('sparkles', 'icon-sm')} ${r ? tr('重新分析', 'Re-analyze') : tr('开始 AI 分析', 'Start AI Analysis')}</button>
          <button type="button" class="btn btn-sm" id="btn-ai-settings">${icon('settings', 'icon-sm')} ${tr('数据与模型设置', 'Model Settings')}</button>
          ${task.canOpenCli ? `<button type="button" class="btn btn-sm" id="btn-ai-cli">${icon('terminal', 'icon-sm')} ${tr('打开 CLI', 'Open CLI')}</button>` : ''}
          ${running ? `<button type="button" class="btn btn-sm btn-danger" id="btn-ai-cancel">${tr('取消', 'Cancel')}</button>` : ''}
          ${S.hideAmounts ? `<span class="badge badge-purple">${tr('隐私模式：CLI 终端仅显示执行阶段', 'Privacy mode: CLI shows stages only')}</span>` : ''}
        </div>

        ${task.error ? `<div class="banner banner-err" role="alert"><span>${esc(task.error)}</span></div>` : ''}
        ${running || (task.lines && task.lines.length) ? `
          <div style="margin-bottom:12px">
            <div class="subtle" style="margin-bottom:4px">${running ? tr('正在运行分析…（本地 CLI 已自动弹出终端窗口）', 'Analysis running… (Local CLI terminal launched automatically)') : tr('最近一次 CLI 执行日志', 'Latest CLI progress log')}</div>
            <div class="cli-log" id="ai-cli-log" role="log" aria-live="polite">${esc((task.lines || []).join('\n') || tr('正在采集持仓与宏观数据…', 'Collecting portfolio & macro data…'))}</div>
          </div>
        ` : ''}

        ${r ? `
          <div class="ai-section">
            <div class="row-between" style="margin-bottom:6px">
              <strong>${tr('综合健康评级', 'Overall Health')}: <span class="badge badge-accent">${esc(r.overall_health_rating)}</span></strong>
              <span class="subtle">${tr('生成时间', 'Generated')}: ${esc(r.generated_at || r.as_of)} · ${tr('置信度', 'Confidence')}: ${esc(r.confidence)}</span>
            </div>
            <p style="margin:0">${esc(r.executive_summary)}</p>
            ${r.today_analysis ? `<p style="margin:8px 0 0;color:var(--text-2)"><strong>${tr('今日归因', 'Today Attribution')}:</strong> ${esc(r.today_analysis)}</p>` : ''}
          </div>

          ${r.macro_bar ? `
            <div class="metrics-grid" style="margin-bottom:10px">
              <div class="metric-tile"><div class="k">Cboe VIX</div><div class="v">${fmtAmt(r.macro_bar.vix_level)}</div></div>
              <div class="metric-tile"><div class="k">CNN Fear & Greed</div><div class="v">${fmtAmt(r.macro_bar.cnn_fear_score)} ${esc(r.macro_bar.cnn_fear_rating_zh || '')}</div></div>
              <div class="metric-tile"><div class="k">10Y 美债 / 实际利率</div><div class="v">${fmtAmt(r.macro_bar.dgs10_pct)}% / ${fmtAmt(r.macro_bar.tips10y_pct)}%</div></div>
              <div class="metric-tile"><div class="k">CPI 同比 / 10Y 盈亏平衡</div><div class="v">${fmtAmt(r.macro_bar.cpi_yoy_pct)}% / ${fmtAmt(r.macro_bar.breakeven_10y_pct)}%</div></div>
              <div class="metric-tile"><div class="k">HY OAS 信用利差</div><div class="v">${fmtAmt(r.macro_bar.hy_oas_pct)}%</div></div>
              <div class="metric-tile"><div class="k">SPX / NDX 距50日线</div><div class="v">${fmtPct(r.macro_bar.spx_dist_50ma_pct)} / ${fmtPct(r.macro_bar.ndx_dist_50ma_pct)}</div></div>
            </div>
          ` : ''}

          <div class="split-cols">
            <div class="ai-section">
              <h4>${tr('持仓结构与盈亏诊断', 'Portfolio Diagnosis')}</h4>
              <p style="margin:0 0 6px">${esc(r.portfolio_diagnosis?.allocation_summary || '')}</p>
              <p style="margin:0 0 6px" class="muted">${esc(r.portfolio_diagnosis?.pnl_and_cost_analysis || '')}</p>
              <ul style="margin:0;padding-left:18px">${(r.portfolio_diagnosis?.concentration_and_risks || []).map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
            </div>
            <div class="ai-section">
              <h4>${tr('宏观与流动性环境', 'Macro Environment')}</h4>
              <p style="margin:0 0 6px">${esc(r.macro_environment?.market_trend_summary || '')}</p>
              <p style="margin:0 0 6px" class="muted">${esc(r.macro_environment?.fear_and_sentiment_summary || '')}</p>
              <p style="margin:0 0 6px" class="muted">${esc(r.macro_environment?.rates_inflation_summary || '')}</p>
            </div>
          </div>

          <div class="ai-section">
            <h4>${tr('逐标的深度分析', 'Per-Holding Analysis')}</h4>
            ${(r.holding_analyses || []).map((h) => `
              <div style="padding:8px 0;border-bottom:1px solid var(--border)">
                <div class="row-between">
                  <strong>${esc(h.name)} (${esc(h.symbol_or_track)}) · ${fmtAmt(h.weight_pct)}%</strong>
                  <span class="badge ${h.risk_level === 'high' ? 'badge-red' : h.risk_level === 'medium' ? 'badge-orange' : 'badge-green'}">${esc(h.risk_level)}</span>
                </div>
                <div style="margin-top:4px">${esc(h.market_and_trend)}</div>
                <div class="muted" style="margin-top:3px">${esc(h.fundamentals_and_news)}</div>
                <div class="accent-color" style="margin-top:3px"><strong>${tr('展望与操作建议', 'Outlook & Action')}:</strong> ${esc(h.outlook_and_action)}</div>
              </div>
            `).join('') || `<div class="muted">—</div>`}
          </div>

          <div class="ai-section">
            <h4>${tr('后市展望与行动计划', 'Outlook & Action Plan')}</h4>
            <p style="margin:0 0 6px"><strong>${tr('短期', 'Short-term')}:</strong> ${esc(r.future_outlook?.short_term || '')}</p>
            <p style="margin:0 0 6px"><strong>${tr('中期', 'Medium-term')}:</strong> ${esc(r.future_outlook?.medium_term || '')}</p>
            <ul style="margin:0;padding-left:18px">${(r.future_outlook?.action_plan || []).map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
          </div>

          ${(r.verified_news && r.verified_news.length) ? `
            <div class="ai-section">
              <h4>${tr('可校验参考资讯来源', 'Verified News References')}</h4>
              ${r.verified_news.slice(0, 12).map((n) => `
                <a class="news-item" href="${esc(n.url)}" target="_blank" rel="noopener noreferrer">
                  <span class="badge">${esc(n.topic)}</span> ${esc(n.title)}
                  <div class="subtle">${esc(n.source)} · ${esc(n.published_at)}</div>
                </a>
              `).join('')}
            </div>
          ` : ''}
        ` : `<div class="muted" style="padding:18px 0;text-align:center">${tr('尚未生成过 AI 持仓报告，点击上方「开始 AI 分析」即可生成。', 'No AI report generated yet. Click "Start AI Analysis" above.')}</div>`}
      </div>
      <div class="modal-foot"><button type="button" class="btn" id="m-done">${tr('关闭', 'Close')}</button></div>
    `, {
      wide: true,
      onClose: stopAIPoll,
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-done').onclick = app.closeModal;
        dlg.querySelector('#btn-ai-settings').onclick = () => { stopAIPoll(); window.SamuelSentinel.openSettingsModal(); };
        dlg.querySelector('#btn-ai-run').onclick = async () => {
          try {
            const res = await app.api('/api/portfolio-ai/run', { body: { force: true, hideAmounts: S.hideAmounts } });
            S.aiTask = res.task;
            renderAIModal();
          } catch (e) { app.toast(e.message, 'err'); }
        };
        const cliBtn = dlg.querySelector('#btn-ai-cli');
        if (cliBtn) cliBtn.onclick = () => app.api('/api/portfolio-ai/open-cli', { body: {} }).catch((e) => app.toast(e.message, 'err'));
        const cancelBtn = dlg.querySelector('#btn-ai-cancel');
        if (cancelBtn) cancelBtn.onclick = () => app.api('/api/portfolio-ai/cancel', { body: {} }).then((r) => { S.aiTask = r.task; renderAIModal(); });

        stopAIPoll();
        if (running) {
          aiPollTimer = setInterval(async () => {
            try {
              const st = await app.api('/api/portfolio-ai/status');
              S.aiTask = st.task;
              if (document.getElementById('modal-backdrop').classList.contains('hidden')) {
                stopAIPoll();
                return;
              }
              if (!st.task.running) {
                stopAIPoll();
                const latest = await app.api('/api/portfolio-ai/latest');
                S.aiReport = latest.report;
                S.aiTask = latest.task;
                renderAIModal();
              } else if (!patchAIModalRunningLog(st.task)) {
                renderAIModal();
              }
            } catch (_) { stopAIPoll(); }
          }, 1200);
        }
      },
    });
  }

  window.SamuelPortfolio = { render, onFrame, openAISummaryModal };
})();
