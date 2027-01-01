'use client';

import { useState, type ReactNode } from 'react';
import { Plug, SquareTerminal, Unplug } from 'lucide-react';
import { useTranslations } from 'next-intl';

import type { EdgeNode } from '@sentinez/proto/sentinez/apps/platform/v1/platform';
import { Badge } from '@sentinez/ui/components/badge';
import { Button } from '@sentinez/ui/components/button';
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@sentinez/ui/components/card';
import IsLoading from '@sentinez/ui/components/common/loading';
import { cn } from '@sentinez/ui/lib/utils';
import { StatusDot } from '@/components/flow/status-dot';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { SampleNote } from '@/components/sample-note';
import { useApi } from '@/hooks/use-api';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { listEdgeNodes } from '@/lib/api/edges';
import { OTHER_COLOR } from '@/lib/chart';
import type { ShellEnd } from '@/lib/edge-shell';
import { useRouter, useSearchParams } from '@/lib/navigation';
import { ShellTerminal } from './components/shell-terminal';

/** The shell shown: its terminal stays once it ended */
type Shell = {
  id: number;
  node: string;
  close: AbortController;
  state: 'connecting' | 'connected' | ShellEnd;
};

/** A shell on an edge, which it only reads; super admin only */
export default function View() {
  const t = useTranslations('Shell');
  const superAdmin = useSuperAdmin();
  const { data, isLoading, error, refresh } = useApi(listEdgeNodes, superAdmin ? {} : null);

  const router = useRouter();
  const asked = useSearchParams().get('node');

  // none: the list of the edges shows
  const [shell, setShell] = useState<Shell | null>(null);
  const setState = (state: Shell['state']) => setShell((was) => was && { ...was, state });

  const connect = (node: string) => {
    router.replace(`?node=${encodeURIComponent(node)}`, { scroll: false });
    setShell({ id: Date.now(), node, close: new AbortController(), state: 'connecting' });
  };
  const disconnect = () => {
    if (!shell) return;
    shell.close.abort();
    setState('closed');
  };

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        {shell ? (
          isOpen(shell.state) ? (
            <Button variant="outline" onClick={disconnect}>
              <Unplug /> {t('disconnect')}
            </Button>
          ) : (
            <>
              <Button variant="ghost" onClick={() => setShell(null)}>
                {t('edges')}
              </Button>
              <Button onClick={() => connect(shell.node)}>
                <Plug /> {t('reconnect')}
              </Button>
            </>
          )
        ) : (
          superAdmin && <RefreshButton onRefresh={() => void refresh()} loading={isLoading} />
        )}
      </PageLayoutHeader>
      <PageLayoutContent size="full">
        {shell ? (
          <section className="flex h-[calc(100dvh-var(--console-bar-height)-var(--console-page-header-height)-2rem)] min-h-80 flex-col gap-3">
            <ShellStatus shell={shell} />
            <div className="min-h-0 flex-1">
              <ShellTerminal
                key={shell.id}
                node={shell.node}
                signal={shell.close.signal}
                label={t('terminal', { node: shell.node })}
                onReady={() => setState('connected')}
                onEnd={setState}
              />
            </div>
          </section>
        ) : superAdmin ? (
          <NodeList nodes={data?.nodes} failed={!!error} last={asked} onPick={connect} />
        ) : (
          <Notice>{t('superAdminOnly')}</Notice>
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}

const isOpen = (state: Shell['state']): state is 'connecting' | 'connected' =>
  state === 'connecting' || state === 'connected';

const COLORS = {
  on: 'var(--color-emerald-500)',
  waiting: 'var(--color-amber-500)',
  off: OTHER_COLOR,
};

function ShellStatus({ shell: { node, state } }: { shell: Shell }) {
  const t = useTranslations('Shell');
  const [color, label, detail] = isOpen(state)
    ? [COLORS[state === 'connected' ? 'on' : 'waiting'], t(state), t('readOnly')]
    : [COLORS.off, t('ended'), t(`ends.${state}`)];

  return (
    <div role="status" className="flex min-w-0 items-center gap-2 text-sm">
      <span className="truncate font-mono font-medium">{node}</span>
      <StatusDot className="text-sm text-foreground" color={color} label={label} />
      <span className="truncate text-muted-foreground">{detail}</span>
    </div>
  );
}

/** What the page tells in place of the edges */
function Notice({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 py-20 text-center text-sm text-muted-foreground">
      <SquareTerminal className="size-8" aria-hidden />
      {children}
    </div>
  );
}

/** The edges, by zone: a click opens a shell on one */
function NodeList({
  nodes,
  failed,
  last,
  onPick,
}: {
  /** None until they load */
  nodes?: EdgeNode[];
  failed: boolean;
  /** The edge of the last shell, or of the link followed */
  last: string | null;
  onPick: (name: string) => void;
}) {
  const t = useTranslations('Shell');
  if (failed) return <Notice>{t('loadFailed')}</Notice>;
  if (!nodes) return <IsLoading />;
  if (!nodes.length) return <Notice>{t('empty')}</Notice>;
  const zones = Map.groupBy(nodes, (n) => n.zone);

  return (
    <>
      <div className="flex flex-col gap-1">
        <p className="text-sm">{t('pick')}</p>
        <SampleNote>{t('sampleNote')}</SampleNote>
      </div>
      {[...zones].map(([zone, members]) => (
        <section key={zone} className="flex flex-col gap-3">
          <h2 className="text-xs font-medium text-muted-foreground">{zone || t('noZone')}</h2>
          <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {members.map((node) => (
              <li key={node.name}>
                <NodeCard node={node} last={node.name === last} onPick={onPick} />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </>
  );
}

/** An edge: its name, its address if it told one, and whether it is ready */
function NodeCard({
  node: { name, address, ready },
  last,
  onPick,
}: {
  node: EdgeNode;
  last: boolean;
  onPick: (name: string) => void;
}) {
  const t = useTranslations('Shell');

  return (
    // no frame: the ring of a Card is off
    <Card
      className={cn(
        'relative h-full bg-muted/50 ring-0 transition-colors hover:bg-muted',
        last && 'bg-muted',
      )}
    >
      <CardHeader>
        <CardTitle className="truncate font-mono text-sm" title={name}>
          {name}
        </CardTitle>
        {address && (
          <CardDescription className="truncate font-mono text-xs" title={address}>
            {address}
          </CardDescription>
        )}
      </CardHeader>
      <CardContent className="mt-auto flex items-center gap-2">
        <StatusDot
          color={COLORS[ready ? 'on' : 'waiting']}
          label={t(ready ? 'ready' : 'notReady')}
        />
        {last && <Badge variant="secondary">{t('last')}</Badge>}
        {/* stretched over the whole card: not in the header, a container, and
            not moved when pressed, which would both hold it */}
        <Button
          variant="ghost"
          size="icon-sm"
          className="static ml-auto cursor-pointer active:not-aria-[haspopup]:translate-none after:absolute after:inset-0 after:rounded-xl"
          aria-label={t('open', { node: name })}
          onClick={() => onPick(name)}
        >
          <SquareTerminal />
        </Button>
      </CardContent>
    </Card>
  );
}
