'use client';

import { useFormatter, useTranslations } from 'next-intl';

import type { BotsChart } from './bot-queries';

/** What the charts of bots leave out, or tell apart otherwise, by bot name */
export function BotNotes({ chart }: { chart: BotsChart }) {
  const t = useTranslations('BotTraffic');
  const format = useFormatter();
  return (['byIps', 'partial', 'unrecognised'] as const)
    .filter((key) => chart[key].length > 0)
    .map((key) => (
      <p key={key} className="px-1 text-xs text-muted-foreground">
        {t(key, { bots: format.list(chart[key]) })}
      </p>
    ));
}
