'use client';

import { useMemo, useState } from 'react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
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
import { FieldGrid } from '@/components/field-grid';
import { FormSection } from '@/components/form-section';
import { useDebounced } from '@/hooks/use-debounced';
import {
  GROUP_LIMITS,
  HEIGHTS,
  KINDS,
  METRICS,
  WIDTHS,
  metricFields,
  metricsOf,
  normalizePanel,
} from './chart-model';
import { ChartPanel } from './chart-panel';
import {
  FilterFields,
  SelectField,
  TextField,
  TypeField,
  draftsOf,
  filtersOf,
} from './editor-fields';
import type { ChartRange } from './use-chart';
import { useChartLabels } from './use-chart-labels';

// The value of "no group": a SelectItem has none empty
const NO_GROUP = '-';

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
  const kind = KINDS.find((k) => k.value === query.kind);
  const metric = METRICS.find((m) => m.value === query.metric);
  const groupArray = source?.dimensions.find((d) => d.name === query.groupBy)?.array;
  const apply = () => onApply({ ...edited, title: draft.title.trim() });

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-2xl data-[side=right]:lg:max-w-6xl">
        <SheetHeader className="border-b pr-12">
          <SheetTitle>{t(isNew ? 'newChart' : 'editChart')}</SheetTitle>
          <SheetDescription>{t('editorHint')}</SheetDescription>
        </SheetHeader>
        {/* The preview stays in sight: beside the form, over it on a narrow
            screen, where they scroll together (not if it is too short) */}
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto lg:flex-row-reverse lg:overflow-hidden">
          <section
            aria-label={t('preview')}
            className="z-10 shrink-0 border-b bg-muted p-4 lg:min-w-0 lg:flex-1 lg:overflow-y-auto lg:border-b-0 [@media(min-height:36rem)]:max-lg:sticky [@media(min-height:36rem)]:max-lg:top-0"
          >
            <ChartPanel
              panel={preview}
              resourceId={resourceId}
              range={range}
              chartClassName="max-lg:h-36"
              fitBars
            />
            <p className="hidden pt-3 text-xs text-muted-foreground lg:block">{t('previewHint')}</p>
          </section>
          <div className="flex flex-col gap-4 p-4 lg:w-96 lg:shrink-0 lg:overflow-y-auto lg:border-r">
            <FormSection title={t('section.type')} hint={t('section.typeHint')}>
              <TypeField
                value={draft.type}
                metric={query.metric}
                onChange={(type) => patch({ type })}
              />
            </FormSection>
            <FormSection title={t('section.data')} hint={t('section.dataHint')}>
              <SelectField
                label={t('source')}
                hint={kind && t(`kindHint.${kind.key}`)}
                value={query.kind}
                options={KINDS.map((k) => ({ value: k.value, label: t(`kind.${k.key}`) }))}
                onChange={changeKind}
              />
              <FieldGrid>
                <SelectField
                  label={t('metric')}
                  hint={metric && t(`metricHint.${metric.key}`)}
                  value={query.metric}
                  options={metricsOf(source).map((m) => ({
                    value: m.value,
                    label: t(`metricName.${m.key}`),
                  }))}
                  onChange={(value) => patchQuery({ metric: value })}
                />
                {fields.length > 0 && (
                  <SelectField
                    label={t('field')}
                    hint={t('fieldHint')}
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
                    hint={t('groupByHint')}
                    value={query.groupBy || NO_GROUP}
                    options={[{ value: NO_GROUP, label: t('noGroup') }, ...dimensions]}
                    onChange={(groupBy) =>
                      patchQuery({ groupBy: groupBy === NO_GROUP ? '' : groupBy })
                    }
                  />
                  {query.groupBy && (
                    <SelectField
                      label={t('limit')}
                      hint={t(groupArray ? 'limitArrayHint' : 'limitHint')}
                      value={query.limit || 5}
                      options={GROUP_LIMITS.map((n) => ({ value: n, label: String(n) }))}
                      onChange={(limit) => patchQuery({ limit })}
                    />
                  )}
                </FieldGrid>
              )}
            </FormSection>
            <FormSection title={t('section.filters')} hint={t('section.filtersHint')}>
              <FilterFields filters={filters} dimensions={dimensions} onChange={setFilters} />
            </FormSection>
            <FormSection title={t('section.display')} hint={t('section.displayHint')}>
              <TextField
                label={t('panelTitle')}
                hint={t('titleHint')}
                value={draft.title}
                placeholder={labels.query(edited.query!)}
                onChange={(title) => patch({ title })}
              />
              <FieldGrid>
                <SelectField
                  label={t('width')}
                  hint={t('widthHint')}
                  value={draft.width}
                  options={WIDTHS.map((w) => ({ value: w.value, label: t(`widthName.${w.key}`) }))}
                  onChange={(width) => patch({ width })}
                />
                <SelectField
                  label={t('height')}
                  value={draft.height}
                  options={HEIGHTS.map((h) => ({
                    value: h.value,
                    label: t(`heightName.${h.key}`),
                  }))}
                  onChange={(height) => patch({ height })}
                />
              </FieldGrid>
            </FormSection>
          </div>
        </div>
        <SheetFooter className="flex-row border-t pb-[max(1rem,env(safe-area-inset-bottom))] max-sm:*:flex-1 sm:justify-end">
          <Button variant="secondary" onClick={onClose}>
            {tc('cancel')}
          </Button>
          <Button onClick={apply}>{t('apply')}</Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}
