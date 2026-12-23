import {
  ChartHeight,
  ChartMetric,
  ChartType,
  type ChartQuery,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type {
  CreateDashboardRequest,
  ListDashboardsRequest,
  UpdateDashboardRequest,
} from '@sentinez/proto/sentinez/apps/analytic/v1/analytic';
import { Dashboard } from '@sentinez/proto/sentinez/apps/analytic/v1/model';
import { applyMask } from '@/lib/api/mask';
import { SampleStore, byIds, byResources } from '@/lib/faker/store';
import { SAMPLE_RESOURCES, SAMPLE_TENANT_ID } from '@/lib/faker/platform';

// ---- Sample dashboards, kept by the server (./server.ts) until it restarts ----

const panel = (
  id: string,
  title: string,
  type: ChartType,
  width: number,
  query: Partial<ChartQuery>,
) => ({ id, title, type, width, height: ChartHeight.CHART_HEIGHT_MEDIUM, query });

const { EVENT_KIND_HTTP_INGRESS: INGRESS, EVENT_KIND_HTTP_EGRESS: EGRESS } = EventKind;
const COUNT = ChartMetric.CHART_METRIC_COUNT;

export const dashboardStore = new SampleStore<Dashboard>([
  Dashboard.fromPartial({
    id: 'dash_sample-1',
    name: 'Traffic',
    description: 'Sample: the requests and the latency of the origins',
    owner: { resourceId: SAMPLE_RESOURCES[0]?.id ?? '', tenantId: SAMPLE_TENANT_ID },
    layout: {
      panels: [
        panel('requests', 'Requests', ChartType.CHART_TYPE_STAT, 6, {
          kind: INGRESS,
          metric: COUNT,
        }),
        panel('country', 'Countries', ChartType.CHART_TYPE_PIE, 6, {
          kind: INGRESS,
          metric: COUNT,
          groupBy: 'country',
        }),
        panel('status', 'Requests by status', ChartType.CHART_TYPE_LINE, 12, {
          kind: INGRESS,
          metric: COUNT,
          groupBy: 'status',
        }),
        panel('paths', 'Top paths', ChartType.CHART_TYPE_LINE, 12, {
          kind: INGRESS,
          metric: COUNT,
          groupBy: 'path',
        }),
        panel('content', 'Content type', ChartType.CHART_TYPE_AREA_PERCENT, 12, {
          kind: EGRESS,
          metric: COUNT,
          groupBy: 'content_type',
        }),
        panel('latency', 'Average latency by upstream', ChartType.CHART_TYPE_BAR_HORIZONTAL, 12, {
          kind: EGRESS,
          metric: ChartMetric.CHART_METRIC_AVG,
          field: 'latency_micros',
          groupBy: 'upstream',
        }),
        panel('bandwidth', 'Bandwidth by path', ChartType.CHART_TYPE_BAR_HORIZONTAL, 12, {
          kind: INGRESS,
          metric: ChartMetric.CHART_METRIC_SUM,
          field: 'response_bytes',
          groupBy: 'path',
          limit: 8,
        }),
      ],
    },
  }),
]);

/** The sample dashboards a request selects, all of them (not paged) */
export function sampleDashboards(req: ListDashboardsRequest): Dashboard[] {
  return byResources(byIds(dashboardStore.all(), req.ids), req.resourceIds);
}

/** Adds the dashboard of req, and returns its id */
export function createSampleDashboard(req: CreateDashboardRequest): string {
  const id = `dash_sample-${Date.now()}`;
  const { resourceId, name, description, layout } = req;
  const owner = { resourceId, tenantId: SAMPLE_TENANT_ID };
  dashboardStore.add(Dashboard.fromPartial({ id, owner, name, description, layout }));
  return id;
}

/** Updates the fields of a dashboard the mask of req names */
export function updateSampleDashboard(req: UpdateDashboardRequest): Dashboard {
  const { id, name, description, layout, updateMask } = req;
  const stored = Dashboard.fromPartial(dashboardStore.find(id) ?? { id });
  const patch = { name, description, layout };
  const dashboard = applyMask(stored, patch, updateMask, Dashboard.fromPartial({}));
  dashboardStore.replace(id, dashboard);
  return dashboard;
}
