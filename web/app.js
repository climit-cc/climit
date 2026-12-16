import {iconButton} from './icons.js';
import {Terminal} from '@xterm/xterm';
import {FitAddon} from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';
import {Compartment, EditorState, Prec} from '@codemirror/state';
import {Decoration, EditorView, MatchDecorator, ViewPlugin, keymap, lineNumbers} from '@codemirror/view';
import {defaultKeymap, history, historyKeymap, insertTab} from '@codemirror/commands';
import {yaml} from '@codemirror/lang-yaml';
import {getCM, vim, Vim} from '@replit/codemirror-vim';

const assetURL = name => {
  const url = new URL(name, import.meta.url);
  url.searchParams.set('v', __BUILD_ID__);
  return url;
};
const $ = id => document.getElementById(id);
// Bubble Tea's non-TTY renderer expects newline-to-CRLF conversion.
const terminal = new Terminal({fontSize: 15, fontFamily: 'monospace', cursorBlink: true,
  scrollback: 0, convertEol: true, theme: {background: '#240d20', foreground: '#eeeeee'}, allowProposedApi: false});
const fit = new FitAddon();
terminal.loadAddon(fit);
terminal.open($('terminal'));
const terminalScreen = $('terminal').querySelector('.xterm-screen');
const aboutTrigger = $('about-trigger');
aboutTrigger.setAttribute('aria-label', 'About ' + __APP_NAME__);
let aboutTriggerEnabled = true;
function positionTitleControl() {
  const rect = terminalScreen.getBoundingClientRect();
  document.documentElement.style.setProperty('--terminal-input-top', `${rect.top}px`);
  document.documentElement.style.setProperty('--terminal-input-left', `${rect.left}px`);
  const buffer = terminal.buffer.active;
  const row = buffer.getLine(buffer.viewportY);
  const heading = row?.translateToString(true);
  aboutTrigger.hidden = !aboutTriggerEnabled ||
    !(heading === __APP_NAME__ || heading?.startsWith(__APP_NAME__ + '  '));
  if (aboutTrigger.hidden) return;
  let col = 0, name = '';
  while (col < terminal.cols && name.length < __APP_NAME__.length) {
    const cell = row.getCell(col);
    name += cell.getChars() || ' ';
    col += cell.getWidth() || 1;
  }
  Object.assign(aboutTrigger.style, {
    left: `${rect.left}px`, top: `${rect.top}px`,
    width: `${col * rect.width / terminal.cols}px`, height: `${rect.height / terminal.rows}px`,
  });
}
terminal.onRender(positionTitleControl);

