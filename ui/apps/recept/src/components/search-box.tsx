import { InputGroup, InputGroupAddon, InputGroupInput } from '@sentinez/ui/components/input-group';
import { cn } from '@sentinez/ui/lib/utils';
import { SearchIcon } from 'lucide-react';

/**
 * The search of the header and of the home and search pages: the shared
 * InputGroup, a form going to /search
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
      <InputGroup className={lg ? 'h-11' : 'h-9'}>
        <InputGroupAddon>
          <SearchIcon />
        </InputGroupAddon>
        <InputGroupInput
          name="q"
          type="search"
          defaultValue={defaultValue}
          placeholder="Search packages or rules"
          aria-label="Search packages or rules"
          autoComplete="off"
          className={cn('[&::-webkit-search-cancel-button]:hidden', lg && 'md:text-base')}
        />
      </InputGroup>
    </form>
  );
}
