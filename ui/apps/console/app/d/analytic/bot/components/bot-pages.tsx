'use client';

import { useCallback, useState } from 'react';
import { useTranslations } from 'next-intl';

import { Input } from '@sentinez/ui/components/input';
import { useDebounced } from '@/hooks/use-debounced';
import { usePagedList } from '@/hooks/use-paged-list';
import { listBots, type Pages } from '@/lib/api/security';

// The limit of ListBotsRequest.query
const QUERY_MAX_LEN = 128;

/** The known bots a page at a time (usePagedList), those of a search */
export function useBotPages(pageSize: number) {
  const t = useTranslations('BotDirectory');
  const [search, setSearch] = useState('');
  const query = useDebounced(search.trim());
  const fetchPage = useCallback(
    async (page: Pages, signal: AbortSignal) => {
      const res = await listBots({ page, query }, { signal });
      return { items: res.bots, total: res.total };
    },
    [query],
  );
  const list = usePagedList(fetchPage, t('loadFailed'), pageSize);
  const { setPagination } = list;

  return {
    ...list,
    /** The search the bots are of, once typed */
    query,
    search,
    onSearch: (text: string) => {
      setSearch(text);
      setPagination((p) => (p.pageIndex ? { ...p, pageIndex: 0 } : p));
    },
    onPageChange: (pageIndex: number) => setPagination((p) => ({ ...p, pageIndex })),
  };
}

interface Props {
  value: string;
  onChange: (text: string) => void;
}

export function BotSearchInput({ value, onChange }: Props) {
  const t = useTranslations('BotDirectory');
  return (
    <Input
      placeholder={t('search')}
      aria-label={t('search')}
      maxLength={QUERY_MAX_LEN}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className="max-w-xs"
    />
  );
}
