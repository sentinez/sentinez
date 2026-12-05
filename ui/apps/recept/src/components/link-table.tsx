type LinkRow = { href: string; name: string; detail?: string; extra?: string };

/** A table of links (files, packages): a mono name, a detail, a right column; the whole row links */
export function LinkTable({ rows, head }: { rows: LinkRow[]; head: [string, string, string?] }) {
  return (
    <div className="overflow-hidden rounded-xl border">
      <table className="w-full text-left text-sm">
        <thead className="text-xs text-muted-foreground">
          <tr className="border-b bg-muted/40">
            <th className="w-1/3 px-4 py-2.5 font-medium">{head[0]}</th>
            <th className="px-4 py-2.5 font-medium">{head[1]}</th>
            {head[2] && <th className="px-4 py-2.5 text-right font-medium">{head[2]}</th>}
          </tr>
        </thead>
        <tbody className="divide-y">
          {rows.map((r) => (
            <tr key={r.href} className="relative transition-colors hover:bg-muted/40">
              <td className="px-4 py-3">
                <a href={r.href} className="font-mono font-medium after:absolute after:inset-0">
                  {r.name}
                </a>
              </td>
              <td className="px-4 py-3 text-muted-foreground">{r.detail}</td>
              {head[2] && (
                <td className="px-4 py-3 text-right text-muted-foreground tabular-nums">
                  {r.extra}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
