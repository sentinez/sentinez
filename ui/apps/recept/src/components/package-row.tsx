import { ClockIcon, FileCodeIcon, LayersIcon, TagIcon, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

import { KindPill, Pill } from '@/components/pill';
import { formatDate, plural, type PackageSummary } from '@/lib/summary';

/**
 * An icon and a text of the stats line; the icon is a component, not an
 * element, so that the Astro pages can pass it too
 */
export function Stat({ icon: Icon, children }: { icon: LucideIcon; children: ReactNode }) {
  return (
    <span className="flex items-center gap-1.5">
      <Icon className="size-4 shrink-0" />
      {children}
    </span>
  );
}

/**
 * A package of a list: its path, its synopsis, its kinds of rules and its
 * stats; the whole row links to it. `rules` lists the rules a search matched.
 */
export function PackageRow({
  pkg,
  rules = [],
}: {
  pkg: PackageSummary;
  rules?: PackageSummary['rules'];
}) {
  const slash = pkg.path.lastIndexOf('/');
  return (
    <li className="group relative flex flex-col gap-2.5 py-6">
      <h3 className="text-xl font-medium tracking-tight break-all sm:text-2xl">
        <a href={`/pkg/${pkg.path}`} className="after:absolute after:inset-0 group-hover:underline">
          <span className="text-muted-foreground">{pkg.path.slice(0, slash + 1)}</span>
          {pkg.path.slice(slash + 1)}
        </a>
      </h3>
      <p className="max-w-2xl text-[15px] leading-6 text-foreground/80">{pkg.synopsis}</p>
      <div className="flex flex-wrap gap-1.5">
        {pkg.kinds.map(({ kind, count }) => (
          <KindPill key={kind} kind={kind} count={count} />
        ))}
        {pkg.keywords.map((k) => (
          <Pill key={k}>{k}</Pill>
        ))}
      </div>
      {rules.length > 0 && (
        // above the row link, so each rule is its own link
        <div className="relative z-10 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
          <span className="text-muted-foreground">Matched</span>
          {rules.map((r) => (
            <a
              key={r.id}
              href={`/pkg/${pkg.path}#${r.id}`}
              className="underline-offset-4 hover:underline"
            >
              {r.name}
            </a>
          ))}
        </div>
      )}
      <p className="flex flex-wrap items-center gap-x-5 gap-y-1 text-sm text-muted-foreground">
        <Stat icon={LayersIcon}>{plural(pkg.rules.length, 'rule')}</Stat>
        <Stat icon={FileCodeIcon}>{plural(pkg.files.length, 'file')}</Stat>
        {pkg.version && (
          <Stat icon={TagIcon}>
            <span className="font-mono">{pkg.version}</span>
          </Stat>
        )}
        <Stat icon={ClockIcon}>Updated {formatDate(pkg.updated)}</Stat>
      </p>
    </li>
  );
}
