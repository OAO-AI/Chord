/* Chord — dashboard shell: chrome, settings, router, editor, recorder, actions, event wiring and boot. */
'use strict';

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
