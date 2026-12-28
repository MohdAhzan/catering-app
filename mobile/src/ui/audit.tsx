import { View } from 'react-native';
import { day, inr, label } from '@/lib/format';
import type { Audit, Change } from '@/lib/types';
import { Row, T } from './base';
import { Sheet } from './overlays';
import { gap, useTheme } from './theme';

const MONEY = /(amount|price|total|charges|discount|fee|subtotal|balance|advances|payments|refunds|signed|taxable|gst)$/;
const HIDE = /(^|\.)(id|version|updated_at|created_at|.*_id|created_by|recorded_by|received_by|attachments|snapshot|occurrences)$/;

function show(field: string, v: unknown): string {
  if (v === null || v === undefined || v === '') return 'empty';
  if (typeof v === 'boolean') return v ? 'Yes' : 'No';
  if (Array.isArray(v)) return v.map((x) => (x && typeof x === 'object' && 'name' in x ? String(x.name) : String(x))).join(', ') || 'none';
  if (typeof v === 'object') return 'name' in v ? String(v.name) : '…';
  const s = String(v);
  if (MONEY.test(field) && /^-?\d+(\.\d+)?$/.test(s)) return inr(s);
  if (/^\d{4}-\d\d-\d\d$/.test(s)) return day(s);
  return /status|kind|method|frequency/.test(field) ? label(s) : s;
}

/** Turns "lines.2.unit_price" into "Line 2 unit price". */
const fieldName = (f: string) => label(f.replace(/^lines\./, 'line ').replace(/\./g, ' '));

export function Changes({ rows }: { rows: Change[] }) {
  const { c } = useTheme();
  const seen = rows.filter((r) => !HIDE.test(r.field) || typeof r.new === 'object');
  if (!seen.length) return <T kind="small" tone="dim">No visible fields changed.</T>;
  return (
    <View style={{ gap: gap.m }}>
      {seen.map((r) => (
        <View key={r.field} style={{ gap: 2, borderLeftWidth: 3, borderColor: c.brandSoft, paddingLeft: gap.m }}>
          <T kind="small" tone="dim">{fieldName(r.field)}</T>
          <Row wrap><T style={{ textDecorationLine: 'line-through' }} tone="dim">{show(r.field, r.old)}</T><T tone="dim">→</T><T kind="strong">{show(r.field, r.new)}</T></Row>
        </View>
      ))}
    </View>
  );
}

export function AuditSheet({ entry, onClose }: { entry: Audit | null; onClose: () => void }) {
  const a = entry;
  const before = a?.before ?? {}, after = a?.after ?? {};
  const both = !!a?.before && !!a?.after;
  const rows: Change[] = [...new Set([...Object.keys(before), ...Object.keys(after)])]
    .filter((k) => JSON.stringify(before[k]) !== JSON.stringify(after[k]))
    .map((k) => ({ field: k, old: before[k], new: after[k] }));
  return (
    <Sheet open={!!a} onClose={onClose} title={a?.summary ?? ''}>
      <T tone="dim">{a ? `${a.user_name} (${a.user_role}), ${new Date(a.created_at).toLocaleString()}` : ''}</T>
      {a?.reason ? <View><T kind="small" tone="dim">Reason</T><T>{a.reason}</T></View> : null}
      {both ? <Changes rows={rows} /> : null}
    </Sheet>
  );
}
