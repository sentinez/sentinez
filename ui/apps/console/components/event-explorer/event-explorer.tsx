'use client';

import { useMemo, useState, type ReactNode } from 'react';
import { useFormatter, useLocale, useTranslations } from 'next-intl';
import type { PaginationState } from '@tanstack/react-table';

import { Card, CardContent, CardHeader } from '@sentinez/ui/components/card';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { useApi } from '@/hooks/use-api';
import { bucketMillisOf, type ApiOptions } from '@/lib/api/analytic';
import { EventDetail } from './event-detail';
import { EventFields } from './event-fields';
import { EventHistogram, HistogramLegend, bucketsOf } from './event-histogram';
import { DEFAULT_PAGE_SIZE, EventTable } from './event-table';
import { EventQuery } from './event-query';
import { REQUEST_FIELD, withCondition } from './query';
import { ShrinkingChart, StickyHistogram } from './sticky-histogram';
import { RemovableBadge } from './removable-badge';
import { AT_PARAM, REQUEST_PARAM } from './request-link';
import { useSearchParams } from '@/lib/navigation';
import {
  DEFAULT_QUICK_RANGE,
  resolutionOf,
  timeZoneOf,
  windowOf,
  zoomOf,
  type TimeRange,
} from '@/lib/time-range';
import { TimeRangePicker } from './time-range-picker';
import { filterParam, type EventConfig, type FieldDef, type FieldFilter } from './types';
import { CompactNumber } from '@/components/compact-number';

const FIRST_PAGE: PaginationState = { pageIndex: 0, pageSize: DEFAULT_PAGE_SIZE };

const dateOf = (millis?: number) => (millis === undefined ? undefined : new Date(millis));

// Keyed a request and the refresh generation: useApi fetches it again when
// either changes
type Keyed<R> = { req: R; key: number };

// The fetch of keyed requests of an API function
const keyed =
  <R, T>(fn: (req: R, options?: ApiOptions) => Promise<T>) =>
  (k: Keyed<R>, options?: ApiOptions) =>
    fn(k.req, options);

// The fetch of a config without byId, never called
const noFetch = async () => null;

// The range around the time of a request a link opens the page on
const AROUND_MILLIS = 30 * 1000;

/**
 * Kibana Discover-like explorer of the events of a kind, for resources: a
 * time range, the histogram of the events per series, the top values of
 * their fields (counted by the API over the range), the query filtering
 * them all and the page of events, each opened in a detail sheet. A click on a bar
 * narrows the list and the top values to its bucket. The histogram, shorter,
 * and the query stay in sight while the events scroll.
 */
