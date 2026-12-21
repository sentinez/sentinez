'use client';

import type { ReactNode } from 'react';
import { X } from 'lucide-react';

import { Badge } from '@sentinez/ui/components/badge';
import { cn } from '@sentinez/ui/lib/utils';

interface Props {
  children: ReactNode;
  /** The label of the remove button */
  removeLabel: string;
  onRemove: () => void;
  className?: string;
  title?: string;
}

/** A badge of a filter, its text truncated, with a button removing it */
export function RemovableBadge({ children, removeLabel, onRemove, className, title }: Props) {
  return (
    <Badge
      variant="secondary"
      className={cn('h-6 max-w-full gap-1 pr-1 pl-2.5 font-normal tabular-nums', className)}
      title={title}
    >
      <span className="truncate">{children}</span>
      <button
        type="button"
        aria-label={removeLabel}
        className="flex size-4 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors outline-none hover:bg-foreground/10 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50"
        onClick={onRemove}
      >
        <X className="size-3" />
      </button>
    </Badge>
  );
}
