// The list of files the TUI shows, laid out by the view and narrowed by the
// filter (filelist.go). A file is { id, name, dir, at, size, isDir, run,
// origin }: dir is where it was deleted from, written with ~, run the rm
// that deleted it, and origin what restoring it meets: '', 'taken' or 'gone'.
import { env } from './env.js';
import { dayLabel } from './time.js';
import { parse, empty, text, matchTerms, keyRest, boundHint, lastWord, valueTerm, candidates as valueCandidates, KEYS } from './query.js';

export const VIEWS = ['group', 'batches', 'picker'];
// fullDir is where f was deleted from, with ~ written out
const fullDir = f => f.dir.replace(/^~/, env.home);
const cmpStr = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
// SORTS are the orders s chooses from: name, short name, and how two files
// compare
export const SORTS = [
  ['Deleted, newest first', 'newest', (a, b) => b.at - a.at],
  ['Deleted, oldest first', 'oldest', (a, b) => a.at - b.at],
  ['Name', 'name', (a, b) => cmpStr(a.name.toLowerCase(), b.name.toLowerCase())],
  ['Size, largest first', 'size', (a, b) => b.size - a.size],
  ['Deleted from', 'from', (a, b) => cmpStr(fullDir(a), fullDir(b))],
];
// sortFiles puts files in the chosen order, newest first where it does
// not tell them apart (sortFiles)
const sortFiles = (m, files) => (m.sort ? files.slice().sort(SORTS[m.sort][2]) : files);
const newestAt = files => Math.max(...files.map(f => +f.at));
const oldestAt = files => Math.min(...files.map(f => +f.at));
export const newest = files => new Date(newestAt(files));
export const oldest = files => new Date(oldestAt(files));
// cmpFolds orders two folds by the chosen order (cmpFolds)
function cmpFolds(m, a, b) {
  switch (m.sort) {
    case 1: return oldestAt(a.files) - oldestAt(b.files);
    case 2: return cmpStr(a.files[0].name.toLowerCase(), b.files[0].name.toLowerCase());
    case 3: { const size = g => g.files.reduce((s, f) => s + f.size, 0); return size(b) - size(a); }
    case 4: return cmpStr(fullDir(a.files[0]), fullDir(b.files[0]));
  }
  return newestAt(b.files) - newestAt(a.files);
}

// newList is the TUI's state over files, the trash newest first. scope is
// ui.scope (auto, here or all) and view ui.view.
export function newList(files, { scope = 'auto', view = 'group' } = {}) {
  const m = {
    files, view: 'group', sort: 0, open: {}, seen: {},
    scoped: scope === 'here' || (scope === 'auto' && files.some(here)),
    filter: '', filtering: false, cursor: 0, top: 0, sel: new Set(),
    detail: false, overlay: null, sortSel: 0, vy: 0, previewed: new Set(), status: '',
  };
  // recent and places, the names before group, are group, places by where
  // files came from (readViews)
  if (view === 'places') m.sort = 4;
  if (view === 'recent' || view === 'places') view = 'group';
  // a view set in the config starts on its first row, a fold in batches,
  // as setFiles does
  m.view = view;
  if (view !== 'group') setView(m, view);
  fixCursor(m, rows(m));
  return m;
}

// here reports whether f was deleted where gomi runs, or under it
export const here = f => f.dir === env.cwd || f.dir.startsWith(env.cwd + '/');
// fullPath is where f goes back to, as the restore prints it
export const fullPath = f => (f.dir + '/' + f.name).replace(/^~/, env.home);

// fuzzy finds q's letters in s in order, and where they are
export function fuzzy(s, q) {
  const pos = []; let j = 0; const rs = [...s];
  for (let i = 0; i < rs.length && j < q.length; i++) if (rs[i].toLowerCase() === q[j]) { pos.push(i); j++; }
  return j === q.length ? pos : null;
}
function pickScore(f, q) {
  let p = fuzzy(f.name, q); if (p) return p[p.length - 1] - p[0] - p.length + 1;
  p = fuzzy(fullPath(f), q); if (p) return 1000 + p[p.length - 1] - p[0];
  return null;
}

