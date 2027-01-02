import { dashboard, NavItem, NavTitleKey } from '@/lib/default';

/** Drops the items marked `hidden`, and `superAdmin` unless for one, at every level. */
function visible(items: NavItem[], superAdmin = false): NavItem[] {
  return items
    .filter((item) => !item.hidden && (superAdmin || !item.superAdmin))
    .map((item) => (item.items ? { ...item, items: visible(item.items, superAdmin) } : item));
}

/** The tabs of the tenant-level pages (`/d/console/(root)`, `/d/analytic`, `/d/operations`, `/d/setting`). */
export const ROOT_NAV = visible(dashboard.rootNavMain);

/** ROOT_NAV with the tabs of the super admins. */
export const SUPER_ADMIN_NAV = visible(dashboard.rootNavMain, true);

/** The tabs of the domain pages, with `/d/console/<path>` urls. */
export const DOMAIN_NAV = visible(dashboard.domainNavMain);

/** Rewrites `/d/console/<path>` urls to `/d/console/<domain>/<path>`. */
export function withDomain(items: NavItem[], domain: string): NavItem[] {
  return items.map((item) => ({
    ...item,
    url: domainUrl(item.url, domain),
    items: item.items ? withDomain(item.items, domain) : undefined,
  }));
}

const CONSOLE_PREFIX = '/d/console/';

/**
 * The `[domain]` segment of a resource: its custom domain, else its namespace
 * (the API looks a single label up as a namespace)
 */
export function resourceKey(r: { domain?: string; namespace?: string }): string {
  return r.domain || r.namespace || '';
}

/** The page at path (no leading slash) of a domain: `/d/console/<domain>/<path>` */
export function domainHref(domain: string, path: string): string {
  return `${CONSOLE_PREFIX}${encodeURIComponent(domain)}/${path}`;
}

function domainUrl(url: string, domain: string) {
  if (!url.startsWith(CONSOLE_PREFIX)) return url;
  const parts = url.split('/');
  if (parts[3] === domain) return url;
  return `${CONSOLE_PREFIX}${domain}/${parts.slice(3).join('/')}`;
}

/** A page of the navigation, with the titles of the items above it. */
export type NavPage = { item: NavItem; trail: NavTitleKey[] };

/** The pages of the items: each one without sub items, at every level. */
export function navPages(items: NavItem[], trail: NavTitleKey[] = []): NavPage[] {
  return items.flatMap((item) =>
    item.items?.length ? navPages(item.items, [...trail, item.titleKey]) : [{ item, trail }],
  );
}

// The flattened pages, by url: the domain ones by their `/d/console/<path>` url
const byUrl = (pages: NavPage[]) => new Map(pages.map((page) => [page.item.url, page]));
const _rootPages = byUrl(navPages(ROOT_NAV));
const _domainPages = byUrl(navPages(DOMAIN_NAV));

/** The tenant-level pages. */
export const ROOT_PAGES = [..._rootPages.values()];

/**
 * The domain of a `/d/console/<domain>/<path>` url and its `/d/console/<path>`
 * form, the inverse of `withDomain`; undefined for any other url.
 */
function splitDomainUrl(url: string): { domain: string; path: string } | undefined {
  if (!url.startsWith(CONSOLE_PREFIX)) return undefined;
  const [domain, ...rest] = url.slice(CONSOLE_PREFIX.length).split('/');
  if (!domain || !rest.length) return undefined;
  return { domain, path: CONSOLE_PREFIX + rest.join('/') };
}

/**
 * The page of the navigation whose url is `url`, with the domain of a domain
 * page; undefined for any other url (a create or detail page).
 */
export function navPageOf(url: string): (NavPage & { domain?: string }) | undefined {
  const root = _rootPages.get(url);
  if (root) return root;
  const split = splitDomainUrl(url);
  const page = split && _domainPages.get(split.path);
  return page && { ...page, domain: split.domain };
}

/** The titles of a trail, as shown: `Security › Logs`. */
export const joinTrail = (titles: string[]) => titles.join(' › ');
