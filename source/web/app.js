/* Chord — dashboard logic. Vanilla JS, no build step, no dependencies. */
(() => {
  'use strict';

  // ---------- tiny helpers ----------
  const $ = (sel, root = document) => root.querySelector(sel);
  const TOKEN = document.querySelector('meta[name="chord-token"]').content;

  function esc(v) {
    return String(v == null ? '' : v)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }

  async function api(path, opts = {}) {
    const { method = 'GET', body } = opts;
    const headers = { 'X-Chord-Token': TOKEN };
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    let res;
    try {
      res = await fetch(path, { method, headers, body: body !== undefined ? JSON.stringify(body) : undefined });
    } catch (_) {
      throw new Error('无法连接到 Chord 本地服务，应用可能已退出');
    }
    if (opts.raw) return res;
    let data = null;
    try { data = await res.json(); } catch (_) {}
    if (!res.ok) {
      const err = new Error((data && data.error) || `请求失败（${res.status}）`);
      err.status = res.status;
      throw err;
    }
    return data;
  }

  const ICONS = {
    plus: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>',
    search: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.2 4.2"/></svg>',
    play: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"><path d="M7 5.5v13l11-6.5-11-6.5Z"/></svg>',
    edit: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h4l10.5-10.5a2.1 2.1 0 0 0-3-3L5 17v3Z"/><path d="m13.5 7.5 3 3"/></svg>',
    trash: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16"/><path d="M9 7V5h6v2"/><path d="m6 7 .8 12.2A1.8 1.8 0 0 0 8.6 21h6.8a1.8 1.8 0 0 0 1.8-1.8L18 7"/><path d="M10 11v6M14 11v6"/></svg>',
    check: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>',
    checkSm: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>',
    alert: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 9v4"/><path d="M12 17h.01"/><path d="M10.3 3.9 2.6 17.2A2 2 0 0 0 4.3 20h15.4a2 2 0 0 0 1.7-2.8L13.7 3.9a2 2 0 0 0-3.4 0Z"/></svg>',
    alertSm: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M12 9v4"/><path d="M12 17h.01"/><path d="M10.3 3.9 2.6 17.2A2 2 0 0 0 4.3 20h15.4a2 2 0 0 0 1.7-2.8L13.7 3.9a2 2 0 0 0-3.4 0Z"/></svg>',
    info: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/></svg>',
    x: '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="m6 6 12 12M18 6 6 18"/></svg>',
    rec: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M12 4v8"/><circle cx="12" cy="15.5" r="4"/></svg>',
  };

  // ---------- domain constants ----------
  const VIEWS = {
    hotkeys: '快捷键',
    templates: '模板',
    monitor: '应用监听',
    activity: '触发记录',
    settings: '设置',
  };

  const RULE_RESULT_LABEL = { observed: '仅记录', blocked: '已屏蔽', replaced: '已替代' };

  const ACTION_TYPES = [
    { id: 'app', label: '程序' },
    { id: 'folder', label: '文件夹' },
    { id: 'url', label: '网址' },
    { id: 'text', label: '文本' },
    { id: 'media', label: '媒体按键' },
  ];

  const MEDIA_KEYS = [
    ['playpause', '播放 / 暂停'],
    ['next', '下一首'],
    ['prev', '上一首'],
    ['stop', '停止'],
    ['mute', '静音'],
    ['volup', '音量 +'],
    ['voldown', '音量 −'],
  ];
  const MEDIA_MAP = Object.fromEntries(MEDIA_KEYS);

  const TYPE_TAGS = { app: 'APP', folder: 'FOLDER', url: 'URL', text: 'TEXT', media: 'MEDIA' };

  const STATUS_LABEL = { active: '生效中', paused: '已暂停', disabled: '已停用', conflict: '被占用' };

  const TEMPLATES = [
    { id: 'calc', name: '打开计算器', cat: '效率', combo: 'Ctrl+Alt+C', desc: '随手调出系统计算器，算完按 Esc 或关闭即可。', action: { type: 'app', path: 'calc.exe' } },
    { id: 'notepad', name: '打开记事本', cat: '效率', combo: 'Ctrl+Alt+N', desc: '快速打开记事本，记下临时想法或待办。', action: { type: 'app', path: 'notepad.exe' } },
    { id: 'terminal', name: '打开终端', cat: '效率', combo: 'Ctrl+Alt+T', desc: '启动 Windows Terminal，直接进入命令行。', action: { type: 'app', path: 'wt.exe' } },
    { id: 'explorer', name: '打开或切换资源管理器', cat: '效率', combo: 'Ctrl+Alt+E', desc: '没有窗口时打开资源管理器；已经打开时切换到它，它在前台时则最小化。', action: { type: 'app', path: 'explorer.exe', toggle: true } },
    { id: 'settings', name: '打开系统设置', cat: '效率', combo: 'Ctrl+Alt+S', desc: '直达 Windows 设置首页，改分辨率、网络或蓝牙更快。', action: { type: 'url', path: 'ms-settings:' } },
    { id: 'recycle', name: '打开回收站', cat: '效率', combo: 'Ctrl+Alt+R', desc: '直接打开回收站，清理或还原刚删掉的文件。', action: { type: 'folder', path: 'shell:RecycleBinFolder' } },
    { id: 'play', name: '播放 / 暂停', cat: '媒体', combo: 'Ctrl+Alt+P', desc: '控制当前正在播放的音乐或视频，不用切到播放器。', action: { type: 'media', key: 'playpause' } },
    { id: 'mute', name: '静音', cat: '媒体', combo: 'Ctrl+Alt+M', desc: '一键静音或取消静音，开会前特别顺手。', action: { type: 'media', key: 'mute' } },
    { id: 'next', name: '下一首', cat: '媒体', combo: 'Ctrl+Alt+Shift+Right', desc: '切到播放列表里的下一首。', action: { type: 'media', key: 'next' } },
    { id: 'prev', name: '上一首', cat: '媒体', combo: 'Ctrl+Alt+Shift+Left', desc: '回到播放列表里的上一首。', action: { type: 'media', key: 'prev' } },
  ];

  // ---------- key recording tables ----------
  const KEYMAP = {};
  for (let i = 0; i < 26; i++) {
    const ch = String.fromCharCode(65 + i);
    KEYMAP['Key' + ch] = ch;
  }
  for (let i = 0; i <= 9; i++) {
    KEYMAP['Digit' + i] = String(i);
    KEYMAP['Numpad' + i] = 'Numpad' + i;
  }
  for (let i = 1; i <= 24; i++) KEYMAP['F' + i] = 'F' + i;
  Object.assign(KEYMAP, {
    Space: 'Space', Enter: 'Enter', Tab: 'Tab', Backspace: 'Backspace',
    Delete: 'Delete', Insert: 'Insert', Home: 'Home', End: 'End',
    PageUp: 'PageUp', PageDown: 'PageDown',
    ArrowLeft: 'Left', ArrowUp: 'Up', ArrowRight: 'Right', ArrowDown: 'Down',
    Pause: 'Pause', NumpadMultiply: 'Multiply', NumpadAdd: 'Add',
    NumpadSubtract: 'Subtract', NumpadDecimal: 'Decimal', NumpadDivide: 'Divide',
  });
  const MODIFIER_CODES = new Set(['ControlLeft', 'ControlRight', 'AltLeft', 'AltRight', 'ShiftLeft', 'ShiftRight', 'MetaLeft', 'MetaRight', 'OSLeft', 'OSRight']);

  // ---------- state ----------
  const S = {
    view: 'hotkeys',
    state: null,
    sig: '',
    filter: 'all',
    query: '',
    noticeDismissed: false,
    logs: [],
    logSig: '',
    observeSig: '',
    monEntries: [],
    monRecent: [],
    monTotal: 0,
    monQuery: '',
    editor: null,
    confirm: null,
    dead: false,
    refreshing: false,
  };

  // ---------- shared rendering bits ----------
  function keycaps(combo, cls = '') {
    const parts = String(combo || '').split('+').filter(Boolean);
    return `<span class="keys ${cls}">` + parts.map(p => `<span class="kbd">${esc(p)}</span>`).join('<span class="kbd-sep">+</span>') + '</span>';
  }

  function sameCombo(a, b) {
    return String(a || '').toLowerCase() === String(b || '').toLowerCase();
  }

  function baseName(p) {
    const s = String(p || '').replace(/\//g, '\\');
    const i = s.lastIndexOf('\\');
    return i >= 0 ? s.slice(i + 1) : s;
  }

  function describeAction(a) {
    if (!a) return '';
    switch (a.type) {
      case 'app': return (a.toggle ? '启动或切换窗口 · ' : '打开程序 · ') + baseName(a.path);
      case 'folder': return '打开文件夹 · ' + a.path;
      case 'url': return '打开网址 · ' + a.path;
      case 'text': {
        const flat = String(a.text || '').replace(/\n/g, ' ');
        return '输入文本 · ' + (flat.length > 24 ? flat.slice(0, 24) + '…' : flat);
      }
      case 'media': return '媒体按键 · ' + (MEDIA_MAP[a.key] || a.key);
      default: return '';
    }
  }

  function fmtClock(iso) {
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '--:--:--';
    const p = n => String(n).padStart(2, '0');
    return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
  }

  // ---------- toasts ----------
  function toast(msg, kind = 'ok') {
    const stack = $('#toastStack');
    const el = document.createElement('div');
    el.className = `toast ${kind}`;
    const icon = kind === 'ok' ? ICONS.checkSm : kind === 'warn' ? ICONS.alertSm : kind === 'error' ? ICONS.alertSm : ICONS.info;
    el.innerHTML = `<span class="toast-icon">${icon}</span><span>${esc(msg)}</span>`;
    stack.appendChild(el);
    setTimeout(() => {
      el.classList.add('out');
      setTimeout(() => el.remove(), 240);
    }, 3200);
  }

  // ---------- confirm dialog ----------
  function askConfirm({ title, text, confirmLabel = '确认', danger = false }) {
    return new Promise(resolve => {
      S.confirm = resolve;
      const modal = $('#modal');
      modal.querySelector('.modal').classList.toggle('danger', !!danger);
      $('#modalTitle').textContent = title;
      $('#modalText').textContent = text;
      $('#modalConfirm').textContent = confirmLabel;
      modal.hidden = false;
      $('#modalConfirm').focus();
    });
  }
  function resolveConfirm(v) {
    const modal = $('#modal');
    if (modal.hidden) return;
    modal.hidden = true;
    const r = S.confirm;
    S.confirm = null;
    if (r) r(v);
  }

  // ---------- chrome (sidebar status, topbar, notices) ----------
  function updateChrome() {
    const st = S.state;
    if (!st) return;
    const c = st.counts || {};
    const enabledCount = (c.active || 0) + (c.paused || 0);

    document.querySelectorAll('.nav-item').forEach(a => a.classList.toggle('active', a.dataset.view === S.view));
    $('#crumbCurrent').textContent = VIEWS[S.view] || '';
    const hkCount = $('#navHotkeyCount');
    hkCount.hidden = !c.total;
    hkCount.textContent = c.total || 0;
    const logCount = $('#navLogCount');
    logCount.hidden = !st.log_count;
    logCount.textContent = st.log_count > 99 ? '99+' : (st.log_count || 0);
    const rules = st.rules || [];
    const rulesEnabled = rules.filter(r => r.enabled).length;
    const ruleCount = $('#navRuleCount');
    if (ruleCount) {
      ruleCount.hidden = !rules.length;
      ruleCount.textContent = rules.length;
    }

    $('#sideVersion').textContent = 'v' + st.version;
    $('#sideEndpoint').textContent = '127.0.0.1:' + st.port;

    const side = $('#sideStatus');
    side.classList.toggle('is-off', !!st.paused);
    $('#sideTitle').textContent = st.paused ? '已暂停' : '监听中';
    let meta = '';
    if (st.paused) meta = '快捷键已全部暂停';
    else {
      const parts = [];
      if (c.total) {
        let s = `${enabledCount} 个生效`;
        if (c.conflict) s += ` · ${c.conflict} 个被占用`;
        parts.push(s);
      }
      if (rulesEnabled) parts.push(`${rulesEnabled} 条应用规则`);
      meta = parts.length ? parts.join(' · ') : '还没有快捷键';
    }
    $('#sideMeta').textContent = meta;

    const pill = $('#listenPill');
    pill.classList.toggle('is-off', !!st.paused);
    pill.classList.toggle('is-warn', !st.paused && c.conflict > 0);
    if (st.paused) $('#listenPillText').textContent = '已暂停';
    else if (c.conflict > 0) $('#listenPillText').textContent = `${c.conflict} 个组合被占用`;
    else $('#listenPillText').textContent = c.total ? `监听中 · ${enabledCount} 个生效` : '监听中 · 等待添加';

    const sw = $('#masterSwitch');
    sw.disabled = false;
    sw.setAttribute('aria-checked', st.paused ? 'false' : 'true');
    $('#masterLabel').textContent = st.paused ? '已暂停' : '监听中';

    document.title = st.paused ? 'Chord — 已暂停' : 'Chord — 快捷键管理';

    // conflict notice bar
    const conflicts = (st.hotkeys || []).filter(h => h.status === 'conflict');
    const bar = $('#noticeBar');
    if (conflicts.length && !S.noticeDismissed) {
      const first = conflicts[0];
      const names = conflicts.length > 1 ? `「${first.name}」等 ${conflicts.length} 个快捷键` : `「${first.name}」`;
      $('#noticeText').textContent = `${names}的组合已被其他程序或系统占用，暂时无法触发。可以编辑它们，换一个没被占用的组合。`;
      bar.hidden = false;
    } else {
      bar.hidden = true;
    }
  }

  function stateSig(st) {
    return JSON.stringify({
      paused: st.paused, silent: st.silent, autostart: st.autostart,
      hotkeys: st.hotkeys, counts: st.counts, log_count: st.log_count, port: st.port,
      rules: st.rules, observe: st.observe, hook_ok: st.hook_ok, hook_error: st.hook_error,
    });
  }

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

  // ---------- monitor view (other apps' shortcuts) ----------
  function ruleModeTag(r) {
    return r.mode === 'block'
      ? '<span class="rule-mode block">屏蔽</span>'
      : '<span class="rule-mode action">替代</span>';
  }

  function ruleRowHTML(r) {
    const apps = (r.apps || []).map(a => `<span class="app-chip" title="${a === '*' ? '匹配所有前台应用' : esc(a)}">${a === '*' ? '所有应用' : esc(a)}</span>`).join('');
    return `
      <div class="hk-row rule-row ${r.enabled ? '' : 'is-off'}" data-id="${esc(r.id)}">
        <button type="button" class="switch" role="switch" aria-checked="${r.enabled ? 'true' : 'false'}" aria-label="${r.enabled ? '停用' : '启用'} ${esc(r.name)}" title="${r.enabled ? '停用' : '启用'}" data-action="toggle-rule" data-id="${esc(r.id)}"></button>
        ${keycaps(r.combo, 'hk-keys')}
        <div class="hk-main">
          <div class="hk-name">${esc(r.name)}${ruleModeTag(r)}</div>
          <div class="hk-sub">
            <span class="rule-apps">${apps}</span>
            <span class="hk-summary" title="${esc(r.summary)}">${esc(r.summary)}</span>
          </div>
        </div>
        <span class="hk-status ${r.enabled ? 'st-active' : 'st-disabled'}"><span class="st-dot"></span>${r.enabled ? '已启用' : '已停用'}</span>
        <div class="hk-actions">
          ${r.mode === 'action' ? `<button type="button" class="hk-act" title="立即试运行" aria-label="试运行 ${esc(r.name)}" data-action="test-rule" data-id="${esc(r.id)}">${ICONS.play}</button>` : ''}
          <button type="button" class="hk-act" title="编辑" aria-label="编辑 ${esc(r.name)}" data-action="edit-rule" data-id="${esc(r.id)}">${ICONS.edit}</button>
          <button type="button" class="hk-act danger" title="删除" aria-label="删除 ${esc(r.name)}" data-action="del-rule" data-id="${esc(r.id)}">${ICONS.trash}</button>
        </div>
      </div>`;
  }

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

  function ruleEmptyHTML() {
    return `
      <div class="empty slim">
        <div class="empty-keys">
          <span class="kbd">Ctrl</span><span class="kbd-sep">+</span>
          <span class="kbd">Shift</span><span class="kbd-sep">+</span>
          <span class="kbd accent">P</span>
        </div>
        <h2>还没有应用规则</h2>
        <p>当某个应用位于前台时，Chord 可以先把它按下的组合键接管过来：屏蔽掉（应用收不到），或替换成 Chord 的动作。其他应用不受影响。</p>
        <div class="empty-actions">
          <button type="button" class="btn primary" data-action="new-rule">${ICONS.plus} 新建应用规则</button>
        </div>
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

  // ---------- settings view ----------
  function renderSettings() {
    const st = S.state;
    if (!st) return;
    const c = st.counts || {};
    const enabled = (c.active || 0) + (c.paused || 0);
    const root = $('#viewRoot');
    root.innerHTML = `
      <div class="view">
        <div class="page-head">
          <div>
            <div class="eyebrow">SETTINGS</div>
            <h1>设置</h1>
            <p class="page-sub">启动方式、触发反馈与配置备份。所有数据都留在本机，不会上传到任何地方。</p>
          </div>
        </div>
        <div class="settings-stack">
          <section class="panel">
            <div class="panel-head"><div class="eyebrow">GENERAL</div></div>
            <div class="set-row">
              <div class="set-main">
                <div class="set-name" id="autostartLabel">开机自动启动</div>
                <div class="set-desc">登录 Windows 后在托盘静默运行 Chord，不弹出窗口。只写入当前用户的启动项，不需要管理员权限。</div>
              </div>
              <div class="set-side"><button type="button" class="switch" role="switch" aria-checked="${st.autostart ? 'true' : 'false'}" aria-labelledby="autostartLabel" data-action="set-autostart"></button></div>
            </div>
            <div class="set-row">
              <div class="set-main">
                <div class="set-name" id="notifyLabel">触发时显示系统通知</div>
                <div class="set-desc">通过快捷键触发动作时，在右下角弹出托盘通知；手动试运行不会弹出。</div>
              </div>
              <div class="set-side"><button type="button" class="switch" role="switch" aria-checked="${st.silent ? 'false' : 'true'}" aria-labelledby="notifyLabel" data-action="set-notify"></button></div>
            </div>
          </section>

          <section class="panel">
            <div class="panel-head"><div class="eyebrow">CONFIGURATION</div></div>
            <div class="set-row">
              <div class="set-main">
                <div class="set-name">导出快捷键配置</div>
                <div class="set-desc">把当前全部快捷键、应用规则与监听开关保存为 chord-hotkeys.json，可用于备份或迁移到另一台电脑。</div>
              </div>
              <div class="set-side"><button type="button" class="btn ghost sm" data-action="export-config">导出…</button></div>
            </div>
            <div class="set-row">
              <div class="set-main">
                <div class="set-name">导入配置</div>
                <div class="set-desc">用 JSON 文件替换当前快捷键与应用规则。导入前会完整校验，文件有误时不会改动现有配置。</div>
              </div>
              <div class="set-side">
                <input type="file" id="importFile" accept=".json,application/json" hidden>
                <button type="button" class="btn ghost sm" data-action="import-config">选择文件…</button>
              </div>
            </div>
            <div class="set-row">
              <div class="set-main">
                <div class="set-name">数据目录</div>
                <div class="set-desc">配置、日志与界面缓存都保存在这里。把 Chord.exe 和 Chord-data 一起复制，就完成了迁移。</div>
              </div>
              <div class="set-side"><button type="button" class="btn ghost sm" data-action="open-data-dir">打开文件夹</button></div>
            </div>
          </section>

          <section class="panel">
            <div class="panel-head"><div class="eyebrow">ABOUT</div></div>
            <dl class="about-grid">
              <dt>版本</dt><dd class="mono">Chord v${esc(st.version)}</dd>
              <dt>数据目录</dt><dd class="mono">${esc(st.data_dir)}</dd>
              <dt>本地监听</dt><dd class="mono">127.0.0.1:${st.port}</dd>
              <dt>快捷键</dt><dd>${c.total || 0} 个（${enabled} 个已启用${c.conflict ? `，其中 ${c.conflict} 个被占用` : ''}）</dd>
              <dt>应用规则</dt><dd>${(st.rules || []).length} 条（${(st.rules || []).filter(r => r.enabled).length} 条已启用）</dd>
            </dl>
            <div class="set-row" style="border-top:1px solid var(--line)">
              <div class="set-main">
                <div class="set-name">退出 Chord</div>
                <div class="set-desc">停止快捷键监听、移除托盘图标并关闭本窗口。已保存的配置不会丢失，下次打开会重新载入。</div>
              </div>
              <div class="set-side"><button type="button" class="btn danger sm" data-action="quit-app">退出 Chord</button></div>
            </div>
          </section>
        </div>
      </div>`;
  }

  // ---------- router ----------
  function parseView() {
    const v = location.hash.replace(/^#\/?/, '').split('?')[0];
    return VIEWS[v] ? v : 'hotkeys';
  }

  function renderView() {
    if (!S.state) return;
    if (S.view === 'hotkeys') renderHotkeys();
    else if (S.view === 'templates') renderTemplates();
    else if (S.view === 'monitor') renderMonitor();
    else if (S.view === 'activity') renderActivity();
    else if (S.view === 'settings') renderSettings();
  }

  function onRoute() {
    const v = parseView();
    if (v === S.view) return;
    S.view = v;
    S.query = '';
    S.filter = 'all';
    document.getElementById('appShell').classList.remove('sidebar-open');
    renderView();
    updateChrome();
    window.scrollTo(0, 0);
    if (v === 'activity') refreshLogs(true);
    if (v === 'monitor') refreshObserve(true);
  }

  // ---------- state refresh ----------
  async function refreshState() {
    const st = await api('/api/state');
    applyState(st);
    return st;
  }

  function applyState(st) {
    S.state = st;
    S.sig = stateSig(st);
    updateChrome();
    if (S.editor) return;
    if (S.view === 'hotkeys') updateHotkeyDynamic();
    else if (S.view === 'templates') renderTemplatesBody();
    else if (S.view === 'monitor') updateMonitorDynamic();
    else if (S.view === 'settings') renderSettings();
  }

  async function poll() {
    if (S.dead) return;
    try {
      const st = await api('/api/state');
      const sig = stateSig(st);
      if (sig !== S.sig) applyState(st);
      if (S.view === 'activity') await refreshLogs(false);
      if (S.view === 'monitor') await refreshObserve(false);
    } catch (_) { /* service may be shutting down */ }
  }

  // ---------- editor ----------
  const DEFAULT_ACTION = () => ({ type: 'app', path: '', args: '', toggle: false, text: '', key: 'playpause' });

  function buildEditorShell() {
    const wrap = document.createElement('div');
    wrap.className = 'modal-backdrop';
    wrap.id = 'editorModal';
    wrap.hidden = true;
    wrap.innerHTML = '<div class="editor" role="dialog" aria-modal="true" aria-labelledby="editorTitle" id="editorBox"></div>';
    document.body.appendChild(wrap);
    wrap.addEventListener('mousedown', (e) => { if (e.target === wrap) closeEditor(); });
  }

  function openEditor(hk) {
    if (hk) {
      const a = hk.action || {};
      S.editor = {
        kind: 'hotkey', mode: 'edit', id: hk.id, name: hk.name, combo: hk.combo, enabled: !!hk.enabled,
        action: {
          type: a.type || 'app', path: a.path || '', args: a.args || '',
          toggle: !!a.toggle, text: a.text || '', key: a.key || 'playpause',
        },
        recording: false, liveMods: null, recHint: null, probe: null, probing: false, error: null, saving: false,
      };
    } else {
      S.editor = {
        kind: 'hotkey', mode: 'create', id: null, name: '', combo: '', enabled: true,
        action: DEFAULT_ACTION(),
        recording: false, liveMods: null, recHint: null, probe: null, probing: false, error: null, saving: false,
      };
    }
    $('#editorModal').hidden = false;
    renderEditor();
    if (!hk) {
      const nameInput = $('#fName');
      if (nameInput) nameInput.focus();
    }
  }

  function closeEditor() {
    if (!S.editor || S.editor.saving) return;
    S.editor = null;
    const m = $('#editorModal');
    if (m) m.hidden = true;
  }

  function openRuleEditor(rule, prefill) {
    const p = prefill || {};
    if (rule) {
      const a = rule.action || {};
      S.editor = {
        kind: 'rule', mode: 'edit', id: rule.id, name: rule.name,
        appsText: (rule.apps || []).join(', '), combo: rule.combo,
        enabled: !!rule.enabled, ruleMode: rule.mode === 'action' ? 'action' : 'block',
        action: {
          type: a.type || 'app', path: a.path || '', args: a.args || '',
          toggle: !!a.toggle, text: a.text || '', key: a.key || 'playpause',
        },
        recording: false, liveMods: null, recHint: null, probe: null, probing: false, error: null, saving: false,
      };
    } else {
      S.editor = {
        kind: 'rule', mode: 'create', id: null, name: p.name || '', appsText: p.appsText || '',
        combo: p.combo || '', enabled: true, ruleMode: 'block', action: DEFAULT_ACTION(),
        recording: false, liveMods: null, recHint: null, probe: null, probing: false, error: null, saving: false,
      };
    }
    $('#editorModal').hidden = false;
    renderEditor();
    if (!rule) {
      const nameInput = $('#fName');
      if (nameInput) nameInput.focus();
    }
  }

  function withFocus(rootEl, fn) {
    const active = document.activeElement;
    let id = null, selStart = null, selEnd = null;
    if (active && rootEl.contains(active) && active.id) {
      id = active.id;
      try { selStart = active.selectionStart; selEnd = active.selectionEnd; } catch (_) {}
    }
    fn();
    if (id) {
      const el = rootEl.querySelector('#' + CSS.escape(id));
      if (el) {
        el.focus({ preventScroll: true });
        if (selStart != null && typeof el.setSelectionRange === 'function') {
          try { el.setSelectionRange(selStart, selEnd); } catch (_) {}
        }
      }
    }
  }

  function recorderHTML(e) {
    if (e.recording) {
      const m = e.liveMods || {};
      const parts = [];
      if (m.ctrl) parts.push('Ctrl');
      if (m.alt) parts.push('Alt');
      if (m.shift) parts.push('Shift');
      if (m.win) parts.push('Win');
      const preview = parts.length
        ? parts.map(p => `<span class="kbd">${p}</span>`).join('<span class="kbd-sep">+</span>') + '<span class="kbd-sep">+</span><span class="kbd" style="opacity:.45">?</span>'
        : '<span class="rec-hint">请按下组合键，例如 Ctrl + Alt + K</span>';
      return `${preview}<span class="rec-right"><span class="rec-live"><span class="rec-dot"></span>正在录制 · Esc 取消</span></span>`;
    }
    if (e.combo) {
      return `${keycaps(e.combo)}
        <span class="rec-right">
          <button type="button" class="rec-btn" data-action="record-start">${ICONS.rec} 重新录制</button>
          <button type="button" class="rec-btn" data-action="clear-combo" aria-label="清除组合键" title="清除组合键">${ICONS.x}</button>
        </span>`;
    }
    return `<span class="rec-hint">点击这里，然后按下想用的组合键，例如 Ctrl + Alt + K</span>`;
  }

  function probeNoteHTML(e) {
    if (!e.combo) {
      return `<div class="combo-note muted">${ICONS.info}<span>至少包含 Ctrl、Alt、Shift、Win 中的一个修饰键；也可以单独使用 F1–F24。</span></div>`;
    }
    if (e.recHint) return `<div class="combo-note bad">${ICONS.alertSm}<span>${esc(e.recHint)}</span></div>`;
    if (e.probing) return `<div class="combo-note muted">${ICONS.info}<span>正在检测组合是否可用…</span></div>`;
    const p = e.probe;
    if (!p) return '';
    if (p.ok) {
      if (p.notice) return `<div class="combo-note warn">${ICONS.alertSm}<span>${esc(p.notice)}</span></div>`;
      return `<div class="combo-note ok">${ICONS.checkSm}<span>组合可用，保存后立即生效。</span></div>`;
    }
    if (p.reason === 'internal') return `<div class="combo-note bad">${ICONS.alertSm}<span>${esc(p.message || '与已有快捷键冲突')}，请换一个组合。</span></div>`;
    if (p.reason === 'occupied') return `<div class="combo-note warn">${ICONS.alertSm}<span>${esc(p.message || '该组合已被占用')}。仍然可以保存，但这项会标记为「被占用」且不会生效。</span></div>`;
    return `<div class="combo-note warn">${ICONS.alertSm}<span>${esc(p.message || '无法检测该组合')}</span></div>`;
  }

  function actionFieldsHTML(e) {
    const a = e.action;
    switch (a.type) {
      case 'app':
        return `
          <div class="field">
            <div class="field-label"><span>程序</span><span class="opt">完整路径，或在 PATH 中的程序名</span></div>
            <div class="input-row">
              <input class="input" id="fPath" data-field="path" value="${esc(a.path)}" placeholder="notepad.exe 或 C:\\Program Files\\App\\app.exe" autocomplete="off" spellcheck="false">
              <button type="button" class="btn ghost" data-action="pick-file">浏览…</button>
            </div>
          </div>
          <div class="field">
            <div class="field-label"><span>启动参数</span><span class="opt">可选</span></div>
            <input class="input" id="fArgs" data-field="args" value="${esc(a.args)}" placeholder="例如 --incognito 或 &quot;C:\\docs\\notes.txt&quot;" autocomplete="off" spellcheck="false">
          </div>
          <div class="check-row">
            <button type="button" class="switch" role="switch" aria-checked="${a.toggle ? 'true' : 'false'}" data-action="toggle-act-option" data-opt="toggle" aria-label="已运行时切换到窗口"></button>
            <div class="set-main">
              <div class="set-name">已运行时切换到窗口</div>
              <div class="set-desc">不重复启动，而是把已打开的窗口切到前台；它已经在前台时则最小化。</div>
            </div>
          </div>`;
      case 'folder':
        return `
          <div class="field">
            <div class="field-label"><span>文件夹</span><span class="opt">支持 %USERPROFILE% 等环境变量</span></div>
            <input class="input" id="fPath" data-field="path" value="${esc(a.path)}" placeholder="C:\\Users\\你\\Downloads 或 shell:RecycleBinFolder" autocomplete="off" spellcheck="false">
          </div>`;
      case 'url':
        return `
          <div class="field">
            <div class="field-label"><span>网址</span><span class="opt">可省略 https://</span></div>
            <input class="input" id="fPath" data-field="path" value="${esc(a.path)}" placeholder="https://example.com 或 ms-settings:" autocomplete="off" spellcheck="false">
            <div class="combo-note muted">${ICONS.info}<span>支持 http、https 链接，以及 ms-settings: 开头的系统设置页面。</span></div>
          </div>`;
      case 'text':
        return `
          <div class="field">
            <div class="field-label"><span>要输入的文字</span><span class="opt">最多 2000 字，支持换行</span></div>
            <textarea class="textarea" id="fText" data-field="text" rows="4" placeholder="按下快捷键时，把这段文字输入到当前窗口…">${esc(a.text)}</textarea>
            <div class="combo-note muted">${ICONS.info}<span>以模拟键盘输入的方式逐字键入，不会占用剪贴板；换行会发送回车。</span></div>
          </div>`;
      case 'media':
        return `
          <div class="field">
            <div class="field-label"><span>媒体按键</span><span class="opt">按下快捷键时发送给系统</span></div>
            <select class="select" id="fKey" data-field="key">
              ${MEDIA_KEYS.map(([k, label]) => `<option value="${k}" ${a.key === k ? 'selected' : ''}>${label}</option>`).join('')}
            </select>
          </div>`;
    }
    return '';
  }

  function ruleComboNoteHTML(e) {
    if (e.recHint) return `<div class="combo-note bad">${ICONS.alertSm}<span>${esc(e.recHint)}</span></div>`;
    if (e.combo) return `<div class="combo-note muted">${ICONS.info}<span>不占用系统全局热键，只在上述应用位于前台时由键盘钩子拦截；同一组合在其他应用里照常生效。</span></div>`;
    return `<div class="combo-note muted">${ICONS.info}<span>点击上方区域，按下要接管的组合键，例如 Ctrl+Shift+P 或 F5。</span></div>`;
  }

  function renderRuleEditor(box, e) {
    const seg = e.ruleMode === 'action'
      ? ACTION_TYPES.map(t => `<button type="button" class="seg-btn ${e.action.type === t.id ? 'active' : ''}" data-action="set-act-type" data-type="${t.id}">${t.label}</button>`).join('')
      : '';
    const html = `
      <div class="editor-head">
        <div>
          <div class="eyebrow">${e.mode === 'edit' ? 'EDIT APP RULE' : 'NEW APP RULE'}</div>
          <h2 id="editorTitle">${e.mode === 'edit' ? '编辑应用规则' : '新建应用规则'}</h2>
        </div>
        <button type="button" class="icon-btn" data-action="close-editor" aria-label="关闭">${ICONS.x}</button>
      </div>
      <div class="editor-body">
        <div class="field">
          <div class="field-label"><span>规则名称</span><span class="opt">最多 40 个字</span></div>
          <input class="input" id="fName" data-field="name" value="${esc(e.name)}" placeholder="例如：在 VS Code 中屏蔽 Ctrl+Shift+P" maxlength="40" autocomplete="off" spellcheck="false">
        </div>
        <div class="field">
          <div class="field-label"><span>作用应用</span><span class="opt">仅这些应用位于前台时生效</span></div>
          <input class="input" id="fApps" data-field="apps" value="${esc(e.appsText)}" placeholder="code.exe, idea64.exe 或 *" autocomplete="off" spellcheck="false">
          <div class="combo-note muted">${ICONS.info}<span>填写进程名（可省略 .exe），多个用逗号分隔；<b>*</b> 代表所有应用。不确定进程名时，可先开启按键监听，从监听到的记录里点「建为规则」。</span></div>
        </div>
        <div class="field">
          <div class="field-label"><span>快捷键组合</span><span class="opt">应用内的快捷键也可以接管</span></div>
          <div class="recorder ${e.recording ? 'is-recording' : ''}" id="recorder" tabindex="0" role="button" aria-label="录制快捷键组合" data-action="record-start">${recorderHTML(e)}</div>
          <div id="comboNote">${ruleComboNoteHTML(e)}</div>
        </div>
        <div class="field">
          <div class="field-label"><span>行为</span><span class="opt">应用里的组合键被按下后</span></div>
          <div class="seg seg-2" role="tablist" aria-label="规则行为">
            <button type="button" class="seg-btn ${e.ruleMode === 'block' ? 'active' : ''}" data-action="set-rule-mode" data-mode="block">屏蔽按键</button>
            <button type="button" class="seg-btn ${e.ruleMode === 'action' ? 'active' : ''}" data-action="set-rule-mode" data-mode="action">替代为动作</button>
          </div>
          ${e.ruleMode === 'block'
            ? `<div class="combo-note muted">${ICONS.info}<span>按下这个组合时直接吞掉，目标应用收不到该按键，相当于禁用它在应用内的快捷键。</span></div>`
            : `<div class="seg" role="tablist" aria-label="动作类型">${seg}</div>${actionFieldsHTML(e)}`}
        </div>
        <div class="check-row">
          <button type="button" class="switch" role="switch" aria-checked="${e.enabled ? 'true' : 'false'}" data-action="toggle-act-option" data-opt="enabled" aria-label="启用此规则"></button>
          <div class="set-main">
            <div class="set-name">启用此规则</div>
            <div class="set-desc">保存后立即生效；关闭后只保留配置，该应用会重新收到这个按键。</div>
          </div>
        </div>
        ${e.error ? `<div class="form-error">${ICONS.alertSm}<span>${esc(e.error)}</span></div>` : ''}
      </div>
      <div class="editor-foot">
        <span class="grow"></span>
        <button type="button" class="btn ghost" data-action="close-editor">取消</button>
        <button type="button" class="btn primary" data-action="save-rule" ${e.saving ? 'disabled' : ''}>${e.saving ? '保存中…' : (e.mode === 'edit' ? '保存修改' : '创建规则')}</button>
      </div>`;
    withFocus(box, () => { box.innerHTML = html; });
  }

  function renderEditor() {
    const e = S.editor;
    if (!e) return;
    const box = $('#editorBox');
    if (!box) return;
    if (e.kind === 'rule') { renderRuleEditor(box, e); return; }
    const seg = ACTION_TYPES.map(t => `<button type="button" class="seg-btn ${e.action.type === t.id ? 'active' : ''}" data-action="set-act-type" data-type="${t.id}">${t.label}</button>`).join('');
    const html = `
      <div class="editor-head">
        <div>
          <div class="eyebrow">${e.mode === 'edit' ? 'EDIT HOTKEY' : 'NEW HOTKEY'}</div>
          <h2 id="editorTitle">${e.mode === 'edit' ? '编辑快捷键' : '新建快捷键'}</h2>
        </div>
        <button type="button" class="icon-btn" data-action="close-editor" aria-label="关闭">${ICONS.x}</button>
      </div>
      <div class="editor-body">
        <div class="field">
          <div class="field-label"><span>名称</span><span class="opt">最多 40 个字</span></div>
          <input class="input" id="fName" data-field="name" value="${esc(e.name)}" placeholder="例如：打开计算器" maxlength="40" autocomplete="off" spellcheck="false">
        </div>
        <div class="field">
          <div class="field-label"><span>快捷键组合</span><span class="opt">全局生效 · 无需窗口在前台</span></div>
          <div class="recorder ${e.recording ? 'is-recording' : ''}" id="recorder" tabindex="0" role="button" aria-label="录制快捷键组合" data-action="record-start">${recorderHTML(e)}</div>
          <div id="comboNote">${probeNoteHTML(e)}</div>
        </div>
        <div class="field">
          <div class="field-label"><span>动作</span><span class="opt">按下组合键时执行</span></div>
          <div class="seg" role="tablist" aria-label="动作类型">${seg}</div>
          ${actionFieldsHTML(e)}
        </div>
        <div class="check-row">
          <button type="button" class="switch" role="switch" aria-checked="${e.enabled ? 'true' : 'false'}" data-action="toggle-act-option" data-opt="enabled" aria-label="启用此快捷键"></button>
          <div class="set-main">
            <div class="set-name">启用此快捷键</div>
            <div class="set-desc">保存后立即注册并开始监听；关闭后只保存配置，不占用组合。</div>
          </div>
        </div>
        ${e.error ? `<div class="form-error">${ICONS.alertSm}<span>${esc(e.error)}</span></div>` : ''}
      </div>
      <div class="editor-foot">
        <span class="grow"></span>
        <button type="button" class="btn ghost" data-action="close-editor">取消</button>
        <button type="button" class="btn primary" data-action="save-hotkey" ${e.saving ? 'disabled' : ''}>${e.saving ? '保存中…' : (e.mode === 'edit' ? '保存修改' : '添加快捷键')}</button>
      </div>`;
    withFocus(box, () => { box.innerHTML = html; });
  }

  function actionPayload(a) {
    switch (a.type) {
      case 'app': return { type: 'app', path: a.path.trim(), args: a.args.trim(), toggle: !!a.toggle };
      case 'folder': return { type: 'folder', path: a.path.trim() };
      case 'url': return { type: 'url', path: a.path.trim() };
      case 'text': return { type: 'text', text: a.text };
      case 'media': return { type: 'media', key: a.key };
    }
    return { type: a.type };
  }

  async function runProbe() {
    const e = S.editor;
    if (!e || e.kind === 'rule' || !e.combo) return;
    const combo = e.combo;
    e.probing = true;
    updateProbeNoteOnly();
    let res;
    try {
      res = await api('/api/probe', { method: 'POST', body: { combo, exclude_id: e.id || '' } });
    } catch (err) {
      res = { ok: false, reason: 'error', message: err.message };
    }
    if (!S.editor || S.editor !== e || e.combo !== combo) return;
    e.probing = false;
    e.probe = res;
    updateProbeNoteOnly();
  }

  function updateProbeNoteOnly() {
    const e = S.editor;
    if (!e) return;
    const holder = $('#comboNote');
    if (holder) holder.innerHTML = probeNoteHTML(e);
  }

  async function saveHotkey() {
    const e = S.editor;
    if (!e || e.saving) return;
    const name = e.name.trim();
    const a = e.action;
    let error = null;
    if (!name) error = '请填写快捷键名称';
    else if (!e.combo) error = '请先录制快捷键组合';
    else if (a.type === 'app' && !a.path.trim()) error = '请填写要打开的程序路径或名称';
    else if (a.type === 'folder' && !a.path.trim()) error = '请填写文件夹路径';
    else if (a.type === 'url' && !a.path.trim()) error = '请填写网址';
    else if (a.type === 'text' && !a.text) error = '请填写要输入的文字';
    if (error) {
      e.error = error;
      e.recording = false;
      renderEditor();
      return;
    }
    e.error = null;
    e.saving = true;
    e.recording = false;
    renderEditor();
    const body = { name, combo: e.combo, enabled: !!e.enabled, action: actionPayload(a) };
    try {
      let saved;
      if (e.mode === 'edit') saved = await api('/api/hotkeys/' + encodeURIComponent(e.id), { method: 'PUT', body });
      else saved = await api('/api/hotkeys', { method: 'POST', body });
      S.editor = null;
      $('#editorModal').hidden = true;
      await refreshState();
      if (saved && saved.status === 'conflict') toast(`已保存「${saved.name}」，但组合被其他程序占用，暂时不会生效`, 'warn');
      else toast(e.mode === 'edit' ? `已保存「${saved.name}」` : `已添加「${saved.name}」，现在可以按下试试`, 'ok');
    } catch (err) {
      if (!S.editor) return;
      S.editor.saving = false;
      S.editor.error = err.message || '保存失败';
      renderEditor();
    }
  }

  async function saveRule() {
    const e = S.editor;
    if (!e || e.saving || e.kind !== 'rule') return;
    const name = e.name.trim();
    const apps = e.appsText.split(/[,，;；\n]+/).map(s => s.trim()).filter(Boolean);
    const a = e.action;
    let error = null;
    if (!name) error = '请填写规则名称';
    else if (!apps.length) error = '请填写作用应用，例如 code.exe，或用 * 表示所有应用';
    else if (!e.combo) error = '请先录制快捷键组合';
    else if (e.ruleMode === 'action') {
      if (a.type === 'app' && !a.path.trim()) error = '请填写要打开的程序路径或名称';
      else if (a.type === 'folder' && !a.path.trim()) error = '请填写文件夹路径';
      else if (a.type === 'url' && !a.path.trim()) error = '请填写网址';
      else if (a.type === 'text' && !a.text) error = '请填写要输入的文字';
    }
    if (error) {
      e.error = error;
      e.recording = false;
      renderEditor();
      return;
    }
    e.error = null;
    e.saving = true;
    e.recording = false;
    renderEditor();
    const body = {
      name, apps, combo: e.combo, mode: e.ruleMode, enabled: !!e.enabled,
      action: e.ruleMode === 'action' ? actionPayload(a) : { type: 'app' },
    };
    try {
      let saved;
      if (e.mode === 'edit') saved = await api('/api/rules/' + encodeURIComponent(e.id), { method: 'PUT', body });
      else saved = await api('/api/rules', { method: 'POST', body });
      S.editor = null;
      $('#editorModal').hidden = true;
      await refreshState();
      toast(e.mode === 'edit' ? `已保存规则「${saved.name}」` : `已创建规则「${saved.name}」，在 ${saved.apps.map(x => x === '*' ? '任意应用' : x).join(' / ')} 中按 ${saved.combo} 试试`, 'ok');
    } catch (err) {
      if (!S.editor) return;
      S.editor.saving = false;
      S.editor.error = err.message || '保存失败';
      renderEditor();
    }
  }

  // ---------- key recording ----------
  function handleRecorderKey(ev) {
    const e = S.editor;
    if (!e || !e.recording) return;
    if (ev.repeat) return;
    const mods = { ctrl: ev.ctrlKey, alt: ev.altKey, shift: ev.shiftKey, win: ev.metaKey };
    const code = ev.code || '';
    if (MODIFIER_CODES.has(code)) {
      e.liveMods = mods;
      e.recHint = null;
      renderEditor();
      return;
    }
    if (code === 'Escape' && !mods.ctrl && !mods.alt && !mods.shift && !mods.win) {
      e.recording = false;
      e.liveMods = null;
      e.recHint = null;
      renderEditor();
      return;
    }
    const keyName = KEYMAP[code];
    if (!keyName) {
      e.liveMods = mods;
      e.recHint = '这个按键暂不支持，换一个试试（字母、数字、F1–F24、方向键、空格等）';
      renderEditor();
      return;
    }
    const labels = [];
    if (mods.ctrl) labels.push('Ctrl');
    if (mods.alt) labels.push('Alt');
    if (mods.shift) labels.push('Shift');
    if (mods.win) labels.push('Win');
    labels.push(keyName);
    const isF = /^F([1-9]|1[0-9]|2[0-4])$/.test(keyName);
    if (labels.length === 1 && !isF) {
      e.liveMods = mods;
      e.recHint = '全局快捷键至少需要 Ctrl、Alt、Shift 或 Win 之一（单独的 F1–F24 除外）';
      renderEditor();
      return;
    }
    const combo = labels.join('+');
    if (combo === 'Ctrl+Alt+Delete') {
      e.liveMods = mods;
      e.recHint = 'Ctrl+Alt+Delete 是系统保留组合，无法注册';
      renderEditor();
      return;
    }
    e.combo = combo;
    e.recording = false;
    e.liveMods = null;
    e.recHint = null;
    e.probe = null;
    e.error = null;
    renderEditor();
    runProbe();
  }

  // ---------- actions ----------
  async function addTemplate(id) {
    const t = TEMPLATES.find(x => x.id === id);
    if (!t) return;
    try {
      const saved = await api('/api/hotkeys', { method: 'POST', body: { name: t.name, combo: t.combo, enabled: true, action: t.action } });
      await refreshState();
      if (saved.status === 'conflict') toast(`已添加「${t.name}」，但 ${t.combo} 已被其他程序占用，暂时不会生效`, 'warn');
      else toast(`已添加「${t.name}」，按下 ${t.combo} 试试`, 'ok');
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  async function exportConfig() {
    try {
      const res = await api('/api/export', { raw: true });
      if (!res.ok) throw new Error('导出失败');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'chord-hotkeys.json';
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast('已导出 chord-hotkeys.json');
    } catch (err) {
      toast(err.message || '导出失败', 'error');
    }
  }

  async function importConfigFile(file) {
    if (!file) return;
    let parsed;
    try {
      parsed = JSON.parse(await file.text());
    } catch (_) {
      toast('这个文件不是有效的 JSON 配置', 'error');
      return;
    }
    if (!parsed || !Array.isArray(parsed.hotkeys)) {
      toast('文件里没有找到 hotkeys 列表，无法导入', 'error');
      return;
    }
    const cur = (S.state.counts && S.state.counts.total) || 0;
    const ruleInfo = Array.isArray(parsed.app_rules) ? `，以及 ${parsed.app_rules.length} 条应用规则` : '（文件未包含应用规则，现有规则会保留）';
    const ok = await askConfirm({
      title: '导入配置',
      text: `将用文件中的 ${parsed.hotkeys.length} 个快捷键${ruleInfo}替换当前配置。导入前会完整校验，格式有误时不会改动现有配置。`,
      confirmLabel: '导入并替换',
    });
    if (!ok) return;
    try {
      const r = await api('/api/import', { method: 'POST', body: { config: parsed } });
      const ruleN = r.state && r.state.rules ? r.state.rules.length : 0;
      toast(`已导入 ${r.imported} 个快捷键${Array.isArray(parsed.app_rules) ? `、${ruleN} 条应用规则` : ''}`, 'ok');
      if (r.state) applyState(r.state);
      if (S.state.paused) toast('当前处于暂停状态，恢复监听后导入的快捷键才会生效', 'warn');
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  async function quitApp() {
    const ok = await askConfirm({
      title: '退出 Chord',
      text: '退出后将停止快捷键监听，并移除系统托盘图标。已保存的配置不会丢失。',
      confirmLabel: '退出 Chord',
      danger: true,
    });
    if (!ok) return;
    try { await api('/api/quit', { method: 'POST' }); } catch (_) {}
    S.dead = true;
    if (S.editor) { S.editor.saving = true; $('#editorModal').hidden = true; S.editor = null; }
    $('#goodbye').hidden = false;
  }

  // ---------- event wiring ----------
  function handleAction(act, el, ev) {
    const id = el.dataset.id;
    switch (act) {
      case 'new-hotkey': openEditor(null); break;
      case 'go-templates': location.hash = '#/templates'; break;
      case 'go-hotkeys': location.hash = '#/hotkeys'; break;
      case 'set-filter': S.filter = el.dataset.filter; updateHotkeyDynamic(); break;
      case 'clear-filter': S.query = ''; S.filter = 'all'; renderHotkeys(); break;
      case 'edit-hk': { const h = findHotkey(id); if (h) openEditor(h); break; }
      case 'del-hk': {
        const h = findHotkey(id);
        if (!h) break;
        askConfirm({ title: '删除快捷键', text: `确定删除「${h.name}」吗？删除后组合 ${h.combo} 会被释放，不再触发任何动作。`, confirmLabel: '删除', danger: true }).then(async (ok) => {
          if (!ok) return;
          try {
            await api('/api/hotkeys/' + encodeURIComponent(id), { method: 'DELETE' });
            toast(`已删除「${h.name}」`);
            await refreshState();
          } catch (err) { toast(err.message, 'error'); }
        });
        break;
      }
      case 'toggle-hk': {
        ev.preventDefault();
        const h = findHotkey(id);
        if (!h) break;
        api(`/api/hotkeys/${encodeURIComponent(id)}/toggle`, { method: 'POST', body: { enabled: !h.enabled } })
          .then(async (v) => {
            await refreshState();
            if (v.status === 'conflict') toast(`已启用「${v.name}」，但组合被占用，暂时无法触发`, 'warn');
            else if (v.enabled) toast(`已启用「${v.name}」`);
            else toast(`已停用「${v.name}」`);
          })
          .catch(err => toast(err.message, 'error'));
        break;
      }
      case 'test-hk': {
        api(`/api/hotkeys/${encodeURIComponent(id)}/test`, { method: 'POST' })
          .then(async (r) => {
            if (r.ok) toast('已执行', 'ok'); else toast(r.error || '执行失败', 'error');
            await refreshState();
            await refreshLogs(false);
          })
          .catch(err => toast(err.message, 'error'));
        break;
      }
      case 'add-template': addTemplate(id); break;
      case 'clear-logs': {
        askConfirm({ title: '清空触发记录', text: '将清空内存中的全部触发记录，此操作不可撤销。', confirmLabel: '清空', danger: true }).then(async (ok) => {
          if (!ok) return;
          try { await api('/api/logs', { method: 'DELETE' }); S.logs = []; S.logSig = ''; renderActivityList(); await refreshState(); toast('已清空触发记录'); }
          catch (err) { toast(err.message, 'error'); }
        });
        break;
      }
      case 'set-autostart': {
        const next = !S.state.autostart;
        api('/api/settings', { method: 'POST', body: { autostart: next } })
          .then(st => { applyState(st); toast(next ? '已开启开机自启' : '已关闭开机自启'); })
          .catch(err => { toast(err.message, 'error'); });
        break;
      }
      case 'set-notify': {
        const currentlyOn = !S.state.silent;
        api('/api/settings', { method: 'POST', body: { silent: currentlyOn } })
          .then(st => { applyState(st); toast(currentlyOn ? '已关闭系统通知' : '已开启系统通知'); })
          .catch(err => toast(err.message, 'error'));
        break;
      }
      case 'export-config': exportConfig(); break;
      case 'import-config': { const f = $('#importFile'); if (f) { f.value = ''; f.click(); } break; }
      case 'open-data-dir':
        api('/api/open-data-dir', { method: 'POST' }).catch(err => toast(err.message, 'error'));
        break;
      case 'quit-app': quitApp(); break;

      // monitor & app rules
      case 'new-rule': openRuleEditor(null); break;
      case 'edit-rule': { const r = findRule(id); if (r) openRuleEditor(r); break; }
      case 'del-rule': {
        const r = findRule(id);
        if (!r) break;
        const apps = (r.apps || []).map(x => x === '*' ? '所有应用' : x).join('、');
        askConfirm({ title: '删除应用规则', text: `确定删除规则「${r.name}」吗？删除后 ${r.combo} 在 ${apps} 中会恢复交给应用自己处理。`, confirmLabel: '删除', danger: true }).then(async (ok) => {
          if (!ok) return;
          try {
            await api('/api/rules/' + encodeURIComponent(id), { method: 'DELETE' });
            toast(`已删除规则「${r.name}」`);
            await refreshState();
          } catch (err) { toast(err.message, 'error'); }
        });
        break;
      }
      case 'toggle-rule': {
        ev.preventDefault();
        const r = findRule(id);
        if (!r) break;
        api(`/api/rules/${encodeURIComponent(id)}/toggle`, { method: 'POST', body: { enabled: !r.enabled } })
          .then(async (v) => {
            await refreshState();
            toast(v.enabled ? `已启用规则「${v.name}」` : `已停用规则「${v.name}」`);
          })
          .catch(err => toast(err.message, 'error'));
        break;
      }
      case 'test-rule': {
        api(`/api/rules/${encodeURIComponent(id)}/test`, { method: 'POST' })
          .then(async (r) => {
            if (r.ok) toast('已执行', 'ok'); else toast(r.error || '执行失败', 'error');
            await refreshState();
            await refreshLogs(false);
          })
          .catch(err => toast(err.message, 'error'));
        break;
      }
      case 'rule-from-obs': {
        const app = el.dataset.app || '';
        const combo = el.dataset.combo || '';
        const unknown = !app || app === '(unknown)' || app === '*';
        const base = app.replace(/\.exe$/i, '');
        const nm = ((unknown ? '全局 · ' : base + ' · ') + combo).slice(0, 40);
        openRuleEditor(null, { appsText: unknown ? '*' : app, combo, name: nm });
        break;
      }
      case 'toggle-observe': {
        const next = !S.state.observe;
        api('/api/observe/toggle', { method: 'POST', body: { enabled: next } })
          .then(st => {
            applyState(st);
            toast(next ? '已开启按键监听' : '已关闭按键监听');
            if (next) refreshObserve(true);
          })
          .catch(err => toast(err.message, 'error'));
        break;
      }
      case 'clear-observe': {
        askConfirm({ title: '清空监听记录', text: '将清空内存中已归类与最近按键的全部监听记录，不影响已配置的应用规则，此操作不可撤销。', confirmLabel: '清空', danger: true }).then(async (ok) => {
          if (!ok) return;
          try {
            await api('/api/observe', { method: 'DELETE' });
            S.monEntries = []; S.monRecent = []; S.monTotal = 0; S.observeSig = '';
            updateMonitorDynamic();
            toast('已清空监听记录');
          } catch (err) { toast(err.message, 'error'); }
        });
        break;
      }
      case 'set-rule-mode':
        if (S.editor && S.editor.kind === 'rule') {
          S.editor.ruleMode = el.dataset.mode === 'action' ? 'action' : 'block';
          S.editor.error = null;
          renderEditor();
        }
        break;
      case 'save-rule': saveRule(); break;

      // editor
      case 'close-editor': closeEditor(); break;
      case 'save-hotkey': saveHotkey(); break;
      case 'set-act-type': if (S.editor) { S.editor.action.type = el.dataset.type; S.editor.error = null; renderEditor(); } break;
      case 'toggle-act-option':
        if (!S.editor) break;
        if (el.dataset.opt === 'enabled') S.editor.enabled = !S.editor.enabled;
        else S.editor.action.toggle = !S.editor.action.toggle;
        renderEditor();
        break;
      case 'record-start':
        if (S.editor && !S.editor.recording) {
          S.editor.recording = true;
          S.editor.liveMods = null;
          S.editor.recHint = null;
          renderEditor();
        }
        break;
      case 'clear-combo':
        if (!S.editor) break;
        S.editor.combo = ''; S.editor.probe = null; S.editor.recording = false; S.editor.liveMods = null; S.editor.recHint = null;
        renderEditor();
        break;
      case 'pick-file':
        api('/api/pick-file', { method: 'POST' }).then(r => {
          if (r && r.path && S.editor) { S.editor.action.path = r.path; S.editor.error = null; renderEditor(); }
        }).catch(err => toast(err.message, 'error'));
        break;

      // confirm modal
      case 'modal-confirm': resolveConfirm(true); break;
      case 'modal-cancel': resolveConfirm(false); break;
    }
  }

  function bindStatic() {
    // global delegated clicks
    document.addEventListener('click', (ev) => {
      const el = ev.target.closest('[data-action]');
      if (!el) return;
      handleAction(el.dataset.action, el, ev);
    }, false);

    // stop recording when clicking outside the recorder
    document.addEventListener('click', (ev) => {
      const e = S.editor;
      if (!e || !e.recording) return;
      const t = ev.target;
      if (t.closest && (t.closest('#recorder') || t.closest('[data-action="save-hotkey"]') || t.closest('[data-action="close-editor"]') || t.closest('[data-action="record-start"]'))) return;
      if (t.closest && t.closest('#editorModal')) {
        e.recording = false; e.liveMods = null; e.recHint = null;
        renderEditor();
      }
    }, true);

    // inputs inside the editor
    document.addEventListener('input', (ev) => {
      const t = ev.target;
      if (t.id === 'hkSearch' && S.view === 'hotkeys') {
        S.query = t.value;
        updateHotkeyDynamic();
        return;
      }
      if (t.id === 'monSearch' && S.view === 'monitor') {
        S.monQuery = t.value;
        updateMonitorDynamic();
        return;
      }
      const field = t.dataset && t.dataset.field;
      if (field && S.editor && t.closest('#editorModal')) {
        if (field === 'name') S.editor.name = t.value;
        else if (field === 'apps') S.editor.appsText = t.value;
        else S.editor.action[field] = t.value;
      }
    });

    document.addEventListener('change', (ev) => {
      const t = ev.target;
      if (t.id === 'fKey' && S.editor) {
        S.editor.action.key = t.value;
      } else if (t.id === 'importFile') {
        importConfigFile(t.files && t.files[0]);
        t.value = '';
      }
    });

    // key recording (capture phase so the page never reacts to the combo)
    document.addEventListener('keydown', (ev) => {
      if (!S.editor) return;
      if (ev.key === 'Escape' && !S.editor.recording) { ev.preventDefault(); closeEditor(); return; }
      const t = ev.target;
      if (!S.editor.recording || !t.closest || !t.closest('#recorder')) return;
      ev.preventDefault();
      ev.stopPropagation();
      handleRecorderKey(ev);
    }, true);

    // confirm modal
    const modal = $('#modal');
    modal.addEventListener('mousedown', (ev) => { if (ev.target === modal) resolveConfirm(false); });

    // topbar
    $('#masterSwitch').addEventListener('click', () => {
      if (!S.state) return;
      const next = !S.state.paused;
      api('/api/master', { method: 'POST', body: { paused: next } })
        .then(st => {
          applyState(st);
          toast(next ? '已暂停全部快捷键' : '已恢复快捷键监听');
        })
        .catch(err => toast(err.message, 'error'));
    });

    const refreshBtn = $('#refreshBtn');
    refreshBtn.addEventListener('click', async () => {
      if (S.refreshing) return;
      S.refreshing = true;
      refreshBtn.querySelector('svg').classList.add('spin');
      try {
        S.sig = '';
        await refreshState();
        if (S.view === 'activity') await refreshLogs(true);
        if (S.view === 'monitor') await refreshObserve(true);
        toast('已刷新', 'info');
      } catch (err) { toast(err.message, 'error'); }
      setTimeout(() => { refreshBtn.querySelector('svg').classList.remove('spin'); S.refreshing = false; }, 420);
    });

    $('#noticeClose').addEventListener('click', () => { S.noticeDismissed = true; updateChrome(); });

    $('#collapseBtn').addEventListener('click', () => {
      document.getElementById('appShell').classList.toggle('is-collapsed');
    });
    $('#mobileMenu').addEventListener('click', () => document.getElementById('appShell').classList.add('sidebar-open'));
    $('#sidebarScrim').addEventListener('click', () => document.getElementById('appShell').classList.remove('sidebar-open'));

    window.addEventListener('hashchange', onRoute);
  }

  // ---------- boot ----------
  async function init() {
    bindStatic();
    buildEditorShell();
    S.view = parseView();
    try {
      const st = await api('/api/state');
      S.state = st;
      S.sig = stateSig(st);
    } catch (err) {
      $('#viewRoot').innerHTML = `
        <div class="view">
          <div class="empty" style="margin-top:60px">
            <h2>无法连接到 Chord 本地服务</h2>
            <p>${esc(err.message)}。请确认 Chord.exe 仍在运行，然后点击右上角的刷新按钮重试。</p>
          </div>
        </div>`;
      return;
    }
    renderView();
    updateChrome();
    if (S.view === 'activity') refreshLogs(true);
    if (S.view === 'monitor') refreshObserve(true);
    setInterval(poll, 2500);
  }

  init();
})();