import { Badge } from '@sentinez/ui/components/badge';
import { cn } from '@sentinez/ui/lib/utils';
import type { ReactNode } from 'react';

import { KINDS, type Kind } from '@/lib/summary';

/** The tones of the pills: a tinted background, its text a shade darker */
const TONES = {
  gray: '',
  indigo: 'bg-indigo-50 text-indigo-600 dark:bg-indigo-500/15 dark:text-indigo-300',
  amber: 'bg-amber-50 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300',
  rose: 'bg-rose-50 text-rose-600 dark:bg-rose-500/15 dark:text-rose-300',
  emerald: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300',
  sky: 'bg-sky-50 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300',
} as const;

type Tone = keyof typeof TONES;

/** Each kind of rule in its own tone, so a list reads at a glance */
const KIND_TONES: Record<Kind, Tone> = {
  ruleset: 'rose',
  secrule: 'indigo',
  limiter: 'amber',
  hook: 'emerald',
  function: 'sky',
};

/** What a match does: stopping the request reads as red, slowing it as amber */
export const actionTone = (a: string): Tone =>
  a === 'block' ? 'rose' : a === 'challenge' || a === 'rate limit' ? 'amber' : 'gray';

/** The shared Badge, secondary, tinted by `tone` */
export function Pill({
  tone = 'gray',
  className,
  children,
}: {
  tone?: Tone;
  className?: string;
  children: ReactNode;
}) {
  return (
    <Badge variant="secondary" className={cn(TONES[tone], className)}>
      {children}
    </Badge>
  );
}

/** A kind of rule, with its count when given */
export function KindPill({ kind, count }: { kind: Kind; count?: number }) {
  return (
    <Pill tone={KIND_TONES[kind]}>
      {count !== undefined && <span className="tabular-nums">{count}</span>}
      {count === undefined || count === 1 ? KINDS[kind].label : KINDS[kind].title}
    </Pill>
  );
}