export const query = m => m.filter.trim().toLowerCase();
// words are the words of the filter, without its terms, as the list
// matches them
export const words = m => text(parse(m.filter));

// matchesQuery reports whether f is shown under q, the filter read: its
// words in the name or the directory (in the picker, their letters in
// order), and its terms holding
function matchesQuery(m, f, q) {
  if (m.scoped && !here(f)) return false;
  if (empty(q)) return true;
  const w = text(q);
  if (w) {
    if (m.view === 'picker') { if (pickScore(f, w) === null) return false; }
    else if (!f.name.toLowerCase().includes(w) && !f.dir.toLowerCase().includes(w)) return false;
  }
  return matchTerms(q, { name: f.name, dir: f.dir.replace(/^~/, env.home), shown: f.dir, size: f.size, age: env.now() - f.at });
}
const matches = (m, f) => matchesQuery(m, f, parse(m.filter));
// shown is the files the scope and the filter keep
export const shown = m => m.files.filter(f => matches(m, f));

// candidates are the values the last word of filter, name: or from:, may
// be completed to, from the files the rest of it leaves
function candidates(m, filter) {
  const word = lastWord(filter), vt = valueTerm(word);
  if (!vt) return { head: '', cands: [] };
  const rest = parse(filter.slice(0, filter.length - word.length));
  const values = m.files.filter(f => matchesQuery(m, f, rest)).map(f => (vt.key === 'from:' ? f.dir : f.name.split(/\s+/)[0]));
  return valueCandidates(filter, values);
}

// cycled are the values tab is going round, while it still is
function cycled(m) {
  const c = m.cyc; if (!c) return null;
  const { head, cands } = candidates(m, c.base);
  return c.at < cands.length && m.filter === head + cands[c.at] ? { head, cands } : null;
}

// complete fills in what the ghost offers: the rest of a key, a value, and
// on the next tab the next value
export function complete(m) {
  const rest = keyRest(m.filter);
  if (rest) { m.filter += rest; return; }
  const c = cycled(m);
  if (c) { m.cyc.at = (m.cyc.at + 1) % c.cands.length; m.filter = c.head + c.cands[m.cyc.at]; return; }
  m.cyc = null;
  const { head, cands } = candidates(m, m.filter);
  if (cands.length) { m.cyc = { base: m.filter, at: 0 }; m.filter = head + cands[0]; }
}

// ghost is what shows faint after the cursor while typing
export function ghost(m) {
  if (!m.filtering) return '';
  const v = m.filter;
  if (v === '') return KEYS.join(' ');
  const rest = keyRest(v); if (rest) return rest;
  const h = boundHint(lastWord(v)); if (h) return h;
  const count = (i, n) => (n < 2 ? '' : ' (' + (i + 1) + '/' + n + ')');
  const c = cycled(m); if (c) return count(m.cyc.at, c.cands.length);
  const { cands } = candidates(m, v);
  if (!cands.length) return '';
  return [...cands[0]].slice([...valueTerm(lastWord(v)).value].length).join('') + count(0, cands.length);
}

// rows lays out the files by the view
export function rows(m) {
  if (m.view === 'batches') return foldRows(m);
  if (m.view === 'picker') return pickRows(m);
  return groupRows(m);
}

// sameRun reports whether one rm deleted a and b; a file with no run is
// a run of its own
const sameRun = (a, b) => !!a.run && a.run === b.run;

