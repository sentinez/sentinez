import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';
import { cn } from '@sentinez/ui/lib/utils';

/**
 * The Sentinéz mark in the brand color (lighter in dark mode), its bars
 * alone so they line up with the text; a decoration: the text says the name
 */
export function LogoMark({ className }: { className?: string }) {
  return <SentinezLogo full fill="currentColor" label="" className={cn('text-brand', className)} />;
}

/** The mark, SENTINÉZ in Phudu, and the app name */
export function Logo() {
  return (
    <span className="flex items-center gap-1.5">
      <LogoMark className="size-5" />
      <span className="font-brand text-xl font-bold text-brand">SENTINÉZ</span>
      <span className="ml-1 border-l pl-2.5 text-sm font-medium text-muted-foreground">recept</span>
    </span>
  );
}
