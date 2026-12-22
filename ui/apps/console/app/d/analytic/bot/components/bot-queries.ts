import { ChartMetric, ChartQuery } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import type { ChartLine } from '@/components/dashboard/use-chart';
import { SERIES_COLORS } from '@/lib/chart';

// The longest filter of a ChartQuery, its field and operator included
const FILTER_MAX_LEN = 512;
// The bots of a chart, a color each
export const MAX_BOTS = SERIES_COLORS.length;
// The user agents, or addresses, of a bot asked for: a query each
const MAX_VALUES = 8;

// The user agents of bot but those holding another one of its own: the
// shorter one matches their requests already (Bot, Bot-Image)
function agentsOf(bot: Bot): string[] {
  const texts = bot.userAgents.map((a) => a.toLowerCase());
  return bot.userAgents.filter((_, i) => {
    const text = texts[i]!;
    return texts.indexOf(text) === i && !texts.some((o) => o !== text && text.includes(o));
  });
}

// The filters of the requests of bot, one of them to match: its user agents,
// its addresses only without any
function filtersOf(bot: Bot) {
  const agents = agentsOf(bot);
  const byIps = agents.length === 0;
  const values = byIps ? bot.ips : agents;
  const prefix = byIps ? 'client_ip|cidr:' : 'user_agent|contains:';
  return {
    byIps,
    partial: values.length > MAX_VALUES,
    filters: values.slice(0, MAX_VALUES).map((v) => `${prefix}${v}`.slice(0, FILTER_MAX_LEN)),
  };
}

// The number of requests of a filter, split by a field or not
const requestsOf = (filter: string, split: Split = {}) =>
  ChartQuery.fromPartial({
    kind: EventKind.EVENT_KIND_HTTP_INGRESS,
    metric: ChartMetric.CHART_METRIC_COUNT,
    filters: [filter],
    ...split,
  });
type Split = Partial<Pick<ChartQuery, 'groupBy' | 'limit'>>;

/**
 * The requests of bot split by a field: a line of a query per user agent (or
 * address), as the filters of a query are all of them to match. None for a
 * bot of neither.
 */
export function botSplitOf(bot: Bot, split: Split): ChartLine[] {
  const { filters } = filtersOf(bot);
  if (filters.length === 0) return [];
  return [{ name: bot.name, queries: filters.map((f) => requestsOf(f, split)) }];
}

/** The chart of the requests of bots, a line each (see botSplitOf) */
export function botsChartOf(bots: readonly Bot[]) {
  const all = bots.map((bot) => ({ bot, name: bot.name, ...filtersOf(bot) }));
  const charted = all.filter((b) => b.filters.length > 0);
  const namesOf = (list: typeof all) => list.map((b) => b.name);
  return {
    series: charted.map(({ name, filters }): ChartLine => ({
      name,
      queries: filters.map((f) => requestsOf(f)),
    })),
    /** The bots of the lines, in their order */
    charted: charted.map((b) => b.bot),
    /** The bots recognised by their addresses, without a user agent */
    byIps: namesOf(charted.filter((b) => b.byIps)),
    /** The bots of more values than MAX_VALUES: the first ones are counted */
    partial: namesOf(charted.filter((b) => b.partial)),
    /** The bots without a user agent nor an address: not charted */
    unrecognised: namesOf(all.filter((b) => b.filters.length === 0)),
  };
}

export type BotsChart = ReturnType<typeof botsChartOf>;
