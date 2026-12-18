'use client';

import { useTranslations } from 'next-intl';
import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { Textarea } from '@sentinez/ui/components/textarea';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@sentinez/ui/components/select';
import { Expression } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import { FieldGrid } from '@/components/field-grid';
import { useConditionSchema } from '@/hooks/use-condition-schema';
import { useSecurityOptions } from '@/hooks/use-security-options';
import type { SelectOption } from '@/lib/type/security';
import { QueryBuilder } from './query-builder';

export function OptionSelect<T extends number>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: SelectOption<T>[];
  onChange: (v: T) => void;
}) {
  const selected = options.find((o) => o.value === value);
  return (
    <div className="grid grid-cols-1 gap-2 content-start">
      <Label>{label}</Label>
      <Select value={String(value)} onValueChange={(v) => onChange(Number(v) as T)}>
        <SelectTrigger className="w-full">
          {/* the value is a flex box, which cannot end its text with an ellipsis */}
          <SelectValue>
            <span className="truncate">{selected?.label}</span>
          </SelectValue>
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

/** What every rule form edits */
export interface RuleCommonValue {
  name: string;
  description: string;
  priority: number;
  status: Status;
  expr: Expression;
}

/** The name, description, status, priority and condition of a rule form */
export function RuleCommonFields({
  value,
  onChange,
  idPrefix,
  tags,
  nameMaxLength,
  descriptionMaxLength,
}: {
  value: RuleCommonValue;
  onChange: (patch: Partial<RuleCommonValue>) => void;
  idPrefix: string;
  /** Whether the conditions take tags */
  tags?: boolean;
  nameMaxLength?: number;
  descriptionMaxLength?: number;
}) {
  const t = useTranslations('RuleFields');
  const options = useSecurityOptions();
  const schema = useConditionSchema();
  // keep a rule's existing custom priority selectable
  const priorityOptions = options.priorityOptions.some((o) => o.value === value.priority)
    ? options.priorityOptions
    : [...options.priorityOptions, options.customPriorityOption(value.priority)];

  return (
    <>
      <div className="grid gap-2">
        <Label htmlFor={`${idPrefix}-name`}>{t('name')}</Label>
        <Input
          id={`${idPrefix}-name`}
          placeholder={t('namePlaceholder')}
          maxLength={nameMaxLength}
          value={value.name}
          onChange={(e) => onChange({ name: e.target.value })}
        />
      </div>
      <div className="grid gap-2">
        <Label htmlFor={`${idPrefix}-description`}>{t('description')}</Label>
        <Textarea
          id={`${idPrefix}-description`}
          placeholder={t('description')}
          maxLength={descriptionMaxLength}
          value={value.description}
          onChange={(e) => onChange({ description: e.target.value })}
        />
      </div>

      <FieldGrid>
        <OptionSelect
          label={t('status')}
          value={value.status}
          options={options.statusOptions}
          onChange={(status) => onChange({ status })}
        />
        <OptionSelect
          label={t('priority')}
          value={value.priority}
          options={priorityOptions}
          onChange={(priority) => onChange({ priority })}
        />
      </FieldGrid>

      <div className="grid gap-2 mt-2">
        <Label>{t('conditionLogic')}</Label>
        <QueryBuilder
          value={value.expr}
          onValueChange={(expr) => onChange({ expr })}
          schema={schema}
          tags={tags}
        />
      </div>
    </>
  );
}
