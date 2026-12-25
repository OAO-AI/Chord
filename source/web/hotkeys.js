/* hotkeys.js — 快捷键视图、模板视图、触发记录视图。 */
'use strict';

  // ---------- hotkeys view ----------
  function statusOf(h) { return h.status || 'disabled'; }

  function statStripHTML() {
    const st = S.state, c = st.counts || {};
    const enabled = (c.active || 0) + (c.paused || 0);
    const activeHint = st.paused ? '监听已暂停' : (enabled ? '正在监听全局按键' : '添加后自动生效');
    return `
      <div class="stat">
        <div class="stat-label"><span class="stat-dot green"></span>生效中</div>
        <div class="stat-value">${st.paused ? 0 : (c.active || 0)}</div>
        <div class="stat-hint">${activeHint}</div>
      </div>
      <div class="stat">
        <div class="stat-label"><span class="stat-dot"></span>已停用</div>
        <div class="stat-value">${c.disabled || 0}</div>
        <div class="stat-hint">保留配置，不占用组合</div>
      </div>
      <div class="stat">
        <div class="stat-label"><span class="stat-dot coral"></span>被占用</div>
        <div class="stat-value">${c.conflict || 0}</div>
        <div class="stat-hint">${c.conflict ? '组合被其他程序或系统占用' : '没有冲突'}</div>
      </div>
      <div class="stat">
        <div class="stat-label"><span class="stat-dot amber"></span>全部</div>
        <div class="stat-value">${c.total || 0}</div>
        <div class="stat-hint">${st.autostart ? '开机自启已开启' : '随 Chord 启动自动加载'}</div>
      </div>`;
  }

  function filteredHotkeys() {
    const list = (S.state && S.state.hotkeys) || [];
    const q = S.query.trim().toLowerCase();
    const countOf = {
      all: list.length,
      active: list.filter(h => h.status === 'active' || h.status === 'paused').length,
      disabled: list.filter(h => h.status === 'disabled').length,
      conflict: list.filter(h => h.status === 'conflict').length,
    };
    const out = list.filter(h => {
      if (S.filter === 'active' && !(h.status === 'active' || h.status === 'paused')) return false;
      if (S.filter === 'disabled' && h.status !== 'disabled') return false;
      if (S.filter === 'conflict' && h.status !== 'conflict') return false;
      if (!q) return true;
      const hay = `${h.name} ${h.combo} ${h.summary || ''} ${h.action && h.action.path ? h.action.path : ''} ${h.error || ''}`.toLowerCase();
      return hay.includes(q);
    });
    return { out, countOf };
  }

  function chipsHTML(countOf) {
    const defs = [['all', '全部'], ['active', '已启用'], ['disabled', '已停用'], ['conflict', '异常']];
    return defs.map(([k, label]) =>
      `<button type="button" class="chip ${S.filter === k ? 'active' : ''}" data-action="set-filter" data-filter="${k}">${label}<span class="n">${countOf[k] || 0}</span></button>`
    ).join('');
  }

  function hotkeyRowHTML(h) {
    const st = statusOf(h);
    const statusTitle = h.status === 'conflict' && h.error ? ` title="${esc(h.error)}"` : '';
    return `
      <div class="hk-row ${h.enabled ? '' : 'is-off'} ${st === 'conflict' ? 'is-conflict' : ''}" data-id="${esc(h.id)}">
        <button type="button" class="switch" role="switch" aria-checked="${h.enabled ? 'true' : 'false'}" aria-label="${h.enabled ? '停用' : '启用'} ${esc(h.name)}" title="${h.enabled ? '停用' : '启用'}" data-action="toggle-hk" data-id="${esc(h.id)}"></button>
        ${keycaps(h.combo, 'hk-keys')}
        <div class="hk-main">
          <div class="hk-name">${esc(h.name)}</div>
          <div class="hk-sub">
            <span class="hk-type-tag">${TYPE_TAGS[h.action && h.action.type] || 'ACTION'}</span>
            <span class="hk-summary" title="${esc(h.summary)}">${esc(h.summary)}</span>
            ${st === 'conflict' ? `<span class="hk-error" title="${esc(h.error || '')}">· ${esc(h.error || '组合被占用')}</span>` : ''}
          </div>
        </div>
        <span class="hk-status st-${st}"${statusTitle}><span class="st-dot"></span>${STATUS_LABEL[st] || st}</span>
        <div class="hk-actions">
          <button type="button" class="hk-act" title="立即试运行" aria-label="试运行 ${esc(h.name)}" data-action="test-hk" data-id="${esc(h.id)}">${ICONS.play}</button>
          <button type="button" class="hk-act" title="编辑" aria-label="编辑 ${esc(h.name)}" data-action="edit-hk" data-id="${esc(h.id)}">${ICONS.edit}</button>
          <button type="button" class="hk-act danger" title="删除" aria-label="删除 ${esc(h.name)}" data-action="del-hk" data-id="${esc(h.id)}">${ICONS.trash}</button>
        </div>
      </div>`;
  }

  function hotkeyListHTML() {
    const st = S.state;
    const all = st.hotkeys || [];
    const { out, countOf } = filteredHotkeys();
    if (!all.length) {
      return `
        <div class="empty">
          <div class="empty-keys">
            <span class="kbd">Ctrl</span><span class="kbd-sep">+</span>
            <span class="kbd">Alt</span><span class="kbd-sep">+</span>
            <span class="kbd accent">K</span>
          </div>
          <h2>还没有快捷键</h2>
          <p>录一个组合键，再挑一个要执行的动作。也可以先从模板开始，几秒钟就能用上。</p>
          <div class="empty-actions">
            <button type="button" class="btn primary" data-action="new-hotkey">${ICONS.plus} 新建快捷键</button>
            <button type="button" class="btn ghost" data-action="go-templates">浏览模板</button>
          </div>
        </div>`;
    }
    if (!out.length) {
      return `
        <div class="empty">
          <h2>没有匹配的快捷键</h2>
          <p>换一个关键词，或者清除当前筛选，查看全部 ${countOf.all} 个快捷键。</p>
          <div class="empty-actions"><button type="button" class="btn soft" data-action="clear-filter">清除筛选</button></div>
        </div>`;
    }
    return `<div class="hk-list">${out.map(hotkeyRowHTML).join('')}</div>`;
  }

  function toolbarMetaText() {
    const { out } = filteredHotkeys();
    const c = S.state.counts || {};
    const base = out.length === (c.total || 0) ? `${c.total || 0} 个快捷键` : `显示 ${out.length} / ${c.total || 0}`;
    return `${base} · ${S.state.paused ? 'LISTENING PAUSED' : 'LISTENING'}`;
  }

  function renderHotkeys() {
    const root = $('#viewRoot');
    root.innerHTML = `
      <div class="view">
        <div class="page-head">
          <div>
            <div class="eyebrow">HOTKEYS</div>
            <h1>快捷键</h1>
            <p class="page-sub">按下组合键，Chord 替你完成剩下的动作。全局生效，窗口在后台时也能触发。</p>
          </div>
          <div class="page-actions">
            <button type="button" class="btn ghost" data-action="go-templates">浏览模板</button>
            <button type="button" class="btn primary" data-action="new-hotkey">${ICONS.plus} 新建快捷键</button>
          </div>
        </div>
        <div class="stat-strip" id="statStrip"></div>
        <div class="toolbar">
          <label class="search-box">
            ${ICONS.search}
            <input id="hkSearch" type="search" placeholder="搜索名称、组合或动作…" autocomplete="off" spellcheck="false" value="${esc(S.query)}" aria-label="搜索快捷键">
          </label>
          <div class="chips" id="hkChips" role="group" aria-label="按状态筛选"></div>
          <div class="toolbar-meta" id="toolbarMeta"></div>
        </div>
        <div id="hkList"></div>
      </div>`;
    updateHotkeyDynamic();
  }

  function updateHotkeyDynamic() {
    if (S.view !== 'hotkeys' || !S.state) return;
    const { countOf } = filteredHotkeys();
    const strip = $('#statStrip');
    if (strip) strip.innerHTML = statStripHTML();
    const chips = $('#hkChips');
    if (chips) chips.innerHTML = chipsHTML(countOf);
    const list = $('#hkList');
    if (list) list.innerHTML = hotkeyListHTML();
    const meta = $('#toolbarMeta');
    if (meta) meta.textContent = toolbarMetaText();
  }

  function findHotkey(id) {
    return ((S.state && S.state.hotkeys) || []).find(h => h.id === id);
  }

  function findRule(id) {
    return ((S.state && S.state.rules) || []).find(r => r.id === id);
  }

  // ---------- templates view ----------
  function renderTemplates() {
    const root = $('#viewRoot');
    root.innerHTML = `
      <div class="view">
        <div class="page-head">
          <div>
            <div class="eyebrow">TEMPLATES</div>
            <h1>模板</h1>
            <p class="page-sub">一组开箱即用的组合，点一下就能加入列表并立即生效。组合若被其他程序占用，添加后会在列表里明确标出，换一个组合即可。</p>
          </div>
          <div class="page-actions">
            <button type="button" class="btn ghost" data-action="new-hotkey">${ICONS.plus} 自定义快捷键</button>
          </div>
        </div>
        <div class="tpl-grid" id="tplGrid"></div>
      </div>`;
    renderTemplatesBody();
  }

  function renderTemplatesBody() {
    const grid = $('#tplGrid');
    if (!grid || !S.state) return;
    const list = S.state.hotkeys || [];
    grid.innerHTML = TEMPLATES.map((t, i) => {
      const added = list.some(h => sameCombo(h.combo, t.combo));
      return `
        <article class="tpl-card" style="animation-delay:${Math.min(i * 28, 220)}ms">
          <div class="tpl-top">
            <span class="tpl-cat">${esc(t.cat)}</span>
            ${added ? '<span class="hk-status st-active"><span class="st-dot"></span>已添加</span>' : ''}
          </div>
          ${keycaps(t.combo)}
          <div>
            <h3 class="tpl-name">${esc(t.name)}</h3>
            <p class="tpl-desc">${esc(t.desc)}</p>
          </div>
          <div class="tpl-foot">
            <span class="tpl-summary" title="${esc(describeAction(t.action))}">${esc(describeAction(t.action))}</span>
            <button type="button" class="btn sm ${added ? 'soft' : 'primary'}" data-action="add-template" data-id="${t.id}" ${added ? 'disabled' : ''}>${added ? '已添加' : '添加'}</button>
          </div>
        </article>`;
    }).join('');
  }

  // ---------- activity view ----------
  function logRowHTML(e) {
    const ok = !!e.ok;
    const isRule = e.source === 'rule';
    const tag = isRule ? '规则' : (e.manual ? '手动' : '快捷键');
    return `
      <div class="log-row">
        <span class="log-time">${esc(fmtClock(e.time))}</span>
        ${keycaps(e.combo, 'log-keys')}
        <span class="log-name" title="${esc(e.name)}">${esc(e.name)}</span>
        <span class="log-tag ${isRule ? 'rule' : ''}">${tag}</span>
        ${isRule && e.app ? `<span class="log-app" title="触发时位于前台的 ${esc(e.app)}">${esc(e.app)}</span>` : ''}
        <span class="log-result ${ok ? 'ok' : 'fail'}">
          ${ok ? `${ICONS.checkSm}<span>成功</span>` : `${ICONS.alertSm}<span class="log-err" title="${esc(e.error || '')}">${esc(e.error || '执行失败')}</span>`}
        </span>
      </div>`;
  }

  function renderActivity() {
    const root = $('#viewRoot');
    root.innerHTML = `
      <div class="view">
        <div class="page-head">
          <div>
            <div class="eyebrow">ACTIVITY</div>
            <h1>触发记录</h1>
            <p class="page-sub">每次快捷键被按下、手动试运行，或应用规则屏蔽 / 替代按键时都会记在这里。记录只保存在内存中，最多 200 条，退出 Chord 后清空。</p>
          </div>
          <div class="page-actions">
            <button type="button" class="btn ghost" data-action="clear-logs" id="clearLogsBtn">${ICONS.trash} 清空记录</button>
          </div>
        </div>
        <div id="logList"></div>
      </div>`;
    renderActivityList();
  }

  function renderActivityList() {
    const box = $('#logList');
    if (!box) return;
    const btn = $('#clearLogsBtn');
    if (btn) btn.disabled = !S.logs.length;
    if (!S.logs.length) {
      box.innerHTML = `
        <div class="empty">
          <div class="empty-keys">
            <span class="kbd">Ctrl</span><span class="kbd-sep">+</span>
            <span class="kbd">Alt</span><span class="kbd-sep">+</span>
            <span class="kbd accent">P</span>
          </div>
          <h2>还没有触发记录</h2>
          <p>按下任意一个已启用的快捷键、点一下「试运行」，或者在应用里触发一条应用规则，结果会立刻出现在这里。</p>
          <div class="empty-actions"><button type="button" class="btn ghost" data-action="go-hotkeys">回到快捷键</button></div>
        </div>`;
      return;
    }
    box.innerHTML = `<div class="log-list">${S.logs.map(logRowHTML).join('')}</div>`;
  }

  async function refreshLogs(force = false) {
    try {
      const d = await api('/api/logs');
      const entries = d.entries || [];
      const lsign = entries.length + '|' + (entries[0] ? `${entries[0].time}|${entries[0].hotkey_id || entries[0].name}|${entries[0].ok}|${entries[0].combo}` : '');
      if (force || lsign !== S.logSig) {
        S.logs = entries;
        S.logSig = lsign;
        if (S.view === 'activity') renderActivityList();
      }
    } catch (_) {}
  }
