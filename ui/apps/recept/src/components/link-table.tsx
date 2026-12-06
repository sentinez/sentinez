import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';

type LinkRow = { href: string; name: string; detail?: string; extra?: string };

/** A table of links (files, packages): a mono name, a detail, a right column; the whole row links */
export function LinkTable({ rows, head }: { rows: LinkRow[]; head: [string, string, string?] }) {
  return (
    <div className="overflow-hidden rounded-xl border">
      <Table>
        <TableHeader className="bg-muted/40">
          <TableRow className="hover:bg-transparent">
            <TableHead className="w-1/3 px-4 text-muted-foreground">{head[0]}</TableHead>
            <TableHead className="px-4 text-muted-foreground">{head[1]}</TableHead>
            {head[2] && (
              <TableHead className="px-4 text-right text-muted-foreground">{head[2]}</TableHead>
            )}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((r) => (
            // relative: the link of the name covers the row
            <TableRow key={r.href} className="relative">
              <TableCell className="px-4 py-3">
                <a href={r.href} className="font-mono font-medium after:absolute after:inset-0">
                  {r.name}
                </a>
              </TableCell>
              <TableCell className="px-4 py-3 whitespace-normal text-muted-foreground">
                {r.detail}
              </TableCell>
              {head[2] && (
                <TableCell className="px-4 py-3 text-right text-muted-foreground tabular-nums">
                  {r.extra}
                </TableCell>
              )}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
