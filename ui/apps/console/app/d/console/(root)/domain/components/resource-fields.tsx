'use client';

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
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { useTranslations } from 'next-intl';
import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import type { CreateResourceRequest } from '@sentinez/proto/sentinez/apps/platform/v1/platform';
import {
  BalanceStrategy,
  ProxyProtocol,
  TlsMode,
  type Upstream,
} from '@sentinez/proto/sentinez/dmz/edge/v1/types';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import {
  DOMAIN_RE,
  NAMESPACE_RE,
  LOCATION_RE,
  NAME_RE,
  PROTOCOL_LABEL,
  UPSTREAM_RE,
  protocolOf,
} from '@/lib/type/edge';
import { FieldGrid } from '@/components/field-grid';
import { FormSection } from '@/components/form-section';
import { useTlsModes } from '@/hooks/use-tls-modes';

export interface OriginRow {
  server: string;
  protocol: ProxyProtocol;
  /** Connections the edge opens to it at most, 0 for the edge default (SZ_UPSTREAM_MAX_CONNS) */
  maxConns: number;
}

/** An origin to fill in: HTTPS, the edge default connection bound */
export const newOriginRow = (): OriginRow => ({
  server: '',
  protocol: ProxyProtocol.PROXY_PROTOCOL_HTTPS,
  maxConns: 0,
});

/** API upstream -> origin row, its connection bound kept */
export const originRowOf = (u: Upstream): OriginRow => ({
  server: u.server,
  protocol: protocolOf(u.protocol),
  maxConns: u.maxConns,
});

/** Origin row -> API upstream */
export const upstreamOf = (o: OriginRow): Upstream => ({
  server: o.server.trim(),
  protocol: o.protocol,
  maxConns: o.maxConns,
});

export interface ResourceFormValue {
  resourceName: string;
  /** The edge serves the resource at <namespace>.<SZ_EDGE_DOMAIN>; fixed once stored */
  resourceNamespace: string;
  /** Optional custom domain, served besides the internal one */
  resourceDomain: string;
  status: Status;
  /** Kept active only when the certificates of the domain fit it (see the backend) */
  tlsMode: TlsMode;
  /** Path the origins serve, e.g. "/" */
  location: string;
  /** Empty means the backend applies its default edge setting */
  origins: OriginRow[];
}

interface Option<T extends number> {
  label: string;
  value: T;
  description?: string;
}

type FieldsTranslator = ReturnType<typeof useTranslations<'ResourceFields'>>;
type StatusTranslator = ReturnType<typeof useTranslations<'Enum.status'>>;
type ValidationTranslator = ReturnType<typeof useTranslations<'Validation'>>;

/** The statuses a resource can be asked to take */
export const statusOptions = (t: FieldsTranslator, ts: StatusTranslator): Option<Status>[] => [
  {
    label: ts('active'),
    value: Status.STATUS_ACTIVE,
    description: t('statusActiveDescription'),
  },
  {
    label: ts('disable'),
    value: Status.STATUS_DISABLE,
    description: t('statusDisableDescription'),
  },
];

export function createEmptyResourceForm(): ResourceFormValue {
  return {
    resourceName: '',
    resourceNamespace: '',
    resourceDomain: '',
    status: Status.STATUS_ACTIVE,
    tlsMode: TlsMode.TLS_MODE_UNSPECIFIED,
    location: '/',
    origins: [],
  };
}

/** Resource (API) -> form value */
export function resourceFormOf(r: Resource): ResourceFormValue {
  const loc = r.locations?.[0];
  return {
    resourceName: r.name ?? '',
    resourceNamespace: r.namespace ?? '',
    resourceDomain: r.domain ?? '',
    status: r.status || Status.STATUS_ACTIVE,
    tlsMode: r.tlsMode,
    location: loc?.location || '/',
    origins: (loc?.proxyPass ?? []).map(originRowOf),
  };
}

/** The namespace of the form as the API stores it: trimmed, lower case */
const namespaceOf = (f: ResourceFormValue) => f.resourceNamespace.trim().toLowerCase();

