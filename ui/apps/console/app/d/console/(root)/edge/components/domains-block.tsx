'use client';

import { createContext, useContext, useEffect } from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { Handle, Position, useUpdateNodeInternals, type NodeProps } from '@xyflow/react';
import { Globe, Search } from 'lucide-react';

import { InputGroup, InputGroupAddon, InputGroupInput } from '@sentinez/ui/components/input-group';
import { cn } from '@sentinez/ui/lib/utils';
import { FlowCard, HIDDEN_HANDLE } from '@/app/d/console/components/flow/flow-card';
import { Pager } from '@/components/pager';
import { domainHref } from '@/lib/nav';
import { DOMAINS, type DomainsNode as DomainsNodeType } from './edges-graph';
import { PolicyBadge } from './edges-nodes';

/** What the block of the domains controls: the search, the page, the focus */
export type DomainsControls = {
  query: string;
  setQuery: (query: string) => void;
  /** 0-based */
  page: number;
  setPage: (page: number) => void;
  pageSize: number;
  /** The domains the search matches */
  matches: number;
  /** All the domains */
  total: number;
  /** A row hovered (its domain), or none */
  onHover: (resourceId: string | null) => void;
  /** A row clicked: pins its domain, or unpins it */
  onPin: (resourceId: string) => void;
};

export const DomainsControlsContext = createContext<DomainsControls | null>(null);

function useDomainsControls(): DomainsControls {
  const controls = useContext(DomainsControlsContext);
  if (!controls) throw new Error('DomainsNode outside of DomainsControlsContext');
  return controls;
}

/**
 * The domains of the tenant in one block: a search, a page of rows (each
 * the way to its overview, its steering policy, and the handle its edges
 * leave by), a pager. Dragged by its header.
 */
export function DomainsNode({ id, data }: NodeProps<DomainsNodeType>) {
  const t = useTranslations('Edges');
  const c = useDomainsControls();

  // xyflow measures the handles of a node when it mounts or resizes only: a
  // search or a page swaps the rows (their handles) in a block of one size
  const updateNodeInternals = useUpdateNodeInternals();
  const rowsKey = data.rows.map((r) => r.resource.id).join();
  useEffect(() => updateNodeInternals(id), [id, rowsKey, updateNodeInternals]);

  return (
    <FlowCard className="pointer-events-auto gap-0 p-0">
      <div
        className="domains-drag flex cursor-grab flex-col justify-center gap-2 border-b px-3 active:cursor-grabbing"
        style={{ height: DOMAINS.header }}
      >
        <div className="flex items-center gap-2 text-sm font-medium">
          <Globe className="size-4 text-muted-foreground" aria-hidden />
          {t('domains')}
          <span className="ml-auto text-xs font-normal text-muted-foreground tabular-nums">
            {c.total}
          </span>
        </div>
        <InputGroup className="nodrag">
          <InputGroupAddon>
            <Search aria-hidden />
          </InputGroupAddon>
          <InputGroupInput
            value={c.query}
            onChange={(e) => c.setQuery(e.target.value)}
            placeholder={t('search')}
            aria-label={t('search')}
          />
        </InputGroup>
      </div>
      {data.rows.length === 0 && (
        <p
          className="flex items-center justify-center text-xs text-muted-foreground"
          style={{ height: DOMAINS.row * 2 }}
        >
          {t('noMatch')}
        </p>
      )}
      {data.rows.map(({ resource, route, dim }) => (
        // relative: the handle of the row sits at its right edge, its middle
        <div
          key={resource.id}
          className={cn(
            'relative flex cursor-pointer items-center gap-2 px-3 transition-opacity hover:bg-muted/50',
            dim && 'opacity-30',
          )}
          style={{ height: DOMAINS.row }}
          onMouseEnter={() => c.onHover(resource.id)}
          onMouseLeave={() => c.onHover(null)}
          onClick={() => c.onPin(resource.id)}
        >
          <Link
            href={domainHref(resource.domain, 'tenant/overview')}
            title={`${resource.domain} · ${t('links.overview')}`}
            className="nodrag truncate text-sm font-medium underline-offset-4 hover:text-primary hover:underline"
            onClick={(e) => e.stopPropagation()}
          >
            {resource.name}
          </Link>
          {route && <PolicyBadge policy={route.policy} className="ml-auto" />}
          <Handle id={resource.id} type="source" position={Position.Right} style={HIDDEN_HANDLE} />
        </div>
      ))}
      {data.paged && (
        <Pager
          className="nodrag mt-auto border-t px-3"
          pageIndex={c.page}
          pageSize={c.pageSize}
          total={c.matches}
          onPageChange={c.setPage}
        />
      )}
    </FlowCard>
  );
}
