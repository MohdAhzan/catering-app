// Amounts arrive from the server as exact text ("1234.50") and are formatted as
// text. They are never turned into floating-point numbers for display or input.

export function inr(v: string | null | undefined, opts: { paise?: boolean } = {}): string {
  if (v == null || v === '') return '—';
  const neg = v.startsWith('-');
  const [w = '0', f = ''] = v.replace('-', '').split('.');
  const frac = (f + '00').slice(0, 2);
  const head = w.length > 3 ? w.slice(0, -3).replace(/\B(?=(\d{2})+(?!\d))/g, ',') + ',' : '';
  const showPaise = opts.paise ?? frac !== '00';
  return `${neg ? '−' : ''}₹${head}${w.slice(-3)}${showPaise ? '.' + frac : ''}`;
}

/** Short form for tight spaces such as chart labels: ₹1.2L, ₹45K. */
export function inrShort(v: string): string {
  const n = Number(v);
  const a = Math.abs(n);
  const s = n < 0 ? '−₹' : '₹';
  const t = (x: number) => x.toFixed(1).replace(/\.0$/, '');
  if (a >= 1e7) return s + t(a / 1e7) + 'Cr';
  if (a >= 1e5) return s + t(a / 1e5) + 'L';
  if (a >= 1e3) return s + t(a / 1e3) + 'K';
  return s + Math.round(a);
}

/** Cleans what someone types or pastes into a valid decimal in progress. */
export function cleanDecimal(s: string, places = 2): string {
  const t = s.replace(/[^\d.]/g, '');
  const i = t.indexOf('.');
  const whole = (i < 0 ? t : t.slice(0, i)).replace(/^0+(?=\d)/, '');
  return i < 0 ? whole : `${whole || '0'}.${t.slice(i + 1).replace(/\./g, '').slice(0, places)}`;
}

export const isNeg = (v?: string | null) => !!v && v.startsWith('-');
export const isZero = (v?: string | null) => !v || /^-?0*\.?0*$/.test(v);

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

// Dates are plain "YYYY-MM-DD" days. Going through UTC keeps the phone's own
// timezone from shifting them.
export const toUTC = (d: string) => new Date(d + 'T00:00:00Z');
export const fromUTC = (d: Date) => d.toISOString().slice(0, 10);
export const addDays = (d: string, n: number) => {
  const x = toUTC(d);
  x.setUTCDate(x.getUTCDate() + n);
  return fromUTC(x);
};
export const daysBetween = (a: string, b: string) => Math.round((toUTC(b).getTime() - toUTC(a).getTime()) / 864e5);

export function day(d: string | null | undefined, o: { weekday?: boolean; year?: boolean } = {}): string {
  if (!d) return '—';
  const x = toUTC(d);
  return `${o.weekday ? DAYS[x.getUTCDay()] + ', ' : ''}${x.getUTCDate()} ${MONTHS[x.getUTCMonth()]}${o.year === false ? '' : ' ' + x.getUTCFullYear()}`;
}

export function range(from: string, to: string): string {
  if (from === to) return day(from);
  const [a, b] = [toUTC(from), toUTC(to)];
  const last = new Date(Date.UTC(b.getUTCFullYear(), b.getUTCMonth() + 1, 0)).getUTCDate();
  if (from.slice(0, 7) === to.slice(0, 7) && a.getUTCDate() === 1 && b.getUTCDate() === last) return `${MONTHS[a.getUTCMonth()]} ${a.getUTCFullYear()}`;
  if (from.slice(5) === '01-01' && to.slice(5) === '12-31' && from.slice(0, 4) === to.slice(0, 4)) return from.slice(0, 4);
  return `${day(from, { year: from.slice(0, 4) !== to.slice(0, 4) })} – ${day(to)}`;
}

export function when(iso: string): string {
  const d = new Date(iso);
  const mins = Math.floor((Date.now() - d.getTime()) / 60000);
  if (mins < 1) return 'just now';
  if (mins < 60) return `${mins} min ago`;
  const time = `${d.getHours()}:${String(d.getMinutes()).padStart(2, '0')}`;
  if (d.toDateString() === new Date().toDateString()) return `today ${time}`;
  return `${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}, ${time}`;
}

export function relativeDay(d: string, today: string): string {
  const n = daysBetween(today, d);
  if (n === 0) return 'Today';
  if (n === 1) return 'Tomorrow';
  if (n === -1) return 'Yesterday';
  return n > 0 && n < 7 ? `In ${n} days` : day(d, { weekday: true });
}

export const label = (s: string) => {
  const t = s.replace(/_/g, ' ');
  return ({ upi: 'UPI', 'nothing due': 'Nothing due' } as Record<string, string>)[t] ?? (t.charAt(0).toUpperCase() + t.slice(1)).replace(/\b(gst|cgst|sgst|igst|sac)\b/gi, (x) => x.toUpperCase());
};

/** Random UUID used to recognise a repeated tap; it is not a secret. */
export const uuid = () =>
  'xxxxxxxx-xxxx-4xxx-8xxx-xxxxxxxxxxxx'.replace(/x/g, () => Math.floor(Math.random() * 16).toString(16));

/** "per plate", or "fixed price" for the built-in "fixed" unit. */
export const perUnit = (unit?: string) => (!unit ? '' : /^fixed/i.test(unit) ? 'fixed price' : `per ${unit}`);

/** Reads a time the way people type it ("8", "8:30", "6 pm", "18.30") as "HH:MM", or null. */
export function parseTime(s: string): string | null {
  const m = /^\s*(\d{1,2})(?:[:. ]?(\d{2}))?\s*([ap])?\.?\s*m?\.?\s*$/i.exec(s);
  if (!m) return null;
  let h = Number(m[1]);
  const min = Number(m[2] ?? 0);
  if (m[3]) {
    if (h < 1 || h > 12) return null;
    h = (h % 12) + (m[3].toLowerCase() === 'p' ? 12 : 0);
  }
  return h > 23 || min > 59 ? null : `${String(h).padStart(2, '0')}:${String(min).padStart(2, '0')}`;
}

/** "18:30" as "6:30 pm". */
export const clock = (t: string) => {
  const [h = 0, m = 0] = t.split(':').map(Number);
  return `${h % 12 || 12}${m ? ':' + String(m).padStart(2, '0') : ''} ${h < 12 ? 'am' : 'pm'}`;
};
