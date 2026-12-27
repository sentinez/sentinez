'use client';

import { useEffect, useMemo, useState } from 'react';

import {
  ChartMetric,
  ChartQuery,
  type ChartSeries,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { HistogramResolution } from '@sentinez/proto/sentinez/types/v1/known';
import { filterParam } from '@/components/event-explorer/types';
import { MAX_RUNNING_CHARTS, queryChart } from '@/lib/api/analytic';
import { mapLimited } from '@/lib/concurrency';
import { windowOf } from '@/lib/time-range';

/** The events of the rules of a kind, and their log page; a constant of the page */
export type RuleEvents = { kind: EventKind; logs: string } & (
  | {
      /** The field of an event naming the rules it matched */
      field: string;
      runningOf?: never;
    }
  | {
      field?: never;
      /** The id of the only rule a resource runs: all the events are its own */
      runningOf: (resourceId: string, signal: AbortSignal) => Promise<string | undefined>;
    }
);

/** The events a rule matched by bucket, the oldest first; empty without any */
export type RuleActivity = { time: number; matches: number }[];

/** The activity of rules by id, null of one that could not be loaded */
export type RuleActivities = ReadonlyMap<string, RuleActivity | null>;

// The most groups the API gives (ChartQuery.limit)
const MAX_GROUPS = 10;

type Window = { from: Date; to?: Date };

// What is known of the rules of a resource since a refresh
type Loaded = {
  window: Window;
  byId: RuleActivities;
  /** The rules not in byId matched nothing, else they are to be asked for */
  complete: boolean;
  /** Before the refresh: shown until the rule is asked for again */
  stale?: RuleActivities;
};

function activityOf(series: ChartSeries | undefined): RuleActivity {
  if (!series?.points.some((p) => p.value > 0)) return [];
  return series.points.map((p) => ({ time: p.time?.getTime() ?? 0, matches: p.value }));
}

async function countOverTime(
  query: Partial<ChartQuery>,
  resourceId: string,
  window: Window,
  signal: AbortSignal,
) {
  const resp = await queryChart(
    {
      query: ChartQuery.fromPartial({ metric: ChartMetric.CHART_METRIC_COUNT, ...query }),
      resourceIds: [resourceId],
      ...window,
      resolution: HistogramResolution.HISTOGRAM_RESOLUTION_24_HOURS,
      timeSeries: true,
    },
    { signal },
  );
  return resp.series;
}

// The busiest rules of the resource, all of them if there are few, in one query
async function loadBusiest(
  { kind, field, runningOf }: RuleEvents,
  resourceId: string,
  signal: AbortSignal,
): Promise<Loaded> {
  const { from, to } = windowOf({ quick: 'last24h' }, Date.now());
  const window = { from: new Date(from), to: to === undefined ? undefined : new Date(to) };
  if (runningOf) {
    const [running, [series]] = await Promise.all([
      runningOf(resourceId, signal),
      countOverTime({ kind }, resourceId, window, signal),
    ]);
    return {
      window,
      byId: new Map(running ? [[running, activityOf(series)]] : []),
      complete: true,
    };
  }
  const query = { kind, groupBy: field, limit: MAX_GROUPS };
  const groups = (await countOverTime(query, resourceId, window, signal)).filter((s) => !s.other);
  return {
    window,
    byId: new Map(groups.map((s) => [s.key, activityOf(s)])),
    complete: groups.length < MAX_GROUPS,
  };
}

/**
 * The activity of the rules over the last 24 hours. The busiest ones are
 * loaded once for all the pages of the list, again when reloadKey changes; a
 * rule that is not one of them is asked for when it is listed. A failure is
 * not a toast: the list is of use without it.
 */
export function useRuleActivity(
  rules: readonly { id: string }[],
  events: RuleEvents,
  resourceId: string | undefined,
  reloadKey: number,
): RuleActivities {
  const [loaded, setLoaded] = useState<Loaded | 'failed' | null>(null);

  useEffect(() => {
    if (!resourceId) return;
    const controller = new AbortController();
    loadBusiest(events, resourceId, controller.signal)
      .then((next) => {
        if (controller.signal.aborted) return;
        setLoaded((last) => (last && last !== 'failed' ? { ...next, stale: last.byId } : next));
      })
      .catch(() => {
        if (!controller.signal.aborted) setLoaded('failed');
      });
    return () => controller.abort();
  }, [events, resourceId, reloadKey]);

  useEffect(() => {
    if (!resourceId || !loaded || loaded === 'failed' || loaded.complete || !events.field) return;
    const { kind, field } = events;
    const left = rules.map((r) => r.id).filter((id) => !loaded.byId.has(id));
    if (left.length === 0) return;
    const controller = new AbortController();
    const add = (found: [string, RuleActivity | null][]) => {
      if (controller.signal.aborted) return;
      setLoaded((last) =>
        last === loaded ? { ...loaded, byId: new Map([...loaded.byId, ...found]) } : last,
      );
    };
    mapLimited(left, MAX_RUNNING_CHARTS, async (id): Promise<[string, RuleActivity]> => {
      const query = { kind, filters: [filterParam({ field, value: id })] };
      const [series] = await countOverTime(query, resourceId, loaded.window, controller.signal);
      return [id, activityOf(series)];
    })
      .then(add)
      .catch(() => {
        add(left.map((id) => [id, null]));
        // the queries left would be for nothing
        controller.abort();
      });
    return () => controller.abort();
  }, [rules, events, resourceId, loaded]);

  return useMemo(() => {
    const activities = new Map<string, RuleActivity | null>();
    if (!loaded) return activities;
    for (const { id } of rules) {
      if (loaded === 'failed') {
        activities.set(id, null);
        continue;
      }
      const activity = loaded.byId.get(id) ?? (loaded.complete ? [] : loaded.stale?.get(id));
      if (activity) activities.set(id, activity);
      else if (loaded.byId.has(id)) activities.set(id, null);
    }
    return activities;
  }, [rules, loaded]);
}
