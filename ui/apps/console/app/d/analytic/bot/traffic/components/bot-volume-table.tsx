'use client';

import { useFormatter, useTranslations } from 'next-intl';

import type { QueryChartResponse } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';
import { lineColorOf, volumeOf } from '@/components/dashboard/chart-series';
import { NameLink } from '@/components/hover-link';
import { SHARE_FORMAT } from '@/lib/number';

interface Props {
  /** The bots of the lines, in their order (botsChartOf) */
  bots: readonly Bot[];
  /** The chart of the bots: a series each, keyed by its line */
  data: QueryChartResponse;
}

/** The requests of each bot of the chart over its range, the most first */
export function BotVolumeTable({ bots, data }: Props) {
  const t = useTranslations('BotTraffic');
  const tb = useTranslations('BotDirectory');
  const format = useFormatter();

  const rows = data.series
    .flatMap((s) => {
      const line = Number(s.key);
      const bot = bots[line];
      return bot ? [{ bot, volume: volumeOf(s), color: lineColorOf(line) }] : [];
    })
    .sort((a, b) => b.volume - a.volume);
  const total = rows.reduce((sum, r) => sum + r.volume, 0);

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{tb('name')}</TableHead>
          <TableHead>{tb('provider')}</TableHead>
          <TableHead className="text-right">{t('requests')}</TableHead>
          <TableHead className="text-right">{t('share')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map(({ bot, volume, color }) => (
          <TableRow key={bot.id}>
            <TableCell>
              <div className="flex items-center gap-2">
                <span
                  aria-hidden
                  className="size-2.5 shrink-0 rounded-[2px]"
                  style={{ backgroundColor: color }}
                />
                <NameLink
                  href={`./directory/${bot.id}`}
                  className="max-w-64 truncate"
                  title={bot.name}
                >
                  {bot.name}
                </NameLink>
              </div>
            </TableCell>
            <TableCell>
              <div className="max-w-48 truncate" title={bot.provider}>
                {bot.provider || '-'}
              </div>
            </TableCell>
            <TableCell className="text-right tabular-nums">{format.number(volume)}</TableCell>
            <TableCell className="text-right tabular-nums">
              {total > 0 ? format.number(volume / total, SHARE_FORMAT) : '-'}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
