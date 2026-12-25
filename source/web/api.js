/* api.js — tiny helpers, API client, constants, shared state, toasts and confirm dialog. */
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
