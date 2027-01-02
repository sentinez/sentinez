import type { ReactNode } from 'react';
import { Info } from 'lucide-react';

import { USE_SAMPLE } from '@/lib/api/fallback';

/** Tells, in sample mode only, what of the page may be sample data */
export function SampleNote({ children }: { children: ReactNode }) {
  if (!USE_SAMPLE) return null;
  return (
    <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
      <Info className="size-3.5 shrink-0" aria-hidden />
      {children}
    </p>
  );
}
