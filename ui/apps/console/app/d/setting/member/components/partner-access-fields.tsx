'use client';

import type { ReactNode } from 'react';
import { Bell, type LucideIcon } from 'lucide-react';
import { Label } from '@sentinez/ui/components/label';
import { Switch } from '@sentinez/ui/components/switch';
import { cn } from '@sentinez/ui/lib/utils';
import { useTranslations } from 'next-intl';
import { Feature, Permission } from '@sentinez/proto/sentinez/types/v1/known';
import type { PartnerAccess } from '@sentinez/proto/sentinez/types/v1/model';
import type { NavItem, NavTitleKey } from '@/lib/default';
import { DOMAIN_NAV, ROOT_NAV } from '@/lib/nav';

const { PERMISSION_READ: READ, PERMISSION_WRITE: WRITE } = Permission;
const PERMISSIONS = [READ, WRITE] as const;

type SwitchedFeature = Exclude<Feature, Feature.FEATURE_UNSPECIFIED | Feature.UNRECOGNIZED>;

interface FeatureRow {
  /** The sidebar holding the tabs; none for what the header shows */
  nav?: NavItem[];
  /** Its tabs the feature opens, all in one group */
  tabs?: NavTitleKey[];
  /** Pages shown elsewhere in the sidebars that it opens too */
  also?: NavTitleKey[];
  /** Whether some method of the feature writes */
  writes?: boolean;
}

/**
 * Where each feature of a partner is in the sidebars. `writes` mirrors
 * perms.Grantable of the backend, which refuses any other permission.
 */
const FEATURE_ROW: Record<SwitchedFeature, FeatureRow> = {
  [Feature.FEATURE_PLAT_TENANT]: { nav: ROOT_NAV, tabs: ['tenant'] },
  [Feature.FEATURE_PLAT_MEMBER]: { nav: ROOT_NAV, tabs: ['member'] },
  [Feature.FEATURE_PLAT_RESOURCE]: {
    nav: ROOT_NAV,
    tabs: ['domains'],
    also: ['resource', 'resourceSetting'],
    writes: true,
  },
  [Feature.FEATURE_PLAT_CERTIFICATE]: {
    nav: DOMAIN_NAV,
    tabs: ['caCertificates'],
    writes: true,
  },
  [Feature.FEATURE_SEC_RULE]: {
    nav: DOMAIN_NAV,
    tabs: ['rateLimiter', 'rule', 'rulesets'],
    writes: true,
  },
  [Feature.FEATURE_DLV_RULE]: {
    nav: DOMAIN_NAV,
    tabs: ['trafficRule', 'waitingRoom', 'cdn'],
    writes: true,
  },
  [Feature.FEATURE_ANA_DASHBOARD]: {
    nav: DOMAIN_NAV,
    tabs: ['dashboards'],
    writes: true,
  },
  [Feature.FEATURE_ANA_EVENT]: {
    nav: DOMAIN_NAV,
    tabs: ['metrics', 'logs'],
    also: ['bot', 'recap'],
  },
  [Feature.FEATURE_ANA_AUDIT_LOG]: { nav: ROOT_NAV, tabs: ['activity'] },
  [Feature.FEATURE_COMMS_NOTIFICATION]: {},
};

const FEATURES = Object.entries(FEATURE_ROW).map(([feature, row]) => ({
  feature: Number(feature) as Feature,
  ...row,
}));

type Row = (typeof FEATURES)[number];

/** The groups of a sidebar that hold a feature, in its order, with their rows */
const groupsOf = (nav: NavItem[]) =>
  nav
    .map((item) => ({
      item,
      rows: FEATURES.filter(
        (f) => f.nav === nav && item.items?.some((tab) => f.tabs?.includes(tab.titleKey)),
      ),
    }))
    .filter(({ rows }) => rows.length !== 0);

const SECTIONS = [
  { title: 'accessTenant', groups: groupsOf(ROOT_NAV) },
  { title: 'accessDomain', groups: groupsOf(DOMAIN_NAV) },
] as const;
// The bell of the header, in no sidebar
const NOTIFICATIONS: Row = {
  feature: Feature.FEATURE_COMMS_NOTIFICATION,
  ...FEATURE_ROW[Feature.FEATURE_COMMS_NOTIFICATION],
};

// The name of the tabs, then the two switches
const COLUMNS = 'grid grid-cols-[1fr_3rem_3rem] items-center gap-x-2 px-4';

function isOn(access: PartnerAccess, feature: Feature, permission: Permission): boolean {
  return access.grants.some((g) => g.feature === feature && g.permissions.includes(permission));
}

/**
 * access with permission on feature switched on or off. Writing needs to see
 * what is written: WRITE brings READ, and losing READ loses WRITE.
 */
