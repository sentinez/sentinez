'use client';

import { useTranslations } from 'next-intl';
import type { NodeProps } from '@xyflow/react';
import { ChevronsRightLeft, Cloud, Server, type LucideIcon } from 'lucide-react';

import { Button } from '@sentinez/ui/components/button';
import { cn } from '@sentinez/ui/lib/utils';
import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';
import type { ZoneId, ZoneNode as ZoneNodeType } from './flow-graph';

// The icon of the zones beside the DMZ, which has the logo of Sentinez
const ICONS: Record<Exclude<ZoneId, 'dmz'>, LucideIcon> = {
  internet: Cloud,
  origin: Server,
};

/**
 * A zone a request crosses: a titled box behind its stages, the DMZ (the
 * Sentinez edge) stressed, its title the logo and the brand font; the open
 * DMZ closes from its title
 */
export function ZoneNode({ data }: NodeProps<ZoneNodeType>) {
  const t = useTranslations('TenantOverview');

  return (
    <div
      className={cn(
        'size-full rounded-2xl border px-4 py-2.5',
        data.zone === 'dmz' ? 'border-primary/30 bg-primary/[0.03]' : 'border-dashed bg-muted/30',
      )}
    >
      <div className="flex items-center gap-2 text-sm">
        <ZoneTitle zone={data.zone} />
        <span className="truncate text-xs text-muted-foreground">
          {t(`zones.${data.zone}.description`)}
        </span>
        {data.onClose && (
          // pointer-events-auto: xyflow turns them off on a node that cannot
          // be dragged or selected
          <Button
            variant="ghost"
            size="xs"
            className="pointer-events-auto ml-auto shrink-0 text-muted-foreground"
            onClick={data.onClose}
          >
            <ChevronsRightLeft aria-hidden />
            {t('dmz.close')}
          </Button>
        )}
      </div>
    </div>
  );
}

// The name of a zone after its icon; the DMZ after the logo, in the brand
// font and color of the SENTINÉZ wordmark
function ZoneTitle({ zone }: { zone: ZoneId }) {
  const t = useTranslations('TenantOverview.zones');
  if (zone === 'dmz') {
    return (
      <span className="flex shrink-0 items-center gap-1.5">
        {/* pointer-events-auto: the bars of the logo stretch on hover */}
        <SentinezLogo className="pointer-events-auto" />
        <span className="font-['Phudu',sans-serif] font-bold whitespace-nowrap text-(--brand)">
          {t('dmz.name')}
        </span>
      </span>
    );
  }
  const Icon = ICONS[zone];
  return (
    <>
      <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
      <span className="shrink-0 font-semibold whitespace-nowrap">{t(`${zone}.name`)}</span>
    </>
  );
}
