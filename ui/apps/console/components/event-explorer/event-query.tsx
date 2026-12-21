'use client';

import {
  Fragment,
  useId,
  useState,
  type ComponentProps,
  type FormEvent,
  type ReactNode,
} from 'react';
import { useTranslations } from 'next-intl';
import { CirclePlus, RotateCcw } from 'lucide-react';

import { Badge } from '@sentinez/ui/components/badge';
import { Button } from '@sentinez/ui/components/button';
import { Card, CardContent, CardHeader, CardTitle } from '@sentinez/ui/components/card';
import { Input } from '@sentinez/ui/components/input';
import { Popover, PopoverContent, PopoverTrigger } from '@sentinez/ui/components/popover';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@sentinez/ui/components/select';
import { errorOf, opsOf, withCondition } from './query';
import { filterParam, type FieldDef, type FieldFilter, type FilterOp } from './types';

interface Props {
  /** The fields a condition can be on */
  fields: FieldDef[];
  /** The conditions of the query, all of them */
  conditions: FieldFilter[];
  onChange: (conditions: FieldFilter[]) => void;
  /** The frequent values of a field, suggested for a condition */
  suggestionsOf: (field: string) => string[];
  /** Whether there is something to reset */
  canReset: boolean;
  onReset: () => void;
}

const PILL = 'h-6 max-w-full px-2.5 text-xs group-hover/condition:brightness-110';

/**
 * The query of the events: pills of a field, an operator and a value,
 * joined by AND. A click on a condition edits or deletes it.
 */
export function EventQuery({
  fields,
  conditions,
  onChange,
  suggestionsOf,
  canReset,
  onReset,
}: Props) {
  const t = useTranslations('Explorer');
  const put = (condition: FieldFilter, index?: number) =>
    onChange(withCondition(conditions, condition, index));

  return (
    <Card className="gap-2 py-4">
      <CardHeader className="flex items-center justify-between gap-2 px-3 sm:px-4">
        <CardTitle className="text-sm">{t('query.title')}</CardTitle>
        <Button
          variant="ghost"
          size="sm"
          disabled={!canReset}
          title={t('resetFiltersHint')}
          onClick={onReset}
        >
          <RotateCcw />
          {t('resetFilters')}
        </Button>
      </CardHeader>
      <CardContent className="flex flex-col items-start gap-2 px-3 sm:px-4">
        {conditions.length > 0 && (
          <div className="flex max-w-full flex-wrap items-center gap-2">
            {conditions.map((condition, i) => (
              <Fragment key={filterParam(condition)}>
                {i > 0 && <span className="text-xs text-muted-foreground">{t('query.and')}</span>}
                <ConditionPopover
                  fields={fields}
                  condition={condition}
                  suggestionsOf={suggestionsOf}
                  onApply={(next) => put(next, i)}
                  onDelete={() => onChange(conditions.filter((_, other) => other !== i))}
                >
                  <ConditionPills
                    field={fields.find((f) => f.name === condition.field)}
                    condition={condition}
                  />
                </ConditionPopover>
              </Fragment>
            ))}
          </div>
        )}
        <p className="text-xs text-muted-foreground">
          {t(conditions.length > 0 ? 'query.hint' : 'query.empty')}
        </p>
        <ConditionPopover fields={fields} suggestionsOf={suggestionsOf} onApply={put}>
          <Button variant="ghost" size="sm" className="-ml-2">
            <CirclePlus />
            {t('query.add')}
          </Button>
        </ConditionPopover>
      </CardContent>
    </Card>
  );
}

/** The trigger of the popover of a condition: its three pills */
function ConditionPills({
  field,
  condition,
  ...props
}: { field?: FieldDef; condition: FieldFilter } & ComponentProps<'button'>) {
  const t = useTranslations('Explorer');
  const op = t(`query.op.${condition.op ?? 'eq'}`);
  const value = field?.format?.(condition.value) ?? condition.value;
  return (
    <button
      type="button"
      {...props}
      title={`${field?.label ?? condition.field} ${op} ${value}`}
      className="group/condition flex max-w-full min-w-0 items-center gap-1 rounded-full outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      <Badge className={`${PILL} bg-blue-500/10 font-mono text-blue-600 dark:text-blue-400`}>
        {condition.field}
      </Badge>
      <Badge variant="secondary" className={PILL}>
        {op}
      </Badge>
      <Badge
        className={`${PILL} min-w-0 shrink bg-emerald-500/10 font-mono text-emerald-600 dark:text-emerald-400`}
      >
        <span className="truncate">{value}</span>
      </Badge>
    </button>
  );
}

