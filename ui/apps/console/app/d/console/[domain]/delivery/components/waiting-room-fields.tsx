'use client';

import { useTranslations } from 'next-intl';

import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { Textarea } from '@sentinez/ui/components/textarea';
import { WaitingRoomRule } from '@sentinez/proto/sentinez/apps/delivery/v1/model';
import { Expression } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import { FieldGrid } from '@/components/field-grid';
import { createEmptyExpression, withoutConditionTags } from '@/lib/type/rule-expr';
import {
  DEFAULT_PRIORITY,
  RuleCommonFields,
  type ValidationTranslator,
} from '../../security/components';
import { DURATION_RE } from '../../security/components/rate-limit-fields';

/** A waiting room rule, as its form edits it */
export interface WaitingRoomRuleFormValue {
  name: string;
  description: string;
  priority: number;
  status: Status;
  expr: Expression;
  maxConcurrent: number;
  /** Go duration string, e.g. "5m" */
  sessionDuration: string;
  /** Go duration string, e.g. "10s" */
  refreshInterval: string;
  message: string;
}

// The lengths of the name, description and message, as the proto bounds them
const NAME_MAX_LEN = 128;
const DESCRIPTION_MAX_LEN = 512;
const MESSAGE_MAX_LEN = 512;

// The defaults of the edge (sznormalize)
const DEFAULT_MAX_CONCURRENT = 500;
const DEFAULT_SESSION_DURATION = '5m';
const DEFAULT_REFRESH_INTERVAL = '10s';

export function createEmptyWaitingRoomRuleForm(): WaitingRoomRuleFormValue {
  return {
    name: '',
    description: '',
    priority: DEFAULT_PRIORITY,
    status: Status.STATUS_ACTIVE,
    expr: createEmptyExpression(),
    maxConcurrent: DEFAULT_MAX_CONCURRENT,
    sessionDuration: DEFAULT_SESSION_DURATION,
    refreshInterval: DEFAULT_REFRESH_INTERVAL,
    message: '',
  };
}

/** WaitingRoomRule (API) -> form value; the edge defaults for what it leaves out */
export function waitingRoomRuleFormOf(r: WaitingRoomRule): WaitingRoomRuleFormValue {
  return {
    name: r.name,
    description: r.description,
    priority: r.priority || DEFAULT_PRIORITY,
    status: r.status || Status.STATUS_ACTIVE,
    expr: r.expr ?? createEmptyExpression(),
    maxConcurrent: r.maxConcurrent || DEFAULT_MAX_CONCURRENT,
    sessionDuration: r.sessionDuration || DEFAULT_SESSION_DURATION,
    refreshInterval: r.refreshInterval || DEFAULT_REFRESH_INTERVAL,
    message: r.message,
  };
}

/**
 * Form value -> WaitingRoomRule (API); a waiting room carries no condition
 * tags. The server gives a new rule its id.
 */
export function waitingRoomRuleOf(f: WaitingRoomRuleFormValue, id = ''): WaitingRoomRule {
  return WaitingRoomRule.fromPartial({
    id,
    name: f.name.trim(),
    description: f.description.trim(),
    priority: f.priority,
    status: f.status,
    expr: withoutConditionTags(f.expr),
    maxConcurrent: f.maxConcurrent,
    sessionDuration: f.sessionDuration.trim(),
    refreshInterval: f.refreshInterval.trim(),
    message: f.message.trim(),
  });
}

// A positive Go duration: the edge refuses a zero one
const positiveDuration = (v: string) => DURATION_RE.test(v.trim()) && /[1-9]/.test(v);

/** Returns an error message, or null when the form is valid */
export function validateWaitingRoomRuleForm(
  f: WaitingRoomRuleFormValue,
  t: ValidationTranslator,
): string | null {
  if (!f.name.trim() || !f.description.trim()) return t('nameDescriptionRequired');
  if (f.name.trim().length > NAME_MAX_LEN || f.description.trim().length > DESCRIPTION_MAX_LEN) {
    return t('ruleTooLong', { name: NAME_MAX_LEN, description: DESCRIPTION_MAX_LEN });
  }
  if (!Number.isInteger(f.maxConcurrent) || f.maxConcurrent < 1) {
    return t('roomMaxConcurrent');
  }
  if (!positiveDuration(f.sessionDuration)) {
    return t('roomSessionDuration');
  }
  if (!positiveDuration(f.refreshInterval)) {
    return t('roomRefreshInterval');
  }
  if (f.message.trim().length > MESSAGE_MAX_LEN) {
    return t('roomMessageTooLong', { max: MESSAGE_MAX_LEN });
  }
  return null;
}

interface Props {
  value: WaitingRoomRuleFormValue;
  onChange: (patch: Partial<WaitingRoomRuleFormValue>) => void;
  idPrefix?: string;
}

/**
 * Form fields of a waiting room rule (apps.delivery.v1.WaitingRoomRule):
 * the requests its conditions match share a room of a limit of active
 * visitors, its durations and the message of its waiting page.
 */
export function WaitingRoomRuleFields({ value, onChange, idPrefix = 'waiting-room' }: Props) {
  const t = useTranslations('WaitingRoomFields');

  return (
    <div className="flex flex-col gap-4">
      <RuleCommonFields
        idPrefix={idPrefix}
        value={value}
        onChange={onChange}
        nameMaxLength={NAME_MAX_LEN}
        descriptionMaxLength={DESCRIPTION_MAX_LEN}
      />
      <FieldGrid cols={3}>
        <div className="grid grid-cols-1 gap-2 content-start">
          <Label htmlFor={`${idPrefix}-max-concurrent`}>{t('maxConcurrent')}</Label>
          <Input
            id={`${idPrefix}-max-concurrent`}
            type="number"
            inputMode="numeric"
            min={1}
            step={1}
            value={Number.isNaN(value.maxConcurrent) ? '' : value.maxConcurrent}
            onChange={(e) => onChange({ maxConcurrent: e.target.valueAsNumber })}
          />
          <p className="text-sm text-muted-foreground">{t('maxConcurrentHint')}</p>
        </div>
        <div className="grid grid-cols-1 gap-2 content-start">
          <Label htmlFor={`${idPrefix}-session`}>{t('sessionDuration')}</Label>
          <Input
            id={`${idPrefix}-session`}
            placeholder={DEFAULT_SESSION_DURATION}
            spellCheck={false}
            autoComplete="off"
            value={value.sessionDuration}
            onChange={(e) => onChange({ sessionDuration: e.target.value })}
          />
          <p className="text-sm text-muted-foreground">{t('sessionDurationHint')}</p>
        </div>
        <div className="grid grid-cols-1 gap-2 content-start">
          <Label htmlFor={`${idPrefix}-refresh`}>{t('refreshInterval')}</Label>
          <Input
            id={`${idPrefix}-refresh`}
            placeholder={DEFAULT_REFRESH_INTERVAL}
            spellCheck={false}
            autoComplete="off"
            value={value.refreshInterval}
            onChange={(e) => onChange({ refreshInterval: e.target.value })}
          />
          <p className="text-sm text-muted-foreground">{t('refreshIntervalHint')}</p>
        </div>
      </FieldGrid>
      <div className="grid grid-cols-1 gap-2">
        <Label htmlFor={`${idPrefix}-message`}>{t('message')}</Label>
        <Textarea
          id={`${idPrefix}-message`}
          rows={2}
          maxLength={MESSAGE_MAX_LEN}
          placeholder={t('messagePlaceholder')}
          value={value.message}
          onChange={(e) => onChange({ message: e.target.value })}
        />
      </div>
    </div>
  );
}
