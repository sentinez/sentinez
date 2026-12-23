import type { ReactNode } from 'react';

/** What a page tells in place of a list or charts without anything to show */
export function EmptyBox({ children }: { children: ReactNode }) {
  return (
    <div className="flex h-52 items-center justify-center rounded-md border text-sm text-muted-foreground">
      {children}
    </div>
  );
}