let running = false;
let volatileSession;
const sessionKey = `${__APP_NAME__}:${new URL('.', location.href).pathname}:session`;
const status = text => {$('status').textContent = text;};
const action = (name, text = '') => {if (running) window[__APP_BRIDGE__ + "Action"](name, text);};
aboutTrigger.onclick = () => action('about');
function showAbout(title, description, repository) {
  $('about-title').textContent = title;
  $('about-description').textContent = description;
  const link = $('about-repository');
  link.hidden = !repository;
  if (repository) link.href = repository;
  else link.removeAttribute('href');
  $('about-dialog').showModal();
}
const input = text => {if (running) window[__APP_BRIDGE__ + "Input"](text);};
const control = letter => input(String.fromCharCode(letter.charCodeAt(0) - 96));
// Send mouse hover through the same input stream as terminal clicks.
let hoverColumn = -1, hoverRow = -1;
function clearHover(force = false) {
  if (!force && hoverColumn < 0) return;
  hoverColumn = hoverRow = -1;
  input(`\x1b[<35;${terminal.cols + 1};${terminal.rows + 1}M`);
}
function reportHover(event) {
  if (!running || event.pointerType !== 'mouse' || event.buttons) return;
  const rect = terminalScreen.getBoundingClientRect();
  const col = Math.floor((event.clientX - rect.left) * terminal.cols / rect.width);
  const row = Math.floor((event.clientY - rect.top) * terminal.rows / rect.height);
  if (col < 0 || col >= terminal.cols || row < 0 || row >= terminal.rows) {
    clearHover();
    return;
  }
  if (col === hoverColumn && row === hoverRow) return;
  hoverColumn = col;
  hoverRow = row;
  input(`\x1b[<35;${col + 1};${row + 1}M`);
}
for (const element of [terminalScreen, aboutTrigger]) {
  element.addEventListener('pointermove', reportHover);
  element.addEventListener('pointerleave', event => clearHover(event.buttons !== 0));
  element.addEventListener('pointercancel', () => clearHover(true));
}
window.addEventListener('blur', () => clearHover(true));
terminalScreen.addEventListener('pointerdown', () => {hoverColumn = hoverRow = -1;});
const touchDevice = () => matchMedia('(pointer: coarse)').matches;
let inputArea = {x: 0, y: 0, width: 0, height: 0};
const refocus = () => {if (running && !touchDevice()) terminal.focus();};
const terminalInput = $('terminal').querySelector('.xterm-helper-textarea');
// Keep xterm's pointer reporting, but only permit the soft keyboard in input.
$('terminal').addEventListener('pointerdown', event => {
  if (!touchDevice()) return;
  const rect = $('terminal').querySelector('.xterm-screen').getBoundingClientRect();
  const x = (event.clientX - rect.left) * terminal.cols / rect.width;
  const y = (event.clientY - rect.top) * terminal.rows / rect.height;
  const editable = x >= inputArea.x && x < inputArea.x + inputArea.width &&
    y >= inputArea.y && y < inputArea.y + inputArea.height;
  terminalInput.readOnly = !editable;
  if (!editable) terminal.blur();
}, true);
terminalInput.readOnly = touchDevice();
const resize = () => {fit.fit(); positionTitleControl(); if (running) window[__APP_BRIDGE__ + "Resize"](terminal.cols, terminal.rows);};
new ResizeObserver(resize).observe($('terminal'));
function fitVisibleViewport() {
  const viewport = window.visualViewport;
  // Preserve browser zoom instead of resizing the app around a magnified view.
  if (!viewport || Math.abs(viewport.scale - 1) > .01) return;
  document.documentElement.style.setProperty('--viewport-height', `${viewport.height}px`);
  document.documentElement.style.setProperty('--viewport-top', `${viewport.offsetTop}px`);
  positionTitleControl();
}
window.visualViewport?.addEventListener('resize', fitVisibleViewport);
window.visualViewport?.addEventListener('scroll', fitVisibleViewport);
window.addEventListener('resize', fitVisibleViewport);
fitVisibleViewport();
// Translate vertical touch gestures into terminal wheel reports for the pane
// where the gesture began. Leave taps and multi-touch gestures to the browser.
let touchScroll, suppressTouchClickUntil = 0;
$('terminal').addEventListener('touchstart', event => {
  touchScroll = null;
  if (!running || event.touches.length !== 1) return;
  const touch = event.touches[0];
  const rect = $('terminal').querySelector('.xterm-screen').getBoundingClientRect();
  if (touch.clientX < rect.left || touch.clientX >= rect.right || touch.clientY < rect.top || touch.clientY >= rect.bottom) return;
  touchScroll = {
    id: touch.identifier, x: touch.clientX, y: touch.clientY, lastY: touch.clientY,
    column: Math.floor((touch.clientX - rect.left) * terminal.cols / rect.width) + 1,
    row: Math.floor((touch.clientY - rect.top) * terminal.rows / rect.height) + 1,
    step: 3 * rect.height / terminal.rows, pending: 0, active: false,
  };
}, {passive: true});
$('terminal').addEventListener('touchmove', event => {
  if (!touchScroll) return;
  if (event.touches.length !== 1) {touchScroll = null; return;}
  const touch = event.touches[0], gesture = touchScroll;
  if (touch.identifier !== gesture.id) {touchScroll = null; return;}
  if (!gesture.active) {
    const dx = Math.abs(touch.clientX - gesture.x), dy = Math.abs(touch.clientY - gesture.y);
    if (Math.max(dx, dy) < 8) return;
    if (dx >= dy) {touchScroll = null; return;}
    gesture.active = true;
  }
  event.preventDefault();
  gesture.pending += gesture.lastY - touch.clientY;
  gesture.lastY = touch.clientY;
  const count = Math.min(24, Math.floor(Math.abs(gesture.pending) / gesture.step));
  if (count) {
    const direction = Math.sign(gesture.pending);
    input(`\x1b[<${direction > 0 ? 65 : 64};${gesture.column};${gesture.row}M`.repeat(count));
    gesture.pending -= direction * count * gesture.step;
  }
}, {passive: false});
const endTouchScroll = event => {
  if (touchScroll?.active) {
    if (event.cancelable) event.preventDefault();
    suppressTouchClickUntil = Date.now() + 400;
  }
  touchScroll = null;
};
$('terminal').addEventListener('touchend', endTouchScroll, {passive: false});
$('terminal').addEventListener('touchcancel', endTouchScroll, {passive: false});
$('terminal').addEventListener('click', event => {
  if (Date.now() < suppressTouchClickUntil) {event.preventDefault(); event.stopImmediatePropagation();}
}, true);
terminal.onData(input);
terminal.attachCustomKeyEventHandler(event => {
  if (!running) return false;
  if (event.type === 'keydown' && event.ctrlKey && !event.altKey && !event.metaKey) {
    const key = event.key.toLowerCase();
    if (!event.shiftKey && __IGNORED_KEYS__.includes(`ctrl+${key}`)) {
      event.preventDefault(); event.stopPropagation(); return false;
    }
    if (__RESERVED_KEYS__.includes(key)) return false;
    if (__CONTROL_KEYS__.includes(key)) {
      event.preventDefault(); event.stopPropagation(); control(key); return false;
    }
  }
  return true;
});

