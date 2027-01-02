'use client';

import { Checkbox } from '@sentinez/ui/components/checkbox';
import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { useTranslations } from 'next-intl';
import type { Member } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { Role } from '@sentinez/proto/sentinez/types/v1/known';
import type { PartnerAccess } from '@sentinez/proto/sentinez/types/v1/model';
import { SENTINEZ_TENANT_ID } from '@/lib/const';
import { PartnerAccessFields } from './partner-access-fields';

export interface MemberFormValue {
  /** Email of the user to invite; read-only once the member exists */
  email: string;
  roles: Role[];
  /** What a partner may do; sent with the partner role only */
  partnerAccess: PartnerAccess;
}

type RoleTranslator = ReturnType<typeof useTranslations<'Enum'>>;
type ValidationTranslator = ReturnType<typeof useTranslations<'Validation'>>;

/** Message key of each role under Enum.role / Enum.roleDescription */
export const ROLE_KEY: Record<Role, string> = {
  [Role.ROLE_UNSPECIFIED]: 'unspecified',
  [Role.ROLE_SUPER_ADMIN]: 'superAdmin',
  [Role.ROLE_ADMIN]: 'admin',
  [Role.ROLE_LEADER]: 'leader',
  [Role.ROLE_MEMBER]: 'member',
  [Role.ROLE_ASSOCIATE]: 'associate',
  [Role.ROLE_PARTNER]: 'partner',
  [Role.UNRECOGNIZED]: 'unknown',
};

// Roles a tenant can grant
const TENANT_ROLES = [
  Role.ROLE_ADMIN,
  Role.ROLE_LEADER,
  Role.ROLE_MEMBER,
  Role.ROLE_ASSOCIATE,
  Role.ROLE_PARTNER,
];

// The tenant that runs the platform alone has super admins
const SENTINEZ_ROLES = [Role.ROLE_SUPER_ADMIN, ...TENANT_ROLES];

// Loose check before the lookup; the backend matches the exact address
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function roleLabel(t: RoleTranslator, role: Role): string {
  return t(`role.${ROLE_KEY[role] ?? 'unknown'}` as Parameters<RoleTranslator>[0]);
}

export function createEmptyMemberForm(): MemberFormValue {
  return { email: '', roles: [Role.ROLE_ASSOCIATE], partnerAccess: { grants: [] } };
}

/** Member (API) and the email of its user -> form value */
export function memberFormOf(m: Member, email: string): MemberFormValue {
  return {
    email,
    roles: [...m.roles],
    partnerAccess: { grants: [...(m.partnerAccess?.grants ?? [])] },
  };
}

/** Form value -> the roles and access of CreateMember / UpdateMember */
export function memberGrantOf(f: MemberFormValue): {
  roles: Role[];
  partnerAccess: PartnerAccess | undefined;
} {
  // the backend refuses an access without the partner role
  const partner = f.roles.includes(Role.ROLE_PARTNER);
  return { roles: f.roles, partnerAccess: partner ? f.partnerAccess : undefined };
}

/** Returns an error message, or null when the invite form is valid */
export function validateMemberForm(f: MemberFormValue, t: ValidationTranslator): string | null {
  if (!EMAIL_RE.test(f.email.trim())) {
    return t('email');
  }
  return validateMemberRoles(f.roles, t);
}

/** CreateMemberRequest / UpdateMemberRequest: roles min_items 1 */
export function validateMemberRoles(roles: Role[], t: ValidationTranslator): string | null {
  return roles.length === 0 ? t('rolesRequired') : null;
}

export function MemberFields({
  value,
  tenantId,
  onChange,
  idPrefix,
  emailReadOnly = false,
}: {
  value: MemberFormValue;
  /** The tenant of the member: it tells the roles there are */
  tenantId: string;
  onChange: (patch: Partial<MemberFormValue>) => void;
  idPrefix: string;
  emailReadOnly?: boolean;
}) {
  const t = useTranslations('Members');
  const te = useTranslations('Enum');
  const sentinez = tenantId === SENTINEZ_TENANT_ID;
  const assignable = sentinez ? SENTINEZ_ROLES : TENANT_ROLES;

  // an integration is a partner and nothing else
  const toggleRole = (role: Role, checked: boolean) => {
    const others = value.roles.filter(
      (r) => r !== role && (r === Role.ROLE_PARTNER) === (role === Role.ROLE_PARTNER),
    );
    onChange({
      roles: checked
        ? assignable.filter((r) => r === role || others.includes(r))
        : value.roles.filter((r) => r !== role),
    });
  };

  return (
    <div className="grid gap-6">
      <div className="grid gap-2">
        <Label htmlFor={`${idPrefix}-email`}>{t('email')}</Label>
        <Input
          id={`${idPrefix}-email`}
          type="email"
          placeholder={t('emailPlaceholder')}
          spellCheck={false}
          autoComplete="off"
          readOnly={emailReadOnly}
          disabled={emailReadOnly}
          value={value.email}
          onChange={(e) => onChange({ email: e.target.value })}
        />
        {!emailReadOnly && <p className="text-sm text-muted-foreground">{t('emailDescription')}</p>}
      </div>

      <div className="grid gap-3">
        <Label>{t('roles')}</Label>
        {sentinez && <p className="text-sm text-muted-foreground">{t('sentinezRoles')}</p>}
        {assignable.map((role) => {
          const key = ROLE_KEY[role];
          const id = `${idPrefix}-role-${key}`;
          return (
            <div key={role} className="flex items-start gap-3">
              <Checkbox
                id={id}
                checked={value.roles.includes(role)}
                onCheckedChange={(c) => toggleRole(role, c === true)}
              />
              <div className="grid gap-1">
                <Label htmlFor={id}>{roleLabel(te, role)}</Label>
                <p className="text-sm text-muted-foreground">
                  {te(`roleDescription.${key}` as Parameters<RoleTranslator>[0])}
                </p>
              </div>
            </div>
          );
        })}
      </div>

      {value.roles.includes(Role.ROLE_PARTNER) && (
        <PartnerAccessFields
          value={value.partnerAccess}
          onChange={(partnerAccess) => onChange({ partnerAccess })}
          idPrefix={idPrefix}
        />
      )}
    </div>
  );
}
