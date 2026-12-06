// What enter restores, and how (restore.go, view_restore.go). A file whose
// place is taken, by a file there now or by a newer file of the same
// restore, opens the restore pane under the list, a row for each file;
// otherwise the status line asks, as restore.confirm does. The site moves
// nothing, so every file is restored at once and nothing fails.
import { env } from './env.js';
import { fg, width, truncate, cutSegs, padR, shortPath, spaces, ELL } from './text.js';
import { plural } from './time.js';

const MAX_ROWS = 8;
const nameOf = f => f.name + (f.isDir ? '/' : '');

// candidate is the n-th name suggested for f: notes.txt is notes_1.txt,
// a directory src src_1
export function candidate(f, n) {
  const dot = f.isDir ? -1 : f.name.lastIndexOf('.');
  if (dot <= 0) return f.name + '_' + n;
  return f.name.slice(0, dot) + '_' + n + f.name.slice(dot);
}

// start opens a restore of files on the TUI m: the pane when a file's
// place is taken, else the question on the status line when confirm is
// set. It returns true when the files are to be restored at once.
export function start(m, files, confirm) {
  const items = files.slice().sort((a, b) => b.at - a.at).map(f => ({ f, kind: f.origin === 'gone' ? 'mkdir' : 'back', why: '' }));
  const claimed = new Set();
  for (const it of items) {
    const at = it.f.dir + '/' + it.f.name;
    // only the newest may replace what is there
    if (claimed.has(at)) it.why = 'round';
    else if (it.f.origin === 'taken') it.why = 'there';
    claimed.add(at);
  }
  const r = { items, phase: 'confirm', pane: false, cur: 0, top: 0, input: '', error: '' };
  // the pane and the question are drawn under the list
  m.detail = false;
  m.restore = r;
  const first = items.findIndex(it => it.why);
  if (first >= 0) {
    r.phase = 'pane'; r.pane = true; r.cur = first;
    for (const it of items) if (it.why) { it.kind = 'rename'; it.name = suggest(r, it); }
    return false;
  }
  if (confirm) return false;
  m.restore = null;
  return true;
}

const nameAs = it => (it.kind === 'rename' ? it.name : it.f.name);

// taken reports whether name is taken where it goes back: by the file
// there, or by another file of the restore
function taken(r, it, name) {
  if (it.f.origin === 'taken' && name === it.f.name) return true;
  return r.items.some(o => o !== it && o.kind !== 'skip' && o.f.dir === it.f.dir && nameAs(o) === name);
}

function suggest(r, it) {
  for (let n = 1; ; n++) if (!taken(r, it, candidate(it.f, n))) return candidate(it.f, n);
}

function validate(r, it, name) {
  if (name === '') return 'the name is empty';
  if (name.includes('/')) return 'a name cannot have /';
  if (name === '.' || name === '..') return 'the name cannot be ' + name;
  if (taken(r, it, name)) return name + ' is taken there';
  return '';
}

// canReplace reports whether it may put what is at its place in the
// trash: not when that is, holds or is inside a file the restore puts back
function canReplace(r, it) {
  const at = it.f.dir + '/' + it.f.name;
  const overlaps = b => at === b || b.startsWith(at + '/') || at.startsWith(b + '/');
  return !r.items.some(o => o !== it && o.kind !== 'skip' && overlaps(o.f.dir + '/' + nameAs(o)));
}

const toRun = r => r.items.filter(it => it.kind !== 'skip');

// key handles k while a restore is open. It returns what the terminal
// does: { run: [{ f, name }] }, { quit }, or null.
export function key(m, k) {
  const r = m.restore;
  if (k === 'ctrl+c') { m.restore = null; return { quit: 'bye!' }; }
  if (r.phase === 'confirm') {
    if (k === 'y' || k === 'Y') return { run: toRun(r).map(it => ({ f: it.f, name: nameAs(it) })) };
    if (['n', 'N', 'Escape'].includes(k)) m.restore = null;
    else if (k === 'q') { m.restore = null; return { quit: 'bye!' }; }
    return null;
  }
  const it = r.items[r.cur];
  if (r.phase === 'edit') {
    if (k === 'Enter') {
      const name = r.input.trim();
      r.error = validate(r, it, name);
      if (!r.error) { it.kind = 'rename'; it.name = name; r.phase = 'pane'; }
    } else if (k === 'Escape') { r.phase = 'pane'; r.error = ''; }
    else {
      if (k === 'Backspace') r.input = [...r.input].slice(0, -1).join('');
      else if (k === 'ctrl+u') r.input = '';
      else if ([...k].length === 1) r.input += k;
      r.error = '';
    }
    return null;
  }
  switch (k) {
    case 'j': case 'ArrowDown': r.cur = Math.min(r.items.length - 1, r.cur + 1); break;
    case 'k': case 'ArrowUp': r.cur = Math.max(0, r.cur - 1); break;
    case 'r': r.input = it.kind === 'rename' ? it.name : suggest(r, it); r.error = ''; r.phase = 'edit'; break;
    // only what is there now is put in the trash
    case 'o': if (it.why === 'there' && canReplace(r, it)) it.kind = 'replace'; break;
    case 's': if (it.kind === 'skip') it.kind = it.was; else { it.was = it.kind; it.kind = 'skip'; } break;
    case 'Enter': {
      const run = toRun(r);
      if (run.length) return { run: run.map(x => ({ f: x.f, name: nameAs(x), replaced: x.kind === 'replace' })) };
      m.restore = null; m.status = 'nothing to restore';
      break;
    }
    case 'Escape': m.restore = null; break;
    case 'q': m.restore = null; return { quit: 'bye!' };
  }
  return null;
}

