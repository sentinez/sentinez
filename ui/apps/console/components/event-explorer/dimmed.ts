import { cn } from '@sentinez/ui/lib/utils';

// The classes of a block refetching: its last data stays, inert, and dimmed
// once the refetch is slow: a quick one would make it blink
export const dimmed = (loading: boolean) =>
  cn('transition-opacity duration-200', loading && 'pointer-events-none opacity-50 delay-300');