const themeKey = sessionKey + ':theme';
let theme = 'dark';
try {if (localStorage.getItem(themeKey) === 'light') theme = 'light';} catch {}
const editorThemeConfig = new Compartment();
const themeButton = document.createElement('button');
function applyTheme() {
  const dark = theme === 'dark';
  document.documentElement.dataset.theme = theme;
  terminal.options.theme = {
    background: dark ? '#240d20' : '#faf7f9',
    foreground: dark ? '#eeeeee' : '#241a22',
    cursor: dark ? '#eeeeee' : '#241a22',
    cursorAccent: dark ? '#240d20' : '#faf7f9',
    selectionBackground: dark ? '#66505e' : '#c9dfe8',
  };
  terminal.options.minimumContrastRatio = dark ? 1 : 4.5;
  iconButton(themeButton, dark ? 'sun' : 'moon',
    dark ? 'Switch to light mode' : 'Switch to dark mode');
}
themeButton.onclick = () => {
  theme = theme === 'dark' ? 'light' : 'dark';
  applyTheme();
  if (editor) editor.dispatch({effects:
    editorThemeConfig.reconfigure(EditorView.theme({}, {dark: theme === 'dark'}))});
  try {localStorage.setItem(themeKey, theme);} catch {}
};
$('actions').prepend(themeButton);
applyTheme();

const helpButton = document.createElement('button');
iconButton(helpButton, 'help', 'Help');
helpButton.title = __APP_GUIDE__;
helpButton.setAttribute('aria-haspopup', 'dialog');
helpButton.setAttribute('aria-controls', 'help-dialog');
helpButton.onclick = () => $('help-dialog').showModal();
$('actions').append(helpButton);
$('help-close').onclick = () => $('help-dialog').close();
$('help-dialog').addEventListener('click', event => {
  const rect = $('help-dialog').getBoundingClientRect();
  if (event.target === $('help-dialog') &&
      (event.clientX < rect.left || event.clientX > rect.right ||
       event.clientY < rect.top || event.clientY > rect.bottom)) {
    $('help-dialog').close();
  }
});
$('help-dialog').addEventListener('close', () => {
  if (running) refocus(); else helpButton.focus();
});

function installToolbar(actions) {
  for (const {label, key, icon, inputOnly} of actions) {
    const button = document.createElement('button');
    iconButton(button, icon, label, __RESERVED_KEYS__.includes(key) ? '' : `Ctrl-${key.toUpperCase()}`);
    if (inputOnly) {
      button.id = 'insert-tab';
      button.hidden = true;
    }
    button.onclick = () => {control(key); refocus();};
    $('actions').append(button);
  }
}
const tabMatcher = new MatchDecorator({
  regexp: /\t/g,
  decoration: Decoration.mark({class: 'cm-hardTab'}),
});
const tabArrows = ViewPlugin.fromClass(class {
  constructor(view) {this.decorations = tabMatcher.createDeco(view);}
  update(update) {this.decorations = tabMatcher.updateDeco(update, this.decorations);}
}, {decorations: plugin => plugin.decorations});

