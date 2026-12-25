/* rules.js — 应用规则列表片段、规则编辑器与保存逻辑。 */
'use strict';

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
