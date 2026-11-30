'use client';

import { useId, useMemo, useState, type ReactNode } from 'react';
import { PlusIcon, Trash2Icon } from 'lucide-react';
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
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@sentinez/ui/components/sheet';
import {
  ChartType,
  type ChartPanel as Panel,
  type ChartQuery,
  type ChartSource,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { filterParam, parseFilter, type FieldFilter } from '@/components/event-explorer/types';
import { FieldGrid } from '@/components/field-grid';
import { useDebounced } from '@/hooks/use-debounced';
import {
  GROUP_LIMITS,
  HEIGHTS,
  KINDS,
  MAX_FILTERS,
  WIDTHS,
  metricFields,
  metricsOf,
  normalizePanel,
  typesOf,
} from './chart-model';
import { ChartPanel } from './chart-panel';
import type { ChartRange } from './use-chart';
import { useChartLabels } from './use-chart-labels';

// FilterDraft a row of the filters; kept while its value is empty
type FilterDraft = FieldFilter & { id: number };

const draftsOf = (filters: string[]): FilterDraft[] =>
  filters.map((f, id) => ({ id, ...parseFilter(f) }));

const filtersOf = (drafts: FilterDraft[]) =>
  drafts
    .map((d) => ({ field: d.field, value: d.value.trim() }))
    .filter((f) => f.value)
    .map(filterParam);

interface Props {
  panel: Panel;
  isNew: boolean;
  sources: ChartSource[];
  resourceId: string;
  range: ChartRange;
  onApply: (panel: Panel) => void;
  onClose: () => void;
}

/** The sheet editing a panel, its chart previewed; mount it with its key */
export function PanelEditor({ panel, isNew, sources, resourceId, range, onApply, onClose }: Props) {
  const t = useTranslations('Dashboard');
  const tc = useTranslations('Common');
  const labels = useChartLabels();
  const sourceOf = (kind?: number) => sources.find((s) => s.kind === kind);
  const [draft, setDraft] = useState<Panel>(() =>
    normalizePanel(panel, sourceOf(panel.query?.kind)),
  );
  const [filters, setFilters] = useState(() => draftsOf(panel.query?.filters ?? []));

  const query = draft.query!;
  const source = sourceOf(query.kind);
  const patch = (change: Partial<Panel>) =>
    setDraft((d) => normalizePanel({ ...d, ...change }, sourceOf(d.query?.kind)));
  const patchQuery = (change: Partial<ChartQuery>) =>
    setDraft((d) =>
      normalizePanel(
        { ...d, query: { ...d.query!, ...change } },
        sourceOf(change.kind ?? d.query?.kind),
      ),
    );
  const changeKind = (kind: number) => {
    const names = new Set(sourceOf(kind)?.dimensions.map((d) => d.name));
    setFilters((rows) => rows.filter((f) => names.has(f.field)));
    patchQuery({ kind });
  };
  const edited = useMemo<Panel>(
    () => ({ ...draft, query: { ...draft.query!, filters: filtersOf(filters) } }),
    [draft, filters],
  );
  const preview = useDebounced(edited, 400);

  const fields = metricFields(source, query.metric);
  const dimensions = useMemo(
    () =>
      (source?.dimensions ?? []).map((d) => ({
        value: d.name,
        label: labels.field(d.name, source?.kind),
      })),
    [source, labels],
  );
  const apply = () => onApply({ ...edited, title: draft.title.trim() });

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="flex w-full flex-col gap-0 data-[side=right]:sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle>{t(isNew ? 'newChart' : 'editChart')}</SheetTitle>
          <SheetDescription>{t('editorHint')}</SheetDescription>
        </SheetHeader>
        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 pb-4">
          <ChartPanel panel={preview} resourceId={resourceId} range={range} className="shrink-0" />
          <TextField
            label={t('panelTitle')}
            value={draft.title}
            placeholder={labels.query(edited.query!)}
            onChange={(title) => patch({ title })}
          />
          <FieldGrid>
            <SelectField
              label={t('source')}
              value={query.kind}
              options={KINDS.map((k) => ({ value: k.value, label: t(`kind.${k.key}`) }))}
              onChange={changeKind}
            />
            <SelectField
              label={t('type')}
              value={draft.type}
              options={typesOf(query.metric).map((o) => ({
                value: o.value,
                label: t(`typeName.${o.key}`),
              }))}
              onChange={(type) => patch({ type })}
            />
            <SelectField
              label={t('metric')}
              value={query.metric}
              options={metricsOf(source).map((m) => ({
                value: m.value,
                label: t(`metricName.${m.key}`),
              }))}
              onChange={(metric) => patchQuery({ metric })}
            />
            {fields.length > 0 && (
              <SelectField
                label={t('field')}
                value={query.field}
                options={fields.map((f) => ({
                  value: f.name,
                  label: labels.field(f.name, query.kind),
                }))}
                onChange={(field) => patchQuery({ field })}
              />
            )}
          </FieldGrid>
          {draft.type !== ChartType.CHART_TYPE_STAT && (
            <FieldGrid>
              <SelectField
                label={t('groupBy')}
                value={query.groupBy || NO_GROUP}
                options={[{ value: NO_GROUP, label: t('noGroup') }, ...dimensions]}
                onChange={(groupBy) => patchQuery({ groupBy: groupBy === NO_GROUP ? '' : groupBy })}
              />
              {query.groupBy && (
                <SelectField
                  label={t('limit')}
                  value={query.limit || 5}
                  options={GROUP_LIMITS.map((n) => ({ value: n, label: String(n) }))}
                  onChange={(limit) => patchQuery({ limit })}
                />
              )}
            </FieldGrid>
          )}
          <FilterFields filters={filters} dimensions={dimensions} onChange={setFilters} />
          <FieldGrid>
            <SelectField
              label={t('width')}
              value={draft.width}
              options={WIDTHS.map((w) => ({ value: w.value, label: t(`widthName.${w.key}`) }))}
              onChange={(width) => patch({ width })}
            />
            <SelectField
              label={t('height')}
              value={draft.height}
              options={HEIGHTS.map((h) => ({ value: h.value, label: t(`heightName.${h.key}`) }))}
              onChange={(height) => patch({ height })}
            />
          </FieldGrid>
        </div>
        <SheetFooter className="flex-row border-t">
          <Button onClick={apply}>{t('apply')}</Button>
          <Button variant="secondary" onClick={onClose}>
            {tc('cancel')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}

// The value of "no group": a SelectItem has none empty
const NO_GROUP = '-';

type Option<V> = { value: V; label: string };

function Field({ id, label, children }: { id: string; label: string; children: ReactNode }) {
  return (
    <div className="grid min-w-0 content-start gap-2">
      <Label htmlFor={id}>{label}</Label>
      {children}
    </div>
  );
}

function TextField({
  label,
  value,
  placeholder,
  onChange,
}: {
  label: string;
  value: string;
  placeholder: string;
  onChange: (value: string) => void;
}) {
  const id = useId();
  return (
    <Field id={id} label={label}>
      <Input
        id={id}
        value={value}
        maxLength={120}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}

function SelectField<V extends string | number>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: V;
  options: readonly Option<V>[];
  onChange: (value: V) => void;
}) {
  const id = useId();
  return (
    <Field id={id} label={label}>
      <Select
        value={String(value)}
        onValueChange={(v) => {
          const option = options.find((o) => String(o.value) === v);
          if (option) onChange(option.value);
        }}
      >
        <SelectTrigger id={id} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {options.map((o) => (
            <SelectItem key={o.value} value={String(o.value)}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Field>
  );
}

function FilterFields({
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
      <Label asChild>
        <span>{t('filters')}</span>
      </Label>
      {filters.map((f) => (
        <div key={f.id} className="flex items-center gap-2">
          <Select value={f.field} onValueChange={(field) => patch(f.id, { field })}>
            <SelectTrigger className="w-40 shrink-0" aria-label={t('field')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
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
            className="shrink-0"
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
