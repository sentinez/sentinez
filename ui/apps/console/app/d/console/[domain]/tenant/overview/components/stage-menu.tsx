'use client';

import { Fragment } from 'react';
import { useTranslations } from 'next-intl';

import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuLabel,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '@sentinez/ui/components/context-menu';
import { useDomain } from '@/hooks/use-domain';
import { Link } from '@/lib/navigation';
import type { Stage } from './flow-status';

/** An action of a menu besides the links of the stages: its label and handler */
export type MenuAction = { label: string; onSelect: () => void };

/**
 * The right-click menu of a card: its actions, then the links of its
 * stages (their settings, their event logs), under the name of each stage
 * when there are several. A card with nothing to offer has no menu.
 */
export function StageMenu({
  stages,
  actions = [],
  children,
}: {
  stages: Stage[];
  actions?: MenuAction[];
  children: React.ReactNode;
}) {
  const t = useTranslations('TenantOverview');
  const domain = useDomain();
  const linked = stages.filter((s) => s.links.length > 0);
  if (actions.length === 0 && linked.length === 0) return children;

  return (
    <ContextMenu>
      {/* block: the card fills the node, the trigger is a span */}
      <ContextMenuTrigger className="block size-full">{children}</ContextMenuTrigger>
      <ContextMenuContent className="min-w-44">
        {actions.map((a) => (
          <ContextMenuItem key={a.label} onSelect={a.onSelect}>
            {a.label}
          </ContextMenuItem>
        ))}
        {linked.map((stage, i) => (
          <Fragment key={stage.id}>
            {(i > 0 || actions.length > 0) && <ContextMenuSeparator />}
            {(linked.length > 1 || actions.length > 0) && (
              <ContextMenuLabel>{t(`stages.${stage.id}.name`)}</ContextMenuLabel>
            )}
            {stage.links.map((l) => (
              <ContextMenuItem key={l.key} asChild>
                <Link href={`/d/console/${domain}/${l.path}`}>{t(`links.${l.key}`)}</Link>
              </ContextMenuItem>
            ))}
          </Fragment>
        ))}
      </ContextMenuContent>
    </ContextMenu>
  );
}
