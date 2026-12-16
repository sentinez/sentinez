'use client';

import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { Button } from '@sentinez/ui/components/button';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { useTranslations } from 'next-intl';
import { SecRule } from '@sentinez/proto/sentinez/apps/security/v1/model';
import { Expression, SecurityActionType } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import type { SelectOption } from '@/lib/type/security';
import { useSecurityOptions } from '@/hooks/use-security-options';
import {
  createEmptyExpression,
  hasConditionTags,
  withoutConditionTags,
} from '@/lib/type/rule-expr';
import { FieldGrid } from '@/components/field-grid';
import { OptionSelect, RuleCommonFields } from './rule-common-fields';

export interface ParamRow {
  key: string;
  value: string;
}

export interface SecRuleFormValue {
  name: string;
  description: string;
  priority: number;
  status: Status;
  action: SecurityActionType;
  /** The tags of Set Tag, as key/value rows */
  actionParams: ParamRow[];
  expr: Expression;
}

export const DEFAULT_PRIORITY = 50;

/** Whether the action sets the tags of its conditions: only Set Tag does */
const setsConditionTags = (action: SecurityActionType) =>
  action === SecurityActionType.SECURITY_ACTION_TYPE_SET_TAG;

export type ValidationTranslator = ReturnType<typeof useTranslations<'Validation'>>;

/** Key/value rows -> action params, the rows with a key and a value */
export function paramsOfRows(rows: ParamRow[]): { [key: string]: string } | undefined {
  const entries = rows
    .filter((r) => r.key.trim() && r.value.trim())
    .map((r) => [r.key.trim(), r.value] as const);
  return entries.length ? Object.fromEntries(entries) : undefined;
}

/** Action params -> key/value rows */
export function rowsOfParams(params?: { [key: string]: unknown }): ParamRow[] {
  return Object.entries(params ?? {}).map(([key, value]) => ({ key, value: String(value) }));
}

export function createEmptySecRuleForm(): SecRuleFormValue {
  return {
    name: '',
    description: '',
    priority: DEFAULT_PRIORITY,
    status: Status.STATUS_ACTIVE,
    action: SecurityActionType.SECURITY_ACTION_TYPE_BLOCK,
    actionParams: [],
    expr: createEmptyExpression(),
  };
}

/** SecRule (API) -> form value */
export function secRuleFormOf(r: SecRule): SecRuleFormValue {
  const action = r.action || SecurityActionType.SECURITY_ACTION_TYPE_BLOCK;
  return {
    name: r.name,
    description: r.description,
    priority: r.priority || DEFAULT_PRIORITY,
    status: r.status || Status.STATUS_ACTIVE,
    action,
    actionParams: setsConditionTags(action) ? rowsOfParams(r.actionParams) : [],
    expr: r.expr ?? createEmptyExpression(),
  };
}

/**
 * Form value -> SecRule (API). The tags of the conditions are kept for Set
 * Tag only: the form keeps them while another action is picked, so picking
 * Set Tag again shows them.
 */
export function secRuleOf(f: SecRuleFormValue, id = ''): SecRule {
  return {
    id,
    name: f.name,
    description: f.description,
    priority: f.priority,
    status: f.status,
    expr: setsConditionTags(f.action) ? f.expr : withoutConditionTags(f.expr),
    action: f.action,
    actionParams: setsConditionTags(f.action) ? paramsOfRows(f.actionParams) : undefined,
    exprPreview: '', // filled by the server
  };
}

/**
 * Returns an error message, or null when the form is valid. Set Tag needs a
 * key and value, or a tag on one of its conditions.
 */
export function validateSecRuleForm(f: SecRuleFormValue, t: ValidationTranslator): string | null {
  if (!f.name || !f.description) return t('nameDescriptionRequired');
  if (!setsConditionTags(f.action) || paramsOfRows(f.actionParams) || hasConditionTags(f.expr)) {
    return null;
  }
  return t('keyValueRequired');
}

interface Props {
  value: SecRuleFormValue;
  onChange: (patch: Partial<SecRuleFormValue>) => void;
  idPrefix?: string;
  /** Restrict the selectable actions (defaults to every action type) */
  actionOptions?: SelectOption<SecurityActionType>[];
}

export function KeyValueRows({
  rows,
  onChange,
  keyLabel,
  keyPlaceholder,
  valuePlaceholder,
  idPrefix,
}: {
  rows: ParamRow[];
  onChange: (rows: ParamRow[]) => void;
  keyLabel: string;
  keyPlaceholder: string;
  valuePlaceholder: string;
  idPrefix: string;
}) {
  const t = useTranslations('SecRuleFields');
  const tc = useTranslations('Common');
  const list = rows.length ? rows : [{ key: '', value: '' }];
  const update = (i: number, patch: Partial<ParamRow>) =>
    onChange(list.map((r, idx) => (idx === i ? { ...r, ...patch } : r)));
  return (
    <div className="grid gap-2">
      <Label>{t('actionValue')}</Label>
      {list.map((r, i) => (
        <div key={i} className="grid grid-cols-[1fr_1fr_auto] gap-2 items-center">
          <Input
            aria-label={t('keyN', { key: keyLabel, n: i + 1 })}
            id={`${idPrefix}-key-${i}`}
            placeholder={keyPlaceholder}
            value={r.key}
            onChange={(e) => update(i, { key: e.target.value })}
          />
          <Input
            aria-label={t('valueN', { n: i + 1 })}
            placeholder={valuePlaceholder}
            value={r.value}
            onChange={(e) => update(i, { value: e.target.value })}
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={tc('remove')}
            disabled={list.length === 1 && !r.key && !r.value}
            onClick={() => onChange(list.filter((_, idx) => idx !== i))}
          >
            <Trash2Icon className="w-4 h-4" />
          </Button>
        </div>
      ))}
      <div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => onChange([...list, { key: '', value: '' }])}
        >
          <PlusIcon className="w-4 h-4" />
          {tc('add')}
        </Button>
      </div>
    </div>
  );
}

/** Form fields matching v1SecRule in security.swagger.json */
export function SecRuleFields({ value, onChange, idPrefix = 'rule', actionOptions }: Props) {
  const t = useTranslations('SecRuleFields');
  const options = useSecurityOptions();
  return (
    <div className="flex flex-col gap-4">
      <RuleCommonFields
        idPrefix={idPrefix}
        value={value}
        onChange={onChange}
        tags={setsConditionTags(value.action)}
      />

      <FieldGrid>
        <OptionSelect
          label={t('action')}
          value={value.action}
          options={actionOptions ?? options.actionTypeOptions}
          onChange={(action) => onChange({ action, actionParams: [] })}
        />
      </FieldGrid>

      {setsConditionTags(value.action) && (
        <KeyValueRows
          idPrefix={idPrefix}
          rows={value.actionParams}
          onChange={(actionParams) => onChange({ actionParams })}
          keyLabel={t('tagKey')}
          keyPlaceholder="tag-key"
          valuePlaceholder={t('tagValuePlaceholder')}
        />
      )}
    </div>
  );
}
