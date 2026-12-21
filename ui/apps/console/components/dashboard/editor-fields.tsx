'use client';

import { useId, type ReactNode } from 'react';
import {
  ChartAreaIcon,
  ChartBarDecreasingIcon,
  ChartColumnIcon,
  ChartLineIcon,
  ChartPieIcon,
  CirclePercentIcon,
  HashIcon,
  PlusIcon,
  TableIcon,
  Trash2Icon,
  type LucideIcon,
} from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@sentinez/ui/components/select';
import { cn } from '@sentinez/ui/lib/utils';
import type { ChartMetric, ChartType } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { filterParam, parseFilter, type FieldFilter } from '@/components/event-explorer/types';
import { MAX_FILTERS, TYPES, isAdditive, typesOf } from './chart-model';

type Option<V> = { value: V; label: string };

// FilterDraft a row of the filters; kept while its value is empty
type FilterDraft = FieldFilter & { id: number };

export const draftsOf = (filters: string[]): FilterDraft[] =>
  filters.map((f, id) => ({ id, ...parseFilter(f) }));

export const filtersOf = (drafts: FilterDraft[]) =>
  drafts
    .map((d) => ({ field: d.field, op: d.op, value: d.value.trim() }))
    .filter((f) => f.value)
    .map(filterParam);

const TYPE_ICONS: Record<(typeof TYPES)[number]['key'], LucideIcon> = {
  line: ChartLineIcon,
  area: ChartAreaIcon,
  percent: CirclePercentIcon,
  bar: ChartColumnIcon,
  hbar: ChartBarDecreasingIcon,
  pie: ChartPieIcon,
  table: TableIcon,
  stat: HashIcon,
};

function Hint({ id, children }: { id: string; children: ReactNode }) {
  return (
    <p id={id} className="text-xs text-muted-foreground">
      {children}
    </p>
  );
}

/** A labeled field and, under it, its hint */
export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: (ids: { id: string; hintId?: string }) => ReactNode;
}) {
  const id = useId();
  const hintId = `${id}-hint`;
  return (
    <div className="grid min-w-0 content-start gap-2">
      <Label htmlFor={id}>{label}</Label>
      {children({ id, hintId: hint ? hintId : undefined })}
      {hint && <Hint id={hintId}>{hint}</Hint>}
    </div>
  );
}

export function TextField({
  label,
  hint,
  value,
  placeholder,
  onChange,
}: {
  label: string;
  hint?: string;
  value: string;
  placeholder: string;
  onChange: (value: string) => void;
}) {
  return (
    <Field label={label} hint={hint}>
      {({ id, hintId }) => (
        <Input
          id={id}
          value={value}
          maxLength={120}
          placeholder={placeholder}
          aria-describedby={hintId}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
    </Field>
  );
}

export function SelectField<V extends string | number>({
  label,
  hint,
  value,
  options,
  onChange,
}: {
  label: string;
  hint?: string;
  value: V;
  options: readonly Option<V>[];
  onChange: (value: V) => void;
}) {
  return (
    <Field label={label} hint={hint}>
      {({ id, hintId }) => (
        <Select
          value={String(value)}
          onValueChange={(v) => {
            const option = options.find((o) => String(o.value) === v);
            if (option) onChange(option.value);
          }}
        >
          <SelectTrigger id={id} className="w-full" aria-describedby={hintId}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper" align="start">
            {options.map((o) => (
              <SelectItem key={o.value} value={String(o.value)}>
                {o.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </Field>
  );
}

/** The types of chart side by side; those that can not draw the metric off */
export function TypeField({
  value,
  metric,
  onChange,
}: {
  value: ChartType;
  metric: ChartMetric;
  onChange: (type: ChartType) => void;
}) {
  const t = useTranslations('Dashboard');
  const id = useId();
  const hintId = `${id}-hint`;
  const drawable = typesOf(metric);
  const picked = TYPES.find((type) => type.value === value);
  return (
    <fieldset className="grid min-w-0 gap-2" aria-describedby={hintId}>
      <legend className="sr-only">{t('section.type')}</legend>
      <div className="grid grid-cols-4 gap-2 sm:grid-cols-8 lg:grid-cols-4">
        {TYPES.map((type) => {
          const Icon = TYPE_ICONS[type.key];
          const off = !drawable.includes(type);
          return (
            <label
              key={type.key}
              className={cn(
                'flex min-w-0 flex-col items-center gap-1.5 rounded-lg border px-2 py-3 text-xs',
                'has-focus-visible:border-ring has-focus-visible:ring-3 has-focus-visible:ring-ring/50',
                'has-checked:border-primary has-checked:bg-primary/5 has-checked:font-medium has-checked:text-primary',
                off ? 'cursor-not-allowed opacity-50' : 'cursor-pointer hover:bg-muted/50',
              )}
            >
              <input
                type="radio"
                name={id}
                className="sr-only"
                checked={type.value === value}
                disabled={off}
                onChange={() => onChange(type.value)}
              />
              <Icon className="size-5" aria-hidden />
              <span className="max-w-full truncate">{t(`typeName.${type.key}`)}</span>
            </label>
          );
        })}
      </div>
      <Hint id={hintId}>
        {picked && t(`typeHint.${picked.key}`)}
        {!isAdditive(metric) && ` ${t('pieHint')}`}
      </Hint>
    </fieldset>
  );
}

export function FilterFields({
  filters,
  dimensions,
  onChange,
}: {
  filters: FilterDraft[];
  dimensions: Option<string>[];
  onChange: (filters: FilterDraft[]) => void;
}) {
  const t = useTranslations('Dashboard');
  const tc = useTranslations('Common');
  const patch = (id: number, change: Partial<FilterDraft>) =>
    onChange(filters.map((f) => (f.id === id ? { ...f, ...change } : f)));
  const add = () =>
    onChange([
      ...filters,
      {
        id: Math.max(-1, ...filters.map((f) => f.id)) + 1,
        field: dimensions[0]?.value ?? '',
        value: '',
      },
    ]);

  return (
    <div className="grid gap-2">
      {filters.map((f) => (
        <div
          key={f.id}
          className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)_auto] items-center gap-2"
        >
          <Select value={f.field} onValueChange={(field) => patch(f.id, { field, op: undefined })}>
            <SelectTrigger className="w-full min-w-0" aria-label={t('field')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent position="popper" align="start">
              {dimensions.map((o) => (
                <SelectItem key={o.value} value={o.value}>
                  {o.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Input
            value={f.value}
            maxLength={400}
            aria-label={t('filterValue')}
            placeholder={t('filterValue')}
            onChange={(e) => patch(f.id, { value: e.target.value })}
          />
          <Button
            variant="ghost"
            size="icon"
            aria-label={tc('remove')}
            onClick={() => onChange(filters.filter((other) => other.id !== f.id))}
          >
            <Trash2Icon />
          </Button>
        </div>
      ))}
      <Button
        variant="outline"
        size="sm"
        className="justify-self-start"
        disabled={filters.length >= MAX_FILTERS || dimensions.length === 0}
        onClick={add}
      >
        <PlusIcon />
        {t('addFilter')}
      </Button>
    </div>
  );
}
