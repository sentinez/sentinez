'use client';

import { Expression } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { CDNRule } from '@sentinez/proto/sentinez/apps/delivery/v1/model';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import { createEmptyExpression, withoutConditionTags } from '@/lib/type/rule-expr';
import {
  DEFAULT_PRIORITY,
  RuleCommonFields,
  type ValidationTranslator,
} from '../../security/components';

/** A CDN rule, as its form edits it */
export interface CDNRuleFormValue {
  name: string;
  description: string;
  priority: number;
  status: Status;
  expr: Expression;
}

// The lengths of the name and description, as the proto bounds them
const NAME_MAX_LEN = 128;
const DESCRIPTION_MAX_LEN = 512;

export function createEmptyCDNRuleForm(): CDNRuleFormValue {
  return {
    name: '',
    description: '',
    priority: DEFAULT_PRIORITY,
    status: Status.STATUS_ACTIVE,
    expr: createEmptyExpression(),
  };
}

/** CDNRule (API) -> form value */
export function cdnRuleFormOf(r: CDNRule): CDNRuleFormValue {
  return {
    name: r.name,
    description: r.description,
    priority: r.priority || DEFAULT_PRIORITY,
    status: r.status || Status.STATUS_ACTIVE,
    expr: r.expr ?? createEmptyExpression(),
  };
}

/**
 * Form value -> CDNRule (API); a CDN rule carries no condition tags. The
 * server gives a new rule its id.
 */
export function cdnRuleOf(f: CDNRuleFormValue, id = ''): CDNRule {
  return CDNRule.fromPartial({
    id,
    name: f.name.trim(),
    description: f.description.trim(),
    priority: f.priority,
    status: f.status,
    expr: withoutConditionTags(f.expr),
  });
}

/** Returns an error message, or null when the form is valid */
export function validateCDNRuleForm(f: CDNRuleFormValue, t: ValidationTranslator): string | null {
  if (!f.name.trim() || !f.description.trim()) return t('nameDescriptionRequired');
  if (f.name.trim().length > NAME_MAX_LEN || f.description.trim().length > DESCRIPTION_MAX_LEN) {
    return t('ruleTooLong', { name: NAME_MAX_LEN, description: DESCRIPTION_MAX_LEN });
  }
  return null;
}

interface Props {
  value: CDNRuleFormValue;
  onChange: (patch: Partial<CDNRuleFormValue>) => void;
  idPrefix?: string;
}

/**
 * Form fields of a CDN rule (apps.delivery.v1.CDNRule): the edge caches
 * the GET requests its conditions match.
 */
export function CDNRuleFields({ value, onChange, idPrefix = 'cdn-rule' }: Props) {
  return (
    <RuleCommonFields
      idPrefix={idPrefix}
      value={value}
      onChange={onChange}
      nameMaxLength={NAME_MAX_LEN}
      descriptionMaxLength={DESCRIPTION_MAX_LEN}
    />
  );
}
