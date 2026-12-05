import { cn } from '@sentinez/ui/lib/utils';
import { useEffect, useMemo, useState, type ReactNode } from 'react';

import { PackageRow } from '@/components/package-row';
import { SearchBox } from '@/components/search-box';
import { KINDS, plural, type Kind, type PackageSummary } from '@/lib/summary';

type Rule = PackageSummary['rules'][number];

type Hit = { pkg: PackageSummary; score: number; rules: Rule[] };

type Sort = 'relevance' | 'newest' | 'name';

const SORTS: { value: Sort; label: string }[] = [
  { value: 'relevance', label: 'Relevance' },
  { value: 'newest', label: 'Newest' },
  { value: 'name', label: 'Name' },
];

/** The state of the page, read from and written to its url */
type Params = { q: string; kind: Kind | null; sort: Sort };

/** A package with its texts lowercased once, for the search */
type Indexed = {
  pkg: PackageSummary;
  path: string;
  synopsis: string;
  keywords: string[];
  rules: [Rule, string][];
};

const indexOf = (pkg: PackageSummary): Indexed => ({
  pkg,
  path: pkg.path.toLowerCase(),
  synopsis: pkg.synopsis.toLowerCase(),
  keywords: pkg.keywords.map((k) => k.toLowerCase()),
  rules: pkg.rules.map((r) => [r, `${r.name} ${r.text}`.toLowerCase()]),
});

/** Ranks a package for the words: its path first, then its doc, keywords, rules */
function rank(p: Indexed, words: string[]): Hit | null {
  let score = 0;
  const rules = new Set<Rule>();
  for (const w of words) {
    const matched = p.rules.filter(([, text]) => text.includes(w)).map(([r]) => r);
    let s = 0;
    if (p.path === w || p.path.endsWith(`/${w}`)) s += 50;
    else if (p.path.includes(w)) s += 20;
    if (p.synopsis.includes(w)) s += 8;
    if (p.keywords.some((k) => k.includes(w))) s += 6;
    if (matched.length) s += 4;
    if (!s) return null; // every word must match somewhere
    score += s;
    matched.forEach((m) => rules.add(m));
  }
  return { pkg: p.pkg, score, rules: [...rules].slice(0, 6) };
}

const COMPARE: Record<Sort, (a: Hit, b: Hit) => number> = {
  relevance: (a, b) => b.score - a.score || a.pkg.path.localeCompare(b.pkg.path),
  newest: (a, b) => b.pkg.updated.localeCompare(a.pkg.updated),
  name: (a, b) => a.pkg.path.localeCompare(b.pkg.path),
};

function readParams(): Params {
  const url = new URLSearchParams(location.search);
  const kind = url.get('kind');
  const sort = url.get('sort');
  return {
    q: url.get('q') ?? '',
    kind: kind && kind in KINDS ? (kind as Kind) : null,
    sort: SORTS.some((s) => s.value === sort) ? (sort as Sort) : 'relevance',
  };
}

function writeParams({ q, kind, sort }: Params) {
  const url = new URLSearchParams();
  if (q) url.set('q', q);
  if (kind) url.set('kind', kind);
  if (sort !== 'relevance') url.set('sort', sort);
  const search = url.toString();
  history.replaceState(null, '', search ? `?${search}` : location.pathname);
}

/** A rounded filter button, filled when on */
function Chip({
  on,
  onClick,
  children,
}: {
  on: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        'h-8 rounded-full border px-3.5 text-sm whitespace-nowrap transition-colors',
        on
          ? 'border-foreground bg-foreground text-background'
          : 'text-muted-foreground hover:border-foreground/30 hover:text-foreground',
      )}
    >
      {children}
    </button>
  );
}

/** The results of /search?q=…&kind=…&sort=…, filtered in the browser */
export function PackageSearch({ packages }: { packages: PackageSummary[] }) {
  // read after hydration: the page is static, the query only lives in the url
  const [params, setParams] = useState<Params | null>(null);
  useEffect(() => setParams(readParams()), []);
  const indexed = useMemo(() => packages.map(indexOf), [packages]);

  // the kinds some package has, in the order of KINDS
  const kinds = useMemo(
    () =>
      (Object.keys(KINDS) as Kind[]).filter((k) =>
        packages.some((p) => p.kinds.some((pk) => pk.kind === k)),
      ),
    [packages],
  );

  const hits = useMemo<Hit[]>(() => {
    if (!params) return [];
    const words = params.q.toLowerCase().split(/\s+/).filter(Boolean);
    const all = words.length
      ? indexed.map((p) => rank(p, words)).filter((h): h is Hit => !!h)
      : packages.map((pkg) => ({ pkg, score: 0, rules: [] }));
    return all
      .filter((h) => !params.kind || h.pkg.kinds.some((k) => k.kind === params.kind))
      .sort(COMPARE[params.sort]);
  }, [packages, indexed, params]);

  if (!params) return null;

  const update = (next: Partial<Params>) => {
    const p = { ...params, ...next };
    setParams(p);
    writeParams(p);
  };

  return (
    <div className="flex flex-col gap-6">
      <SearchBox key={params.q} defaultValue={params.q} size="lg" />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap gap-2" role="group" aria-label="Kind of rule">
          <Chip on={!params.kind} onClick={() => update({ kind: null })}>
            All
          </Chip>
          {kinds.map((k) => (
            <Chip
              key={k}
              on={params.kind === k}
              onClick={() => update({ kind: params.kind === k ? null : k })}
            >
              {KINDS[k].title}
            </Chip>
          ))}
        </div>
        <div className="flex items-center gap-1 text-sm" role="group" aria-label="Sort">
          {SORTS.map((s) => (
            <button
              key={s.value}
              type="button"
              aria-pressed={params.sort === s.value}
              onClick={() => update({ sort: s.value })}
              className={cn(
                'rounded-full px-3 py-1 transition-colors',
                params.sort === s.value
                  ? 'bg-muted font-medium text-foreground'
                  : 'text-muted-foreground hover:text-foreground',
              )}
            >
              {s.label}
            </button>
          ))}
        </div>
      </div>
      <p className="text-sm text-muted-foreground">
        {plural(hits.length, 'package')}
        {params.q && (
          <>
            {' '}
            for <span className="font-medium text-foreground">“{params.q}”</span>
          </>
        )}
        {params.kind && <> with {KINDS[params.kind].title.toLowerCase()}</>}
      </p>
      {hits.length ? (
        <ul className="-mt-6 divide-y">
          {hits.map(({ pkg, rules }) => (
            <PackageRow key={pkg.path} pkg={pkg} rules={rules} />
          ))}
        </ul>
      ) : (
        <div className="rounded-2xl border border-dashed p-12 text-center text-sm text-muted-foreground">
          No package matches. Try a shorter word, or{' '}
          <a href="/search" className="font-medium text-foreground underline underline-offset-4">
            list every package
          </a>
          .
        </div>
      )}
    </div>
  );
}
