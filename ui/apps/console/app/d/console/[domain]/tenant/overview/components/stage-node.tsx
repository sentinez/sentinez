'use client';

import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { Position, type NodeProps } from '@xyflow/react';
import {
  Cpu,
  DatabaseZap,
  Gauge,
  Globe,
  Hourglass,
  LockKeyhole,
  Route,
  Server,
  ShieldAlert,
  ShieldCheck,
  type LucideIcon,
} from 'lucide-react';

import { Tooltip, TooltipContent, TooltipTrigger } from '@sentinez/ui/components/tooltip';
import { cn } from '@sentinez/ui/lib/utils';
import {
  FlowCard,
  HiddenHandles,
  type FlowHandle,
} from '@/app/d/console/components/flow/flow-card';
import { StatusDot } from '@/app/d/console/components/flow/status-dot';
import { useDomain } from '@/hooks/use-domain';
import { OTHER_COLOR } from '@/lib/chart';
import type { StageNode as StageNodeType } from './flow-graph';
import type { StageId, StageState } from './flow-status';

const ICONS: Record<StageId, LucideIcon> = {
  client: Globe,
  xdp: Cpu,
  tls: LockKeyhole,
  caching: DatabaseZap,
  ratelimit: Gauge,
  waitingroom: Hourglass,
  secrule: ShieldCheck,
  ruleset: ShieldAlert,
  router: Route,
  upstream: Server,
};

// The handles the edges of graphOf use (`<side>` a source, `<side>-in` a
// target)
const HANDLES: FlowHandle[] = [
  { id: 'right', type: 'source', position: Position.Right },
  { id: 'bottom', type: 'source', position: Position.Bottom },
  { id: 'top', type: 'source', position: Position.Top },
  { id: 'left-in', type: 'target', position: Position.Left },
  { id: 'top-in', type: 'target', position: Position.Top },
];

/** What a badge shows: the state of a stage, or that the request skips it */
type BadgeState = StageState | 'bypassed';

// The color of the dot of each state: the Tailwind palette of the theme,
// as its variables (see components/event-explorer/status.ts)
const STATE_COLORS: Record<BadgeState, string> = {
  active: 'var(--color-emerald-500)',
  always: 'var(--color-sky-500)',
  warning: 'var(--color-amber-500)',
  unknown: 'var(--color-red-500)',
  inactive: OTHER_COLOR,
  yamlOnly: OTHER_COLOR,
  unsupported: OTHER_COLOR,
  bypassed: OTHER_COLOR,
};

// The states a stage cannot be configured in from the console: drawn faint
const FAINT: ReadonlySet<StageState> = new Set(['yamlOnly', 'unsupported']);

// The upstream servers a node lists before "+N"
const MAX_SERVERS = 2;

/** A stage of the request flow: its state, what it does, and where to tune it */
export function StageNode({ data }: NodeProps<StageNodeType>) {
  const t = useTranslations('TenantOverview');
  const domain = useDomain();
  const { stage } = data;
  const Icon = ICONS[stage.id];
  const servers = stage.servers ?? [];
  const faint = FAINT.has(stage.state);

  return (
    // pointer-events-auto: xyflow turns them off on a node that cannot be
    // dragged or selected, and the links must take clicks
    <FlowCard faint={faint} className={cn('pointer-events-auto', stage.bypassed && 'opacity-60')}>
      <HiddenHandles handles={HANDLES} />
      <div className="flex items-center gap-2">
        <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
        <span className="truncate text-sm font-medium">{t(`stages.${stage.id}.name`)}</span>
        <StateBadge state={stage.bypassed ? 'bypassed' : stage.state} className="ml-auto" />
      </div>
      <p className="line-clamp-2 text-xs text-muted-foreground">
        {stage.description
          ? t(`descriptions.${stage.description}`)
          : t(`stages.${stage.id}.description`)}
      </p>
      {stage.summary && (
        <p className="truncate text-xs font-medium tabular-nums">
          {t(`summary.${stage.summary.key}`, stage.summary.values)}
        </p>
      )}
      {servers.slice(0, MAX_SERVERS).map((s) => (
        <p key={s} className="truncate font-mono text-[11px] text-muted-foreground">
          {s}
        </p>
      ))}
      {servers.length > MAX_SERVERS && (
        <p className="text-[11px] text-muted-foreground">
          {t('moreServers', { count: servers.length - MAX_SERVERS })}
        </p>
      )}
      <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
        {stage.links.map((l) => (
          <Link
            key={l.key}
            href={`/d/console/${domain}/${l.path}`}
            className="font-medium text-primary underline-offset-4 hover:underline"
          >
            {t(`links.${l.key}`)}
          </Link>
        ))}
        <span className="ml-auto flex items-center gap-1">
          {stage.hooks && <HooksChip />}
          {stage.exits && (
            <span
              className="rounded border px-1 font-mono text-[10px] text-muted-foreground"
              title={t('exitsHint')}
            >
              ↳ {stage.exits}
            </span>
          )}
        </span>
      </div>
    </FlowCard>
  );
}

/** The state of a stage, as a dot and a word */
export function StateBadge({ state, className }: { state: BadgeState; className?: string }) {
  const t = useTranslations('TenantOverview.states');
  return <StatusDot color={STATE_COLORS[state]} label={t(state)} className={className} />;
}

// The Lua hooks a stage takes, configured in proxy.yaml only
function HooksChip() {
  const t = useTranslations('TenantOverview');
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="cursor-default rounded border border-dashed px-1 font-mono text-[10px] text-muted-foreground">
          Lua
        </span>
      </TooltipTrigger>
      <TooltipContent>{t('hooksHint')}</TooltipContent>
    </Tooltip>
  );
}