/** Form value -> CreateResourceRequest (API) for a resource of `tenantId` */
export function resourceOf(f: ResourceFormValue, tenantId: string): CreateResourceRequest {
  const origins = f.origins.filter((o) => o.server.trim());
  return {
    status: f.status,
    tenantId,
    resource: {
      name: f.resourceName.trim(),
      // the edge keys the resource by it, served at <namespace>.<SZ_EDGE_DOMAIN>
      namespace: namespaceOf(f),
      // the edge also serves the requests of this domain with it
      domain: f.resourceDomain.trim().toLowerCase(),
      // assigned by the API
      id: '',
      tlsMode: f.tlsMode,
      locations:
        origins.length === 0
          ? []
          : [
              {
                location: f.location.trim(),
                proxyRewrite: '/',
                proxyPass: origins.map(upstreamOf),
                balanceStrategy: BalanceStrategy.BALANCE_STRATEGY_ROUND_ROBIN,
                proxySetHeaders: {},
              },
            ],
    },
  };
}

/** Returns an error message, or null when the form is valid */
export function validateResourceForm(f: ResourceFormValue, t: ValidationTranslator): string | null {
  if (!NAME_RE.test(f.resourceName.trim())) {
    return t('resourceName');
  }
  if (!NAMESPACE_RE.test(namespaceOf(f))) {
    return t('resourceNamespace');
  }
  const domain = f.resourceDomain.trim();
  if (domain && !DOMAIN_RE.test(domain)) {
    return t('resourceDomain');
  }
  const origins = f.origins.filter((o) => o.server.trim());
  if (origins.length === 0) return null;
  if (!LOCATION_RE.test(f.location.trim())) {
    return t('location');
  }
  const bad = origins.find((o) => !UPSTREAM_RE.test(o.server.trim()));
  if (bad) {
    return t('origin', { server: bad.server });
  }
  return null;
}

