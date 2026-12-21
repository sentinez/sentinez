import {
  CDNRule,
  TrafficRule,
  WaitingRoomRule,
} from '@sentinez/proto/sentinez/apps/delivery/v1/model';

import { SAMPLE_RESOURCES, SAMPLE_TENANT_ID } from '@/lib/faker/platform';
import { SampleStore } from '@/lib/faker/store';

// Sample rows belong to the first sample resource of lib/faker/platform
const owner = { resourceId: SAMPLE_RESOURCES[0]?.id ?? '', tenantId: SAMPLE_TENANT_ID };

// Written as proto JSON (the wire format), parsed with TrafficRule.fromJSON:
// the traffic rule of cmd/szedge/v1/proxy.yaml, and a route
const SAMPLE_TRAFFIC_RULES_JSON = [
  {
    id: 'trule_old_docs',
    name: 'Redirect /old-docs to /docs',
    description: 'The docs moved',
    status: 'STATUS_DISABLE',
    priority: 10,
    expr: {
      orCondition: [
        {
          rules: [
            {
              condition: {
                source: 'FIELD_SOURCE_PATH',
                operator: 'OPERATOR_PREFIX',
                value: '/old-docs',
              },
            },
          ],
        },
      ],
    },
    action: 'TRAFFIC_ACTION_TYPE_REDIRECT',
    actionParams: { location: '/docs', status: 301 },
  },
  {
    id: 'trule_api_beta',
    name: 'Beta API to /api',
    description: 'Requests of the beta header go to the API location',
    status: 'STATUS_ACTIVE',
    priority: 50,
    expr: {
      orCondition: [
        {
          rules: [
            {
              condition: {
                source: 'FIELD_SOURCE_HEADER',
                key: 'X-Beta',
                operator: 'OPERATOR_EQ',
                value: '1',
              },
            },
          ],
        },
      ],
    },
    action: 'TRAFFIC_ACTION_TYPE_ROUTE_TO',
    actionParams: { location: '/api' },
  },
];

const SAMPLE_TRAFFIC_RULES = SAMPLE_TRAFFIC_RULES_JSON.map((r) =>
  TrafficRule.fromJSON({ ...r, owner }),
);

export const trafficRuleStore = new SampleStore(SAMPLE_TRAFFIC_RULES);

// The CDN rule of cmd/szedge/v1/proxy.yaml, and one of the static files
const SAMPLE_CDN_RULES_JSON = [
  {
    id: 'cdnr_proxy_yaml',
    name: 'cache request with condition',
    description: 'Cache the GET requests but the login page',
    status: 'STATUS_ACTIVE',
    priority: 10,
    expr: {
      orCondition: [
        {
          rules: [
            {
              condition: {
                source: 'FIELD_SOURCE_PATH',
                key: '/login',
                operator: 'OPERATOR_NE',
                value: '/login',
              },
            },
          ],
        },
      ],
    },
  },
  {
    id: 'cdnr_static',
    name: 'Static files',
    description: 'Cache the files under /static',
    status: 'STATUS_DISABLE',
    priority: 50,
    expr: {
      orCondition: [
        {
          rules: [
            {
              condition: {
                source: 'FIELD_SOURCE_PATH',
                operator: 'OPERATOR_PREFIX',
                value: '/static/',
              },
            },
          ],
        },
      ],
    },
  },
];

const SAMPLE_CDN_RULES = SAMPLE_CDN_RULES_JSON.map((r) => CDNRule.fromJSON({ ...r, owner }));

export const cdnRuleStore = new SampleStore(SAMPLE_CDN_RULES);

// The waiting room of cmd/szedge/v1/proxy.yaml, and one of the checkout
const SAMPLE_WAITING_ROOM_RULES_JSON = [
  {
    id: 'wroom_proxy_yaml',
    name: 'Whole site',
    description: 'Admit one visitor per edge at a time',
    status: 'STATUS_ACTIVE',
    priority: 1,
    maxConcurrent: 1,
    sessionDuration: '30s',
    refreshInterval: '5s',
    message: 'Server is busy, please wait...',
  },
  {
    id: 'wroom_checkout',
    name: 'Checkout',
    description: 'Queue the visitors of the checkout during a sale',
    status: 'STATUS_DISABLE',
    priority: 50,
    maxConcurrent: 200,
    sessionDuration: '5m',
    refreshInterval: '10s',
    message: 'The checkout is busy, your turn is coming.',
    expr: {
      orCondition: [
        {
          rules: [
            {
              condition: {
                source: 'FIELD_SOURCE_PATH',
                operator: 'OPERATOR_PREFIX',
                value: '/checkout',
              },
            },
          ],
        },
      ],
    },
  },
];

const SAMPLE_WAITING_ROOM_RULES = SAMPLE_WAITING_ROOM_RULES_JSON.map((r) =>
  WaitingRoomRule.fromJSON({ ...r, owner }),
);

export const waitingRoomRuleStore = new SampleStore(SAMPLE_WAITING_ROOM_RULES);