const editorModeKey = sessionKey + ':editor-mode';
let editorMode = 'normal';
try {if (localStorage.getItem(editorModeKey) === 'vim') editorMode = 'vim';} catch {}
const editorModeConfig = new Compartment();
let editor, finishEdit;
$('editor-mode').value = editorMode;
$('editor-mode').onchange = () => {
  editorMode = $('editor-mode').value;
  try {localStorage.setItem(editorModeKey, editorMode);} catch {
    $('editor-error').textContent = 'Editor mode could not be saved in this browser.';
  }
  if (editor) {
    editor.dispatch({effects: editorModeConfig.reconfigure(editorMode === 'vim' ? vim() : [])});
    editor.focus();
  }
};
function edit(kind, text, readonly, validate) {
  return new Promise(resolve => {
    $('editor-title').textContent = kind === 'preview' ? 'Pane preview' : kind === 'settings' ? 'Session settings' : kind === 'input' ? 'Input' : kind;
    $('editor-error').textContent = '';
    $('apply').hidden = readonly;
    $('editor-tab').hidden = readonly;
    const original = text;
    const finish = apply => {
      const value = editor.state.doc.toString();
      if (apply && !readonly) {const error = validate(value); if (error) {$('editor-error').textContent = error; return false;}}
      editor.destroy(); editor = null; finishEdit = null; $('editor-dialog').close();
      resolve({text: value, apply: apply && !readonly}); refocus(); return true;
    };
    finishEdit = (apply, force = false) => {
      if (!apply && !force && !readonly && editor.state.doc.toString() !== original) {
        $('editor-error').textContent = 'Unsaved changes. Use :q! or Cancel to discard.'; return false;
      }
      return finish(apply);
    };
    editor = new EditorView({parent: $('editor'), state: EditorState.create({doc: text,
      extensions: [lineNumbers(), tabArrows, EditorState.tabSize.of(2),
        readonly ? [] : Prec.highest(keymap.of([{key: 'Tab', run: view => editorMode === 'vim' && !getCM(view)?.state.vim?.insertMode ? true : insertTab(view), preventDefault: true}])), editorModeConfig.of(editorMode === 'vim' ? vim() : []), history(), keymap.of([...defaultKeymap, ...historyKeymap]), __APP_LANGUAGE__ === 'yaml' ? yaml() : [],
        EditorState.readOnly.of(readonly), editorThemeConfig.of(EditorView.theme({}, {dark: theme === 'dark'}))]})});
    editor.dom.addEventListener('keydown', event => {
      if (event.key === 'Tab' && editorMode === 'vim' && !getCM(editor)?.state.vim?.insertMode) {
        event.preventDefault();
        event.stopPropagation();
      }
    }, true);
    $('editor-tab').onclick = () => {
      if (!readonly && (editorMode !== 'vim' || getCM(editor)?.state.vim?.insertMode)) {
        insertTab(editor);
      }
      editor.focus();
    };
    $('apply').onclick = () => finish(true);
    $('cancel').onclick = () => finish(false);
    $('editor-dialog').oncancel = event => {event.preventDefault();};
    $('editor-dialog').showModal(); editor.focus();
  });
}
Vim.defineEx('write', 'w', () => finishEdit?.(true));
Vim.defineEx('wq', 'wq', () => finishEdit?.(true));
Vim.defineEx('quit', 'q', (_cm, params) => finishEdit?.(false, params.argString?.trim() === '!'));
Vim.defineEx('xit', 'x', () => finishEdit?.(true));

