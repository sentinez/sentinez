import type { ReactNode } from 'react';
import type { ColumnDef } from '@tanstack/react-table';

import type {
  GetEventHistogramResponse,
  GetEventTopValuesResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { HistogramResolution } from '@sentinez/proto/sentinez/types/v1/known';
import type { ApiOptions, Pages } from '@/lib/api/analytic';

// ListRequest the request of a page of events, the latest first
export type ListRequest = {
  resourceIds: string[];
  /** The requests of the events: the one the query names (REQUEST_FIELD) */
  requestIds: string[];
  /** The field filters of the page, all of them, as filterParam makes them */
  filters: string[];
  page: Pages;
  from?: Date;
  to?: Date;
};

// HistogramRequest the request of the histogram of the events of a list
export type HistogramRequest = Omit<ListRequest, 'page'> & { resolution: HistogramResolution };

// HistogramData the buckets of a histogram
export type HistogramData = Pick<GetEventHistogramResponse, 'points' | 'interval' | 'truncated'>;

// TopValuesRequest the request of the top values of the fields of the
// events of a list
export type TopValuesRequest = Omit<ListRequest, 'page'> & { fields: string[] };

// TopValuesData the top values of the fields of the events
export type TopValuesData = GetEventTopValuesResponse;

// FilterOp how a filter compares a field to its value, as the API names it
export type FilterOp = 'eq' | 'ne' | 'contains' | 'prefix' | 'gte' | 'lte' | 'cidr';

// FieldFilter the events whose field of the name field compares to value by
// op, equal to it by default
export type FieldFilter = { field: string; op?: FilterOp; value: string };

// The API form of a filter: "field:value", "field|op:value" with an operator
// (the field before the first colon)
export const filterParam = ({ field, op = 'eq', value }: FieldFilter) =>
  op === 'eq' ? `${field}:${value}` : `${field}|${op}:${value}`;

// The filter of its API form
export function parseFilter(param: string): FieldFilter {
  const at = param.indexOf(':');
  const [field = '', op] = param.slice(0, at).split('|');
  const value = param.slice(at + 1);
  return op ? { field, op: op as FilterOp, value } : { field, value };
}

// SeriesDef a series of the histogram, the events of some keys
export interface SeriesDef {
  /** A CSS-safe id, the key of the chart config */
  id: string;
  label: string;
  color: string;
}

// FieldType what a field holds, which gives the operators of its conditions:
// a list (of numbers) is repeated, or an id only compared as a whole
export type FieldType = 'text' | 'number' | 'ip' | 'list' | 'numbers';

// FieldDef a field of the events: its top values, and the conditions on it
export interface FieldDef {
  /** The name of the API (the proto field name) */
  name: string;
  label: string;
  /** Text by default */
  type?: FieldType;
  /** All the values it can hold, when they are known: the codes of an enum */
  options?: string[];
  /** The label of a top value, the value itself by default */
  format?: (value: string) => string;
}

// RequestRef the request received by the edge an event is about
export type RequestRef = { id: string; time: number };

// DetailSection a titled list of name / value pairs of the detail sheet
export interface DetailSection {
  title: string;
  pairs: [string, ReactNode][];
}

/**
 * EventConfig what the explorer of a kind of events shows: how it lists
 * them, their columns, the series of their histogram, their fields and
 * their detail.
 */
export interface EventConfig<T> {
  title: string;
  subtitle: string;
  list: (req: ListRequest, options?: ApiOptions) => Promise<T[]>;
  /** The histogram of the events, keyed by seriesOf */
  histogram: (req: HistogramRequest, options?: ApiOptions) => Promise<HistogramData>;
  /** The top values of the fields of the events */
  topValues: (req: TopValuesRequest, options?: ApiOptions) => Promise<TopValuesData>;
  /** The label of the id the API takes as request_ids, `Request ID` by default */
  idLabel?: string;
  idOf: (e: T) => string;
  /** When the event happened, in millis */
  timeOf: (e: T) => number;
  /** The columns after the time one */
  columns: ColumnDef<T>[];
  series: SeriesDef[];
  /** The series of a key of the histogram (see GetEventHistogramRequest) */
  seriesOf: (key: number) => string;
  /** The fields of the field list, in this order */
  fields: FieldDef[];
  /** The request an event is about, linked to the ingress page */
  requestOf?: (e: T) => RequestRef | undefined;
  /**
   * The event of an id among those of a resource, null when none: the page
   * opens the one of its `request` param (see REQUEST_PARAM)
   */
  /** The event of a request id, looked up within from-to when given */
  byId?: (
    req: { id: string; resourceId: string; from?: Date; to?: Date },
    options?: ApiOptions,
  ) => Promise<T | null>;
  detail: EventDetailDef<T>;
}

// TableConfig what the table of events needs of a config
export type TableConfig<T> = Pick<EventConfig<T>, 'idOf' | 'timeOf' | 'columns' | 'requestOf'>;

// DetailConfig what the detail sheet of an event needs of a config
export type DetailConfig<T> = Pick<EventConfig<T>, 'idOf' | 'timeOf' | 'requestOf' | 'detail'>;

// EventDetailDef the detail sheet of an event
export interface EventDetailDef<T> {
  title: (e: T) => ReactNode;
  /** The rows after the time one */
  rows: (e: T) => [string, ReactNode][];
  sections?: (e: T) => DetailSection[];
  toJSON: (e: T) => unknown;
}
