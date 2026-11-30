'use client';

import { useState, useEffect, useCallback, useRef } from 'react';
import type { ApiOptions } from '@/lib/api/options';
import { handleStatusError } from '@/lib/error-handler';
import axios from 'axios';
import { useTranslations } from 'next-intl';

/**
 * A standard hook for managing data fetching with automatic error toasts and request cancellation.
 * Nothing is fetched while `req` is null.
 */
export function useApi<Req, T>(
  apiFn: (req: Req, options?: ApiOptions) => Promise<T>,
  req: NoInfer<Req> | null,
) {
  const t = useTranslations('Errors');
  const [data, setData] = useState<T | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(req !== null);
  const [error, setError] = useState<Error | null>(null);

  // Refetch only when the serialized request changes, not on every new object.
  // The ref is synced in an effect (declared before the fetch effect so it
  // runs first): mutating it during render breaks under Strict Mode, where
  // the second render saw "unchanged" requests and the fetch never re-ran.
  const reqKey = JSON.stringify(req);
  const reqRef = useRef(req);
  useEffect(() => {
    reqRef.current = req;
  });

  const fetchData = useCallback(
    async (signal?: AbortSignal) => {
      const asked = reqRef.current;
      if (asked === null) {
        setIsLoading(false);
        return;
      }
      setIsLoading(true);
      setError(null);
      try {
        const result = await apiFn(asked, { signal });

        if (!result) {
          if (!signal?.aborted) {
            handleStatusError({ response: { status: 404 } }, t);
            setError(new Error('Not Found'));
          }
        } else {
          setData(result);
        }
      } catch (err) {
        if (axios.isCancel(err) || signal?.aborted) {
          // Silent abort
          return;
        }
        handleStatusError(err, t);
        setError(err instanceof Error ? err : new Error(String(err)));
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [apiFn, t],
  );

  useEffect(() => {
    const controller = new AbortController();

    fetchData(controller.signal);

    return () => {
      controller.abort();
    };
  }, [fetchData, reqKey]);

  return { data, isLoading, error, refresh: fetchData };
}