function file(section, writing) {
  return new Promise(resolve => {
    $('file-title').textContent = `${section} settings`;
    $('file-hint').textContent = writing ? 'Select an existing file to merge, or export a new file.' : 'Select a YAML file to import.';
    $('file-new').hidden = !writing; $('file-input').value = ''; $('file-error').textContent = '';
    const finish = result => {$('file-dialog').close(); resolve(result); refocus();};
    $('file-input').onchange = async () => {
      const selected = $('file-input').files[0]; if (!selected) return;
      try {finish({text: await selected.text(), apply: true});}
      catch (error) {$('file-error').textContent = String(error);}
    };
    $('file-new').onclick = () => finish({text: '', apply: true});
    $('file-cancel').onclick = () => finish({text: '', apply: false});
    $('file-dialog').oncancel = event => {event.preventDefault(); finish({text: '', apply: false});};
    $('file-dialog').showModal();
  });
}
function download(name, text) {
  const url = URL.createObjectURL(new Blob([text], {type: 'application/yaml'}));
  const a = document.createElement('a'); a.href = url; a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
async function copy(text) {
  await navigator.clipboard.writeText(text);
}

const workerModule = WebAssembly.compileStreaming(fetch(assetURL('./worker.wasm')));
// Handle preload failure even if no processing job has been requested yet.
workerModule.catch(error => status(`Unable to load processor: ${error}`));
const slots = new Map();
function cancelRun(slot, id) {
  const job = slots.get(slot);
  if (!job || (id !== undefined && job.id !== id)) return;
  job.worker?.terminate(); job.resolve({text: '', error: 'Cancelled'}); slots.delete(slot);
}
function run(slot, input, args, id, request) {
  cancelRun(slot);
  return new Promise(resolve => {
    const job = {id, resolve}; slots.set(slot, job);
    workerModule.then(module => {
      if (slots.get(slot) !== job) return;
      const worker = new Worker(assetURL('./worker.js')); job.worker = worker;
      worker.onerror = event => {status(event.message); finish({text: '', error: event.message});};
      const finish = result => {if (slots.get(slot) === job) {slots.delete(slot); worker.terminate(); resolve(result);}};
      worker.onmessage = ({data}) => {if (data.ready) worker.postMessage({input, args, request}); else finish(data);};
      worker.postMessage({module});
    }).catch(error => {if (slots.get(slot) === job) {slots.delete(slot); resolve({text: '', error: String(error)});}});
  });
}
window.addEventListener('hashchange', () => {
  if (running && location.hash.startsWith('#session=')) action('paste', location.href);
});
window[__APP_BRIDGE__ + "Browser"] = {
  inputArea: (x, y, width, height, focused) => {
    const insertTab = $('insert-tab');
    if (insertTab) insertTab.hidden = !focused;
    inputArea = {x, y, width, height};
    if (touchDevice() && !width) {
      terminalInput.readOnly = true;
      terminal.blur();
    }
  },
  shareLoaded: link => {
    if (location.href === link && location.hash.startsWith('#session=')) {
      const clean = new URL(location.href);
      clean.hash = '';
      clean.searchParams.delete('refresh');
      window.history.replaceState(window.history.state, '', clean.pathname + clean.search);
    }
  },
 shareBase: () => location.origin + location.pathname,
  phoneOrientation: () => {
    if (matchMedia('(max-width: 600px) and (orientation: portrait)').matches) return 'portrait';
    if (matchMedia('(max-width: 1000px) and (max-height: 600px) and (orientation: landscape)').matches) return 'landscape';
    return '';
  },
  size: () => {fit.fit(); return {width: terminal.cols, height: terminal.rows};},
  toolbar: json => installToolbar(JSON.parse(json)),
  write: text => terminal.write(text), run, cancelRun, edit, file, download, copy, status,
  hover: clickable => terminalScreen.classList.toggle('clickable', clickable),
  about: showAbout,
  repositoryLinkEnabled: enabled => {
    if (aboutTriggerEnabled === enabled) return;
    aboutTriggerEnabled = enabled;
    positionTitleControl();
  },
  loadInputIcons: () => {
    try {return localStorage.getItem('climit:input-icons') ?? '';} catch {return '';}
  },
  saveInputIcons: value => {
    try {localStorage.setItem('climit:input-icons', value); return '';} catch (error) {return String(error);}
  },
  load: () => {if (location.hash.startsWith("#session=")) return location.href;if (volatileSession !== undefined) return volatileSession; try {return localStorage.getItem(sessionKey);} catch (error) {status(`Storage unavailable: ${error}`); return null;}},
  save: text => {volatileSession = text; try {localStorage.setItem(sessionKey, text); return '';} catch (error) {status(`Session could not be saved: ${error}`); return String(error);}},
  ready: () => {running = true; status(''); resize(); refocus();},
  stopped: () => {running = false; for (const slot of slots.keys()) cancelRun(slot); status('Session stopped. Reload the page to continue.');},
  screen: () => {
    const buffer = terminal.buffer.active;
    return Array.from({length: terminal.rows}, (_, i) =>
      buffer.getLine(buffer.viewportY + i)?.translateToString(true) || '').join('\n');
  },
};
try {
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(fetch(assetURL('./ui.wasm')), go.importObject);
  go.run(result.instance).catch(error => status(`CLI stopped: ${error}`));
} catch (error) {status(`Unable to load CLI: ${error}`);}
