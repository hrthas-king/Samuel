// Samuel Finance Workbench: US Market Macro Sentinel, Calibration & Data/Model Settings
(function () {
  const A = () => window.SamuelApp;
  let macroPollTimer = null;

  async function load() {
    const app = A();
    const { state: S } = app;
    try {
      const res = await app.api('/api/sentinel/latest?style=' + encodeURIComponent(S.sentinelStyle));
      S.sentinelReport = res.report;
      S.sentinelCal = res.calibration;
      S.sentinelTask = res.task;
    } catch (e) {
      app.toast(e.message, 'err');
    }
    app.renderView();
  }

  function patchRunningLog(task) {
    const app = A();
    const { tr } = app;
    const logEl = document.getElementById('sent-cli-log');
    if (!logEl) return false;
    const wasAtBottom = logEl.scrollHeight - logEl.scrollTop - logEl.clientHeight < 24;
    const nextText = (task.lines || []).join('\n') || tr('正在获取市场日线、FRED 宏观指标、CNN 恐惧贪婪指数与 48 小时财经快讯…', 'Fetching daily market bars, FRED series, CNN Fear & Greed, and 48h news…');
    if (logEl.textContent !== nextText) {
      logEl.textContent = nextText;
      if (wasAtBottom) logEl.scrollTop = logEl.scrollHeight;
    }
    const cliBtn = document.getElementById('btn-sent-cli');
    if (task.canOpenCli && !cliBtn) {
      return false; // Need full render once to expose the Open CLI button
    }
    return true;
  }

  function startPoll() {
    if (macroPollTimer) return;
    const app = A();
    const { state: S } = app;
    macroPollTimer = setInterval(async () => {
      try {
        const st = await app.api('/api/sentinel/status');
        S.sentinelTask = st.task;
        if (!st.task.running) {
          clearInterval(macroPollTimer);
          macroPollTimer = null;
          await load();
        } else if (S.view === 'sentinel') {
          if (!patchRunningLog(st.task)) {
            app.renderView();
          }
        }
      } catch (_) {
        clearInterval(macroPollTimer);
        macroPollTimer = null;
      }
    }, 1200);
  }

  function render(container) {
    const app = A();
    const { state: S, esc, tr, fmtAmt, fmtPct, icon } = app;
    const r = S.sentinelReport;
    const task = S.sentinelTask || {};
    const running = !!task.running;
    const cal = S.sentinelCal;

    const temp = r ? r.market_temperature : null;
    const tempColor = temp === null ? 'var(--border)' : (temp <= 40 ? 'var(--green)' : temp > 80 ? 'var(--red)' : 'var(--accent)');

    container.innerHTML = `
      <div class="page-header">
        <div class="page-title-wrap">
          <h1 class="page-title">${tr('美股宏观情绪与择时', 'US Market Macro Sentinel')}</h1>
          ${r ? `<span class="badge ${r.analysis_mode === 'llm' ? 'badge-green' : 'badge-orange'}">${esc(r.analysis_mode === 'llm' ? 'LLM + 量化护栏' : tr('纯量化模式', 'Quant Mode'))}</span>` : ''}
        </div>
        <div class="toolbar">
          <div class="segmented" id="sent-style" role="group" aria-label="${tr('择时策略模式', 'Timing Strategy Mode')}">
            <button type="button" class="seg-btn ${S.sentinelStyle === 'left_dca' ? 'active' : ''}" aria-pressed="${S.sentinelStyle === 'left_dca'}" data-s="left_dca">${tr('左侧分批定投 (left_dca)', 'Contrarian DCA')}</button>
            <button type="button" class="seg-btn ${S.sentinelStyle === 'right_confirm' ? 'active' : ''}" aria-pressed="${S.sentinelStyle === 'right_confirm'}" data-s="right_confirm">${tr('右侧反转确认 (right_confirm)', 'Reversal Confirm')}</button>
          </div>
          <button type="button" class="btn btn-primary btn-sm" id="btn-sent-run" ${running ? 'disabled' : ''}>${icon('play', 'icon-sm')} ${tr('运行今日研判', 'Run Analysis')}</button>
          <button type="button" class="btn btn-sm" id="btn-sent-cal" ${running ? 'disabled' : ''}>${icon('ruler', 'icon-sm')} ${tr('回填与胜率', 'Calibrate')}</button>
          <label for="sent-force" class="row-gap" style="font-size:0.8125rem;gap:4px"><input type="checkbox" id="sent-force" ${S.sentinelForce ? 'checked' : ''}> ${tr('强制刷新', 'Force')}</label>
          ${task.canOpenCli ? `<button type="button" class="btn btn-sm" id="btn-sent-cli">${icon('terminal', 'icon-sm')} ${tr('打开 CLI', 'Open CLI')}</button>` : ''}
          ${running ? `<button type="button" class="btn btn-sm btn-danger" id="btn-sent-cancel">${tr('取消', 'Cancel')}</button>` : ''}
          <button type="button" class="btn btn-sm" id="btn-sent-settings">${icon('settings', 'icon-sm')} ${tr('数据与模型设置', 'Settings')}</button>
        </div>
      </div>

      ${task.error ? `<div class="banner banner-err" role="alert"><span>${esc(task.error)}</span></div>` : ''}
      ${running ? `
        <div class="card">
          <div class="card-header"><h2 class="card-title">${tr('正在执行宏观研判…', 'Running macro analysis…')}</h2></div>
          <div class="cli-log" id="sent-cli-log" role="log" aria-live="polite">${esc((task.lines || []).join('\n') || tr('正在获取市场日线、FRED 宏观指标、CNN 恐惧贪婪指数与 48 小时财经快讯…', 'Fetching daily market bars, FRED series, CNN Fear & Greed, and 48h news…'))}</div>
        </div>
      ` : ''}

      ${r ? `
        ${r.credit_data_missing || r.risk_data_throttle_applied ? `<div class="banner banner-warn" role="status"><span class="row-gap">${icon('alert', 'icon-sm')} ${esc(r.risk_data_warning || tr('信用利差缺失或指标覆盖率不足 60%，护栏 E 已限制定投倍率上限为 1.00×。', 'Guardrail E active: DCA multiplier capped at 1.00× due to missing credit data or low coverage.'))}</span></div>` : ''}
        ${r.recession_circuit_breaker_triggered ? `<div class="banner banner-err" role="alert"><span class="row-gap">${icon('stop', 'icon-sm')} ${tr('护栏 B 衰退熔断已触发：高收益信用利差 HY OAS 异常走阔，倍率上限 0.50×。', 'Guardrail B Recession Circuit Breaker triggered: multiplier capped at 0.50×.')}</span></div>` : ''}

        <div class="card">
          <div class="row-between" style="gap:20px">
            <div class="temp-gauge">
              <div class="temp-circle" style="border-color:${tempColor}">
                <span class="big" style="color:${tempColor}">${r.market_temperature}</span>
                <span class="lbl">${tr('风险温度', 'Temp')}</span>
              </div>
              <div>
                <div style="font-size:1.125rem;font-weight:700">${esc(r.action_label_zh || r.action_signal)} <span class="badge badge-accent">${fmtAmt(r.suggested_dca_multiplier)}× ${tr('建议倍率', 'DCA')}</span></div>
                <div class="muted" style="margin-top:4px">
                  ${tr('指数偏好', 'Preference')}: <strong>${esc(r.index_preference)}</strong> ·
                  ${tr('基础量化分', 'Quant Base')}: ${r.quant_base_score} ·
                  ${tr('消息微调', 'News Adj')}: ${r.news_adjustment >= 0 ? '+' : ''}${fmtAmt(r.news_adjustment)} ·
                  ${tr('覆盖率', 'Coverage')}: ${(r.coverage_ratio * 100).toFixed(0)}%
                  ${r.temperature_delta_vs_prev !== null && r.temperature_delta_vs_prev !== undefined ? ` · ${tr('较上次', 'Δ Prev')}: ${r.temperature_delta_vs_prev >= 0 ? '+' : ''}${r.temperature_delta_vs_prev}` : ''}
                </div>
                <div class="subtle" style="margin-top:2px">${tr('观测日期', 'As of')}: ${esc(r.as_of_date)} ${r.spx_close_date ? `· SPX ${esc(r.spx_close_date)}` : ''} ${r.ndx_close_date ? `· NDX ${esc(r.ndx_close_date)}` : ''}</div>
              </div>
            </div>
          </div>
          <p style="margin:12px 0 0">${esc(r.executive_summary)}</p>
          ${r.index_preference_rationale ? `<p class="muted" style="margin:6px 0 0"><strong>${tr('偏好依据', 'Rationale')}:</strong> ${esc(r.index_preference_rationale)}</p>` : ''}
        </div>

        <div class="split-cols">
          <div class="card">
            <div class="card-header"><h2 class="card-title">${tr('情绪与恐慌双锚 (VIX + CNN)', 'Fear & Greed Anchors (VIX + CNN)')}</h2></div>
            <div class="metrics-grid" style="grid-template-columns:repeat(2,1fr)">
              <div class="metric-tile">
                <div class="k">Cboe VIX ${esc(r.fear_indices?.vix?.date || '')}</div>
                <div class="v">${fmtAmt(r.fear_indices?.vix?.level)}</div>
                <div class="subtle">${tr('一年分位', '1Y Pct')}: ${r.fear_indices?.vix?.percentile_1y !== undefined && r.fear_indices?.vix?.percentile_1y !== null ? r.fear_indices.vix.percentile_1y.toFixed(1) + '%' : '—'}</div>
              </div>
              <div class="metric-tile">
                <div class="k">CNN Fear & Greed ${esc(r.fear_indices?.cnn_fear_greed?.date || '')}</div>
                <div class="v">${fmtAmt(r.fear_indices?.cnn_fear_greed?.level)} ${esc(r.fear_indices?.cnn_fear_greed?.rating_zh || '')}</div>
                <div class="subtle">${esc(r.fear_indices?.cnn_fear_greed?.published_at || r.fear_indices?.cnn_fear_greed?.source || '')}</div>
              </div>
            </div>
          </div>

          <div class="card">
            <div class="card-header"><h2 class="card-title">${tr('四大维度拆解与风控护栏 A–E', '4 Dimensions & Guardrails A–E')}</h2></div>
            <div style="font-size:0.8125rem;display:flex;flex-direction:column;gap:6px">
              <div><strong>1. ${tr('恐慌与广度 (40%)', 'Panic & Breadth (40%)')}:</strong> ${fmtAmt(r.dimension_breakdown?.panic_and_breadth?.score)} — <span class="muted">${esc(r.dimension_breakdown?.panic_and_breadth?.summary)}</span></div>
              <div><strong>2. ${tr('美联储与流动性 (30%)', 'Fed & Liquidity (30%)')}:</strong> ${fmtAmt(r.dimension_breakdown?.fed_and_liquidity?.score)} — <span class="muted">${esc(r.dimension_breakdown?.fed_and_liquidity?.summary)}</span></div>
              <div><strong>3. ${tr('系统性信用与趋势 (30%)', 'Systemic Credit (30%)')}:</strong> ${fmtAmt(r.dimension_breakdown?.systemic_credit_risk?.score)} — <span class="muted">${esc(r.dimension_breakdown?.systemic_credit_risk?.summary)}</span></div>
              <div><strong>4. ${tr('消息面微调 (±15)', 'News Adjustment (±15)')}:</strong> ${fmtAmt(r.dimension_breakdown?.news_and_catalysts?.adjustment, true)} (${esc(r.dimension_breakdown?.news_and_catalysts?.fed_tone || '')}) — <span class="muted">${esc(r.dimension_breakdown?.news_and_catalysts?.priced_in_assessment)}</span></div>
            </div>
          </div>
        </div>

        <div class="split-cols">
          <div class="card">
            <div class="card-header"><h2 class="card-title">${tr('核心驱动、事件风险与失效条件', 'Drivers, Event Risks & Invalidation')}</h2></div>
            <div style="font-size:0.8125rem">
              <strong>${tr('核心驱动', 'Key Drivers')}:</strong>
              <ul style="margin:4px 0 8px;padding-left:18px">${(r.key_drivers || []).map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
              <strong>${tr('未来 72 小时高影响事件', 'Upcoming 72h High-Impact Events')}:</strong>
              <ul style="margin:4px 0 8px;padding-left:18px">${(r.upcoming_event_risks || []).map((x) => `<li>${esc(x)}</li>`).join('') || `<li class="muted">${tr('暂无', 'None')}</li>`}</ul>
              <strong>${tr('失效触发条件', 'Invalidation Triggers')}:</strong>
              <ul style="margin:4px 0 0;padding-left:18px">${(r.invalidation_triggers || []).map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
            </div>
          </div>

          <div class="card">
            <div class="card-header">
              <h2 class="card-title">${tr('护栏执行记录与 48 小时快讯', 'Guardrail Log & 48h Headlines')}</h2>
              <button type="button" class="btn btn-xs" id="btn-toggle-news" aria-expanded="${S.sentinelShowHeadlines}">${S.sentinelShowHeadlines ? tr('收起快讯', 'Hide News') : tr('展开快讯', 'Show News')} (${(r.headlines_48h || []).length})</button>
            </div>
            ${(r.guardrail_log && r.guardrail_log.length) ? `<ul style="margin:0 0 10px;padding-left:18px;font-size:0.8125rem">${r.guardrail_log.map((g) => `<li>${esc(g)}</li>`).join('')}</ul>` : `<div class="subtle" style="margin-bottom:8px">${tr('所有风控护栏 A–E 校验通过，无强制降级。', 'All guardrails A–E satisfied.')}</div>`}
            ${S.sentinelShowHeadlines ? (r.headlines_48h || []).map((h) => `
              ${h.url ? `<a class="news-item" href="${esc(h.url)}" target="_blank" rel="noopener noreferrer">` : `<div class="news-item">`}
                <div>${esc(h.title)}</div>
                <div class="subtle">${esc(h.source || '')} · ${esc(h.published_at || '')}</div>
              ${h.url ? `</a>` : `</div>`}
            `).join('') : ''}
          </div>
        </div>
      ` : `<div class="card muted" style="text-align:center;padding:30px">${tr('当前策略尚未生成研判报告，点击上方「运行今日研判」开始。', 'No saved report for this strategy. Click "Run Analysis" above.')}</div>`}

      ${cal ? `
        <div class="card">
          <div class="card-header"><h2 class="card-title">${tr('历史信号 5 / 20 / 60 交易日胜率回填校准', 'Historical 5 / 20 / 60-Day Calibration')} (${cal.snapshots} ${tr('条快照', 'snapshots')}, ${tr('本次更新', 'updated')} ${cal.updated_snapshots})</h2></div>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>${tr('信号', 'Signal')}</th>
                  <th class="r">${tr('样本', 'N')}</th>
                  <th class="r">SPX 5D</th><th class="r">SPX 20D</th><th class="r">SPX 60D</th>
                  <th class="r">NDX 5D</th><th class="r">NDX 20D</th><th class="r">NDX 60D</th>
                </tr>
              </thead>
              <tbody>
                ${(cal.groups || []).map((g) => {
                  const cell = (h) => h && h.samples ? `${fmtPct(h.mean_return_pct)} (${h.win_rate_pct?.toFixed(0)}%, n=${h.samples})` : '—';
                  return `<tr>
                    <td><strong>${esc(g.action_signal)}</strong></td>
                    <td class="r">${g.snapshots}</td>
                    <td class="r">${cell(g.spx?.['5d'])}</td>
                    <td class="r">${cell(g.spx?.['20d'])}</td>
                    <td class="r">${cell(g.spx?.['60d'])}</td>
                    <td class="r">${cell(g.ndx?.['5d'])}</td>
                    <td class="r">${cell(g.ndx?.['20d'])}</td>
                    <td class="r">${cell(g.ndx?.['60d'])}</td>
                  </tr>`;
                }).join('') || `<tr><td colspan="8" class="muted">${tr('尚无足够历史交易日可供回填', 'Not enough elapsed trading days yet')}</td></tr>`}
              </tbody>
            </table>
          </div>
        </div>
      ` : ''}
    `;

    container.querySelectorAll('#sent-style .seg-btn').forEach((b) => {
      b.onclick = () => { S.sentinelStyle = b.dataset.s; load(); };
    });
    document.getElementById('sent-force').onchange = (e) => { S.sentinelForce = e.target.checked; };
    document.getElementById('btn-sent-run').onclick = async () => {
      try {
        const res = await app.api('/api/sentinel/run', { body: { style: S.sentinelStyle, force: S.sentinelForce } });
        S.sentinelTask = res.task;
        startPoll();
        render(container);
      } catch (e) { app.toast(e.message, 'err'); }
    };
    document.getElementById('btn-sent-cal').onclick = async () => {
      app.toast(tr('正在回填 5/20/60 交易日历史收益…', 'Calibrating 5/20/60d outcomes…'), 'info');
      try {
        const res = await app.api('/api/sentinel/calibrate', { body: { force: S.sentinelForce } });
        S.sentinelCal = res.calibration;
        render(container);
        app.toast(tr('历史胜率校准完成', 'Calibration finished'), 'ok');
      } catch (e) { app.toast(e.message, 'err'); }
    };
    document.getElementById('btn-sent-settings').onclick = openSettingsModal;
    const cliBtn = document.getElementById('btn-sent-cli');
    if (cliBtn) cliBtn.onclick = () => app.api('/api/sentinel/open-cli', { body: {} }).catch((e) => app.toast(e.message, 'err'));
    const cancelBtn = document.getElementById('btn-sent-cancel');
    if (cancelBtn) cancelBtn.onclick = () => app.api('/api/sentinel/cancel', { body: {} }).then((r) => { S.sentinelTask = r.task; render(container); });
    const newsBtn = document.getElementById('btn-toggle-news');
    if (newsBtn) newsBtn.onclick = () => { S.sentinelShowHeadlines = !S.sentinelShowHeadlines; render(container); };

    if (running) startPoll();
  }

  // --- Data & Model Settings Modal ---
  async function openSettingsModal() {
    const app = A();
    const { esc, tr, icon } = app;
    let prefs;
    try {
      const res = await app.api('/api/sentinel/settings');
      prefs = res.settings;
    } catch (e) {
      app.toast(e.message, 'err');
      return;
    }

    app.openModal(`
      <div class="modal-head">
        <h3>${tr('数据与模型设置 (FRED / API / CLI)', 'Data & Model Settings')}</h3>
        <button type="button" class="btn btn-ghost btn-sm btn-icon" id="m-close">✕</button>
      </div>
      <div class="modal-body">
        <div class="form-grid">
          <div class="form-field full">
            <label for="ms-fred">FRED API Key ${prefs.hasFREDKey ? `<span class="badge badge-green">${tr('已保存，留空保留', 'Saved')}</span>` : `<span class="subtle">${tr('（留空自动回退公开 CSV）', '(optional · falls back to public CSV)')}</span>`}</label>
            <div class="row-gap">
              <input type="password" id="ms-fred" style="flex:1" placeholder="${prefs.hasFREDKey ? tr('已配置，输入新值可覆盖', 'Configured · leave blank to keep') : 'FRED_API_KEY'}">
              ${prefs.hasFREDKey ? `<label for="ms-clr-fred" class="row-gap" style="font-size:0.75rem;gap:4px"><input type="checkbox" id="ms-clr-fred"> ${tr('清除', 'Clear')}</label>` : ''}
            </div>
          </div>

          <div class="form-field full">
            <label for="ms-backend">${tr('研判模型后端', 'Analysis Backend')}</label>
            <select id="ms-backend">
              <option value="api" ${prefs.backend === 'api' ? 'selected' : ''}>API (OpenAI Chat Completions HTTPS)</option>
              <option value="agy" ${prefs.backend === 'agy' ? 'selected' : ''}>Antigravity CLI (agy)</option>
              <option value="opencode" ${prefs.backend === 'opencode' ? 'selected' : ''}>OpenCode CLI (opencode)</option>
              <option value="codex" ${prefs.backend === 'codex' ? 'selected' : ''}>Codex CLI (codex)</option>
              <option value="claude" ${prefs.backend === 'claude' ? 'selected' : ''}>Claude CLI (claude)</option>
            </select>
          </div>

          <div class="form-field ms-api"><label for="ms-url">${tr('API 提供商 HTTPS 地址', 'API Base URL (HTTPS)')}</label><input type="text" id="ms-url" value="${esc(prefs.baseURL || 'https://api.openai.com/v1')}"></div>
          <div class="form-field ms-api"><label for="ms-model">${tr('模型 ID', 'Model ID')}</label><input type="text" id="ms-model" value="${esc(prefs.model || '')}" placeholder="gpt-4.1-mini / deepseek-chat"></div>
          <div class="form-field ms-api full">
            <label for="ms-apikey">API Key ${prefs.hasAPIKey ? `<span class="badge badge-green">${tr('已保存', 'Saved')}</span>` : ''}</label>
            <div class="row-gap">
              <input type="password" id="ms-apikey" style="flex:1" placeholder="${prefs.hasAPIKey ? tr('已配置，留空保留', 'Configured · leave blank to keep') : 'sk-...'}">
              ${prefs.hasAPIKey ? `<label for="ms-clr-api" class="row-gap" style="font-size:0.75rem;gap:4px"><input type="checkbox" id="ms-clr-api"> ${tr('清除', 'Clear')}</label>` : ''}
            </div>
          </div>

          <div class="form-field ms-cli">
            <label for="ms-cli-model">${tr('CLI 模型名称 (留空用默认)', 'CLI Model (blank for default)')} <button type="button" class="btn btn-xs" id="btn-ms-models" style="margin-left:6px">${icon('refresh', 'icon-sm')} ${tr('刷新模型列表', 'Load Models')}</button></label>
            <input type="text" id="ms-cli-model" list="cli-model-list">
            <datalist id="cli-model-list"></datalist>
          </div>
          <div class="form-field ms-cli">
            <label for="ms-cli-path">${tr('CLI 可执行文件路径 (留空自动查找)', 'CLI Executable Path (blank = auto)')}</label>
            <input type="text" id="ms-cli-path" placeholder="${tr('留空自动查找 PATH / 默认安装路径', 'Leave blank to locate automatically')}">
          </div>
        </div>
        ${prefs.environmentOverrides ? `<div class="banner banner-info" role="status" style="margin-top:10px"><span>${tr('当前进程的非空环境变量优先于已保存的 .env 配置。', 'Active environment variables take precedence over saved .env values.')}</span></div>` : ''}
        <div id="ms-err" class="field-err" role="alert"></div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" id="m-cancel">${tr('取消', 'Cancel')}</button>
        <button type="button" class="btn btn-primary" id="m-save">${tr('保存设置', 'Save Settings')}</button>
      </div>
    `, {
      onMount(dlg) {
        dlg.querySelector('#m-close').onclick = app.closeModal;
        dlg.querySelector('#m-cancel').onclick = app.closeModal;
        const backendEl = dlg.querySelector('#ms-backend');
        const cliModelEl = dlg.querySelector('#ms-cli-model');
        const cliPathEl = dlg.querySelector('#ms-cli-path');
        const dl = dlg.querySelector('#cli-model-list');

        const cliMap = {
          agy: { path: prefs.agyPath || '', model: prefs.agyModel || '' },
          opencode: { path: prefs.opencodePath || '', model: prefs.opencodeModel || '' },
          codex: { path: prefs.codexPath || '', model: prefs.codexModel || '' },
          claude: { path: prefs.claudePath || '', model: prefs.claudeModel || '' },
        };
        let currentTool = prefs.backend;

        const syncBackend = () => {
          if (cliMap[currentTool]) {
            cliMap[currentTool].model = cliModelEl.value.trim();
            cliMap[currentTool].path = cliPathEl.value.trim();
          }
          const b = backendEl.value;
          currentTool = b;
          const isAPI = b === 'api';
          dlg.querySelectorAll('.ms-api').forEach((e) => e.style.display = isAPI ? '' : 'none');
          dlg.querySelectorAll('.ms-cli').forEach((e) => e.style.display = isAPI ? 'none' : '');
          if (!isAPI && cliMap[b]) {
            cliModelEl.value = cliMap[b].model;
            cliPathEl.value = cliMap[b].path;
            dl.innerHTML = b === 'claude' ? '<option value="sonnet"><option value="opus"><option value="haiku">' : '';
          }
        };
        backendEl.onchange = syncBackend;
        if (cliMap[currentTool]) {
          cliModelEl.value = cliMap[currentTool].model;
          cliPathEl.value = cliMap[currentTool].path;
        }
        syncBackend();

        dlg.querySelector('#btn-ms-models').onclick = async () => {
          const tool = backendEl.value;
          if (tool === 'api') return;
          const btn = dlg.querySelector('#btn-ms-models');
          btn.disabled = true;
          try {
            const res = await app.api(`/api/sentinel/models?tool=${encodeURIComponent(tool)}&path=${encodeURIComponent(cliPathEl.value.trim())}`);
            const list = res.models || [];
            dl.innerHTML = list.map((m) => `<option value="${esc(m.id)}">${esc(m.label)}</option>`).join('');
            app.toast(list.length ? `${tr('已加载模型数量', 'Models loaded')}: ${list.length}` : tr('未读取到可用模型，请确认 CLI 已登录或手动填写', 'No models discovered; check CLI login or type manually'), list.length ? 'ok' : 'info');
          } catch (e) { app.toast(e.message, 'err'); }
          btn.disabled = false;
        };

        dlg.querySelector('#m-save').onclick = async () => {
          const errEl = dlg.querySelector('#ms-err');
          errEl.textContent = '';
          const b = backendEl.value;
          if (cliMap[b]) {
            cliMap[b].model = cliModelEl.value.trim();
            cliMap[b].path = cliPathEl.value.trim();
          }
          const changes = {
            backend: b,
            baseURL: dlg.querySelector('#ms-url').value.trim(),
            model: dlg.querySelector('#ms-model').value.trim(),
            agyPath: cliMap.agy.path, agyModel: cliMap.agy.model,
            opencodePath: cliMap.opencode.path, opencodeModel: cliMap.opencode.model,
            codexPath: cliMap.codex.path, codexModel: cliMap.codex.model,
            claudePath: cliMap.claude.path, claudeModel: cliMap.claude.model,
          };
          const fred = dlg.querySelector('#ms-fred').value.trim();
          if (dlg.querySelector('#ms-clr-fred')?.checked || fred) changes.fredKey = dlg.querySelector('#ms-clr-fred')?.checked ? '' : fred;
          const apiKey = dlg.querySelector('#ms-apikey').value.trim();
          if (dlg.querySelector('#ms-clr-api')?.checked || apiKey) changes.apiKey = dlg.querySelector('#ms-clr-api')?.checked ? '' : apiKey;
          try {
            await app.api('/api/sentinel/settings', { body: changes });
            app.closeModal();
            app.toast(tr('数据与模型设置已保存', 'Model settings saved'), 'ok');
          } catch (e) { errEl.textContent = e.message; }
        };
      },
    });
  }

  window.SamuelSentinel = { load, render, openSettingsModal };
})();
