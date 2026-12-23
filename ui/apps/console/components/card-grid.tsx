import type { ComponentProps, ReactNode } from 'react';

import { cn } from '@sentinez/ui/lib/utils';

/** The cards of a list side by side, sharing their borders */
export function CardGrid({ children, busy }: { children: ReactNode; busy?: boolean }) {
  return (
    <div className="@container" aria-busy={busy}>
      <div className="grid overflow-hidden rounded-md border @2xl:grid-cols-2 @5xl:grid-cols-3">
        {children}
      </div>
    </div>
  );
}

/**
 * A card of a CardGrid. It draws its right and bottom lines, pulled over the
 * ones of the grid. `interactive`: a CARD_LINK_CLASS link covers it.
 */
export function CardCell({
  interactive,
  className,
  ...props
}: ComponentProps<'div'> & { interactive?: boolean }) {
  return (
    <div
      {...props}
      className={cn(
        '-mr-px -mb-px flex min-h-52 min-w-0 flex-col gap-3 border-r border-b p-6',
        interactive &&
          'relative transition-colors hover:bg-muted/40 has-[a:focus-visible]:bg-muted/40',
        className,
      )}
    />
  );
}

/** The link of an interactive CardCell, stretched over the whole card */
export const CARD_LINK_CLASS = 'outline-none after:absolute after:inset-0 focus-visible:underline';

/** The icon button in the corner of an interactive CardCell, above its link */
export const CARD_ACTION_CLASS = 'relative -mt-1 -mr-2 size-8 shrink-0 text-muted-foreground';
