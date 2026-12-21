import type { FieldDef, FieldFilter, FieldType, FilterOp } from './types';

// The field of a condition on the request id: the API takes it as
// request_ids, not as a filter
export const REQUEST_FIELD = 'request_id';

// The operators the API applies to a field of a type
const OPS: Record<FieldType, readonly FilterOp[]> = {
  text: ['eq', 'ne', 'contains', 'prefix'],
  number: ['eq', 'ne', 'gte', 'lte'],
  ip: ['eq', 'ne', 'cidr', 'contains', 'prefix'],
  list: ['eq', 'ne'],
  numbers: ['eq', 'ne'],
};

/** The operators of a condition on a field, the default one first */
export function opsOf(field: FieldDef): readonly FilterOp[] {
  if (field.name === REQUEST_FIELD) return ['eq'];
  // a value picked among options is a code: only compared as a whole
  return OPS[field.options ? 'list' : (field.type ?? 'text')];
}

const INT32_MAX = 2 ** 31 - 1;

const isInt32 = (value: string) => /^-?\d+$/.test(value) && Math.abs(Number(value)) <= INT32_MAX;

// Whether value is an IP, or a CIDR; an IPv6 one is only checked loosely,
// the API does the rest
export function isNetwork(value: string): boolean {
  const [ip = '', bits, ...rest] = value.split('/');
  if (rest.length > 0) return false;
  const v4 =
    /^\d{1,3}(\.\d{1,3}){3}$/.test(ip) && ip.split('.').every((octet) => Number(octet) <= 255);
  const v6 = /^[0-9a-f:.]+$/i.test(ip) && ip.split(':').length > 2;
  if (!v4 && !v6) return false;
  return bits === undefined || (/^\d{1,3}$/.test(bits) && Number(bits) <= (v4 ? 32 : 128));
}

/** What is wrong with the value of a condition, a key of Explorer.query */
export function errorOf(
  field: FieldDef,
  op: FilterOp,
  value: string,
): 'invalidNumber' | 'invalidNetwork' | undefined {
  if (op === 'cidr') return isNetwork(value) ? undefined : 'invalidNetwork';
  if (field.type === 'number' || field.type === 'numbers')
    return isInt32(value) ? undefined : 'invalidNumber';
  return undefined;
}

const same = (a: FieldFilter, b: FieldFilter) =>
  a.field === b.field && (a.op ?? 'eq') === (b.op ?? 'eq') && a.value === b.value;

/**
 * The conditions with next in place of the one at index, else added. One
 * already there is not repeated; only one is on the request id, an event
 * having a single one.
 */
export function withCondition(
  conditions: FieldFilter[],
  next: FieldFilter,
  index = conditions.length,
): FieldFilter[] {
  const clashes = (c: FieldFilter) =>
    same(c, next) || (next.field === REQUEST_FIELD && c.field === REQUEST_FIELD);
  const placed =
    index < conditions.length
      ? conditions.map((c, i) => (i === index ? next : c))
      : [...conditions, next];
  return placed.filter((c) => c === next || !clashes(c));
}
