'use client';

import { Label } from '@sentinez/ui/components/label';
import { Switch } from '@sentinez/ui/components/switch';
import { useTranslations } from 'next-intl';
import { Feature, Permission } from '@sentinez/proto/sentinez/types/v1/known';
import type { PartnerAccess } from '@sentinez/proto/sentinez/types/v1/model';

const { PERMISSION_READ: READ, PERMISSION_WRITE: WRITE } = Permission;
const PERMISSIONS = [READ, WRITE] as const;

type SwitchedFeature = Exclude<Feature, Feature.FEATURE_UNSPECIFIED | Feature.UNRECOGNIZED>;

/**
 * Each feature of a partner: its message key under Members.feature, and
 * whether some method of it writes. Mirrors perms.Grantable of the backend,
 * which refuses any other permission.
 */
const FEATURE_ROW: Record<SwitchedFeature, { key: string; writes?: boolean }> = {
  [Feature.FEATURE_PLAT_TENANT]: { key: 'platTenant' },
  [Feature.FEATURE_PLAT_MEMBER]: { key: 'platMember' },
  [Feature.FEATURE_PLAT_RESOURCE]: { key: 'platResource', writes: true },
  [Feature.FEATURE_PLAT_CERTIFICATE]: { key: 'platCertificate', writes: true },
  [Feature.FEATURE_SEC_RULE]: { key: 'secRule', writes: true },
  [Feature.FEATURE_DLV_RULE]: { key: 'dlvRule', writes: true },
  [Feature.FEATURE_ANA_DASHBOARD]: { key: 'anaDashboard', writes: true },
  [Feature.FEATURE_ANA_EVENT]: { key: 'anaEvent' },
  [Feature.FEATURE_ANA_AUDIT_LOG]: { key: 'anaAuditLog' },
  [Feature.FEATURE_COMMS_NOTIFICATION]: { key: 'commsNotification' },
};

// In the order of the enum
const FEATURES = Object.entries(FEATURE_ROW).map(([feature, row]) => ({
  feature: Number(feature) as Feature,
  ...row,
}));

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

/** The switches of what a partner may do, one row per feature */
export function PartnerAccessFields({
  value,
  onChange,
  idPrefix,
}: {
  value: PartnerAccess;
  onChange: (access: PartnerAccess) => void;
  idPrefix: string;
}) {
  const t = useTranslations('Members');
  const name = (key: string) => t(`feature.${key}` as Parameters<typeof t>[0]);
  const heading = { [READ]: t('permissionRead'), [WRITE]: t('permissionWrite') };

  return (
    <div className="grid gap-3">
      <div className="grid gap-1">
        <Label>{t('partnerAccess')}</Label>
        <p className="text-sm text-muted-foreground">{t('partnerAccessDescription')}</p>
      </div>
      <div className="grid grid-cols-[1fr_auto_auto] items-center gap-x-6 gap-y-3 text-sm">
        <span />
        {PERMISSIONS.map((p) => (
          <span key={p} className="text-muted-foreground">
            {heading[p]}
          </span>
        ))}
        {FEATURES.map(({ feature, key, writes }) => (
          <div key={feature} className="col-span-full grid grid-cols-subgrid items-center">
            <span>{name(key)}</span>
            {PERMISSIONS.map((p) =>
              p === WRITE && !writes ? (
                <span key={p} />
              ) : (
                <Switch
                  key={p}
                  id={`${idPrefix}-${key}-${p}`}
                  aria-label={`${name(key)}: ${heading[p]}`}
                  checked={isOn(value, feature, p)}
                  onCheckedChange={(on) => onChange(toggled(value, feature, p, on))}
                />
              ),
            )}
          </div>
        ))}
      </div>
    </div>
  );
}
