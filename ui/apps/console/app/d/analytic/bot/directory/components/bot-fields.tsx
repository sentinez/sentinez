'use client';

import { useTranslations } from 'next-intl';

import { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { Textarea } from '@sentinez/ui/components/textarea';
import { FieldGrid } from '@/components/field-grid';

/** A bot, as its form edits it: the lists are texts, one value per line */
export interface BotFormValue {
  name: string;
  provider: string;
  description: string;
  url: string;
  tags: string;
  userAgents: string;
  ips: string;
}

type Translator = ReturnType<typeof useTranslations<'BotDirectory'>>;

// The limits of the proto (sentinez.types.observe.v1.Bot)
const NAME_MAX_LEN = 128;
const PROVIDER_MAX_LEN = 128;
const DESCRIPTION_MAX_LEN = 1024;
const URL_MAX_LEN = 2048;
// The most values of each list, and the longest one
const LIST_LIMITS = {
  tags: { max: 32, len: 64 },
  userAgents: { max: 64, len: 512 },
  ips: { max: 4096, len: 64 },
} as const;
type ListField = keyof typeof LIST_LIMITS;
const LIST_FIELDS: ListField[] = ['tags', 'userAgents', 'ips'];

// The shape only: the service checks the address, and that a range has no
// host bits
const ADDRESS = /^(\d{1,3}(\.\d{1,3}){3}|[0-9a-f]*:[0-9a-f:.]*)(\/\d{1,3})?$/i;

// One value per line: a User-Agent may hold commas and spaces
const lines = (text: string) =>
  text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);

export const createEmptyBotForm = (): BotFormValue => ({
  name: '',
  provider: '',
  description: '',
  url: '',
  tags: '',
  userAgents: '',
  ips: '',
});

/** Bot (API) -> form value */
export const botFormOf = (bot: Bot): BotFormValue => ({
  name: bot.name,
  provider: bot.provider,
  description: bot.description,
  url: bot.url,
  tags: bot.tags.join('\n'),
  userAgents: bot.userAgents.join('\n'),
  ips: bot.ips.join('\n'),
});

/** Form value -> Bot (API); the server gives a new bot its id */
export const botOf = (f: BotFormValue, id = ''): Bot =>
  Bot.fromPartial({
    id,
    name: f.name.trim(),
    provider: f.provider.trim(),
    description: f.description.trim(),
    url: f.url.trim(),
    tags: lines(f.tags),
    userAgents: lines(f.userAgents),
    ips: lines(f.ips),
  });

/** Returns an error message, or null when the form is valid */
export function validateBotForm(f: BotFormValue, t: Translator): string | null {
  if (!f.name.trim()) return t('nameRequired');
  if (f.url.trim() && !/^https?:\/\/\S+$/.test(f.url.trim())) return t('urlInvalid');
  for (const field of LIST_FIELDS) {
    const values = lines(f[field]);
    const { max, len } = LIST_LIMITS[field];
    const label = t(field);
    if (values.length > max) return t('listTooMany', { field: label, max });
    if (values.some((v) => v.length > len)) return t('listTooLong', { field: label, max: len });
    const twice = values.find((v, i) => values.indexOf(v) !== i);
    if (twice) return t('listDuplicate', { field: label, value: twice });
  }
  const bad = lines(f.ips).find((ip) => !ADDRESS.test(ip));
  return bad ? t('ipInvalid', { value: bad }) : null;
}

interface Props {
  value: BotFormValue;
  onChange: (patch: Partial<BotFormValue>) => void;
  idPrefix?: string;
  /** The fields are shown, not edited */
  readOnly?: boolean;
}

const PLACEHOLDERS: Record<ListField, string> = {
  tags: 'search\ncrawler',
  userAgents: 'ExampleBot',
  ips: '192.0.2.0/24\n2001:db8::/32',
};

/** Form fields of a known bot (types.observe.v1.Bot) */
export function BotFields({ value, onChange, idPrefix = 'bot', readOnly }: Props) {
  const t = useTranslations('BotDirectory');

  const text = (field: 'name' | 'provider' | 'url', maxLength: number, placeholder?: string) => (
    <div className="grid gap-2">
      <Label htmlFor={`${idPrefix}-${field}`}>{t(field)}</Label>
      <Input
        id={`${idPrefix}-${field}`}
        maxLength={maxLength}
        placeholder={placeholder}
        readOnly={readOnly}
        value={value[field]}
        onChange={(e) => onChange({ [field]: e.target.value })}
      />
    </div>
  );

  return (
    <div className="grid gap-6">
      <FieldGrid>
        {text('name', NAME_MAX_LEN)}
        {text('provider', PROVIDER_MAX_LEN)}
      </FieldGrid>
      <div className="grid gap-2">
        <Label htmlFor={`${idPrefix}-description`}>{t('description')}</Label>
        <Textarea
          id={`${idPrefix}-description`}
          maxLength={DESCRIPTION_MAX_LEN}
          readOnly={readOnly}
          value={value.description}
          onChange={(e) => onChange({ description: e.target.value })}
        />
      </div>
      {text('url', URL_MAX_LEN, 'https://example.com/bot')}
      {LIST_FIELDS.map((field) => (
        <div key={field} className="grid gap-2">
          <Label htmlFor={`${idPrefix}-${field}`}>{t(field)}</Label>
          <Textarea
            id={`${idPrefix}-${field}`}
            className="max-h-64 font-mono"
            placeholder={PLACEHOLDERS[field]}
            readOnly={readOnly}
            spellCheck={false}
            value={value[field]}
            onChange={(e) => onChange({ [field]: e.target.value })}
          />
          <p className="text-xs text-muted-foreground">{t(`${field}Hint`)}</p>
        </div>
      ))}
    </div>
  );
}