// inRestore reports whether f is a file of the restore open on m
export const inRestore = (m, f) => !!m.restore && m.restore.items.some(it => it.f === f);

// paneRows is how many files the pane shows in a TUI H rows tall
export function paneRows(m, H) {
  const chrome = 5 + (m.filtering || m.filter !== '' ? 1 : 0);
  return Math.max(1, Math.min(m.restore.items.length, MAX_ROWS, H - chrome));
}

// paneHeight is how many rows the pane takes with its keys
export const paneHeight = (m, H) => paneRows(m, H) + 3;

// confirmLine is the status line while a restore asks there
export function confirmLine(m, W) {
  const P = env.P, r = m.restore;
  const what = r.items.length === 1 ? nameOf(r.items[0].f) : r.items.length + ' files';
  const keys = [['y', { fg: P.Cursor, b: true }], [' restore', fg(P.Description)], [' · ', fg(P.HelpSeparator)], ['esc', { fg: P.Cursor, b: true }], [' back', fg(P.Description)]];
  const line = w => [['  ', {}], ['restore ' + w + '?', { fg: P.Dialog, b: true }], ['  ', {}], ...keys];
  let segs = line(what);
  if (width(segs) > W) segs = line(truncate(what, Math.max(1, W - width(line(''))), ELL));
  return cutSegs(segs, W);
}

// action is how a row's file goes back
function action(r, it, cur) {
  const P = env.P, desc = fg(P.Description), dim = fg(P.DimmedDescription);
  if (r.phase === 'edit' && cur) return [['rename to ', desc], [r.input, {}], [' ', { r: true }]];
  let segs;
  switch (it.kind) {
    case 'back': segs = [['back', desc]]; break;
    case 'mkdir': segs = [['back, making the directory', desc]]; break;
    case 'rename': segs = [['rename to ', desc], [it.name, { fg: P.Name, b: true }]]; break;
    case 'replace': segs = [['replace', { fg: P.Dialog, b: true }], [', trashing the one there', desc]]; break;
    case 'skip': segs = [['skip (stays in the trash)', dim]]; break;
  }
  if (it.why === 'round' && it.kind !== 'skip') segs.push(['  (a newer one goes there)', dim]);
  return segs;
}

// paneLines draws the pane W columns wide in a TUI H rows tall, and the
// keys under it
export function paneLines(m, W, H) {
  const P = env.P, r = m.restore, n = paneRows(m, H), total = r.items.length;
  if (r.cur < r.top) r.top = r.cur;
  if (r.cur >= r.top + n) r.top = r.cur - n + 1;
  r.top = Math.max(0, Math.min(r.top, total - n));
  const border = fg(P.Border);
  const head = [['╭─ ', border], ['restore ' + total + ' ' + plural(total, 'file'), { fg: P.Heading, b: true }], [' ', {}]];
  const tail = total > n ? [[' ' + (r.top + 1) + '-' + (r.top + n) + ' of ' + total + ' ', fg(P.Description)], ['─╮', border]] : [['╮', border]];
  const out = [cutSegs([...head, ['─'.repeat(Math.max(1, W - width(head) - width(tail))), border], ...tail], W)];

  const inner = Math.max(1, W - 4);
  const nameW = Math.min(24, Math.max(12, Math.floor(inner * 24 / 100)));
  let dirW = Math.min(18, Math.max(10, Math.floor(inner * 20 / 100)));
  const room = inner - 11 - nameW - dirW;
  if (room < 16) dirW -= 16 - room;
  if (dirW < 10) dirW = 0;
  for (let i = r.top; i < r.top + n && i < total; i++) {
    const it = r.items[i], cur = i === r.cur, skip = it.kind === 'skip';
    const on = st => (cur ? Object.assign({}, st, { bg: P.CursorRow }) : st);
    const mark = it.why ? ['!', { fg: P.Dialog, b: true }] : it.f.origin === 'gone' ? ['+', fg(P.Description)] : [' ', {}];
    const nm = truncate(nameOf(it.f), nameW, ELL);
    let segs = [[cur ? '▎' : ' ', { fg: P.Cursor }], ['   ', {}],
      [padR(nm, nameW), skip ? fg(P.DimmedDescription) : { fg: it.f.isDir ? P.DirName : P.Name, b: true }], ['  ', {}]];
    if (dirW > 0) segs.push([padR(shortPath(it.f.dir, dirW), dirW), fg(skip ? P.DimmedDescription : P.Description)], ['  ', {}]);
    segs.push(mark, ['  ', {}], ...action(r, it, cur));
    segs = width(segs) > inner ? cutSegs(segs, inner - 1).concat([[ELL, {}]]) : segs;
    segs.push([spaces(inner - width(segs)), {}]);
    out.push([['│ ', border], ...segs.map(([t, st]) => [t, on(st)]), [' │', border]]);
  }
  out.push([['╰' + '─'.repeat(Math.max(0, W - 2)) + '╯', border]]);

  const keys = r.phase === 'edit' ? [['enter', 'ok'], ['esc', 'cancel']]
    : [['enter', 'restore ' + toRun(r).length], ['r', 'rename'], ['o', 'replace'], ['s', 'skip'], ['↑/↓', 'move'], ['esc', 'back']];
  const segs = [['  ', {}]];
  keys.forEach(([k, d], i) => { if (i) segs.push([' • ', fg(P.HelpSeparator)]); segs.push([k, fg(P.HelpKey)], [' ' + d, fg(P.HelpDesc)]); });
  if (r.phase === 'edit' && r.error) segs.push(['   ', {}], [r.error, fg(P.Dialog)]);
  out.push(width(segs) > W ? cutSegs(segs, W - 1).concat([[ELL, fg(P.HelpEllipsis)]]) : segs);
  return out;
}
