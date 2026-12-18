'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import axios from 'axios';
import { ChartLineIcon, DownloadIcon, PencilIcon, PlusIcon } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import { Input } from '@sentinez/ui/components/input';
import { cn } from '@sentinez/ui/lib/utils';
import type { ChartPanel } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { Dashboard } from '@sentinez/proto/sentinez/apps/analytic/v1/model';
import { createEmptyPanel, MAX_PANELS } from '@/components/dashboard/chart-model';
import { DashboardGrid } from '@/components/dashboard/dashboard-grid';
import { ExportDialog } from '@/components/dashboard/export-dialog';
import { PanelEditor } from '@/components/dashboard/panel-editor';
import type { ChartRange } from '@/components/dashboard/use-chart';
import { TimeRangePicker } from '@/components/event-explorer/time-range-picker';
import { chartIntervalOf, resolutionOf, windowOf, zoomOf, type TimeRange } from '@/lib/time-range';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { useApi } from '@/hooks/use-api';
import { useResourceId } from '@/hooks/use-resource-id';
import { getDashboard, listChartSources, updateDashboard } from '@/lib/api/analytic';
import type { UpdateMask } from '@/lib/api/mask';
import { toast } from '@/lib/toast';

const UPDATE_MASK: UpdateMask = ['name', 'description', 'layout'];

// Draft the dashboard being edited
type Draft = { name: string; description: string; panels: ChartPanel[] };

const draftOf = (d: Dashboard): Draft => ({
  name: d.name,
  description: d.description,
  panels: d.layout?.panels ?? [],
});

