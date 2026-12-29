// Samuel Finance Workbench: Bookkeeping (Living Cash, 2-Level Categories, Budgets, Linked Investment Transfers, Monthly/Annual Charts & Excel Export)
(function () {
  const A = () => window.SamuelApp;

  function shiftMonth(ym, delta) {
    const [y, m] = ym.split('-').map(Number);
    const total = y * 12 + (m - 1) + delta;
    const ny = Math.floor(total / 12);
    const nm = ((total % 12) + 12) % 12 + 1;
    return `${ny}-${String(nm).padStart(2, '0')}`;
  }

  function catLabel(cat, en) {
    return en && cat.english ? cat.english : cat.name;
  }

  function catPath(view, catId, en) {
    const map = new Map((view.categories || []).map((c) => [c.id, c]));
    const c = map.get(catId);
    if (!c) return catId || '—';
    if (c.parentId && map.has(c.parentId)) {
      return catLabel(map.get(c.parentId), en) + ' / ' + catLabel(c, en);
    }
    return catLabel(c, en);
  }

  async function load() {
    const app = A();
    const { state: S } = app;
    if (S.bookLoading) return;
    S.bookLoading = true;
    S.bookError = null;
    try {
      const res = await app.api('/api/bookkeeping/query', { body: S.bookQuery });
      S.bookView = res.view;
      if (!S.bookQuery.month && res.view) S.bookQuery.month = res.view.month;
      if (!S.bookQuery.year && res.view) S.bookQuery.year = res.view.year;
    } catch (e) {
      S.bookError = e.message;
      app.toast(e.message, 'err');
    } finally {
      S.bookLoading = false;
    }
    app.renderView();
  }

  async function mutate(action, fields) {
    const app = A();
    const { state: S } = app;
    const v = S.bookView;
    const body = Object.assign({
      action,
      expectedRevision: v ? v.revision : 0,
      expectedPortfolioRevision: v ? v.portfolioRevision : undefined,
      query: S.bookQuery,
    }, fields);
    const res = await app.api('/api/bookkeeping/mutate', { body });
    S.bookView = res.view;
    if (res.investmentChanged) {
      const nf = await app.api('/api/frame').catch(() => null);
      if (nf) S.frame = nf;
    }
    app.renderView();
    return res;
  }

  function render(container) {
    const app = A();
    const { state: S, esc, tr, en, fmtFen, icon } = app;
    const v = S.bookView;
    if (!v) {
      if (S.bookError) {
        container.innerHTML = `
          <div class="card" style="max-width:520px;margin:40px auto;text-align:center;padding:24px">
            <h2 style="margin-top:0;font-size:1.0625rem">${tr('打开记账本失败', 'Failed to Open Bookkeeping Ledger')}</h2>
            <p class="down-color" role="alert">${esc(S.bookError)}</p>
            <button type="button" class="btn btn-primary" id="btn-bk-retry">${tr('重新加载', 'Retry')}</button>
          </div>
        `;
        const retryBtn = document.getElementById('btn-bk-retry');
        if (retryBtn) retryBtn.onclick = () => { S.bookError = null; load(); };
        return;
      }
      container.innerHTML = `<div class="loading-center">${tr('正在打开记账本…', 'Opening bookkeeping ledger…')}</div>`;
      if (!S.bookLoading) load();
      return;
    }
    const reconciled = !v.investmentIssue;
    const b = v.budget || {};
    const budgetColor = ['over', 'full'].includes(b.state) ? 'var(--red)' : (b.state === 'warning' ? 'var(--orange)' : 'var(--accent)');
    const budgetStates = {
      unset: tr('未设置', 'Not set'),
      zero: tr('零预算', 'Zero budget'),
      normal: tr('正常', 'On track'),
      warning: tr('接近上限 (≥80%)', 'Near limit (≥80%)'),
      full: tr('已用完 · 100%', '100% used'),
      over: tr('已超预算', 'Over budget'),
    };
    const ratioPct = b.ratio !== null && b.ratio !== undefined ? (b.ratio * 100).toFixed(2) + '%' : '';
    const fillPct = b.state === 'over' ? 100 : Math.min(100, (b.ratio || 0) * 100);
    const cashOut = (v.monthly.expenseFen || 0) + (v.monthly.investmentFen || 0);

    container.innerHTML = `
      <div class="page-header">
        <div class="page-title-wrap">
          <h1 class="page-title">${tr('记账', 'Bookkeeping')}</h1>
          <span class="badge">CNY · ${esc(v.today)}</span>
        </div>
        <div class="toolbar">
          <button type="button" class="btn btn-primary btn-sm" id="btn-bk-add">${icon('plus', 'icon-sm')} ${tr('记一笔 (Ctrl+N)', 'New Entry')}</button>
          <button type="button" class="btn btn-sm" id="btn-bk-opening">${tr('期初现金', 'Opening')}</button>
          <button type="button" class="btn btn-sm" id="btn-bk-budget">${tr('月度预算', 'Budget')}</button>
          <button type="button" class="btn btn-sm" id="btn-bk-cats">${tr('管理分类', 'Categories')}</button>
          <button type="button" class="btn btn-sm" id="btn-bk-exp-m">${icon('table', 'icon-sm')} ${tr('导出本月 Excel', 'Export Month')}</button>
          <button type="button" class="btn btn-sm" id="btn-bk-exp-y">${icon('table', 'icon-sm')} ${tr('导出全年 Excel', 'Export Year')}</button>
          <button type="button" class="btn btn-sm" id="btn-bk-port">${icon('briefcase', 'icon-sm')} ${tr('我的持仓', 'Portfolio')}</button>
        </div>
      </div>

      ${v.investmentIssue ? `<div class="banner banner-warn" role="status"><span>${tr('持仓联动待核对', 'Portfolio sync notice')}: ${esc(v.investmentIssue)}</span></div>` : ''}

      <div class="row-gap" style="margin-bottom:12px">
        <span class="muted">${tr('月份', 'Month')}:</span>
        <button type="button" class="btn btn-xs" id="btn-m-prev" aria-label="${tr('上一个月', 'Previous month')}">${icon('chevronLeft', 'icon-sm')}</button>
        <strong class="num" style="font-size:0.9375rem">${esc(v.month)}</strong>
        <button type="button" class="btn btn-xs" id="btn-m-next" aria-label="${tr('下一个月', 'Next month')}">${icon('chevronRight', 'icon-sm')}</button>
        <button type="button" class="btn btn-xs" id="btn-m-now">${tr('本月', 'This Month')}</button>
      </div>

      <div class="summary-grid">
        <button type="button" class="stat-card stat-card-btn highlight clickable" id="card-bk-cash">
          <div class="stat-label"><span>${tr('记账总现金 · 截至今日', 'Ledger Cash · As of Today')}</span><span class="subtle" aria-hidden="true">${icon('edit', 'icon-sm')}</span></div>
          <div class="stat-value">${reconciled ? (v.cashFen === null || v.cashFen === undefined ? tr('待补录', 'Not set') : fmtFen(v.cashFen)) : tr('待核对', 'Pending')}</div>
          <div class="stat-sub">${v.opening?.date ? tr('基准日 ', 'Opening ') + esc(v.opening.date) : tr('点击设置期初余额', 'Click to set opening')}</div>
        </button>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('当月收入', 'Monthly Income')}</span></div>
          <div class="stat-value teal-color">${fmtFen(v.monthly.incomeFen)}</div>
          <div class="stat-sub">${esc(v.month)}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('当月花销', 'Monthly Spending')}</span></div>
          <div class="stat-value orange-color">${fmtFen(v.monthly.expenseFen)}</div>
          <div class="stat-sub">${tr('仅统计实际消费', 'Consumption only')}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('当月投资转入', 'Invested This Month')}</span></div>
          <div class="stat-value purple-color">${reconciled ? fmtFen(v.monthly.investmentFen) : '—'}</div>
          <div class="stat-sub">${tr('与持仓账户同步', 'Synced with Portfolio')}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label"><span>${tr('当月净现金流', 'Net Cash Flow')}</span></div>
          <div class="stat-value">${reconciled ? fmtFen(v.monthly.netFen, true) : '—'}</div>
          <div class="stat-sub">${tr('现金流出', 'Cash out')} ${reconciled ? fmtFen(cashOut) : '—'}</div>
        </div>
      </div>

      <div class="card">
        <div class="row-between">
          <div class="row-gap">
            <strong>${tr('月度支出预算', 'Monthly Spending Budget')}</strong>
            <span class="badge" style="color:${budgetColor}">${esc(budgetStates[b.state] || b.state)}</span>
          </div>
          <div class="row-gap">
            ${ratioPct ? `<strong class="num" style="color:${budgetColor}">${ratioPct}</strong>` : ''}
            <button type="button" class="btn btn-xs" id="btn-bk-edit-budget">${icon('edit', 'icon-sm')} ${tr('编辑预算', 'Edit')}</button>
          </div>
        </div>
        <div class="progress-track" role="progressbar" aria-label="${tr('月度预算进度', 'Monthly budget usage')}" aria-valuenow="${Math.round(fillPct)}" aria-valuemin="0" aria-valuemax="100"><div class="progress-fill" style="width:${fillPct}%;background:${budgetColor}"></div></div>
        <div class="subtle num row-gap" style="gap:18px">
          <span>${tr('预算', 'Limit')}: ${b.limitFen !== null && b.limitFen !== undefined ? fmtFen(b.limitFen) : '—'}</span>
          <span>${tr('已用', 'Used')}: ${fmtFen(b.usedFen)}</span>
          ${b.remainingFen !== null && b.remainingFen !== undefined
            ? (b.remainingFen < 0
                ? `<span class="down-color">${tr('超支', 'Over by')}: ${fmtFen(-b.remainingFen)}</span>`
                : `<span>${tr('剩余', 'Remaining')}: ${fmtFen(b.remainingFen)}</span>`)
            : ''}
        </div>
      </div>

      <div style="margin-bottom:12px">
        <div class="segmented" id="bk-tabs" role="tablist" aria-label="${tr('记账视图切换', 'Bookkeeping views')}">
          <button type="button" role="tab" class="seg-btn ${S.bookTab === 'entries' ? 'active' : ''}" aria-selected="${S.bookTab === 'entries'}" data-t="entries">${tr('每日流水', 'Daily Entries')}</button>
          <button type="button" role="tab" class="seg-btn ${S.bookTab === 'month' ? 'active' : ''}" aria-selected="${S.bookTab === 'month'}" data-t="month">${tr('月报与分类', 'Monthly Report')}</button>
          <button type="button" role="tab" class="seg-btn ${S.bookTab === 'year' ? 'active' : ''}" aria-selected="${S.bookTab === 'year'}" data-t="year">${tr('年报与走势', 'Annual Report')}</button>
        </div>
      </div>

      <div id="bk-tab-body"></div>
    `;

    document.getElementById('btn-bk-add').onclick = () => openEntryModal(null);
    document.getElementById('btn-bk-opening').onclick = openOpeningModal;
    document.getElementById('card-bk-cash').onclick = openOpeningModal;
    document.getElementById('btn-bk-budget').onclick = openBudgetModal;
    document.getElementById('btn-bk-edit-budget').onclick = openBudgetModal;
    document.getElementById('btn-bk-cats').onclick = openCategoriesModal;
    document.getElementById('btn-bk-exp-m').onclick = () => exportBookExcel('month', v.month);
    document.getElementById('btn-bk-exp-y').onclick = () => exportBookExcel('year', String(v.year));
    document.getElementById('btn-bk-port').onclick = () => app.setView('portfolio');

    document.getElementById('btn-m-prev').onclick = () => { S.bookQuery.month = shiftMonth(v.month, -1); S.bookQuery.offset = 0; load(); };
    document.getElementById('btn-m-next').onclick = () => { S.bookQuery.month = shiftMonth(v.month, 1); S.bookQuery.offset = 0; load(); };
    document.getElementById('btn-m-now').onclick = () => { S.bookQuery.month = v.today.slice(0, 7); S.bookQuery.offset = 0; load(); };

    container.querySelectorAll('#bk-tabs .seg-btn').forEach((btn) => {
      btn.onclick = () => {
        S.bookTab = btn.dataset.t;
        S.bookChartHover = null;
        S.bookChartPinned = null;
        render(container);
      };
    });

    const body = document.getElementById('bk-tab-body');
    if (S.bookTab === 'entries') renderEntriesTab(body, v);
    else if (S.bookTab === 'month') renderMonthTab(body, v);
    else renderYearTab(body, v);
  }

  function renderEntriesTab(body, v) {
    const app = A();
    const { state: S, esc, tr, en, fmtFen, icon } = app;
    const filtered = !!(S.bookQuery.type || S.bookQuery.categoryId || S.bookQuery.search);
    const primaries = (v.categories || []).filter((c) => !c.parentId && (!S.bookQuery.type || c.type === S.bookQuery.type));
    const byParent = new Map();
    (v.categories || []).forEach((c) => {
      if (c.parentId) {
        if (!byParent.has(c.parentId)) byParent.set(c.parentId, []);
        byParent.get(c.parentId).push(c);
      }
    });

    const grouped = new Map();
    (v.entries || []).forEach((e) => {
      if (!grouped.has(e.date)) grouped.set(e.date, []);
      grouped.get(e.date).push(e);
    });
    const days = [...grouped.keys()].sort((a, b) => (a < b ? 1 : -1));

    body.innerHTML = `
      <div class="card">
        <div class="toolbar" style="margin-bottom:12px">
          <select id="bk-f-type" aria-label="${tr('按收支类型筛选', 'Filter by entry type')}">
            <option value="">${tr('全部类型', 'All Types')}</option>
            <option value="expense" ${S.bookQuery.type === 'expense' ? 'selected' : ''}>${tr('花销', 'Spending')}</option>
            <option value="income" ${S.bookQuery.type === 'income' ? 'selected' : ''}>${tr('收入', 'Income')}</option>
            <option value="investment_transfer" ${S.bookQuery.type === 'investment_transfer' ? 'selected' : ''}>${tr('投资转入', 'Investment Transfer')}</option>
          </select>
          <select id="bk-f-cat" aria-label="${tr('按分类筛选', 'Filter by category')}" ${S.bookQuery.type === 'investment_transfer' ? 'disabled' : ''}>
            <option value="">${tr('全部分类', 'All Categories')}</option>
            ${primaries.map((p) => {
              const subs = byParent.get(p.id) || [];
              return `<option value="${esc(p.id)}" ${S.bookQuery.categoryId === p.id ? 'selected' : ''}>${esc(catLabel(p, en()))}${subs.length ? tr('（全部）', ' (all)') : ''}${p.archived ? tr('（归档）', ' (archived)') : ''}</option>` +
                subs.map((s) => `<option value="${esc(s.id)}" ${S.bookQuery.categoryId === s.id ? 'selected' : ''}>   └ ${esc(catLabel(s, en()))}${s.archived ? tr('（归档）', ' (archived)') : ''}</option>`).join('');
            }).join('')}
          </select>
          <input type="text" id="bk-f-search" aria-label="${tr('搜索备注、分类或持仓账户', 'Search note, category or account')}" placeholder="${tr('搜索备注、分类或持仓账户…', 'Search note, category or account…')}" value="${esc(S.bookQuery.search)}" style="flex:1;min-width:160px">
          ${filtered ? `<button type="button" class="btn btn-sm" id="bk-f-clear">${tr('清除筛选', 'Clear')}</button>` : ''}
        </div>

        ${days.length === 0 ? `<div class="muted" style="padding:18px 0;text-align:center">${filtered ? tr('没有匹配的流水', 'No matching entries') : tr('本月暂无流水，点击「记一笔」开始记录。', 'No entries this month.')}</div>` : days.map((day) => {
          const t = (v.dayTotals && v.dayTotals[day]) || {};
          return `
            <div style="margin-bottom:14px">
              <div class="row-between" style="padding:6px 8px;background:var(--surface-2);border-radius:6px;margin-bottom:4px">
                <strong>${esc(day)}</strong>
                <span class="subtle num">
                  ${filtered ? tr('筛选小计', 'Filtered subtotal') : tr('当日小计', 'Day subtotal')} ·
                  ${tr('收', 'In')} ${fmtFen(t.incomeFen || 0)} ·
                  ${tr('花销', 'Spent')} ${fmtFen(t.expenseFen || 0)}
                  ${t.investmentFen ? `· ${tr('投资', 'Invested')} ${fmtFen(t.investmentFen)}` : ''}
                  · ${tr('净', 'Net')} ${fmtFen(t.netFen || 0, true)}
                </span>
              </div>
              <div class="table-wrap">
                <table>
                  <tbody>
                    ${grouped.get(day).map((row) => {
                      const isInv = row.type === 'investment_transfer';
                      const isInc = row.type === 'income';
                      const badgeCls = isInv ? 'badge-purple' : (isInc ? 'badge-green' : 'badge-orange');
                      const typeLbl = isInv ? tr('投资转入', 'Invest Transfer') : (isInc ? tr('收入', 'Income') : tr('花销', 'Spending'));
                      return `
                        <tr>
                          <td style="width:96px"><span class="badge ${badgeCls}">${typeLbl}</span></td>
                          <td style="width:200px">
                            ${isInv
                              ? `<button type="button" class="btn btn-xs" data-go-port="1">${icon('arrowUpRight', 'icon-sm')} ${esc(row.portfolioAccount)}</button>`
                              : esc(catPath(v, row.categoryId, en()))}
                          </td>
                          <td class="muted">${esc(row.note || '')}</td>
                          <td class="r" style="width:120px"><strong class="${isInc ? 'teal-color' : isInv ? 'purple-color' : ''}">${isInc ? '+' : '−'}${fmtFen(row.amountFen)}</strong></td>
                          <td class="r" style="width:120px">
                            <div class="actions-cell">
                              <button type="button" class="btn btn-xs" data-ed-e="${esc(row.id)}">${tr('编辑', 'Edit')}</button>
                              <button type="button" class="btn btn-xs btn-danger" data-rm-e="${esc(row.id)}">${isInv ? tr('撤销', 'Undo') : tr('删除', 'Del')}</button>
                            </div>
                          </td>
                        </tr>
                      `;
                    }).join('')}
                  </tbody>
                </table>
              </div>
            </div>
          `;
        }).join('')}

        ${v.count > v.pageSize ? `
          <div class="row-between" style="margin-top:8px">
            <button type="button" class="btn btn-sm" id="bk-prev" ${v.offset === 0 ? 'disabled' : ''}>${tr('上一页', 'Prev')}</button>
            <span class="subtle num">${v.offset + 1}–${v.offset + v.entries.length} / ${v.count}</span>
            <button type="button" class="btn btn-sm" id="bk-next" ${v.offset + v.pageSize >= v.count ? 'disabled' : ''}>${tr('下一页', 'Next')}</button>
          </div>
        ` : ''}
      </div>
    `;

    document.getElementById('bk-f-type').onchange = (e) => { S.bookQuery.type = e.target.value; S.bookQuery.categoryId = ''; S.bookQuery.offset = 0; load(); };
    document.getElementById('bk-f-cat').onchange = (e) => { S.bookQuery.categoryId = e.target.value; S.bookQuery.offset = 0; load(); };
    let searchTimer = null;
    document.getElementById('bk-f-search').oninput = (e) => {
      S.bookQuery.search = e.target.value;
      S.bookQuery.offset = 0;
      clearTimeout(searchTimer);
      searchTimer = setTimeout(load, 260);
    };
    const clearBtn = document.getElementById('bk-f-clear');
    if (clearBtn) clearBtn.onclick = () => { S.bookQuery.type = ''; S.bookQuery.categoryId = ''; S.bookQuery.search = ''; S.bookQuery.offset = 0; load(); };
    body.querySelectorAll('[data-go-port]').forEach((b) => { b.onclick = () => app.setView('portfolio'); });
    body.querySelectorAll('[data-ed-e]').forEach((b) => {
      const row = (v.entries || []).find((x) => x.id === b.dataset.edE);
      b.onclick = () => openEntryModal(row);
    });
    body.querySelectorAll('[data-rm-e]').forEach((b) => {
      const row = (v.entries || []).find((x) => x.id === b.dataset.rmE);
      b.onclick = async () => {
        const isInv = row.type === 'investment_transfer';
        const ok = await app.confirmModal({
          title: isInv ? tr('撤销投资转入', 'Undo Investment Transfer') : tr('删除流水', 'Delete Entry'),
          message: isInv
            ? tr('撤销该笔投资转入？记账现金与对应持仓入金将一并撤销。', 'Undo this investment transfer? Both bookkeeping cash and portfolio deposit will revert.')
            : tr('确认删除这笔流水？现金与预算将同步重算。', 'Delete this entry? Cash and budget will recalculate.'),
          confirmText: isInv ? tr('确认撤销', 'Undo') : tr('确认删除', 'Delete'),
          danger: true,
        });
        if (!ok) return;
        try {
          await mutate('delete', { id: row.id });
          app.toast(tr('已删除', 'Deleted'), 'ok');
        } catch (e) { app.toast(e.message, 'err'); }
      };
    });
    const prevBtn = document.getElementById('bk-prev');
    if (prevBtn) prevBtn.onclick = () => { S.bookQuery.offset = Math.max(0, v.offset - v.pageSize); load(); };
    const nextBtn = document.getElementById('bk-next');
    if (nextBtn) nextBtn.onclick = () => { S.bookQuery.offset = v.offset + v.pageSize; load(); };
  }

  function renderBreakdownHTML(view, list, title, emptyText) {
    const { esc, en, fmtFen } = A();
    const catById = new Map((view.categories || []).map((c) => [c.id, c]));
    const nameOf = (id) => {
      const c = catById.get(id);
      return c ? catLabel(c, en()) : id;
    };
    return `
      <div class="card">
        <div class="card-header"><h2 class="card-title">${esc(title)}</h2></div>
        ${(list && list.length) ? list.map((g) => `
          <div class="breakdown-row" style="border-bottom:1px solid var(--border)">
            <strong>${esc(nameOf(g.categoryId))}</strong>
            <span class="num"><strong>${fmtFen(g.amountFen)}</strong> <span class="subtle">(${((g.ratio || 0) * 100).toFixed(1)}%)</span></span>
          </div>
          ${(g.subcategories || []).map((c) => `
            <div class="breakdown-row breakdown-sub">
              <span>└ ${esc(nameOf(c.categoryId))}</span>
              <span class="num">${fmtFen(c.amountFen)} (${((c.ratio || 0) * 100).toFixed(1)}%)</span>
            </div>
          `).join('')}
        `).join('') : `<div class="muted">${esc(emptyText)}</div>`}
      </div>
    `;
  }

  function renderMonthTab(body, v) {
    const { tr } = A();
    body.innerHTML = `
      <div class="card">
        <div class="card-header">
          <h2 class="card-title">${tr('每日收支与净现金流趋势', 'Daily Income, Spending & Net Cash Flow')} · ${v.month}</h2>
          <span class="subtle">${tr('完整自然日（含周末与闰日）', 'Full calendar days')}</span>
        </div>
        <div class="chart-readout" id="bk-m-readout">${tr('悬停、拖动或方向键查看当日收支，单击固定', 'Hover, drag or use ←/→ keys to inspect a day')}</div>
        <div class="chart-box" tabindex="0" id="bk-m-box" aria-label="${tr('月度每日收支图，使用左右方向键巡检', 'Monthly daily cash flow chart, use arrow keys to inspect')}"><canvas id="bk-m-canvas"></canvas></div>
      </div>
      <div class="split-cols">
        ${renderBreakdownHTML(v, v.expenseBreakdown, tr('月度支出分类明细 (一级 / 二级)', 'Monthly Expense Breakdown (L1 / L2)'), tr('本月暂无支出', 'No expenses this month'))}
        ${renderBreakdownHTML(v, v.incomeBreakdown, tr('月度收入分类明细 (一级 / 二级)', 'Monthly Income Breakdown (L1 / L2)'), tr('本月暂无收入', 'No income this month'))}
      </div>
    `;
    bindBookChart('bk-m-canvas', 'bk-m-box', 'bk-m-readout', v.days || [], 'flow');
  }

  function renderYearTab(body, v) {
    const app = A();
    const { state: S, tr, fmtFen, icon } = app;
    body.innerHTML = `
      <div class="row-gap" style="margin-bottom:12px">
        <span class="muted">${tr('报表年份', 'Year')}:</span>
        <button type="button" class="btn btn-xs" id="btn-y-prev" aria-label="${tr('上一年', 'Previous year')}">${icon('chevronLeft', 'icon-sm')}</button>
        <strong class="num" style="font-size:0.9375rem">${v.year}</strong>
        <button type="button" class="btn btn-xs" id="btn-y-next" aria-label="${tr('下一年', 'Next year')}">${icon('chevronRight', 'icon-sm')}</button>
        <button type="button" class="btn btn-xs" id="btn-y-now">${tr('今年', 'This Year')}</button>
        <span class="subtle" style="margin-left:8px">
          ${tr('全年收入', 'Income')} ${fmtFen(v.annual.incomeFen)} ·
          ${tr('全年花销', 'Spending')} ${fmtFen(v.annual.expenseFen)} ·
          ${tr('全年投资转入', 'Invested')} ${fmtFen(v.annual.investmentFen)} ·
          ${tr('净结余', 'Net')} ${fmtFen(v.annual.netFen, true)}
        </span>
      </div>
      <div class="split-cols">
        <div class="card">
          <div class="card-header"><h2 class="card-title">${tr('1–12月收支与净结余 (支持负结余)', 'Monthly Flow & Net Balance')}</h2></div>
          <div class="chart-readout" id="bk-y-flow-readout">${tr('悬停、拖动或方向键查看某月收支', 'Hover, drag or use ←/→ keys to inspect a month')}</div>
          <div class="chart-box" tabindex="0" id="bk-y-flow-box" aria-label="${tr('年度月收支与净结余图，使用左右方向键巡检', 'Annual monthly flow chart, use arrow keys to inspect')}"><canvas id="bk-y-flow-canvas"></canvas></div>
        </div>
        <div class="card">
          <div class="card-header"><h2 class="card-title">${tr('月末现金走势', 'Month-End Cash Trend')}</h2></div>
          <div class="chart-readout" id="bk-y-cash-readout">${tr('年末现金', 'Year-end cash')}: <strong>${fmtFen(v.yearCashFen)}</strong></div>
          <div class="chart-box" tabindex="0" id="bk-y-cash-box" aria-label="${tr('年度月末现金走势图，使用左右方向键巡检', 'Annual month-end cash trend chart, use arrow keys to inspect')}"><canvas id="bk-y-cash-canvas"></canvas></div>
        </div>
      </div>
      <div class="split-cols">
        ${renderBreakdownHTML(v, v.annualExpenseBreakdown, tr('年度支出分类汇总 (一级 / 二级)', 'Annual Expense Breakdown'), tr('本年暂无支出', 'No annual expenses'))}
        ${renderBreakdownHTML(v, v.annualIncomeBreakdown, tr('年度收入分类汇总 (一级 / 二级)', 'Annual Income Breakdown'), tr('本年暂无收入', 'No annual income'))}
      </div>
    `;
    document.getElementById('btn-y-prev').onclick = () => { S.bookQuery.year = v.year - 1; load(); };
    document.getElementById('btn-y-next').onclick = () => { S.bookQuery.year = v.year + 1; load(); };
    document.getElementById('btn-y-now').onclick = () => { S.bookQuery.year = Number(v.today.slice(0, 4)); load(); };
    bindBookChart('bk-y-flow-canvas', 'bk-y-flow-box', 'bk-y-flow-readout', v.months || [], 'flow');
    bindBookChart('bk-y-cash-canvas', 'bk-y-cash-box', 'bk-y-cash-readout', v.months || [], 'cash');
  }

  function bindBookChart(canvasId, boxId, readoutId, points, mode) {
    const { tr, fmtFen } = A();
    const canvas = document.getElementById(canvasId);
    const box = document.getElementById(boxId);
    const readout = document.getElementById(readoutId);
    if (!canvas) return;
    let hover = null, pinned = null;
    const draw = () => {
      const idx = hover !== null ? hover : pinned;
      let ariaSummary = mode === 'cash' ? tr('现金走势图', 'Cash trend chart') : tr('收支与净现金流图', 'Cash flow chart');
      if (readout && idx !== null && points[idx]) {
        const p = points[idx];
        const t = p.totals;
        if (mode === 'cash') {
          ariaSummary = `${p.date} ${tr('期末现金', 'Ending Cash')} ${fmtFen(p.cashFen)}`;
          readout.innerHTML = `<strong>${p.date}</strong> · ${tr('期末现金', 'Ending Cash')}: <strong>${fmtFen(p.cashFen)}</strong>`;
        } else if (t) {
          ariaSummary = `${p.date} ${tr('收入', 'In')} ${fmtFen(t.incomeFen)} ${tr('花销', 'Spent')} ${fmtFen(t.expenseFen)} ${tr('净', 'Net')} ${fmtFen(t.netFen, true)}`;
          readout.innerHTML = `<strong>${p.date}</strong> · ${tr('收入', 'In')} <span class="teal-color">${fmtFen(t.incomeFen)}</span> · ${tr('花销', 'Spent')} <span class="orange-color">${fmtFen(t.expenseFen)}</span> · ${tr('投资', 'Inv')} <span class="purple-color">${fmtFen(t.investmentFen || 0)}</span> · ${tr('净', 'Net')} <strong>${fmtFen(t.netFen, true)}</strong>`;
        } else {
          ariaSummary = `${p.date} ${tr('未来日期', 'Future date')}`;
          readout.innerHTML = `<strong>${p.date}</strong> · <span class="muted">${tr('未来日期', 'Future date')}</span>`;
        }
      }
      window.SamuelCharts.renderBookkeepingChart(canvas, points, { mode, activeIndex: idx, ariaLabel: ariaSummary });
    };
    draw();
    window.SamuelCharts.bindChartInteraction(canvas, box, {
      getHover: () => hover,
      setHover: (v) => { hover = v; },
      getPinned: () => pinned,
      setPinned: (v) => { pinned = v; },
      getCount: () => points.length,
      onDraw: draw,
    });
  }

  // --- Modals: Entry / Opening / Budget / Categories ---
  function openEntryModal(editRow) {
    const app = A();
    const { state: S, esc, tr, en } = app;
    const v = S.bookView;
    if (!v) return;
    const type = editRow ? editRow.type : 'expense';
    const cats = (v.categories || []).filter((c) => !c.archived || (editRow && c.id === editRow.categoryId));
    const portAccounts = (v.portfolioAccounts && v.portfolioAccounts.length) ? v.portfolioAccounts : ['默认账户'];

    app.openModal(`
      <div class="modal-head">
        <h3>${editRow ? tr('编辑流水', 'Edit Entry') : tr('记一笔', 'New Entry')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-grid">
          <div class="form-field">
            <label for="be-type">${tr('类型', 'Type')}</label>
            <select id="be-type">
              <option value="expense" ${type === 'expense' ? 'selected' : ''}>${tr('花销 (消费支出)', 'Spending')}</option>
              <option value="income" ${type === 'income' ? 'selected' : ''}>${tr('收入', 'Income')}</option>
              <option value="investment_transfer" ${type === 'investment_transfer' ? 'selected' : ''}>${tr('投资转入 (同步至持仓账户)', 'Investment Transfer → Portfolio')}</option>
            </select>
          </div>
          <div class="form-field">
            <label for="be-date">${tr('日期', 'Date')}</label>
            <input type="date" id="be-date" value="${esc(editRow ? editRow.date : v.today)}" max="${esc(v.today)}">
          </div>
          <div class="form-field">
            <label for="be-amt">${tr('金额 (人民币元)', 'Amount (CNY)')}</label>
            <input type="number" step="0.01" min="0.01" id="be-amt" value="${editRow ? (editRow.amountFen / 100).toFixed(2) : ''}" placeholder="0.00" autofocus>
          </div>
          <div class="form-field" id="be-cat-wrap">
            <label for="be-cat">${tr('分类', 'Category')}</label>
            <select id="be-cat"></select>
          </div>
          <div class="form-field" id="be-acc-wrap" style="display:none">
            <label for="be-acc">${tr('目标持仓账户', 'Target Portfolio Account')}</label>
            <input type="text" id="be-acc" list="bk-port-accs" value="${esc(editRow?.portfolioAccount || portAccounts[0])}">
            <datalist id="bk-port-accs">${portAccounts.map((a) => `<option value="${esc(a)}">`).join('')}</datalist>
          </div>
          <div class="form-field full">
            <label for="be-note">${tr('备注', 'Note')}</label>
            <input type="text" id="be-note" value="${esc(editRow?.note || '')}">
          </div>
        </div>
        <div id="be-shift-wrap" style="display:none;margin-top:10px" class="banner banner-warn">
          <div style="width:100%">
            <label for="be-shift-open" style="display:block;margin-bottom:6px">${tr('所选日期早于当前期初基准日，可在此直接前移期初日期并确认新期初余额：', 'Date is earlier than opening date. Confirm shifted opening balance:')}</label>
            <input type="number" step="0.01" id="be-shift-open" placeholder="${tr('新期初余额 (元)', 'New opening balance (CNY)')}" style="width:200px">
          </div>
        </div>
        <div id="be-err" class="field-err" role="alert"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('保存', 'Save')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        const typeEl = dlg.querySelector('#be-type');
        const dateEl = dlg.querySelector('#be-date');
        const catEl = dlg.querySelector('#be-cat');
        const fillCats = () => {
          const t = typeEl.value;
          const isInv = t === 'investment_transfer';
          dlg.querySelector('#be-cat-wrap').style.display = isInv ? 'none' : '';
          dlg.querySelector('#be-acc-wrap').style.display = isInv ? '' : 'none';
          if (!isInv) {
            const prims = cats.filter((c) => c.type === t && !c.parentId);
            let html = '';
            prims.forEach((p) => {
              const subs = cats.filter((c) => c.parentId === p.id);
              html += `<option value="${esc(p.id)}">${esc(catLabel(p, en()))}</option>`;
              subs.forEach((s) => {
                html += `<option value="${esc(s.id)}">  └ ${esc(catLabel(s, en()))}</option>`;
              });
            });
            catEl.innerHTML = html;
            if (editRow && editRow.categoryId) catEl.value = editRow.categoryId;
          }
          checkShift();
        };
        const checkShift = () => {
          const isInv = typeEl.value === 'investment_transfer';
          const needShift = !isInv && v.opening?.amountFen !== null && v.opening?.amountFen !== undefined && dateEl.value && dateEl.value < v.opening.date;
          dlg.querySelector('#be-shift-wrap').style.display = needShift ? '' : 'none';
        };
        typeEl.onchange = fillCats;
        dateEl.onchange = checkShift;
        fillCats();

        dlg.querySelector('#m-save').onclick = async () => {
          const errEl = dlg.querySelector('#be-err');
          errEl.textContent = '';
          const amtYuan = Number(dlg.querySelector('#be-amt').value);
          if (!Number.isFinite(amtYuan) || amtYuan <= 0) {
            errEl.textContent = tr('请输入大于 0 的金额', 'Enter a positive amount');
            return;
          }
          const amountFen = Math.round(amtYuan * 100);
          const t = typeEl.value;
          const fields = {
            id: editRow ? editRow.id : ('bk-' + Date.now() + '-' + Math.random().toString(36).slice(2, 7)),
            date: dateEl.value,
            type: t,
            amountFen,
            categoryId: t === 'investment_transfer' ? '' : catEl.value,
            portfolioAccount: t === 'investment_transfer' ? dlg.querySelector('#be-acc').value.trim() : '',
            note: dlg.querySelector('#be-note').value.trim(),
          };
          const shiftRaw = dlg.querySelector('#be-shift-open').value.trim();
          if (dlg.querySelector('#be-shift-wrap').style.display !== 'none' && shiftRaw !== '') {
            fields.openingDate = dateEl.value;
            fields.openingAmountFen = Math.round(Number(shiftRaw) * 100);
          }
          try {
            await mutate(editRow ? 'edit' : 'add', fields);
            app.closeModal();
            app.toast(tr('流水已保存', 'Entry saved'), 'ok');
          } catch (e) { errEl.textContent = e.message; }
        };
      },
    });
  }

  function openOpeningModal() {
    const app = A();
    const { state: S, esc, tr } = app;
    const v = S.bookView;
    const open = (v && v.opening) || {};
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('设置记账期初现金', 'Opening Cash Balance')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <p class="muted" style="margin-top:0">${tr('期初余额是基准日首笔流水发生前的生活现金。填 0 代表真实零余额，留空代表待补录。', 'Opening balance before the first entry on the baseline date. Enter 0 for zero balance, or leave blank for unset.')}</p>
        <div class="form-grid">
          <div class="form-field"><label for="bo-date">${tr('期初基准日期', 'Baseline Date')}</label><input type="date" id="bo-date" value="${esc(open.date || v.today)}" max="${esc(v.today)}"></div>
          <div class="form-field"><label for="bo-amt">${tr('期初现金 (元，留空=待补录)', 'Opening Amount (CNY, blank=unset)')}</label><input type="number" step="0.01" id="bo-amt" value="${open.amountFen !== null && open.amountFen !== undefined ? (open.amountFen / 100).toFixed(2) : ''}" autofocus></div>
        </div>
        <div id="bo-err" class="field-err" role="alert"></div>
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
          const raw = dlg.querySelector('#bo-amt').value.trim();
          const fields = { date: dlg.querySelector('#bo-date').value, amountFen: raw === '' ? null : Math.round(Number(raw) * 100) };
          try {
            await mutate('opening', fields);
            app.closeModal();
            app.toast(tr('期初设置已更新', 'Opening updated'), 'ok');
          } catch (e) { dlg.querySelector('#bo-err').textContent = e.message; }
        };
      },
    });
  }

  function openBudgetModal() {
    const app = A();
    const { state: S, esc, tr } = app;
    const v = S.bookView;
    const limitFen = v.budget && v.budget.limitFen;
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('月度支出预算', 'Monthly Spending Budget')} · ${esc(v.month)}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-field">
          <label for="bb-amt">${tr('本月支出预算上限 (元，留空清除预算)', 'Monthly Budget Limit (CNY, blank to clear)')}</label>
          <input type="number" step="0.01" min="0" id="bb-amt" value="${limitFen !== null && limitFen !== undefined ? (limitFen / 100).toFixed(2) : ''}" autofocus>
        </div>
        ${v.hasPreviousBudget ? `<div style="margin-top:10px"><button type="button" class="btn btn-sm" id="bb-copy">${tr('一键复制上月预算额度', 'Copy Previous Month Budget')}</button></div>` : ''}
        <div id="bb-err" class="field-err" role="alert"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('保存', 'Save')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        const cp = dlg.querySelector('#bb-copy');
        if (cp) cp.onclick = async () => {
          try {
            await mutate('copy_budget', { month: v.month });
            app.closeModal();
            app.toast(tr('已复制上月预算', 'Copied previous month budget'), 'ok');
          } catch (e) { dlg.querySelector('#bb-err').textContent = e.message; }
        };
        dlg.querySelector('#m-save').onclick = async () => {
          const raw = dlg.querySelector('#bb-amt').value.trim();
          try {
            await mutate('budget', { month: v.month, amountFen: raw === '' ? null : Math.round(Number(raw) * 100) });
            app.closeModal();
            app.toast(tr('预算已更新', 'Budget updated'), 'ok');
          } catch (e) { dlg.querySelector('#bb-err').textContent = e.message; }
        };
      },
    });
  }

  function openCategoriesModal() {
    const app = A();
    const { state: S, esc, tr, en, icon } = app;
    const v = S.bookView;
    const prims = (v.categories || []).filter((c) => !c.parentId);
    app.openModal(`
      <div class="modal-head">
        <h3>${tr('收支分类管理 (一级 / 二级)', 'Manage Categories (L1 / L2)')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-grid" style="margin-bottom:14px;padding:10px;background:var(--surface-2);border-radius:8px">
          <div class="form-field">
            <label for="nc-type">${tr('类型', 'Type')}</label>
            <select id="nc-type"><option value="expense">${tr('花销', 'Expense')}</option><option value="income">${tr('收入', 'Income')}</option></select>
          </div>
          <div class="form-field">
            <label for="nc-parent">${tr('归属一级分类 (留空则新建一级)', 'Parent L1 Category (blank for new L1)')}</label>
            <select id="nc-parent"></select>
          </div>
          <div class="form-field">
            <label for="nc-name">${tr('新分类名称', 'New Category Name')}</label>
            <input type="text" id="nc-name" placeholder="${tr('例如：宠物、数码配件', 'e.g. Pets, Gadgets')}">
          </div>
          <div class="form-field" style="justify-content:flex-end">
            <button type="button" class="btn btn-primary" id="btn-nc-add">${icon('plus', 'icon-sm')} ${tr('新增分类', 'Add Category')}</button>
          </div>
        </div>
        <div id="nc-err" class="field-err" role="alert" style="margin-bottom:8px"></div>
        <div class="table-wrap">
          <table>
            <thead><tr><th>${tr('分类', 'Category')}</th><th>${tr('类型', 'Type')}</th><th>${tr('状态', 'Status')}</th><th class="r">${tr('操作', 'Actions')}</th></tr></thead>
            <tbody>
              ${(v.categories || []).map((c) => `
                <tr>
                  <td>${c.parentId ? '&nbsp;&nbsp;└ ' : '<strong>'}${esc(catLabel(c, en()))}${c.parentId ? '' : '</strong>'}</td>
                  <td>${c.type === 'income' ? tr('收入', 'Income') : tr('花销', 'Expense')}</td>
                  <td>${c.builtIn ? `<span class="badge">${tr('内置', 'Built-in')}</span>` : (c.archived ? `<span class="badge badge-orange">${tr('已归档', 'Archived')}</span>` : `<span class="badge badge-green">${tr('自定义', 'Custom')}</span>`)}</td>
                  <td class="r">
                    ${!c.builtIn && !c.archived ? `
                      <div class="actions-cell">
                        <button type="button" class="btn btn-xs" data-ren-c="${esc(c.id)}" data-ren-name="${esc(c.name)}">${tr('改名', 'Rename')}</button>
                        <button type="button" class="btn btn-xs btn-danger" data-arc-c="${esc(c.id)}" data-arc-name="${esc(c.name)}">${tr('归档', 'Archive')}</button>
                      </div>
                    ` : '—'}
                  </td>
                </tr>
              `).join('')}
            </tbody>
          </table>
        </div>
      </div>
      <div class="modal-foot"><button type="button" class="btn" id="m-done">${tr('完成', 'Done')}</button></div>
    `, {
      wide: true,
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-done').onclick = app.closeModal;
        const typeEl = dlg.querySelector('#nc-type');
        const parEl = dlg.querySelector('#nc-parent');
        const fillParents = () => {
          const t = typeEl.value;
          parEl.innerHTML = `<option value="">${tr('无（作为一级分类）', 'None (Primary L1)')}</option>` +
            prims.filter((p) => p.type === t && !p.archived).map((p) => `<option value="${esc(p.id)}">${esc(catLabel(p, en()))}</option>`).join('');
        };
        typeEl.onchange = fillParents;
        fillParents();

        dlg.querySelector('#btn-nc-add').onclick = async () => {
          const name = dlg.querySelector('#nc-name').value.trim();
          if (!name) return;
          try {
            await mutate('add_category', {
              id: 'cat-' + Date.now() + '-' + Math.random().toString(36).slice(2, 6),
              type: typeEl.value,
              parentId: parEl.value,
              name,
            });
            openCategoriesModal();
            app.toast(tr('已添加分类', 'Category added'), 'ok');
          } catch (e) { dlg.querySelector('#nc-err').textContent = e.message; }
        };
        dlg.querySelectorAll('[data-ren-c]').forEach((b) => {
          b.onclick = async () => {
            const name = await app.promptModal({
              title: tr('重命名分类', 'Rename Category'),
              label: tr('输入新的分类名称', 'New category name'),
              initialValue: b.dataset.renName || '',
              confirmText: tr('保存', 'Save'),
            });
            if (!name || !name.trim()) return;
            try {
              await mutate('rename_category', { id: b.dataset.renC, name: name.trim() });
              openCategoriesModal();
            } catch (e) { dlg.querySelector('#nc-err').textContent = e.message; }
          };
        });
        dlg.querySelectorAll('[data-arc-c]').forEach((b) => {
          b.onclick = async () => {
            const ok = await app.confirmModal({
              title: tr('归档分类', 'Archive Category'),
              message: tr(`确认归档「${b.dataset.arcName || ''}」？归档后不再作为新建默认选项，历史记录仍可筛选查询。`, `Archive "${b.dataset.arcName || ''}"? Historical entries remain searchable.`),
              confirmText: tr('确认归档', 'Archive'),
              danger: true,
            });
            if (!ok) return;
            try {
              await mutate('archive_category', { id: b.dataset.arcC });
              openCategoriesModal();
            } catch (e) { dlg.querySelector('#nc-err').textContent = e.message; }
          };
        });
      },
    });
  }

  async function exportBookExcel(scope, period) {
    const app = A();
    const { state: S, tr } = app;
    const v = S.bookView;
    if (!v) return;
    const body = {
      scope,
      period,
      expectedRevision: v.revision,
      expectedPortfolioRevision: v.portfolioRevision,
      query: S.bookQuery,
      useNative: !!(S.frame && S.frame.nativeDialogs),
    };
    try {
      if (body.useNative) {
        const res = await app.api('/api/bookkeeping/export-xlsx', { body });
        if (!res.cancelled) app.toast(tr('已导出记账 Excel: ', 'Exported: ') + res.filename, 'ok');
        return;
      }
      const res = await app.api('/api/bookkeeping/export-xlsx', { body, blob: true });
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `Samuel_Bookkeeping_${period}.xlsx`;
      a.click();
      URL.revokeObjectURL(url);
      app.toast(tr('已开始下载记账 Excel', 'Bookkeeping Excel download started'), 'ok');
    } catch (e) { app.toast(e.message, 'err'); }
  }

  window.SamuelBookkeeping = { load, render, openEntryModal };
})();
