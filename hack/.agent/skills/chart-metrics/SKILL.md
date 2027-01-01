---
name: chart-metrics
description: Add or change what the analytic charts measure, end to end from the edge event to the console. Use when adding a number an event carries (a measure), percentiles of one, a rollup, the bucket width of a chart, or a metrics page under analytic/metrics.
---

# Chart metrics

A **measure** is a number of an event that a chart aggregates: sum, avg,
min, max, and percentiles when it has buckets. It goes through one pipeline,
and every hop has to know it:

```
edge handler       sets the field on the pooled event   (internal/dmz/dmzproxy/handlers/...)
proto              field of the event                   (api/proto/sentinez/types/...)
  kafka            unchanged
collector table    column of the hypertable             (controlplane/pkg/schema/analytic.go)
repo spec          eventreader.Spec.Measures            (apps/collector/v1/repos/<events>/)
rollup views       <m>_sum/_count/_min/_max [+ <m>_le_<bound>], 1m/5m/1h
chartquery         SQL of the metric                    (apps/collector/v1/storage/chartquery/)
chart.Catalog      what a ChartQuery may name           (controlplane/pkg/chart/plan.go)
QueryChart         POST /analytic/chart/query           (apps/analytic/v1/service/charts.go)
console            panels + faker + labels              (ui/apps/console)
```

The reference (metrics, rollups, percentile interpolation, `interval`) is
[docs/07-controlplane.md](../../../../docs/07-controlplane.md#analytic-charts-and-dashboards);
the chart components are in [docs/10-ui.md](../../../../docs/10-ui.md). Read
`go-style-guide` before the Go steps and the `console-page` skill
(`ui/.claude/skills/console-page`) before a page.

## Add a measure

1. **Edge.** Set the field where the event is built, after `next.Handle` when
   it depends on the response (`setMeasures` in
   `handlers/logging/logging.go` is the model). A value the edge cannot see
   on every engine goes through `szhttp.Context`, implemented in
   `pkg/network/httpx` (Standard, QUIC), `contrib/httphz` (Hertz) and
   `defense/internal/httpreq` (`ResponseSize` is the model). Done when
   a unit test of the handler sets and checks the field.
2. **Proto.** Add the field with a comment naming its unit, then run the
   `generate.sh` of the dir and `cd api && buf generate` (node on PATH).
3. **Table.** Add the column to the schema of `pkg/schema/analytic.go`
   (`dbx.Int8` for counts, bytes, micros). The schema test compares it with
   the generated `<Event>Columns()`.
4. **Spec.** Add a `chartquery.Measure` to `Measures` of the repo, with its
   `ChartUnit`. An expression that drops the unknown values
   (`CASE WHEN x >= 0 THEN x END`, egress `content_length`) keeps them out of
   avg and min.
5. **Console.** The fields come from `listChartSources`; the sample mode
   mirrors them, so add the measure to `SAMPLE_CHART_SOURCES`
   (`lib/faker/analytic/charts.ts`), its values to the `measures` of the
   sample records of the kind (`lib/faker/analytic/events.ts`), and its label
   to `FIELD_COLUMNS` (`components/dashboard/use-chart-labels.ts`) with a
   `Logs.column` key in `messages/{en,vi}.json`.

Done when the panel editor of a dashboard offers the measure and charts it in
sample mode.

## Add percentiles

Give the `Measure` its `Buckets`: ascending bounds in its unit, few (each is a
column of every view), spanning the values that matter (a latency takes
`chartquery.LatencyBounds`: 1ms to 10s). `viewDef` adds the `<m>_le_<bound>` sums,
`chart.Catalog` exposes `percentiles`, and `CHART_METRIC_P50..P99` apply. A
value above the last bound reads as the max. Done when `percentile_test.go`
style tests pass and, with `SZ_TEST_PG_URI` set, a live test like
`httpingressevent/chart_live_test.go` gives the percentiles of a known
distribution from the views and from the events alike.

## Change a rollup

A view is created once, by name: new fields need a new `Rollup.Name`, and a
new measure or bucket needs the views dropped (the dev DB is wiped; there are
no migrations). The fields of a rollup are columns, and every field must be in
one (`TestRollupsHoldEveryField`). The levels are `_levels` of `rollup.go`
(1m kept 7 days, 5m, 1h): a chart reads the widest view whose buckets divide
its own, else scans the events.

## Bucket width of a chart

The width comes from the resolution of the range (`RESOLUTION_SPECS`,
`lib/api/analytic/common.ts`). A page that wants narrower buckets, to show the
peaks, sets `ChartRange.interval` (`components/dashboard/use-chart.ts`), sent
as `QueryChartRequest.interval`; the API takes only an interval that divides
the bucket of the resolution (`histogram.Window.Refined`), at most 1000
buckets. Prefer widths of the rollup levels from 3 hours on, so the views
answer.

## A metrics page

`app/d/console/[domain]/analytic/metrics/{ingress,egress}/view.tsx` are the
models: a fixed list of cards, made by `cardsOf(kind)`
(`metrics/components/cards.ts`), given to `MetricsPage`
(`metrics/components/metrics-page.tsx`). It draws the `ChartPanel`s on 12
columns, with the `TimeRangePicker` and zoom of a dashboard, the buckets of `chartIntervalOf` (`lib/time-range.ts`, shared
with the dashboards) per resolution, and:

- `transform` of `ChartPanel` to fold the series before they are drawn
  (`byStatusClass` of `chart-series.ts`: the status codes into 2xx..5xx),
  picked by the `groupBy` of the panel in `FOLDS` of `metrics-page.tsx`;
- `PeakCard` (`metrics/components/peak-card.tsx`): the busiest bucket of a
  count, per second or per minute.

Register the page in the `metrics` group of `lib/default/index.ts`, its
titles under `Metrics` in `messages/{en,vi}.json`.

## Verify

- Go, per module with `GOMEMLIMIT=3GiB GOMAXPROCS=4 GOFLAGS=-p=2`: the tests
  of the edge handler, `chartquery`, `pkg/chart`, the repo, and
  `apps/analytic/v1/service`; `golangci-lint run -j 2` in each touched module.
- Console: `tsc --noEmit --incremental false`, eslint `--max-warnings 0`,
  prettier on the touched paths, then the page in sample mode.
