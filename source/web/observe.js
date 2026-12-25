/* observe.js — 应用监听视图：规则/观察统计、监听到的按键列表与最近动态。 */
'use strict';

  // ---------- monitor view (other apps' shortcuts) ----------
  function monHeroHTML() {
    const st = S.state;
    const hookOff = !st.hook_ok;
    const enabled = !!st.observe;
    const paused = !!st.paused;
    const cls = hookOff ? 'is-bad' : paused ? 'is-paused' : enabled ? 'is-on' : '';
    const stateText = hookOff ? '不可用' : paused ? '已暂停' : enabled ? '正在监听' : '已关闭';
    let desc;
    if (hookOff) desc = `无法安装全局键盘钩子，应用监听与应用规则暂不可用：${st.hook_error || '未知原因'}`;
    else if (paused) desc = '总开关处于暂停状态，快捷键、应用规则与按键监听都已暂停，恢复后继续工作。';
    else if (enabled) desc = '正在观察所有应用里按下的快捷键组合：只记录带 Ctrl / Alt / Shift / Win 的组合与 F1–F24，不记录普通文字输入。';
    else desc = '开启后会观察其他应用里按下的快捷键组合并按应用归类；关闭后不再记录，已启用的应用规则不受影响。';
    return `
      <section class="mon-hero ${cls}">
        <div class="mon-hero-main">
          <div class="mon-orb"><span></span></div>
          <div class="set-main">
            <div class="set-name">按键监听</div>
            <div class="set-desc">${esc(desc)}</div>
          </div>
        </div>
        <div class="mon-hero-side">
          <span class="mon-state">${stateText}</span>
          <button type="button" class="switch" role="switch" aria-checked="${enabled ? 'true' : 'false'}" aria-label="按键监听开关" data-action="toggle-observe" ${hookOff ? 'disabled' : ''}></button>
        </div>
      </section>
      <div class="stat-strip" id="monStats">${monStatsHTML()}</div>`;
  }

  function monStatsHTML() {
    const st = S.state;
    const entries = S.monEntries || [];
    const apps = new Set(entries.map(e => e.app).filter(Boolean)).size;
    let handled = 0;
    entries.forEach(e => { handled += (e.blocked || 0) + (e.replaced || 0); });
    const rules = st.rules || [];
    const rulesOn = rules.filter(r => r.enabled).length;
    return `
      <div class="stat">
        <div class="stat-label"><span class="stat-dot green"></span>已发现组合</div>
        <div class="stat-value">${entries.length}</div>
        <div class="stat-hint">${st.paused ? '监听已暂停' : st.observe ? '按应用与组合归类' : '按键监听未开启'}</div>
      </div>
      <div class="stat">
        <div class="stat-label"><span class="stat-dot amber"></span>涉及应用</div>
        <div class="stat-value">${apps}</div>
        <div class="stat-hint">响应快捷键的应用（未识别不计）</div>
      </div>
      <div class="stat">
        <div class="stat-label"><span class="stat-dot coral"></span>已接管</div>
        <div class="stat-value">${handled}</div>
        <div class="stat-hint">${handled ? '被屏蔽或替代的按键次数' : '还没有规则命中'}</div>
      </div>
      <div class="stat">
        <div class="stat-label"><span class="stat-dot"></span>应用规则</div>
        <div class="stat-value">${rulesOn}</div>
        <div class="stat-hint">${rules.length ? `共 ${rules.length} 条 · ${rulesOn} 条启用` : '还没有应用规则'}</div>
      </div>`;
  }


  function filteredObserved() {
    const list = S.monEntries || [];
    const q = S.monQuery.trim().toLowerCase();
    if (!q) return list;
    return list.filter(e => `${e.app || ''} ${e.title || ''} ${e.foreground || ''} ${e.foreground_title || ''} ${e.combo} ${e.global ? '全局' : ''} ${e.app ? '' : '未知'}`.toLowerCase().includes(q));
  }

  function obsRowHTML(e) {
    const handled = (e.blocked || 0) + (e.replaced || 0);
    const unknown = !e.app;
    const global = !!e.global;
    const chip = unknown
      ? `<span class="app-chip warn" title="${global ? '组合已被其他程序注册为全局热键，但 600ms 内没有捕捉到响应窗口' : '无法识别按键所在的应用'}">${global ? '未知响应应用' : '未知应用'}</span>`
      : `<span class="app-chip" title="${global ? '响应这个全局热键的应用' : '按键时所在的前台应用'}">${esc(e.app)}</span>`;
    const mainTitle = e.title || (unknown ? '全局热键 · 其他程序注册并处理' : (global ? '响应窗口（无标题）' : '（无窗口标题）'));
    const fgDiff = e.foreground && (!e.app || e.foreground.toLowerCase() !== e.app.toLowerCase());
    const sub = [];
    if (fgDiff) sub.push(`按键时前台 ${esc(e.foreground)}${e.foreground_title && e.foreground_title !== mainTitle ? ' · ' + esc(e.foreground_title) : ''}`);
    sub.push(`最近 ${esc(fmtClock(e.last))}`);
    sub.push(`首次 ${esc(fmtClock(e.first))}`);
    if (handled) sub.push(`已接管 ${handled} 次`);
    const ruleApp = global || unknown ? '*' : e.app;
    const btnTitle = global || unknown ? '基于这个组合为所有应用新建一条屏蔽规则' : '基于这个组合新建一条应用规则';
    return `
      <div class="obs-row${unknown ? ' is-global-unknown' : ''}">
        ${keycaps(e.combo, 'hk-keys obs-keys')}
        <div class="obs-main">
          <div class="obs-app">
            ${chip}
            <span class="obs-title" title="${esc(e.title || e.foreground_title || '')}">${esc(mainTitle)}</span>
          </div>
          <div class="obs-sub">${sub.join(' · ')}</div>
        </div>
        <span class="obs-count" title="按下次数">${e.count}<small>次</small></span>
        <div class="hk-actions">
          <button type="button" class="btn soft sm" title="${btnTitle}" data-action="rule-from-obs" data-app="${esc(ruleApp)}" data-combo="${esc(e.combo)}">建为规则</button>
        </div>
      </div>`;
  }

  function obsListHTML() {
    const all = S.monEntries || [];
    if (!all.length) {
      const st = S.state;
      let hint = '打开「按键监听」开关后，在任意应用里按一下带修饰键的组合（如 Ctrl+Shift+P）或 F 键，这里就会按应用和组合归类显示。';
      if (st.paused) hint = '总开关当前处于暂停状态，恢复监听并开启「按键监听」后，其他应用的快捷键会显示在这里。';
      else if (!st.observe) hint = '「按键监听」当前已关闭。打开它以后，其他应用里按下的快捷键组合会实时归类显示在这里。';
      return `<div class="empty slim"><h2>还没有监听到快捷键</h2><p>${esc(hint)}</p></div>`;
    }
    const out = filteredObserved();
    if (!out.length) {
      return `<div class="empty slim"><h2>没有匹配的记录</h2><p>换一个关键词，或者清空搜索查看全部 ${all.length} 个组合。</p></div>`;
    }
    return `<div class="obs-list">${out.map(obsRowHTML).join('')}</div>`;
  }

  function recentHTML() {
    const recent = S.monRecent || [];
    if (!recent.length) return '';
    const rows = recent.slice(0, 14).map(ev => {
      const label = RULE_RESULT_LABEL[ev.result] || ev.result;
      const unknown = !ev.app;
      const fgDiff = ev.foreground && (!ev.app || ev.foreground.toLowerCase() !== ev.app.toLowerCase());
      const chip = unknown
        ? `<span class="app-chip warn">${ev.global ? '未知响应' : '未知应用'}</span>`
        : `<span class="app-chip">${esc(ev.app)}</span>`;
      const title = ev.title || (unknown ? '全局热键' : '');
      return `
        <div class="recent-row">
          <span class="log-time">${esc(fmtClock(ev.time))}</span>
          ${chip}
          ${fgDiff ? `<span class="recent-fg" title="按键时的前台窗口">前台 ${esc(ev.foreground)}</span>` : ''}
          <span class="recent-title" title="${esc(ev.title || ev.foreground_title || '')}">${esc(title)}</span>
          ${keycaps(ev.combo, 'log-keys')}
          <span class="recent-result res-${esc(ev.result)}">${esc(label)}${ev.rule ? ' · ' + esc(ev.rule) : ''}</span>
        </div>`;
    }).join('');
    return `
      <section class="panel recent-panel">
        <div class="panel-head"><div class="eyebrow">LIVE FEED · 最近按键</div></div>
        <div class="recent-list">${rows}</div>
      </section>`;
  }

  function renderMonitor() {
    const root = $('#viewRoot');
    root.innerHTML = `
      <div class="view">
        <div class="page-head">
          <div>
            <div class="eyebrow">APP SHORTCUTS</div>
            <h1>应用监听</h1>
            <p class="page-sub">观察其他应用里按下的快捷键，并按应用屏蔽或替换它们。普通组合归到按键时的前台应用；被其他程序注册的全局热键会短暂观察响应窗口，归到真正响应它的应用，识别不到则标为「未知响应应用」。记录只留在本机内存里。</p>
          </div>
          <div class="page-actions">
            <button type="button" class="btn ghost" data-action="clear-observe" id="clearObsBtn">${ICONS.trash} 清空记录</button>
            <button type="button" class="btn primary" data-action="new-rule">${ICONS.plus} 新建应用规则</button>
          </div>
        </div>
        <div id="monHero"></div>
        <div class="section-head">
          <div><div class="eyebrow">RULES</div><h2 class="sec-title">应用规则</h2></div>
          <span class="sec-meta" id="ruleMeta"></span>
        </div>
        <div id="ruleList"></div>
        <div class="section-head">
          <div><div class="eyebrow">OBSERVED</div><h2 class="sec-title">监听到的快捷键</h2></div>
          <span class="sec-meta" id="obsMeta"></span>
        </div>
        <div class="toolbar">
          <label class="search-box">
            ${ICONS.search}
            <input id="monSearch" type="search" placeholder="搜索应用、窗口或组合…" autocomplete="off" spellcheck="false" value="${esc(S.monQuery)}" aria-label="搜索监听到的快捷键">
          </label>
          <div class="toolbar-meta" id="obsHint"></div>
        </div>
        <div id="obsList"></div>
        <div id="recentWrap"></div>
      </div>`;
    updateMonitorDynamic();
  }

  function updateMonitorDynamic() {
    if (S.view !== 'monitor' || !S.state) return;
    const st = S.state;
    const hero = $('#monHero');
    if (hero) hero.innerHTML = monHeroHTML();
    const rules = st.rules || [];
    const ruleMeta = $('#ruleMeta');
    if (ruleMeta) ruleMeta.textContent = `${rules.filter(r => r.enabled).length} 条生效 · 共 ${rules.length} 条`;
    const ruleList = $('#ruleList');
    if (ruleList) ruleList.innerHTML = rules.length ? `<div class="hk-list">${rules.map(ruleRowHTML).join('')}</div>` : ruleEmptyHTML();

    const entries = S.monEntries || [];
    const obsMeta = $('#obsMeta');
    if (obsMeta) obsMeta.textContent = entries.length ? `${entries.length} 个组合 · ${new Set(entries.map(e => e.app).filter(Boolean)).size} 个应用` : '暂无数据';
    const obsHint = $('#obsHint');
    if (obsHint) obsHint.textContent = st.paused ? 'LISTENING PAUSED' : st.observe ? 'OBSERVING' : 'OBSERVE OFF';
    const obsList = $('#obsList');
    if (obsList) obsList.innerHTML = obsListHTML();
    const recentWrap = $('#recentWrap');
    if (recentWrap) recentWrap.innerHTML = recentHTML();
    const clearBtn = $('#clearObsBtn');
    if (clearBtn) clearBtn.disabled = !(entries.length || (S.monRecent || []).length);
  }

  async function refreshObserve(force = false) {
    try {
      const d = await api('/api/observe');
      const entries = d.entries || [];
      const recent = d.recent || [];
      const total = d.total || 0;
      const first = recent[0];
      const sig = `${total}|${entries.length}|${first ? `${first.time}|${first.combo}|${first.result}|${first.app || ''}|${first.foreground || ''}|${first.global ? 'g' : ''}` : ''}|${entries[0] ? `${entries[0].app || ''}|${entries[0].count}|${entries[0].last}` : ''}`;
      if (force || sig !== S.observeSig) {
        S.monEntries = entries;
        S.monRecent = recent;
        S.monTotal = total;
        S.observeSig = sig;
        if (S.view === 'monitor') updateMonitorDynamic();
      }
    } catch (_) {}
  }

