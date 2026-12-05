import { cn } from '@sentinez/ui/lib/utils';
import { SearchIcon } from 'lucide-react';

/**
 * The search of the header and of the home and search pages: a rounded
 * field, a form going to /search
 */
export function SearchBox({
  defaultValue,
  size = 'default',
  className,
}: {
  defaultValue?: string;
  size?: 'default' | 'lg';
  className?: string;
}) {
  const lg = size === 'lg';
  return (
    <form action="/search" method="get" role="search" className={cn('w-full', className)}>
      <label
        className={cn(
          'flex w-full items-center gap-2.5 rounded-full border bg-background px-4 transition-colors',
          'focus-within:border-foreground/40 focus-within:ring-4 focus-within:ring-ring',
          lg ? 'h-12 shadow-xs' : 'h-9 border-transparent bg-muted focus-within:bg-background',
        )}
      >
        <SearchIcon className={cn('shrink-0 text-muted-foreground', lg ? 'size-5' : 'size-4')} />
        <input
          name="q"
          type="search"
          defaultValue={defaultValue}
          placeholder="Search packages or rules"
          aria-label="Search packages or rules"
          autoComplete="off"
          className={cn(
            'min-w-0 flex-1 bg-transparent outline-none placeholder:text-muted-foreground',
            '[&::-webkit-search-cancel-button]:hidden',
            lg ? 'text-base' : 'text-sm',
          )}
        />
      </label>
    </form>
  );
}
