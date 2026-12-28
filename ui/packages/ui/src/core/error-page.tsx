'use client';

import { MoveLeft, RotateCw } from 'lucide-react';

import { Button } from '@sentinez/ui/components/button';
import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';
import { cn } from '@sentinez/ui/lib/utils';

export interface ErrorPageText {
  title: string;
  retry: string;
  backHome: string;
  /** Before the id of the error in the logs of the server */
  code: string;
}

/**
 * In the languages of the apps. Not in the messages of the console: an error of
 * its root layout, which gives them, shows these too
 */
export const ERROR_PAGE_TEXT: Record<'en' | 'vi', ErrorPageText> = {
  en: {
    title: 'Something went wrong!',
    retry: 'Try again',
    backHome: 'Back to home',
    code: 'Error code',
  },
  vi: {
    title: 'Đã xảy ra lỗi!',
    retry: 'Thử lại',
    backHome: 'Về trang chủ',
    code: 'Mã lỗi',
  },
};

interface ErrorPageProps {
  text: ErrorPageText;
  /** What was thrown: anything, not always an Error */
  error: unknown;
  /** Renders the page again */
  onRetry: () => void;
  homeHref: string;
  /** Its height: `h-dvh` alone in the window, `flex-1` inside a layout */
  className?: string;
}

/** The id an error of the server has in its logs; its message stays there */
function digestOf(error: unknown): string | undefined {
  return error instanceof Error && 'digest' in error ? String(error.digest) : undefined;
}

/**
 * What a page that failed to render shows in its place, laid out as the 404
 * page of the apps (app/not-found.tsx)
 */
export function ErrorPage({ text, error, onRetry, homeHref, className }: ErrorPageProps) {
  const digest = digestOf(error);

  return (
    <div role="alert" className={cn('flex items-center justify-center px-4 py-8', className)}>
      <div className="flex flex-col gap-5">
        <div className="flex items-center gap-2">
          <SentinezLogo size={150} className="max-sm:size-28" />
          <div className="mx-2 flex min-w-0 flex-col gap-2 font-mono">
            <div className="text-7xl font-medium">500</div>
            <h1 className="text-2xl font-medium">{text.title}</h1>
            {digest && (
              <p className="text-xs break-all text-muted-foreground">
                {text.code}: {digest}
              </p>
            )}
          </div>
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <Button size="sm" variant="outline" onClick={onRetry}>
            <RotateCw /> {text.retry}
          </Button>
          <Button size="sm" asChild>
            {/* not a link of the framework: a full load drops the broken state */}
            <a href={homeHref}>
              <MoveLeft /> {text.backHome}
            </a>
          </Button>
        </div>
      </div>
    </div>
  );
}
