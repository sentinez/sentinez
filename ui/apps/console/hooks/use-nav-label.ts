'use client';

import { useTranslations } from 'next-intl';
import { useCallback } from 'react';

import type { NavPage } from '@/lib/nav';

/** Translates the title of a nav page and those of its trail. */
export function useNavLabel() {
  const t = useTranslations('Nav');
  return useCallback(
    ({ item, trail }: NavPage) => ({ title: t(item.titleKey), trail: trail.map((k) => t(k)) }),
    [t],
  );
}
