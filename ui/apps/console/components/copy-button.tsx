'use client';

import type { ComponentProps } from 'react';
import { CheckIcon, CopyIcon } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import { useCopy } from '@/hooks/use-copy';

/** An icon button copying `text`, its icon a check for a moment after */
export function CopyButton({ text, label }: { text: string; label: string }) {
  const { copied, copy } = useCopy();
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      aria-label={label}
      title={label}
      onClick={() => copy(text)}
    >
      {copied ? <CheckIcon /> : <CopyIcon />}
    </Button>
  );
}

/** A button copying `text`, saying so for a moment after */
export function CopyTextButton({
  text,
  ...props
}: { text: string } & Omit<ComponentProps<typeof Button>, 'onClick' | 'children'>) {
  const t = useTranslations('Common');
  const { copied, copy } = useCopy();
  return (
    <Button type="button" {...props} onClick={() => copy(text)}>
      {copied ? <CheckIcon /> : <CopyIcon />}
      <span aria-live="polite">{t(copied ? 'copied' : 'copy')}</span>
    </Button>
  );
}
