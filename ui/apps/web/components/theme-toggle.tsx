'use client';

import type { ComponentProps } from 'react';
import { MoonIcon, SunIcon } from 'lucide-react';
import { useTheme } from 'next-themes';

import { Button } from '@sentinez/ui/components/button';

import type { Lang } from '@/lib/lang';

const LABEL: Record<Lang, string> = {
  en: 'Toggle theme',
  vi: 'Đổi giao diện sáng, tối',
};

type ThemeToggleProps = Pick<ComponentProps<typeof Button>, 'variant' | 'className'> & {
  lang: Lang;
};

/** Light / dark; the icons switch by CSS, so the server render matches */
export function ThemeToggle({ lang, variant = 'ghost', className }: ThemeToggleProps) {
  const { resolvedTheme, setTheme } = useTheme();
  return (
    <Button
      variant={variant}
      size="icon"
      className={className}
      aria-label={LABEL[lang]}
      onClick={() => setTheme(resolvedTheme === 'dark' ? 'light' : 'dark')}
    >
      <SunIcon className="dark:hidden" />
      <MoonIcon className="hidden dark:block" />
    </Button>
  );
}