// SIZE_BANDS are the bands of the order by size, largest first
const SIZE_BANDS = ['TB', 'GB', 'MB', 'KB', 'B', 'being sized'];
// band is the band f goes in under the chosen order (band)
function band(m, f) {
  switch (m.sort) {
    case 2: { const c = [...f.name][0].toUpperCase(); return c >= 'A' && c <= 'Z' && c.length === 1 ? c : '#'; }
    case 3: {
      const n = f.size;
      if (n == null) return 'being sized';
      return n >= 1024 ** 4 ? 'TB' : n >= 1024 ** 3 ? 'GB' : n >= 1024 ** 2 ? 'MB' : n >= 1024 ? 'KB' : 'B';
    }
    case 4: return f.dir;
  }
  return dayLabel(f.at);
}
// cmpBands orders two bands by the chosen order (cmpBands)
function cmpBands(m, a, b) {
  switch (m.sort) {
    case 1: return oldestAt(a.files) - oldestAt(b.files);
    case 2: return cmpStr(a.name, b.name);
    case 3: return SIZE_BANDS.indexOf(a.name) - SIZE_BANDS.indexOf(b.name);
    case 4: return cmpStr(fullDir(a.files[0]), fullDir(b.files[0]));
  }
  return newestAt(b.files) - newestAt(a.files);
}
// groupRows lays out group: the files under headings that follow the
// order; under days the files of one rm are joined, under the others the
// time column says the day (groupRows)
function groupRows(m) {
  const groups = [], by = {};
  for (const f of shown(m)) {
    const k = band(m, f);
    if (!by[k]) { by[k] = { name: k, files: [] }; groups.push(by[k]); }
    by[k].files.push(f);
  }
  groups.forEach(g => { g.files = sortFiles(m, g.files); });
  const sorted = m.sort ? groups.slice().sort((a, b) => cmpBands(m, a, b)) : groups;
  const days = m.sort <= 1, out = [];
  for (const g of sorted) {
    const files = g.files;
    out.push({ kind: 'day', day: g.name, files });
    files.forEach((f, i) => {
      const first = !days || i === 0 || !sameRun(files[i - 1], f);
      const last = !days || i === files.length - 1 || !sameRun(files[i + 1], f);
      out.push({ kind: 'file', file: f, first, last, batch: !first || !last, dated: !days });
    });
  }
  return out;
}

// foldOf is the key of the fold f is in
export const foldOf = (m, f) => f.run || 'file:' + f.id;

function foldRows(m) {
  const folds = [], by = {};
  for (const f of m.files) {
    const k = foldOf(m, f);
    if (!by[k]) { by[k] = { key: k, total: 0, files: [] }; folds.push(by[k]); }
    by[k].total++;
    if (matches(m, f)) by[k].files.push(f);
  }
  let kept = folds.filter(g => g.files.length);
  if (m.sort) {
    kept.forEach(g => { g.files = sortFiles(m, g.files); });
    kept = kept.slice().sort((a, b) => cmpFolds(m, a, b));
  }
  const out = [];
  for (const g of kept) {
    const open = !!m.open[m.view + ':' + g.key] || query(m) !== '';
    out.push({ kind: 'fold', key: g.key, files: g.files, total: g.total, open });
    if (open) g.files.forEach((f, i) => out.push({ kind: 'file', file: f, depth: 1, last: i === g.files.length - 1 }));
  }
  return out;
}

function pickRows(m) {
  const q = words(m); let files = shown(m);
  if (!q) files = files.slice().sort(SORTS[m.sort][2]);
  else files = files.slice().sort((a, b) => pickScore(a, q) - pickScore(b, q));
  return files.map(f => ({ kind: 'file', file: f }));
}

export const keyOf = r => (r.kind === 'file' ? r.file.id : r.kind === 'fold' ? 'fold:' + r.key : '');

// fixCursor keeps the cursor on a row it can be on: never a day heading
export function fixCursor(m, rs) {
  if (!rs.length) { m.cursor = 0; return; }
  m.cursor = Math.max(0, Math.min(m.cursor, rs.length - 1));
  let i = m.cursor; while (i < rs.length && rs[i].kind === 'day') i++;
  if (i >= rs.length) { i = m.cursor; while (i > 0 && rs[i].kind === 'day') i--; }
  m.cursor = i;
}