export function OptionSelect<T extends number>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: Option<T>[];
  onChange: (v: T) => void;
}) {
  const selected = options.find((o) => o.value === value);
  return (
    <div className="grid grid-cols-1 gap-2 content-start">
      <Label>{label}</Label>
      <Select value={String(value)} onValueChange={(v) => onChange(Number(v) as T)}>
        <SelectTrigger className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent position="popper" align="start">
          {options.map((o) => (
            <SelectItem key={o.value} value={String(o.value)}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {selected?.description && (
        <p className="text-sm text-muted-foreground">{selected.description}</p>
      )}
    </div>
  );
}

export function OriginRows({
  rows,
  onChange,
  idPrefix,
}: {
  rows: OriginRow[];
  onChange: (rows: OriginRow[]) => void;
  idPrefix: string;
}) {
  const t = useTranslations('ResourceFields');
  const patchRow = (i: number, patch: Partial<OriginRow>) =>
    onChange(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  return (
    <div className="flex flex-col gap-2">
      {rows.map((row, i) => (
        <div key={i} className="flex gap-2">
          <Select
            value={String(row.protocol)}
            onValueChange={(v) => patchRow(i, { protocol: Number(v) as ProxyProtocol })}
          >
            <SelectTrigger className="w-28 shrink-0" aria-label={t('protocol')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent position="popper" align="start">
              {PROTOCOL_LABEL.map((o) => (
                <SelectItem key={o.value} value={String(o.value)}>
                  {o.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Input
            id={`${idPrefix}-origin-${i}`}
            aria-label={t('originServer')}
            placeholder={t('originPlaceholder')}
            spellCheck={false}
            autoComplete="off"
            value={row.server}
            onChange={(e) => patchRow(i, { server: e.target.value })}
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('removeOrigin')}
            onClick={() => onChange(rows.filter((_, j) => j !== i))}
          >
            <Trash2Icon className="w-4 h-4" />
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="w-fit"
        onClick={() => onChange([...rows, newOriginRow()])}
      >
        <PlusIcon className="w-4 h-4" />
        {t('addOrigin')}
      </Button>
    </div>
  );
}

interface Props {
  value: ResourceFormValue;
  onChange: (patch: Partial<ResourceFormValue>) => void;
  idPrefix?: string;
}

/** Form fields matching v1CreateResourceRequest in tenant.swagger.json */
export function ResourceFields({ value, onChange, idPrefix = 'resource' }: Props) {
  const t = useTranslations('ResourceFields');
  const ts = useTranslations('Enum.status');
  const { options: tlsModes } = useTlsModes();
  const hasOrigins = value.origins.length > 0;

  // the name follows the namespace until it is typed in
  const changeNamespace = (resourceNamespace: string) =>
    onChange(
      value.resourceName === value.resourceNamespace
        ? { resourceNamespace, resourceName: resourceNamespace }
        : { resourceNamespace },
    );
  const addOrigin = () => onChange({ origins: [...value.origins, newOriginRow()] });

  return (
    <div className="flex flex-col gap-4">
      <FormSection title={t('generalTitle')} hint={t('generalHint')}>
        <FieldGrid>
          <div className="grid grid-cols-1 content-start gap-2">
            <Label htmlFor={`${idPrefix}-namespace`}>{t('namespace')}</Label>
            <Input
              id={`${idPrefix}-namespace`}
              placeholder="shop"
              spellCheck={false}
              autoComplete="off"
              autoFocus
              value={value.resourceNamespace}
              onChange={(e) => changeNamespace(e.target.value)}
            />
            <p className="text-sm text-muted-foreground">{t('namespaceHint')}</p>
          </div>
          <div className="grid grid-cols-1 content-start gap-2">
            <Label htmlFor={`${idPrefix}-domain`}>{t('domain')}</Label>
            <Input
              id={`${idPrefix}-domain`}
              placeholder="shop.example.com"
              spellCheck={false}
              autoComplete="off"
              value={value.resourceDomain}
              onChange={(e) => onChange({ resourceDomain: e.target.value })}
            />
            <p className="text-sm text-muted-foreground">{t('domainHint')}</p>
          </div>
          <div className="grid grid-cols-1 content-start gap-2">
            <Label htmlFor={`${idPrefix}-name`}>{t('name')}</Label>
            <Input
              id={`${idPrefix}-name`}
              placeholder="example-com"
              spellCheck={false}
              autoComplete="off"
              value={value.resourceName}
              onChange={(e) => onChange({ resourceName: e.target.value })}
            />
            <p className="text-sm text-muted-foreground">{t('nameHint')}</p>
          </div>
        </FieldGrid>
      </FormSection>

      <FormSection title={t('servingTitle')} hint={t('servingHint')}>
        <FieldGrid>
          <OptionSelect
            label={t('status')}
            value={value.status}
            options={statusOptions(t, ts)}
            onChange={(status) => onChange({ status })}
          />
          <OptionSelect
            label={t('tlsMode')}
            value={value.tlsMode}
            options={tlsModes}
            onChange={(tlsMode) => onChange({ tlsMode })}
          />
        </FieldGrid>
      </FormSection>

      <FormSection title={t('origin')} hint={t('originSectionHint')}>
        {hasOrigins ? (
          <>
            <FieldGrid>
              <div className="grid grid-cols-1 content-start gap-2">
                <Label htmlFor={`${idPrefix}-location`}>{t('location')}</Label>
                <Input
                  id={`${idPrefix}-location`}
                  placeholder="/"
                  spellCheck={false}
                  autoComplete="off"
                  className="font-mono"
                  value={value.location}
                  onChange={(e) => onChange({ location: e.target.value })}
                />
                <p className="text-sm text-muted-foreground">{t('locationHint')}</p>
              </div>
            </FieldGrid>
            <div className="grid gap-2">
              <Label>{t('originServers')}</Label>
              <OriginRows
                rows={value.origins}
                onChange={(origins) => onChange({ origins })}
                idPrefix={idPrefix}
              />
            </div>
          </>
        ) : (
          <div className="flex flex-col items-start gap-3 rounded-lg border border-dashed p-4 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-sm text-muted-foreground">{t('originEmpty')}</p>
            <Button type="button" variant="outline" size="sm" onClick={addOrigin}>
              <PlusIcon />
              {t('addOrigin')}
            </Button>
          </div>
        )}
      </FormSection>
    </div>
  );
}