export function EventExplorer<T>({
  config,
  resourceIds,
  pending = false,
  actions,
}: {
  config: EventConfig<T>;
  /** The resources of the events, all of those the caller sees when empty */
  resourceIds: string[];
  /** The resources are not known yet: nothing is fetched until they are */
  pending?: boolean;
  /** Controls of the header, before the time range */
  actions?: ReactNode;
}) {
  const t = useTranslations('Explorer');
  const format = useFormatter();
  const locale = useLocale();

  // A link to a request (RequestLink) opens the page around its time, the
  // query on its id and its detail
  const params = useSearchParams();
  const focusId = params.get(REQUEST_PARAM) ?? '';
  const focusAt = Number(params.get(AT_PARAM)) || 0;

  const [range, setRange] = useState<TimeRange>(() =>
    focusAt
      ? { from: focusAt - AROUND_MILLIS, to: focusAt + AROUND_MILLIS }
      : { quick: DEFAULT_QUICK_RANGE },
  );
  // When the range was picked or refreshed: a quick range ends then
  const [now, setNow] = useState(() => Date.now());
  // The start of the bucket a click on the histogram selected
  const [bucket, setBucket] = useState<number | undefined>();
  const [pagination, setPagination] = useState<PaginationState>(FIRST_PAGE);
  // The conditions of the query, which a click on a top value adds to: the
  // API applies them to the histogram, the list and the top values
  const [conditions, setConditions] = useState<FieldFilter[]>(() =>
    focusId ? [{ field: REQUEST_FIELD, value: focusId }] : [],
  );
  // The event a click opened, null when closed; undefined until then, the
  // event of the request of a link opening
  const [selected, setSelected] = useState<T | null | undefined>();

  // The refresh generation, in every request: a refresh fetches them all
  // again, an absolute range not moving
  const [reloadKey, setReloadKey] = useState(0);

  const { list, seriesOf } = config;
  const fetchHistogram = useMemo(() => keyed(config.histogram), [config.histogram]);
  const fetchTopValues = useMemo(() => keyed(config.topValues), [config.topValues]);
  const resolution = resolutionOf(range, now);
  const bounds = useMemo(() => windowOf(range, now), [range, now]);
  // The window the histogram loads, the one before a zoom that kept its
  // buckets; a past one cannot change, a refresh keeps it
  const loaded = ('loaded' in range && range.loaded) || bounds;
  const histogramKey = loaded.to !== undefined && loaded.to <= now ? 0 : reloadKey;
  const selection = useMemo(
    () => ({
      resourceIds,
      requestIds: conditions.filter((c) => c.field === REQUEST_FIELD).map((c) => c.value),
      filters: conditions.filter((c) => c.field !== REQUEST_FIELD).map(filterParam),
    }),
    [resourceIds, conditions],
  );
  // An absolute range ends its buckets with it: the API ends them before
  // to, back the span of the resolution
  const histogram = useApi(
    fetchHistogram,
    !pending
      ? {
          req: {
            resolution,
            ...selection,
            to: dateOf(loaded.to),
            from: dateOf(loaded.from),
          },
          key: histogramKey,
        }
      : null,
  );
  // The width of the buckets: the interval the API answered with, else the
  // one of the resolution until it does
  const bucketMillis = bucketMillisOf(resolution, histogram.data?.interval);
  // The API returns a fixed number of buckets: keep those within the range
  const buckets = useMemo(
    () =>
      bucketsOf(histogram.data?.points ?? [], seriesOf).filter(
        (b) => b.time + bucketMillis > bounds.from && b.time < (bounds.to ?? Infinity),
      ),
    [histogram.data, seriesOf, bucketMillis, bounds],
  );
  const hits = bucket
    ? (buckets.find((b) => b.time === bucket)?.total ?? 0)
    : buckets.reduce((sum, b) => sum + b.total, 0);

  // The range of the list and of the top values: the selected bucket, else
  // the time range
  const listRange = useMemo(
    () => ({
      from: bucket ?? bounds.from,
      to: bucket === undefined ? bounds.to : bucket + bucketMillis,
    }),
    [bucket, bounds, bucketMillis],
  );
  const idLabel = config.idLabel ?? t('requestId');
  const queryFields = useMemo<FieldDef[]>(
    () => [...config.fields, { name: REQUEST_FIELD, label: idLabel }],
    [config.fields, idLabel],
  );
  const fieldNames = useMemo(() => config.fields.map((f) => f.name), [config.fields]);
  const topValues = useApi(
    fetchTopValues,
    !pending
      ? {
          req: {
            ...selection,
            from: new Date(listRange.from),
            to: dateOf(listRange.to),
            fields: fieldNames,
          },
          key: reloadKey,
        }
      : null,
  );

  const fetchList = useMemo(() => keyed(list), [list]);
  const page = useApi(
    fetchList,
    !pending
      ? {
          req: {
            ...selection,
            page: { index: pagination.pageIndex + 1, size: pagination.pageSize, total: false },
            from: new Date(listRange.from),
            to: dateOf(listRange.to),
          },
          key: reloadKey,
        }
      : null,
  );
  const events = useMemo(() => page.data ?? [], [page.data]);

  const { byId } = config;
  const fetchFocus = useMemo(() => (byId ? keyed(byId) : noFetch), [byId]);
  // Looked up around its time: the table has no index on the request id
  const focus = useApi(
    fetchFocus,
    byId && focusId && !pending
      ? {
          req: {
            id: focusId,
            resourceId: resourceIds[0] ?? '',
            from: focusAt ? new Date(focusAt - AROUND_MILLIS) : undefined,
            to: focusAt ? new Date(focusAt + AROUND_MILLIS) : undefined,
          },
          key: 0,
        }
      : null,
  );
  const loading = page.isLoading;

  const firstPage = () => setPagination((p) => (p.pageIndex === 0 ? p : { ...p, pageIndex: 0 }));
  const pickRange = (r: TimeRange) => {
    setRange(r);
    setNow(Date.now());
    setBucket(undefined);
    firstPage();
  };
  const refresh = () => {
    setNow(Date.now());
    setReloadKey((k) => k + 1);
    firstPage();
  };
  const changeConditions = (next: FieldFilter[]) => {
    setConditions(next);
    firstPage();
  };
  const pickBucket = (time?: number) => {
    setBucket(time === bucket ? undefined : time);
    firstPage();
  };
  const addFilter = (field: string, value: string) =>
    changeConditions(withCondition(conditions, { field, value }));
  const suggestionsOf = (field: string) =>
    topValues.data?.fields.find((f) => f.field === field)?.values.map((v) => v.value) ?? [];
  // Without the zone: the header of the histogram shows it
  const bucketLabel = (time: number) =>
    format.dateTimeRange(new Date(time), new Date(time + bucketMillis), {
      dateStyle: 'short',
      timeStyle: 'medium',
    });

  return (
    <PageLayout>
      <PageLayoutHeader title={config.title} subtitle={config.subtitle}>
        <div className="flex min-w-0 max-w-full items-center gap-2">
          {actions}
          <TimeRangePicker value={range} onChange={pickRange} />
          <RefreshButton
            loading={loading || histogram.isLoading || topValues.isLoading}
            onRefresh={refresh}
          />
        </div>
      </PageLayoutHeader>

      <PageLayoutContent size="full">
        <StickyHistogram>
          {/* overflow-visible: the tooltip is taller than the compact chart */}
          <Card className="gap-2 overflow-visible py-2.5">
            <CardHeader className="flex flex-wrap items-center gap-x-4 gap-y-1 px-3 sm:px-4">
              <div className="flex shrink-0 items-baseline gap-2">
                <CompactNumber value={hits} className="text-xl font-bold tabular-nums" />
                <span className="text-sm text-muted-foreground">{t('hits')}</span>
              </div>
              <HistogramLegend data={buckets} series={config.series} />
              {bucket !== undefined && (
                <RemovableBadge
                  className="min-w-0 shrink"
                  removeLabel={t('clearBucket')}
                  onRemove={() => pickBucket(undefined)}
                >
                  {bucketLabel(bucket)}
                </RemovableBadge>
              )}
              {histogram.data?.truncated && (
                <span className="text-xs text-amber-600 dark:text-amber-500 font-medium">
                  {t('histogramTruncated', { count: buckets.length })}
                </span>
              )}
              {/* truncated, never a second line; on a phone the table has the zone */}
              <span className="hidden min-w-0 flex-1 truncate text-right text-xs text-muted-foreground md:block">
                {t('histogramHint')} · {t('timeZone', { zone: timeZoneOf(locale) })}
              </span>
            </CardHeader>
            <CardContent className="px-2 sm:px-4">
              {/* A refetch keeps the chart as it is: the refresh button spins */}
              <ShrinkingChart>
                {histogram.data && (
                  <EventHistogram
                    data={buckets}
                    series={config.series}
                    resolution={resolution}
                    bucketMillis={bucketMillis}
                    selected={bucket}
                    onSelect={pickBucket}
                    onSelectRange={(from, to) => pickRange(zoomOf(resolution, from, to, loaded))}
                  />
                )}
              </ShrinkingChart>
            </CardContent>
            <EventQuery
              fields={queryFields}
              conditions={conditions}
              onChange={changeConditions}
              suggestionsOf={suggestionsOf}
              canReset={conditions.length > 0 || bucket !== undefined}
              onReset={() => {
                setBucket(undefined);
                changeConditions([]);
              }}
            />
          </Card>
        </StickyHistogram>

        {/* Sized by the content width (sidebar, zoom), not the viewport */}
        {/* Its skeletons are still: pulsing, they blink by the chart drawn above */}
        <div className="@container **:data-[slot=skeleton]:animate-none">
          <div className="grid grid-cols-1 gap-6 @4xl:grid-cols-[14rem_minmax(0,1fr)]">
            {/* as tall as the table beside it (the row), at least 24rem:
                contain-size keeps the fields from stretching the row, they
                scroll */}
            <div className="hidden min-h-96 min-w-0 overflow-y-auto pr-1 contain-size @4xl:block">
              <EventFields
                fields={config.fields}
                data={topValues.data}
                loading={topValues.isLoading}
                onFilter={addFilter}
              />
            </div>
            <EventTable
              config={config}
              events={events}
              loading={loading}
              initial={page.data === null}
              pagination={pagination}
              onPaginationChange={setPagination}
              hasNext={events.length >= pagination.pageSize}
              onSelect={setSelected}
            />
          </div>
        </div>
      </PageLayoutContent>

      <EventDetail
        config={config}
        event={selected === undefined ? (focus.data ?? null) : selected}
        onClose={() => setSelected(null)}
      />
    </PageLayout>
  );
}
