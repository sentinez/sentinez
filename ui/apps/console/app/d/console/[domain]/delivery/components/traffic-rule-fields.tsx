'use client';

import { useTranslations } from 'next-intl';

import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { Expression, TrafficActionType } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { TrafficRule } from '@sentinez/proto/sentinez/apps/delivery/v1/model';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import { FieldGrid } from '@/components/field-grid';
import { useSecurityOptions } from '@/hooks/use-security-options';
import { createEmptyExpression, withoutConditionTags } from '@/lib/type/rule-expr';
import { HEADER_NAME_RE, LOCATION_RE } from '@/lib/type/edge';
import type { SelectOption } from '@/lib/type/security';
import {
  DEFAULT_PRIORITY,
  KeyValueRows,
  OptionSelect,
  RuleCommonFields,
  paramsOfRows,
  rowsOfParams,
  type ParamRow,
  type ValidationTranslator,
} from '../../security/components';

/** A traffic rule, as its form edits it */
export interface TrafficRuleFormValue {
  name: string;
  description: string;
  priority: number;
  status: Status;
  action: TrafficActionType;
  /** The target of a redirect, the location of a route */
  location: string;
  /** The status of a redirect */
  redirectStatus: number;
  /** The upstream headers of Modify Header */
  headers: ParamRow[];
  expr: Expression;
}

/** The redirect statuses the edge answers with; others fall back to 302 */
const REDIRECT_STATUSES = [301, 302, 303, 307, 308] as const;

const DEFAULT_REDIRECT_STATUS = 302;

// The lengths of the name and description, as the proto bounds them
const NAME_MAX_LEN = 128;
const DESCRIPTION_MAX_LEN = 512;

export function createEmptyTrafficRuleForm(): TrafficRuleFormValue {
  return {
    name: '',
    description: '',
    priority: DEFAULT_PRIORITY,
    status: Status.STATUS_ACTIVE,
    action: TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT,
    location: '',
    redirectStatus: DEFAULT_REDIRECT_STATUS,
    headers: [],
    expr: createEmptyExpression(),
  };
}

/** TrafficRule (API) -> form value */
export function trafficRuleFormOf(r: TrafficRule): TrafficRuleFormValue {
  const params = r.actionParams ?? {};
  const action = r.action || TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT;
  return {
    name: r.name,
    description: r.description,
    priority: r.priority || DEFAULT_PRIORITY,
    status: r.status || Status.STATUS_ACTIVE,
    action,
    location: typeof params.location === 'string' ? params.location : '',
    redirectStatus: Number(params.status) || DEFAULT_REDIRECT_STATUS,
    headers:
      action === TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER ? rowsOfParams(params) : [],
    expr: r.expr ?? createEmptyExpression(),
  };
}

/** The params of the action of f */
function paramsOf(f: TrafficRuleFormValue): { [key: string]: unknown } | undefined {
  switch (f.action) {
    case TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT:
      return { location: f.location.trim(), status: f.redirectStatus };
    case TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO:
      return { location: f.location.trim() };
    case TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER:
      return paramsOfRows(f.headers);
    default:
      return undefined;
  }
}

/**
 * Form value -> TrafficRule (API); a traffic rule carries no condition
 * tags. The server gives a new rule its id.
 */
export function trafficRuleOf(f: TrafficRuleFormValue, id = ''): TrafficRule {
  return TrafficRule.fromPartial({
    id,
    name: f.name.trim(),
    description: f.description.trim(),
    priority: f.priority,
    status: f.status,
    expr: withoutConditionTags(f.expr),
    action: f.action,
    actionParams: paramsOf(f),
  });
}

// A redirect target: a path of the domain, or an http(s) URL
const validRedirect = (v: string) =>
  !/[\r\n]/.test(v) && (LOCATION_RE.test(v) || /^https?:\/\/[^\s/]+/i.test(v));

