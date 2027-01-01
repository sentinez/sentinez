import {
  User,
  Server,
  Building2,
  Shield,
  ShieldCheck,
  Activity,
  ChartColumn,
  ShieldAlert,
  SquareActivity,
  SquareTerminal,
  Users,
  Gamepad2,
  Truck,
  BrickWallFire,
  Signal,
  Globe,
  Settings,
  House,
  BadgeCheck,
  FileBadge,
  ArrowDownToLine,
  ArrowUpFromLine,
  Workflow,
  Network,
  ServerCog,
  Route,
  Hourglass,
  Gauge,
  Bot,
  BookUser,
  CalendarRange,
  type LucideIcon,
} from 'lucide-react';
import type messages from '@/messages/en.json';
import { CONSOLE_HOME_PATH } from '@/lib/session';

export type NavTitleKey = keyof (typeof messages)['Nav'];

export interface NavItem {
  /** Key in the "Nav" messages namespace */
  titleKey: NavTitleKey;
  url: string;
  icon?: LucideIcon;
  isActive?: boolean;
  /** Left out of the sidebar (the page stays reachable by its url) */
  hidden?: boolean;
  /** Shown to the super admins alone (useSuperAdmin) */
  superAdmin?: boolean;
  /** false: left out of the recent pages of the home */
  recent?: boolean;
  items?: NavItem[];
}