type ConditionProps = {
  fields: FieldDef[];
  /** The condition edited, a new one without */
  condition?: FieldFilter;
  suggestionsOf: (field: string) => string[];
  onApply: (condition: FieldFilter) => void;
  onDelete?: () => void;
};

/** The form of a condition, in a popover its children open */
function ConditionPopover({
  children,
  onApply,
  ...form
}: ConditionProps & { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{children}</PopoverTrigger>
      <PopoverContent align="start" className="w-80 max-w-[calc(100vw-2rem)]">
        {/* mounted when the popover opens: the draft starts from the condition */}
        <ConditionForm
          {...form}
          onApply={(condition) => {
            setOpen(false);
            onApply(condition);
          }}
        />
      </PopoverContent>
    </Popover>
  );
}

function ConditionForm({ fields, condition, suggestionsOf, onApply, onDelete }: ConditionProps) {
  const t = useTranslations('Explorer');
  const tc = useTranslations('Common');
  const errorId = useId();
  const [name, setName] = useState(condition?.field ?? fields[0]?.name ?? '');
  const [op, setOp] = useState<FilterOp>(condition?.op ?? 'eq');
  const [value, setValue] = useState(condition?.value ?? '');

  const field = fields.find((f) => f.name === name);
  if (!field) return null;
  const ops = opsOf(field);
  const trimmed = value.trim();
  const error = trimmed ? errorOf(field, op, trimmed) : undefined;
  const suggestions = field.options ? [] : suggestionsOf(name);

  const pickField = (next: string) => {
    const def = fields.find((f) => f.name === next);
    if (!def) return;
    setName(next);
    setValue('');
    if (!opsOf(def).includes(op)) setOp('eq');
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (trimmed && !error) onApply({ field: name, op, value: trimmed });
  };

  return (
    <form className="flex flex-col gap-2.5" onSubmit={submit}>
      <Select value={name} onValueChange={pickField}>
        <SelectTrigger className="w-full" aria-label={t('query.field')}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent position="popper" align="start">
          {fields.map((f) => (
            <SelectItem key={f.name} value={f.name}>
              {f.label}
              <span className="font-mono text-xs text-muted-foreground">{f.name}</span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Select value={op} onValueChange={(next) => setOp(next as FilterOp)}>
        <SelectTrigger className="w-full" aria-label={t('query.operator')}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent position="popper" align="start">
          {ops.map((o) => (
            <SelectItem key={o} value={o}>
              {t(`query.op.${o}`)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {field.options ? (
        <Select value={value} onValueChange={setValue}>
          <SelectTrigger className="w-full" aria-label={t('query.value')}>
            <SelectValue placeholder={t('query.value')} />
          </SelectTrigger>
          <SelectContent position="popper" align="start">
            {field.options.map((o) => (
              <SelectItem key={o} value={o}>
                {field.format?.(o) ?? o}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ) : (
        <Input
          value={value}
          onChange={(e) => setValue(e.target.value)}
          placeholder={op === 'cidr' ? '192.168.1.0/24' : t('query.value')}
          aria-label={t('query.value')}
          aria-invalid={error !== undefined}
          aria-describedby={error && errorId}
          className="font-mono text-sm"
        />
      )}
      {error && (
        <p id={errorId} className="text-xs text-destructive">
          {t(`query.${error}`)}
        </p>
      )}
      {suggestions.length > 0 && (
        <div className="flex flex-wrap gap-1" aria-label={t('query.suggestions')} role="group">
          {suggestions.map((s) => (
            <Button
              key={s}
              type="button"
              variant="secondary"
              size="xs"
              className="max-w-full font-mono font-normal"
              title={s}
              onClick={() => setValue(s)}
            >
              <span className="truncate">{field.format?.(s) ?? s}</span>
            </Button>
          ))}
        </div>
      )}
      <div className="flex items-center justify-end gap-2">
        {onDelete && (
          <Button
            type="button"
            variant="destructive"
            size="sm"
            className="mr-auto"
            onClick={onDelete}
          >
            {tc('delete')}
          </Button>
        )}
        <Button type="submit" size="sm" disabled={!trimmed || error !== undefined}>
          {t('apply')}
        </Button>
      </div>
    </form>
  );
}
