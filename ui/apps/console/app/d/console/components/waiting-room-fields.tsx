'use client';

import { useTranslations } from 'next-intl';

import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { Textarea } from '@sentinez/ui/components/textarea';
import { TrafficControl, WaitingRoom } from '@sentinez/proto/sentinez/dmz/edge/v1/setting';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import { FieldGrid } from '@/components/field-grid';
import { DURATION_RE } from '../[domain]/security/components/rate-limit-fields';
import { SwitchField } from '../[domain]/security/components/ruleset-rules';

type ValidationTranslator = ReturnType<typeof useTranslations<'Validation'>>;

/** The waiting room of a resource, as its form edits it */
export interface WaitingRoomFormValue {
  enabled: boolean;
  maxConcurrent: number;
  /** Go duration string, e.g. "5m" */
  sessionDuration: string;
  /** Go duration string, e.g. "10s" */
  refreshInterval: string;
  message: string;
}

// The message of the waiting page, as the proto bounds it
const MESSAGE_MAX_LEN = 512;

/** The waiting room of a resource (API) -> form value; the edge defaults when it has none */
export function waitingRoomFormOf(room: WaitingRoom | undefined): WaitingRoomFormValue {
  return {
    enabled: room?.status === Status.STATUS_ACTIVE,
    maxConcurrent: room?.maxConcurrent || 500,
    sessionDuration: room?.sessionDuration || '5m',
    refreshInterval: room?.refreshInterval || '10s',
    message: room?.message ?? '',
  };
}

/** Form value -> the traffic control of a resource (API) */
export function trafficControlOf(f: WaitingRoomFormValue): TrafficControl {
  return TrafficControl.fromPartial({
    waitingRoom: {
      status: f.enabled ? Status.STATUS_ACTIVE : Status.STATUS_DISABLE,
      maxConcurrent: f.maxConcurrent,
      sessionDuration: f.sessionDuration.trim(),
      refreshInterval: f.refreshInterval.trim(),
      message: f.message.trim(),
    },
  });
}

// A positive Go duration: the edge refuses a zero one
const positiveDuration = (v: string) => DURATION_RE.test(v.trim()) && /[1-9]/.test(v);

/** Returns an error message, or null when the form is valid */
export function validateWaitingRoomForm(
  f: WaitingRoomFormValue,
  t: ValidationTranslator,
): string | null {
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
  value: WaitingRoomFormValue;
  onChange: (patch: Partial<WaitingRoomFormValue>) => void;
  idPrefix?: string;
}

/** The fields of the waiting room: on or off, its limit, its durations and its message */
export function WaitingRoomFields({ value, onChange, idPrefix = 'waiting-room' }: Props) {
  const t = useTranslations('WaitingRoomFields');

  return (
    <div className="flex flex-col gap-4">
      <SwitchField
        id={`${idPrefix}-enabled`}
        label={t('enabled')}
        hint={t('enabledHint')}
        checked={value.enabled}
        onChange={(enabled) => onChange({ enabled })}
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
            placeholder="5m"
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
            placeholder="10s"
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
