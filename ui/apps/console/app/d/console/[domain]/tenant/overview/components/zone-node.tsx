'use client';

import { useTranslations } from 'next-intl';
import type { NodeProps } from '@xyflow/react';
import { Cloud, Server, ShieldHalf, type LucideIcon } from 'lucide-react';

import { cn } from '@sentinez/ui/lib/utils';
import type { ZoneId, ZoneNode as ZoneNodeType } from './flow-graph';

const ICONS: Record<ZoneId, LucideIcon> = {
  internet: Cloud,
  dmz: ShieldHalf,
  origin: Server,
};

/** A zone a request crosses: a titled box behind its stages, the DMZ stressed */
export function ZoneNode({ data }: NodeProps<ZoneNodeType>) {
  const t = useTranslations('TenantOverview.zones');
  const Icon = ICONS[data.zone];

  return (
    <div
      className={cn(
        'size-full rounded-2xl border px-4 py-2.5',
        data.zone === 'dmz' ? 'border-primary/30 bg-primary/[0.03]' : 'border-dashed bg-muted/30',
      )}
    >
      <div className="flex items-center gap-2 text-sm">
        <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
        <span className="shrink-0 font-semibold whitespace-nowrap">{t(`${data.zone}.name`)}</span>
        <span className="truncate text-xs text-muted-foreground">
          {t(`${data.zone}.description`)}
        </span>
      </div>
    </div>
  );
}
