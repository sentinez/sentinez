'use client';

import { createContext, useContext, useEffect } from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { Handle, Position, useUpdateNodeInternals, type NodeProps } from '@xyflow/react';
import { Building2, ChevronDown, Search, Waypoints } from 'lucide-react';

import { InputGroup, InputGroupAddon, InputGroupInput } from '@sentinez/ui/components/input-group';
import { cn } from '@sentinez/ui/lib/utils';
import { FlowCard, HIDDEN_HANDLE } from '@/app/d/console/components/flow/flow-card';
import { Pager } from '@/components/pager';
import { domainHref, resourceKey } from '@/lib/nav';
import { DOMAINS, TENANT_HANDLE, type DomainsNode as DomainsNodeType } from './edges-graph';
import { PolicyBadge } from './edges-nodes';

/**
 * What the card of the tenant controls: whether it lists its domains, the
 * search, the page, the focus
 */
export type DomainsControls = {
  /** Opens the card (lists its domains), or closes it */
  toggle: () => void;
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
  /** Opens the form of the route of a domain; none when the user may not set it */
  onEditRoute?: (resourceId: string) => void;
};

export const DomainsControlsContext = createContext<DomainsControls | null>(null);

function useDomainsControls(): DomainsControls {
  const controls = useContext(DomainsControlsContext);
  if (!controls) throw new Error('DomainsNode outside of DomainsControlsContext');
  return controls;
}

/**
 * The card of the tenant: its header (its name, the count of its domains)
 * opens it as a dropdown, or closes it. Closed, its edges leave by the
 * header; open, it lists its domains: a search, a page of rows (each the
 * way to its overview, its steering policy, the button of the form of its
 * route for a super admin, and the handle its edges leave by), a pager.
 * Dragged by its header.
 */
export function DomainsNode({ id, data }: NodeProps<DomainsNodeType>) {
  const t = useTranslations('Edges');
  const c = useDomainsControls();

  // xyflow measures the handles of a node when it mounts or resizes only: a
  // search or a page swaps the rows (their handles) in a card of one size
  const updateNodeInternals = useUpdateNodeInternals();
  const rowsKey = data.open ? data.rows.map((r) => r.resource.id).join() : '';
  useEffect(() => updateNodeInternals(id), [id, rowsKey, updateNodeInternals]);

  return (
    <FlowCard className="pointer-events-auto gap-0 p-0">
      {/* relative: the handle of the closed card sits at its right edge */}
      <button
        type="button"
        className="domains-drag relative flex w-full shrink-0 cursor-grab items-center gap-2.5 px-3 text-left active:cursor-grabbing"
        style={{ height: DOMAINS.header }}
        aria-expanded={data.open}
        title={data.open ? t('hideDomains') : t('showDomains')}
        onClick={c.toggle}
      >
        <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-muted">
          <Building2 className="size-4 text-muted-foreground" aria-hidden />
        </span>
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-sm font-medium">{data.tenant}</span>
          <span className="text-xs text-muted-foreground tabular-nums">
            {t('domainsCount', { count: c.total })}
          </span>
        </span>
        <ChevronDown
          className={cn(
            'ml-auto size-4 shrink-0 text-muted-foreground transition-transform',
            data.open && 'rotate-180',
          )}
          aria-hidden
        />
        {!data.open && (
          <Handle
            id={TENANT_HANDLE}
            type="source"
            position={Position.Right}
            style={HIDDEN_HANDLE}
          />
        )}
      </button>
      {data.open && <DomainsList rows={data.rows} paged={data.paged} />}
    </FlowCard>
  );
}

// The domains of the open card: the search, the rows of the page, the pager
function DomainsList({ rows, paged }: Pick<DomainsNodeType['data'], 'rows' | 'paged'>) {
  const t = useTranslations('Edges');
  const c = useDomainsControls();

  return (
    <>
      <div className="flex shrink-0 items-center border-y px-3" style={{ height: DOMAINS.search }}>
        <InputGroup className="nodrag h-8">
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
      {rows.length === 0 && (
        <p
          className="flex items-center justify-center text-xs text-muted-foreground"
          style={{ height: DOMAINS.row * 2 }}
        >
          {t('noMatch')}
        </p>
      )}
      {rows.map(({ resource, route, dim }) => (
        // relative: the handle of the row sits at its right edge, its middle
        <div
          key={resource.id}
          className={cn(
            'group relative flex cursor-pointer items-center gap-2 px-3 transition-opacity hover:bg-muted/50',
            dim && 'opacity-30',
          )}
          style={{ height: DOMAINS.row }}
          onMouseEnter={() => c.onHover(resource.id)}
          onMouseLeave={() => c.onHover(null)}
          onClick={() => c.onPin(resource.id)}
        >
          <Link
            href={domainHref(resourceKey(resource), 'tenant/overview')}
            title={`${resourceKey(resource)} · ${t('links.overview')}`}
            className="nodrag truncate text-sm font-medium underline-offset-4 hover:text-primary hover:underline"
            onClick={(e) => e.stopPropagation()}
          >
            {resource.name}
          </Link>
          {route && <PolicyBadge policy={route.policy} className="ml-auto" />}
          {c.onEditRoute && (
            <button
              type="button"
              className={cn(
                'nodrag flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:bg-muted hover:text-foreground focus-visible:opacity-100',
                !route && 'ml-auto',
              )}
              title={t('route.edit')}
              aria-label={t('route.edit')}
              onClick={(e) => {
                e.stopPropagation();
                c.onEditRoute?.(resource.id);
              }}
            >
              <Waypoints className="size-3.5" aria-hidden />
            </button>
          )}
          <Handle id={resource.id} type="source" position={Position.Right} style={HIDDEN_HANDLE} />
        </div>
      ))}
      {paged && (
        <Pager
          className="nodrag mt-auto border-t px-3"
          pageIndex={c.page}
          pageSize={c.pageSize}
          total={c.matches}
          onPageChange={c.setPage}
        />
      )}
    </>
  );
}
