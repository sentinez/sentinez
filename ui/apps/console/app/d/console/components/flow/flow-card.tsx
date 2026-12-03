import { Handle, type Position } from '@xyflow/react';

import { cn } from '@sentinez/ui/lib/utils';

/** A handle of a card: its id, whether edges leave or enter by it, its side */
export type FlowHandle = { id: string; type: 'source' | 'target'; position: Position };

/** The style of a hidden handle: its edges are drawn, not drawn by hand */
export const HIDDEN_HANDLE = { opacity: 0 };

/** The handles of a card, hidden: its edges are drawn, not drawn by hand */
export function HiddenHandles({ handles }: { handles: readonly FlowHandle[] }) {
  return handles.map((h) => <Handle key={h.id} {...h} style={HIDDEN_HANDLE} />);
}

/**
 * A card of a diagram; faint for what cannot be set from the console
 * (dashed, muted), dim for what is out of focus
 */
export function FlowCard({
  faint,
  dim,
  className,
  children,
}: {
  faint?: boolean;
  dim?: boolean;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div
      className={cn(
        'flex size-full flex-col gap-1.5 overflow-hidden rounded-lg border bg-card p-3 text-card-foreground shadow-xs transition-opacity',
        faint && 'border-dashed bg-muted/40',
        dim ? 'opacity-30' : faint && 'opacity-60',
        className,
      )}
    >
      {children}
    </div>
  );
}
