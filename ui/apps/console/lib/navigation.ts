'use client';

import type { ComponentProps, ReactNode } from 'react';
import NextLink from 'next/link';
import {
  useParams as useNextParams,
  usePathname as useNextPathname,
  useRouter as useNextRouter,
  useSearchParams as useNextSearchParams,
} from 'next/navigation';

// The routing of the framework, for the client: the only file to rewrite when
// the framework changes (navigation-server.ts for the server). The types are
// the console's own, no wider than what it uses.

export interface Router {
  push(href: string): void;
  /** `scroll: false` keeps the scroll position */
  replace(href: string, options?: { scroll?: boolean }): void;
  back(): void;
  /** Renders the server part of the page again, the client state kept */
  refresh(): void;
}

export type LinkProps = Omit<ComponentProps<'a'>, 'href'> & {
  href: string;
  /** null: the default of the framework; false: never */
  prefetch?: boolean | null;
};

export const Link: (props: LinkProps) => ReactNode = NextLink;

export const useRouter: () => Router = useNextRouter;

export const usePathname: () => string = useNextPathname;

/** The dynamic segments of the route, URL-encoded */
export const useParams: <T extends Record<string, string | string[]>>() => T = useNextParams;

/** The query of the url, read only */
export const useSearchParams: () => Pick<URLSearchParams, 'get' | 'getAll' | 'has' | 'toString'> =
  useNextSearchParams;