// find puts the cursor on the row of key, or on the first row
export function find(m, key) {
  const rs = rows(m);
  m.cursor = 0;
  const i = rs.findIndex(r => key !== '' && keyOf(r) === key);
  if (i >= 0) m.cursor = i;
  fixCursor(m, rs);
}

export const currentRow = m => { const rs = rows(m); fixCursor(m, rs); return rs[m.cursor]; };
export const currentFile = m => { const r = currentRow(m); return r && r.kind === 'file' ? r.file : null; };

// setView lays the files out by view, keeping the cursor on its file, or
// on the fold the file is in. batches shown for the first time opens its
// first fold.
export function setView(m, view) {
  const f = currentFile(m);
  m.view = view;
  m.filtering = view === 'picker';
  if (view === 'picker') m.filter = '';
  const rs = rows(m);
  if (view === 'batches' && rs.length && !m.seen[view]) {
    m.open[view + ':' + rs[0].key] = true;
    m.seen[view] = true;
  }
  if (!f) { m.cursor = 0; fixCursor(m, rows(m)); return; }
  find(m, f.id);
  const c = currentFile(m);
  if (!c || c.id !== f.id) find(m, 'fold:' + foldOf(m, f));
}

// move moves the cursor n rows, over day headings
export function move(m, n) {
  const rs = rows(m); let i = m.cursor;
  const step = n > 0 ? 1 : -1;
  for (let left = Math.abs(n); left > 0; left--) {
    let j = i + step;
    while (j >= 0 && j < rs.length && rs[j].kind === 'day') j += step;
    if (j < 0 || j >= rs.length) break;
    i = j;
  }
  m.cursor = i; m.vy = 0;
}

// moveFile moves the cursor to the next or the previous file
export function moveFile(m, n) {
  const rs = rows(m); let i = m.cursor;
  do { i += n; } while (i >= 0 && i < rs.length && rs[i].kind !== 'file');
  if (i >= 0 && i < rs.length) { m.cursor = i; m.vy = 0; }
}

// scroll keeps the cursor among the n rows shown, and the day above it
export function scroll(m, rs, n) {
  if (m.cursor < m.top) { m.top = m.cursor; if (m.top > 0 && rs[m.top - 1].kind === 'day') m.top--; }
  if (m.cursor >= m.top + n) m.top = m.cursor - n + 1;
  m.top = Math.max(0, Math.min(m.top, Math.max(0, rs.length - n)));
}

// select selects the file on the cursor, or a fold's files, and moves down
export function select(m) {
  const r = currentRow(m); if (!r) return;
  const files = r.kind === 'fold' ? r.files : [r.file];
  const all = files.every(f => m.sel.has(f.id));
  files.forEach(f => (all ? m.sel.delete(f.id) : m.sel.add(f.id)));
  move(m, 1);
}

// toggleAll selects files, or drops them when they are all selected (toggleAll)
function toggleAll(m, files) {
  const all = files.every(f => m.sel.has(f.id));
  files.forEach(f => (all ? m.sel.delete(f.id) : m.sel.add(f.id)));
}
// selectBand selects the band (group) or the rm (batches) the cursor is in,
// as a does (bandFiles)
export function selectBand(m) {
  const rs = rows(m); fixCursor(m, rs);
  if (m.view === 'group') {
    for (let i = m.cursor; i >= 0; i--) if (rs[i].kind === 'day') { toggleAll(m, rs[i].files); return; }
  } else if (m.view === 'batches') {
    const r = rs[m.cursor]; if (!r) return;
    const key = r.kind === 'fold' ? r.key : foldOf(m, r.file);
    const fold = rs.find(x => x.kind === 'fold' && x.key === key);
    if (fold) toggleAll(m, fold.files);
  }
}
// selectAll selects every file shown, as ctrl+a does
export const selectAll = m => toggleAll(m, shown(m));
