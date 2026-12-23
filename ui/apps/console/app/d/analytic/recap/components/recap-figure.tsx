import type { ReactNode } from 'react';

/** A chart or a list of a recap, under its name */
export function RecapFigure({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <h3 className="mb-2 text-sm font-medium">{title}</h3>
      {children}
    </div>
  );
}