function toggled(
  access: PartnerAccess,
  feature: Feature,
  permission: Permission,
  on: boolean,
): PartnerAccess {
  const had = access.grants.find((g) => g.feature === feature)?.permissions ?? [];
  let permissions: Permission[];
  if (on) permissions = permission === WRITE ? [READ, WRITE] : [READ];
  else permissions = permission === WRITE ? had.filter((p) => p !== WRITE) : [];
  const grants = access.grants.filter((g) => g.feature !== feature);
  return {
    grants: permissions.length === 0 ? grants : [...grants, { feature, permissions }],
  };
}

interface AccessProps {
  value: PartnerAccess;
  onChange: (access: PartnerAccess) => void;
  idPrefix: string;
}

function Tab({ icon: Icon, title }: { icon?: LucideIcon; title: string }) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      {Icon && <Icon className="size-4 shrink-0 text-muted-foreground" />}
      <span className="truncate">{title}</span>
    </span>
  );
}

/** One feature: the tabs it opens, and its switches */
function AccessRow({
  row: { feature, also, writes },
  tabs,
  value,
  onChange,
  idPrefix,
}: AccessProps & { row: Row; tabs: { icon?: LucideIcon; title: string }[] }) {
  const t = useTranslations('Members');
  const tn = useTranslations('Nav');
  const name = tabs.map((tab) => tab.title).join(', ');
  const heading = { [READ]: t('permissionRead'), [WRITE]: t('permissionWrite') };

  return (
    <div className={cn(COLUMNS, 'py-3')}>
      <div className="grid min-w-0 gap-2">
        {tabs.map((tab) => (
          <Tab key={tab.title} {...tab} />
        ))}
        {also && (
          <p className="text-xs text-muted-foreground">
            {t('accessAlso', { pages: also.map((key) => tn(key)).join(', ') })}
          </p>
        )}
      </div>
      {PERMISSIONS.map((p) =>
        p === WRITE && !writes ? (
          <span key={p} />
        ) : (
          <Switch
            key={p}
            id={`${idPrefix}-feature-${feature}-${p}`}
            className="justify-self-center"
            aria-label={`${name}: ${heading[p]}`}
            checked={isOn(value, feature, p)}
            onCheckedChange={(on) => onChange(toggled(value, feature, p, on))}
          />
        ),
      )}
    </div>
  );
}

/** A group of the sidebar: its name over its rows */
function AccessGroup({
  icon,
  title,
  children,
}: {
  icon?: LucideIcon;
  title: string;
  children: ReactNode;
}) {
  const t = useTranslations('Members');

  return (
    <div className="divide-y rounded-lg border">
      <div className={cn(COLUMNS, 'rounded-t-lg bg-muted/50 py-2 font-medium')}>
        <Tab icon={icon} title={title} />
        <span className="text-center text-xs text-muted-foreground">{t('permissionRead')}</span>
        <span className="text-center text-xs text-muted-foreground">{t('permissionWrite')}</span>
      </div>
      {children}
    </div>
  );
}

/** The switches of what a partner may do, laid out as the sidebars */
export function PartnerAccessFields(props: AccessProps) {
  const t = useTranslations('Members');
  const tn = useTranslations('Nav');
  const ts = useTranslations('Sidebar');

  // the tabs of a row, in the order of the sidebar
  const tabsOf = (item: NavItem, row: Row) =>
    (item.items ?? [])
      .filter((tab) => row.tabs?.includes(tab.titleKey))
      .map((tab) => ({ icon: tab.icon, title: tn(tab.titleKey) }));

  return (
    <div className="grid gap-4 text-sm">
      <div className="grid gap-1">
        <Label>{t('partnerAccess')}</Label>
        <p className="text-muted-foreground">{t('partnerAccessDescription')}</p>
      </div>
      {SECTIONS.map(({ title, groups }) => (
        <section key={title} className="grid gap-3">
          <h3 className="font-medium text-muted-foreground">{t(title)}</h3>
          {groups.map(({ item, rows }) => (
            <AccessGroup key={item.titleKey} icon={item.icon} title={tn(item.titleKey)}>
              {rows.map((row) => (
                <AccessRow key={row.feature} row={row} tabs={tabsOf(item, row)} {...props} />
              ))}
            </AccessGroup>
          ))}
          {title === 'accessTenant' && (
            <AccessGroup title={t('accessHeader')}>
              <AccessRow
                row={NOTIFICATIONS}
                tabs={[{ icon: Bell, title: ts('notifications') }]}
                {...props}
              />
            </AccessGroup>
          )}
        </section>
      ))}
    </div>
  );
}
