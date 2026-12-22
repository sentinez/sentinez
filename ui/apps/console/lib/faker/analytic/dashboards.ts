import {
  ChartHeight,
  ChartMetric,
  ChartType,
  type ChartQuery,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { Dashboard } from '@sentinez/proto/sentinez/apps/analytic/v1/model';
import { SampleStore } from '@/lib/faker/store';
import { SAMPLE_RESOURCES, SAMPLE_TENANT_ID } from '@/lib/faker/platform';

// The sample dashboards stay in the browser, as the rows of the other sample
// services: the charts they draw are sampled by the server (./server.ts)

// ---- Sample dashboards ----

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
        panel('status', 'Requests by status', ChartType.CHART_TYPE_AREA_PERCENT, 12, {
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
