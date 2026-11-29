// The filter's words and key:value terms: name:, from:, size: and deleted:
// (internal/ui/query).

export const KEYS = ['name:', 'from:', 'size:', 'deleted:'];

const DAY = 24 * 3600e3;
// BOUNDS are the keys that take a bound: what their units are worth, in
// bytes and in milliseconds, and what the ghost says at each step
const BOUNDS = {
  'size:': {
    units: { '': 1, b: 1, k: 1024, kb: 1024, m: 1024 ** 2, mb: 1024 ** 2, g: 1024 ** 3, gb: 1024 ** 3, t: 1024 ** 4, tb: 1024 ** 4 },
    start: '>10GB, <1MB, also >= and <=', number: '10GB', unit: ' bytes, or KB, MB, GB, TB', invalid: '  not a size: try size:>10GB',
  },
  'deleted:': {
    units: { m: 60e3, h: 3600e3, d: DAY, w: 7 * DAY, mo: 30 * DAY, y: 365 * DAY },
    start: '<7d within 7 days, >1y over a year ago', number: '7d', unit: ' m, h, d, w, mo or y', invalid: '  not an age: try deleted:<7d',
  },
};
const BOUND_TERM = /^(>=|<=|>|<)?(\d+\.?\d*|\.\d+)([a-z]*)$/;
const isOp = v => ['>', '<', '>=', '<='].includes(v);

// parseBound reads a value of a bound key: { b } when whole, { typing }
// while it is still being typed, {} when wrong
function parseBound(k, v) {
  if (v === '' || isOp(v)) return { typing: true };
  const m = BOUND_TERM.exec(v);
  if (!m || !m[1]) return {};
  if (!(m[3] in k.units)) return { typing: m[3] === '' };
  return { b: { op: m[1], value: parseFloat(m[2]) * k.units[m[3]] } };
}

// parse reads a filter, lower-cased
export function parse(s) {
  const q = { words: [], name: [], from: [], size: [], deleted: [] };
  for (const w of s.toLowerCase().split(/\s+/).filter(Boolean)) {
    const i = w.indexOf(':');
    if (i >= 0) {
      const key = w.slice(0, i + 1), v = w.slice(i + 1);
      if (BOUNDS[key]) {
        const r = parseBound(BOUNDS[key], v);
        if (r.b) q[key.slice(0, -1)].push(r.b);
        if (r.b || r.typing) continue;
      } else if (key === 'name:' || key === 'from:') {
        if (v) q[key.slice(0, -1)].push(v);
        continue;
      }
    }
    q.words.push(w);
  }
  return q;
}

export const empty = q => q.words.length + q.name.length + q.from.length + q.size.length + q.deleted.length === 0;
export const text = q => q.words.join(' ');

const holds = (b, n) => (b.op === '>' ? n > b.value : b.op === '>=' ? n >= b.value : b.op === '<' ? n < b.value : n <= b.value);

// matchTerms says whether the terms of q hold for it: { name, dir, shown,
// size, age }, dir the full directory and shown the same written with ~
export function matchTerms(q, it) {
  const name = it.name.toLowerCase();
  if (q.name.length && !q.name.some(v => name.includes(v))) return false;
  if (q.from.length && !q.from.some(v => it.shown.toLowerCase().includes(v) || it.dir.toLowerCase().includes(v))) return false;
  if (!q.deleted.every(b => holds(b, it.age))) return false;
  if (it.size != null && !q.size.every(b => holds(b, it.size))) return false;
  return true;
}

export function boundHint(word) {
  const w = word.toLowerCase(), i = w.indexOf(':');
  if (i < 0) return '';
  const k = BOUNDS[w.slice(0, i + 1)]; if (!k) return '';
  const v = w.slice(i + 1), r = parseBound(k, v);
  if (v === '') return k.start;
  if (isOp(v)) return k.number;
  if (!r.b && !r.typing) return k.invalid;
  const c = v[v.length - 1];
  return c === '.' || (c >= '0' && c <= '9') ? k.unit : '';
}

export const lastWord = s => { const m = /(\S*)$/.exec(s); return m ? m[1] : ''; };

export function keyRest(query) {
  const w = lastWord(query).toLowerCase();
  if ([...w].length < 2 || w.includes(':')) return '';
  const hits = KEYS.filter(k => k.startsWith(w));
  return hits.length === 1 ? hits[0].slice(w.length) : '';
}

// valueTerm is { key, value } for a word that is name: or from:
export function valueTerm(word) {
  const i = word.indexOf(':'); if (i < 0) return null;
  const key = word.slice(0, i + 1).toLowerCase();
  return key === 'name:' || key === 'from:' ? { key, value: word.slice(i + 1) } : null;
}

// isKey is the key word starts with, as typed, or ''
export function isKey(word) {
  const i = word.indexOf(':');
  return i >= 0 && KEYS.includes(word.slice(0, i + 1).toLowerCase()) ? word.slice(0, i + 1) : '';
}

// candidates are the values the last word of query may be completed to,
// from values, one for each file the rest of the query leaves
export function candidates(query, values) {
  const vt = valueTerm(lastWord(query));
  if (!vt) return { head: '', cands: [] };
  const low = vt.value.toLowerCase(), count = new Map();
  for (const v of values) {
    const l = v.toLowerCase();
    if (l !== low && l.startsWith(low)) count.set(v, (count.get(v) || 0) + 1);
  }
  const cmp = (a, b) => (a.toLowerCase() < b.toLowerCase() ? -1 : a.toLowerCase() > b.toLowerCase() ? 1 : 0);
  const cands = [...count.keys()].sort((a, b) => count.get(b) - count.get(a) || cmp(a, b));
  return { head: query.slice(0, query.length - vt.value.length), cands };
}