export default function View({ id }: { id: string }) {
  const t = useTranslations('Dashboard');
  const tc = useTranslations('Common');
  const { resourceId } = useResourceId();
  const [dashboard, setDashboard] = useState<Dashboard | null>(null);
  const [loading, setLoading] = useState(true);
  // The changes not saved, null when the dashboard is only looked at
  const [draft, setDraft] = useState<Draft | null>(null);
  const [saving, setSaving] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [editor, setEditor] = useState<{ panel: ChartPanel; isNew: boolean } | null>(null);
  const [range, setRange] = useState<TimeRange>({ quick: 'last24h' });
  // When the range was picked or refreshed: a quick range ends then
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const controller = new AbortController();
    getDashboard({ id }, { signal: controller.signal })
      .then(({ dashboard: found }) => {
        setDashboard(found ?? null);
        if (found && !found.layout?.panels.length) setDraft(draftOf(found));
      })
      .catch((err: unknown) => {
        if (!axios.isCancel(err)) toast.error(t('loadDetailFailed'));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [id, t]);

  // Only the editor needs what the charts can ask
  const { data: catalog } = useApi(listChartSources, draft ? {} : null);

  const chartRange = useMemo<ChartRange>(() => {
    const resolution = resolutionOf(range, now);
    const interval = chartIntervalOf(resolution);
    return { ...windowOf(range, now), resolution, interval, key: now };
  }, [range, now]);
  const pickRange = useCallback((next: TimeRange) => {
    setRange(next);
    setNow(Date.now());
  }, []);
  // stable, whatever the range: every chart is drawn again, and animated, for
  // another one
  const shownRange = useRef(chartRange);
  useEffect(() => {
    shownRange.current = chartRange;
  }, [chartRange]);
  const zoom = useCallback(
    (from: number, to: number) => {
      const { resolution, ...loaded } = shownRange.current;
      pickRange(zoomOf(resolution, from, to, loaded));
    },
    [pickRange],
  );

  if (loading) return <IsLoading />;
  if (!dashboard) {
    return (
      <PageLayout>
        <PageLayoutHeader title={t('title')} subtitle={t('loadDetailFailed')} />
      </PageLayout>
    );
  }

  const shown = draft ?? draftOf(dashboard);
  const patch = (change: Partial<Draft>) => setDraft((d) => d && { ...d, ...change });
  const applyPanel = (panel: ChartPanel) => {
    const known = shown.panels.some((p) => p.id === panel.id);
    patch({
      panels: known
        ? shown.panels.map((p) => (p.id === panel.id ? panel : p))
        : [...shown.panels, panel],
    });
    setEditor(null);
  };
  const handleSave = async () => {
    if (!draft) return;
    if (!draft.name.trim()) {
      toast.error(t('nameRequired'));
      return;
    }
    setSaving(true);
    try {
      const resp = await updateDashboard({
        id,
        name: draft.name.trim(),
        description: draft.description,
        layout: { panels: draft.panels },
        updateMask: UPDATE_MASK,
      });
      if (resp.dashboard) setDashboard(resp.dashboard);
      setDraft(null);
      toast.success(t('saved'));
    } catch {
      toast.error(t('saveFailed'));
    } finally {
      setSaving(false);
    }
  };
  const full = shown.panels.length >= MAX_PANELS;
  const editHint = full ? t('maxPanels', { max: MAX_PANELS }) : t('editHint');
  const addChart = () => setEditor({ panel: createEmptyPanel(), isNew: true });

  return (
    <PageLayout>
      <PageLayoutHeader title={shown.name} subtitle={shown.description || t('subtitle')}>
        {draft ? (
          <>
            <Button disabled={saving} onClick={handleSave}>
              {saving ? tc('saving') : tc('save')}
            </Button>
            <Button variant="secondary" disabled={saving} onClick={() => setDraft(null)}>
              {tc('cancel')}
            </Button>
          </>
        ) : (
          <>
            <Button variant="outline" onClick={() => setExporting(true)}>
              <DownloadIcon />
              {t('exportJson')}
            </Button>
            <Button variant="outline" onClick={() => setDraft(draftOf(dashboard))}>
              <PencilIcon />
              {t('edit')}
            </Button>
          </>
        )}
      </PageLayoutHeader>
      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar className="flex-wrap">
            {draft && (
              <>
                <Input
                  value={draft.name}
                  maxLength={120}
                  aria-label={t('name')}
                  className="sm:max-w-xs"
                  onChange={(e) => patch({ name: e.target.value })}
                />
                <Button
                  variant="outline"
                  className="max-sm:flex-1"
                  disabled={full || !catalog}
                  onClick={addChart}
                >
                  <PlusIcon />
                  {t('addChart')}
                </Button>
              </>
            )}
            <div className="ml-auto flex min-w-0 items-center gap-2">
              <TimeRangePicker value={range} onChange={pickRange} />
              <RefreshButton onRefresh={() => setNow(Date.now())} />
            </div>
          </PageLayoutToolbar>
          {shown.panels.length > 0 && (
            <p
              className={cn(
                'pb-4 text-xs text-muted-foreground',
                // there is no drag over a chart on a phone
                !draft && 'hidden md:block',
              )}
            >
              {draft ? editHint : t('zoomHint')}
            </p>
          )}
          {shown.panels.length === 0 ? (
            <div className="flex flex-col items-center gap-3 rounded-xl border border-dashed px-4 py-12 text-center">
              <ChartLineIcon className="size-8 text-muted-foreground" />
              <div className="grid gap-1">
                <p className="font-medium">{t('empty')}</p>
                <p className="max-w-md text-sm text-muted-foreground">
                  {t(draft ? 'emptyEditHint' : 'emptyHint')}
                </p>
              </div>
              {draft && (
                <Button disabled={!catalog} onClick={addChart}>
                  <PlusIcon />
                  {t('addChart')}
                </Button>
              )}
            </div>
          ) : (
            <DashboardGrid
              panels={shown.panels}
              resourceId={resourceId}
              range={chartRange}
              onSelectRange={zoom}
              editing={draft !== null && catalog !== null}
              onChange={(panels) => patch({ panels })}
              onEdit={(panel) => setEditor({ panel, isNew: false })}
            />
          )}
        </div>
      </PageLayoutContent>
      {exporting && <ExportDialog dashboard={dashboard} onClose={() => setExporting(false)} />}
      {editor && catalog && (
        <PanelEditor
          key={editor.panel.id}
          panel={editor.panel}
          isNew={editor.isNew}
          sources={catalog.sources}
          resourceId={resourceId}
          range={chartRange}
          onApply={applyPanel}
          onClose={() => setEditor(null)}
        />
      )}
    </PageLayout>
  );
}
