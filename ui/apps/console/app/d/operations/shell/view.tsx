'use client';

import { useState } from 'react';
import { Plug, Unplug } from 'lucide-react';
import { useTranslations } from 'next-intl';

import type { EdgeNode } from '@sentinez/proto/sentinez/apps/platform/v1/platform';
import { Badge } from '@sentinez/ui/components/badge';
import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from '@sentinez/ui/components/select';
import { EmptyBox } from '@/components/empty-box';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { useApi } from '@/hooks/use-api';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { listEdgeNodes } from '@/lib/api/edges';
import type { ShellEnd } from '@/lib/edge-shell';
import { useRouter, useSearchParams } from '@/lib/navigation';
import { ShellTerminal } from './components/shell-terminal';

/** The last shell opened: its terminal stays once it ended */
type Shell = {
  id: number;
  node: string;
  close: AbortController;
  state: 'connecting' | 'connected' | ShellEnd;
};

const isOpen = (shell: Shell | null) =>
  shell?.state === 'connecting' || shell?.state === 'connected';

/** A shell on an edge, which it only reads; super admin only */
export default function View() {
  const t = useTranslations('Shell');
  const superAdmin = useSuperAdmin();
  const { data, isLoading, error, refresh } = useApi(listEdgeNodes, superAdmin ? {} : null);
  const nodes = data?.nodes ?? [];

  const router = useRouter();
  const asked = useSearchParams().get('node');
  const node = nodes.find((n) => n.name === asked) ?? nodes[0];

  const [shell, setShell] = useState<Shell | null>(null);
  const open = isOpen(shell);
  // of the shell id only: another one may have been opened since
  const setState = (id: number, state: Shell['state']) =>
    setShell((was) => (was?.id === id ? { ...was, state } : was));

  const connect = (name: string) =>
    setShell((was) => ({
      id: (was?.id ?? 0) + 1,
      node: name,
      close: new AbortController(),
      state: 'connecting',
    }));
  const disconnect = () => {
    if (!shell) return;
    shell.close.abort();
    setState(shell.id, 'closed');
  };

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        {superAdmin && (
          <>
            <RefreshButton onRefresh={() => void refresh()} loading={isLoading} />
            <NodeSelect
              nodes={nodes}
              value={open ? shell?.node : node?.name}
              disabled={open}
              onChange={(name) =>
                router.replace(`?node=${encodeURIComponent(name)}`, { scroll: false })
              }
            />
            {open ? (
              <Button variant="outline" onClick={disconnect}>
                <Unplug /> {t('disconnect')}
              </Button>
            ) : (
              <Button disabled={!node} onClick={() => node && connect(node.name)}>
                <Plug /> {t(shell ? 'reconnect' : 'connect')}
              </Button>
            )}
          </>
        )}
      </PageLayoutHeader>
      <PageLayoutContent size="full">
        {shell ? (
          <section className="flex h-[calc(100dvh-var(--console-bar-height)-var(--console-page-header-height)-2rem)] min-h-80 flex-col gap-2">
            <ShellStatus shell={shell} />
            <div className="min-h-0 flex-1 rounded-md border p-2">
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
          <EmptyBox>{t('superAdminOnly')}</EmptyBox>
        ) : error ? (
          <EmptyBox>{t('loadFailed')}</EmptyBox>
        ) : !data ? (
          <IsLoading />
        ) : (
          <EmptyBox>{t(node ? 'hint' : 'empty')}</EmptyBox>
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}

function ShellStatus({ shell: { node, state } }: { shell: Shell }) {
  const t = useTranslations('Shell');
  const open = state === 'connecting' || state === 'connected';

  return (
    <div role="status" className="flex min-w-0 items-center gap-2 text-sm">
      <Badge variant={state === 'connected' ? 'default' : 'secondary'}>
        {open ? t(state) : t('ended')}
      </Badge>
      <span className="truncate font-mono">{node}</span>
      <span className="truncate text-muted-foreground">
        {open ? t('readOnly') : t(`ends.${state}`)}
      </span>
    </div>
  );
}

/** The edges, by zone */
function NodeSelect({
  nodes,
  value,
  disabled,
  onChange,
}: {
  nodes: EdgeNode[];
  value?: string;
  disabled: boolean;
  onChange: (name: string) => void;
}) {
  const t = useTranslations('Shell');
  const zones = Map.groupBy(nodes, (n) => n.zone);

  return (
    <Select value={value ?? ''} disabled={disabled || !nodes.length} onValueChange={onChange}>
      <SelectTrigger className="w-56" aria-label={t('edge')}>
        <SelectValue placeholder={t('edge')} />
      </SelectTrigger>
      <SelectContent>
        {[...zones].map(([zone, members]) => (
          <SelectGroup key={zone}>
            <SelectLabel>{zone || t('noZone')}</SelectLabel>
            {members.map((n) => (
              <SelectItem key={n.name} value={n.name}>
                {n.ready ? n.name : t('notReady', { node: n.name })}
              </SelectItem>
            ))}
          </SelectGroup>
        ))}
      </SelectContent>
    </Select>
  );
}
