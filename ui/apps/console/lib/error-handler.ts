import type { useTranslations } from 'next-intl';
import { toast } from '@/lib/toast';

export type ErrorsTranslator = ReturnType<typeof useTranslations<'Errors'>>;

// What is read of a thrown value: an axios error, an Error
type ErrorLike = {
  message?: string;
  response?: { status?: number; data?: { message?: string } };
};

// A thrown value, of nothing known when it is no object
const errorOf = (err: unknown): ErrorLike => (typeof err === 'object' && err !== null ? err : {});

/**
 * Handle API status errors and show notifications.
 * This function is safe to call on both client and server.
 * `t` comes from `useTranslations('Errors')` in the caller.
 */
export const handleStatusError = (err: unknown, t: ErrorsTranslator) => {
  if (typeof window === 'undefined') return;

  const error = errorOf(err);
  const status = error.response?.status ?? 0;
  const message = error.response?.data?.message || error.message;

  if (status === 404) {
    toast.error(t('notFound'), t('notFoundDescription'));
  } else if (status >= 500) {
    toast.error(t('server'), t('serverDescription'));
  } else {
    toast.error(t('generic'), message || t('unexpected'));
  }
};