/** Returns an error message, or null when the form is valid */
export function validateTrafficRuleForm(
  f: TrafficRuleFormValue,
  t: ValidationTranslator,
): string | null {
  if (!f.name.trim() || !f.description.trim()) return t('nameDescriptionRequired');
  if (f.name.trim().length > NAME_MAX_LEN || f.description.trim().length > DESCRIPTION_MAX_LEN) {
    return t('trafficRuleTooLong', { name: NAME_MAX_LEN, description: DESCRIPTION_MAX_LEN });
  }
  const location = f.location.trim();
  switch (f.action) {
    case TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT:
      return validRedirect(location) ? null : t('redirectLocation');
    case TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO:
      return LOCATION_RE.test(location) ? null : t('location');
    case TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER: {
      const params = paramsOfRows(f.headers);
      if (!params) return t('keyValueRequired');
      const bad = Object.keys(params).find((name) => !HEADER_NAME_RE.test(name));
      return bad ? t('headerName', { name: bad }) : null;
    }
    default:
      return t('actionValueRequired');
  }
}

interface Props {
  value: TrafficRuleFormValue;
  onChange: (patch: Partial<TrafficRuleFormValue>) => void;
  idPrefix?: string;
  /** The locations of the resource, offered to Route To */
  locations?: string[];
}

/** Form fields of a traffic rule (apps.delivery.v1.TrafficRule) */
export function TrafficRuleFields({
  value,
  onChange,
  idPrefix = 'traffic-rule',
  locations,
}: Props) {
  const t = useTranslations('TrafficRuleFields');
  const options = useSecurityOptions();
  const statusOptions: SelectOption<number>[] = REDIRECT_STATUSES.map((code) => ({
    label: String(code),
    value: code,
    description: t(`redirectStatusDescription.s${code}`),
  }));
  const isRedirect = value.action === TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT;
  const isRoute = value.action === TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO;
  const isHeader = value.action === TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER;
  const locationsId = `${idPrefix}-locations`;

  return (
    <div className="flex flex-col gap-4">
      <RuleCommonFields
        idPrefix={idPrefix}
        value={value}
        onChange={onChange}
        nameMaxLength={NAME_MAX_LEN}
        descriptionMaxLength={DESCRIPTION_MAX_LEN}
      />

      <FieldGrid>
        <OptionSelect
          label={t('action')}
          value={value.action}
          options={options.trafficActionTypeOptions}
          onChange={(action) => onChange({ action })}
        />
        {(isRedirect || isRoute) && (
          <div className="grid grid-cols-1 gap-2 content-start">
            <Label htmlFor={`${idPrefix}-location`}>{t('location')}</Label>
            <Input
              id={`${idPrefix}-location`}
              placeholder={isRedirect ? 'https://example.com/new' : '/api'}
              spellCheck={false}
              autoComplete="off"
              list={isRoute && locations?.length ? locationsId : undefined}
              value={value.location}
              onChange={(e) => onChange({ location: e.target.value })}
            />
            <p className="text-sm text-muted-foreground">
              {isRedirect ? t('redirectLocationHint') : t('routeLocationHint')}
            </p>
            {isRoute && locations?.length ? (
              <datalist id={locationsId}>
                {locations.map((l) => (
                  <option key={l} value={l} />
                ))}
              </datalist>
            ) : null}
          </div>
        )}
        {isRedirect && (
          <OptionSelect
            label={t('redirectStatus')}
            value={value.redirectStatus}
            options={statusOptions}
            onChange={(redirectStatus) => onChange({ redirectStatus })}
          />
        )}
      </FieldGrid>

      {isHeader && (
        <KeyValueRows
          idPrefix={idPrefix}
          rows={value.headers}
          onChange={(headers) => onChange({ headers })}
          keyLabel={t('headerName')}
          keyPlaceholder="X-Custom-Header"
          valuePlaceholder={t('headerValuePlaceholder')}
        />
      )}
    </div>
  );
}
