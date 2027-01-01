'use client';

import { useState, type ReactNode } from 'react';
import { Info, Plug, SquareTerminal, Unplug } from 'lucide-react';
import { useTranslations } from 'next-intl';

import type { EdgeNode } from '@sentinez/proto/sentinez/apps/platform/v1/platform';
import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import { cn } from '@sentinez/ui/lib/utils';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { useApi } from '@/hooks/use-api';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { listEdgeNodes } from '@/lib/api/edges';
import { USE_SAMPLE } from '@/lib/api/fallback';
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
  // of the shell id only: another one may have been opened since
  const setState = (id: number, state: Shell['state']) =>
    setShell((was) => (was?.id === id ? { ...was, state } : was));

  const connect = (node: string) => {
    router.replace(`?node=${encodeURIComponent(node)}`, { scroll: false });
    setShell({ id: Date.now(), node, close: new AbortController(), state: 'connecting' });
  };
  const disconnect = () => {
    if (!shell) return;
    shell.close.abort();
    setState(shell.id, 'closed');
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
      <PageLayoutContent size={shell ? 'full' : 'md'}>
        {shell ? (
          <section className="flex h-[calc(100dvh-var(--console-bar-height)-var(--console-page-header-height)-2rem)] min-h-80 flex-col gap-3">
            <ShellStatus shell={shell} />
            <div className="min-h-0 flex-1">
              <ShellTerminal
                key={shell.id}
                node={shell.node}
                signal={shell.close.signal}
                label={t('terminal', { node: shell.node })}
                onReady={() => setState(shell.id, 'connected')}
                onEnd={(why) => setState(shell.id, why)}
              />
            </div>
          </section>
        ) : !superAdmin ? (
          <Notice>{t('superAdminOnly')}</Notice>
        ) : error ? (
          <Notice>{t('loadFailed')}</Notice>
        ) : !data ? (
          <IsLoading />
        ) : data.nodes.length === 0 ? (
          <Notice>{t('empty')}</Notice>
        ) : (
          <NodeList nodes={data.nodes} last={asked} onPick={connect} />
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}

const isOpen = (state: Shell['state']) => state === 'connecting' || state === 'connected';

function Dot({ className }: { className: string }) {
  return <span aria-hidden className={cn('size-2 shrink-0 rounded-full', className)} />;
}

function ShellStatus({ shell: { node, state } }: { shell: Shell }) {
  const t = useTranslations('Shell');

  return (
    <div role="status" className="flex min-w-0 items-center gap-2 text-sm">
      <Dot
        className={
          state === 'connected'
            ? 'bg-emerald-500'
            : state === 'connecting'
              ? 'animate-pulse bg-amber-500'
              : 'bg-muted-foreground'
        }
      />
      <span className="truncate font-mono font-medium">{node}</span>
      <span className="shrink-0">{isOpen(state) ? t(state) : t('ended')}</span>
      <span className="truncate text-muted-foreground">
        {isOpen(state) ? t('readOnly') : t(`ends.${state}`)}
      </span>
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
  last,
  onPick,
}: {
  nodes: EdgeNode[];
  /** The edge of the last shell, or of the link followed */
  last: string | null;
  onPick: (name: string) => void;
}) {
  const t = useTranslations('Shell');
  const zones = Map.groupBy(nodes, (n) => n.zone);

  return (
    <>
      <div className="flex flex-col gap-1">
        <p className="text-sm">{t('pick')}</p>
        {USE_SAMPLE && (
          <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Info className="size-3.5 shrink-0" aria-hidden />
            {t('sampleNote')}
          </p>
        )}
      </div>
      {[...zones].map(([zone, members]) => (
        <section key={zone} className="flex flex-col gap-1">
          <h2 className="px-3 text-xs font-medium text-muted-foreground">{zone || t('noZone')}</h2>
          <ul>
            {members.map(({ name, ready }) => (
              <li key={name}>
                <button
                  type="button"
                  aria-current={name === last || undefined}
                  className="group flex w-full cursor-pointer items-center gap-3 rounded-md px-3 py-2.5 text-left text-sm outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring aria-[current]:bg-accent/50"
                  onClick={() => onPick(name)}
                >
                  <Dot className={ready ? 'bg-emerald-500' : 'bg-amber-500'} />
                  <span className="min-w-0 flex-1 truncate font-mono">{name}</span>
                  <span className="shrink-0 text-xs text-muted-foreground">
                    {t(ready ? 'ready' : 'notReady')}
                  </span>
                  <SquareTerminal
                    aria-hidden
                    className="size-4 shrink-0 text-muted-foreground group-hover:text-foreground"
                  />
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </>
  );
}
