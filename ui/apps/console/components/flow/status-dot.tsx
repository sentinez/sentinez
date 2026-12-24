import { cn } from '@sentinez/ui/lib/utils';

/** A state as a colored dot and a word; color a CSS color (a theme variable) */
export function StatusDot({
  color,
  label,
  className,
}: {
  color: string;
  label: string;
  className?: string;
}) {
  return (
    <span
      className={cn(
        'flex shrink-0 items-center gap-1 text-[11px] text-muted-foreground',
        className,
      )}
    >
      <span className="size-2 rounded-full" style={{ backgroundColor: color }} aria-hidden />
      {label}
    </span>
  );
}