// This is sample data
export const dashboard: {
  user: { name: string; email: string; avatar: string };
  tenant: { name: string; logo: LucideIcon; plan: string }[];
  rootNavMain: NavItem[];
  domainNavMain: NavItem[];
} = {
  user: {
    name: 'shadcn',
    email: 'm@example.com',
    avatar: '/assets/sz.png',
  },
  tenant: [
    {
      name: 'sentinez',
      logo: Users,
      plan: 'member',
    },
  ],
  rootNavMain: [
    {
      titleKey: 'console',
      url: CONSOLE_HOME_PATH,
      icon: Gamepad2,
      isActive: true,
      items: [
        {
          titleKey: 'home',
          url: CONSOLE_HOME_PATH,
          icon: House,
          recent: false,
          items: [],
        },
        {
          titleKey: 'domains',
          url: '/d/console/domain',
          icon: Globe,
          items: [],
        },
        {
          titleKey: 'activity',
          url: '/d/console/activity',
          icon: ShieldAlert,
          items: [],
        },
      ],
    },
    {
      titleKey: 'analytic',
      url: '/d/analytic/bot/directory',
      icon: Activity,
      isActive: false,
      items: [
        {
          titleKey: 'bot',
          url: '/d/analytic/bot',
          icon: Bot,
          items: [
            {
              titleKey: 'botDirectory',
              url: '/d/analytic/bot/directory',
              icon: BookUser,
            },
            {
              titleKey: 'botTraffic',
              url: '/d/analytic/bot/traffic',
              icon: ChartColumn,
            },
          ],
        },
        {
          titleKey: 'recap',
          url: '/d/analytic/recap',
          icon: CalendarRange,
          items: [],
        },
      ],
    },
    {
      titleKey: 'operations',
      // its first page shown
      url: '/d/operations/shell',
      superAdmin: true,
      icon: ServerCog,
      isActive: false,
      items: [
        {
          titleKey: 'edges',
          url: '/d/operations/edge',
          hidden: true,
          icon: Network,
          items: [],
        },
        {
          titleKey: 'shell',
          url: '/d/operations/shell',
          icon: SquareTerminal,
          items: [],
        },
      ],
    },
    {
      titleKey: 'setting',
      url: '/d/setting',
      icon: Settings,
      isActive: false,
      items: [
        {
          titleKey: 'account',
          url: '/d/setting/account',
          icon: BadgeCheck,
          items: [],
        },
        {
          titleKey: 'tenant',
          url: '/d/setting/tenant',
          icon: Building2,
          items: [],
        },
        {
          titleKey: 'member',
          url: '/d/setting/member',
          icon: Users,
          items: [],
        },
      ],
    },
  ],
  domainNavMain: [
    {
      titleKey: 'tenant',
      url: '/d/console/tenant/resource',
      icon: User,
      isActive: true,
      items: [
        {
          titleKey: 'resource',
          url: '/d/console/tenant/resource',
          icon: Server,
        },
        {
          titleKey: 'overview',
          url: '/d/console/tenant/overview',
          icon: Workflow,
        },
        {
          titleKey: 'resourceSetting',
          url: '/d/console/tenant/setting',
          icon: Settings,
        },
        {
          titleKey: 'caCertificates',
          url: '/d/console/tenant/ca-certificates',
          icon: FileBadge,
        },
      ],
    },
    {
      titleKey: 'delivery',
      url: '/d/console/delivery/traffic-rule',
      icon: Truck,
      isActive: false,
      items: [
        {
          titleKey: 'trafficRule',
          url: '/d/console/delivery/traffic-rule',
          icon: Route,
        },
        {
          titleKey: 'waitingRoom',
          url: '/d/console/delivery/waiting-room',
          icon: Hourglass,
        },
        {
          titleKey: 'cdn',
          url: '/d/console/delivery/cdn',
          icon: Globe,
        },
      ],
    },
    {
      titleKey: 'security',
      url: '/d/console/security/sec-rate-limit',
      icon: Shield,
      isActive: false,
      items: [
        {
          titleKey: 'rateLimiter',
          url: '/d/console/security/sec-rate-limit',
          icon: Signal,
        },
        {
          titleKey: 'rule',
          url: '/d/console/security/sec-rule',
          icon: ShieldCheck,
        },
        {
          titleKey: 'rulesets',
          url: '/d/console/security/sec-ruleset',
          icon: BrickWallFire,
        },
      ],
    },
    {
      titleKey: 'analytic',
      url: '/d/console/analytic/dashboards',
      icon: Activity,
      isActive: false,
      items: [
        {
          titleKey: 'dashboards',
          url: '/d/console/analytic/dashboards',
          icon: ChartColumn,
        },
        {
          titleKey: 'metrics',
          url: '/d/console/analytic/metrics',
          icon: Gauge,
          items: [
            {
              titleKey: 'ingressMetrics',
              url: '/d/console/analytic/metrics/ingress',
              icon: ArrowDownToLine,
            },
            {
              titleKey: 'egressMetrics',
              url: '/d/console/analytic/metrics/egress',
              icon: ArrowUpFromLine,
            },
            {
              titleKey: 'rateLimiter',
              url: '/d/console/analytic/metrics/sec-rate-limit',
              icon: Signal,
            },
            {
              titleKey: 'rule',
              url: '/d/console/analytic/metrics/sec-rule',
              icon: ShieldCheck,
            },
            {
              titleKey: 'rulesets',
              url: '/d/console/analytic/metrics/sec-ruleset',
              icon: BrickWallFire,
            },
            {
              titleKey: 'trafficRuleLog',
              url: '/d/console/analytic/metrics/traffic-rule',
              icon: Route,
            },
            {
              titleKey: 'cdnRuleLog',
              url: '/d/console/analytic/metrics/cdn-rule',
              icon: Globe,
            },
            {
              titleKey: 'waitingRoomLog',
              url: '/d/console/analytic/metrics/waiting-room',
              icon: Hourglass,
            },
          ],
        },
        {
          titleKey: 'logs',
          url: '/d/console/analytic/logs',
          icon: SquareActivity,
          isActive: true,
          items: [
            {
              titleKey: 'ingress',
              url: '/d/console/analytic/logs/ingress',
              icon: ArrowDownToLine,
            },
            {
              titleKey: 'egress',
              url: '/d/console/analytic/logs/egress',
              icon: ArrowUpFromLine,
            },
            {
              titleKey: 'rateLimiter',
              url: '/d/console/analytic/logs/sec-rate-limit',
              icon: Signal,
            },
            {
              titleKey: 'rule',
              url: '/d/console/analytic/logs/sec-rule',
              icon: ShieldCheck,
            },
            {
              titleKey: 'rulesets',
              url: '/d/console/analytic/logs/sec-ruleset',
              icon: BrickWallFire,
            },
            {
              titleKey: 'trafficRuleLog',
              url: '/d/console/analytic/logs/traffic-rule',
              icon: Route,
            },
            {
              titleKey: 'cdnRuleLog',
              url: '/d/console/analytic/logs/cdn-rule',
              icon: Globe,
            },
            {
              titleKey: 'waitingRoomLog',
              url: '/d/console/analytic/logs/waiting-room',
              icon: Hourglass,
            },
          ],
        },
      ],
    },
  ],
};
