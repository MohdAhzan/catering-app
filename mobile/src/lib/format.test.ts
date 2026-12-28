import assert from 'node:assert/strict';
import { test } from 'node:test';
import { addDays, cleanDecimal, day, inr, inrShort, range, relativeDay, clock, parseTime } from './format.ts';

test('rupees use Indian grouping and stay exact', () => {
  assert.equal(inr('1234567.5'), '₹12,34,567.50');
  assert.equal(inr('100000'), '₹1,00,000');
  assert.equal(inr('999'), '₹999');
  assert.equal(inr('-20200'), '−₹20,200');
  assert.equal(inr('99999999999.99'), '₹99,99,99,99,999.99'); // beyond what a float keeps when summed
  assert.equal(inr(null), '—');
  assert.equal(inrShort('125000'), '₹1.3L');
  assert.equal(inrShort('-4500'), '−₹4.5K');
});
test('typed amounts are cleaned', () => {
  assert.equal(cleanDecimal('₹1,20,000.505'), '120000.50');
  assert.equal(cleanDecimal('007'), '7');
  assert.equal(cleanDecimal('.5'), '0.5');
  assert.equal(cleanDecimal('1.2.3'), '1.23');
  assert.equal(cleanDecimal('-5'), '5');
});
test('dates never drift with the timezone', () => {
  assert.equal(day('2026-01-31', { weekday: true }), 'Sat, 31 Jan 2026');
  assert.equal(addDays('2026-02-28', 1), '2026-03-01');
  assert.equal(range('2026-02-01', '2026-02-28'), 'Feb 2026');
  assert.equal(range('2026-01-01', '2026-12-31'), '2026');
  assert.equal(range('2026-02-03', '2026-02-09'), '3 Feb – 9 Feb 2026');
  assert.equal(relativeDay('2026-03-01', '2026-02-28'), 'Tomorrow');
});

test('times as people type them', () => {
  for (const [a, b] of Object.entries({ '8': '08:00', '8:30': '08:30', '0830': '08:30', '6 pm': '18:00', '6.30PM': '18:30', '12am': '00:00', '12 p.m.': '12:00', '23:59': '23:59' })) assert.equal(parseTime(a), b, a);
  for (const x of ['', '24', '8:75', 'noon', '13 pm', '0 am', '8:3']) assert.equal(parseTime(x), null, x);
  assert.equal(clock('18:30'), '6:30 pm');
  assert.equal(clock('00:00'), '12 am');
});
