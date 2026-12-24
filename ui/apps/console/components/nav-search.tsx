'use client';

import { Search } from 'lucide-react';
import { useTranslations } from 'next-intl';
import {
  createContext,
  Fragment,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useState,
} from 'react';

import { Button } from '@sentinez/ui/components/button';
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from '@sentinez/ui/components/command';
import { cn } from '@sentinez/ui/lib/utils';

import { useDomain } from '@/hooks/use-domain';
import { NavItem, NavTitleKey } from '@/lib/default';
import { useNavLabel } from '@/hooks/use-nav-label';
import { DOMAIN_NAV, ROOT_PAGES, joinTrail, navPages, withDomain } from '@/lib/nav';
import { useRouter } from '@/lib/navigation';

/** A page of the search, its titles translated: those of its trail first */
type SearchPage = { url: string; icon: NavItem['icon']; title: string; trail: string[] };

const NavSearchContext = createContext<() => void>(() => {});

/**
 * The search of the console pages: one command menu in a dialog, which finds
 * the pages of the console navigation (lib/default) by their title or the
 * titles above them: the tenant-level ones and, on a domain page, those of
 * the domain; a group with its icons per tab, a separator between two.
 * Picking one goes to it. Ctrl+K (⌘K on a Mac) toggles it from anywhere;
 * the NavSearch boxes under it open it.
 */
export function NavSearchProvider({ children }: Readonly<{ children: ReactNode }>) {
  const ts = useTranslations('Sidebar');
  const [open, setOpen] = useState(false);
  const show = useCallback(() => setOpen(true), []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'k' || !(e.ctrlKey || e.metaKey)) return;
      // the browser's own Ctrl+K: its search bar
      e.preventDefault();
      setOpen((was) => !was);
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, []);

  return (
    <NavSearchContext value={show}>
      {children}
      <CommandDialog open={open} onOpenChange={setOpen} title={ts('search')}>
        {/* CommandDialog is only the dialog: the menu is a Command of its own */}
        <Command>
          <CommandInput placeholder={ts('search')} />
          {/* mounted while the dialog is open: built then */}
          <NavSearchList onGo={() => setOpen(false)} />
        </Command>
      </CommandDialog>
    </NavSearchContext>
  );
}

/** The pages of the menu, built when it opens; `onGo` closes it. */
function NavSearchList({ onGo }: Readonly<{ onGo: () => void }>) {
  const t = useTranslations('Nav');
  const tc = useTranslations('Common');
  const label = useNavLabel();
  const router = useRouter();
  const domain = useDomain();

  const pages = [...ROOT_PAGES, ...(domain ? navPages(withDomain(DOMAIN_NAV, domain)) : [])];
  const byTab = new Map<NavTitleKey, SearchPage[]>();
  for (const page of pages) {
    const tab = page.trail[0] ?? page.item.titleKey;
    const row = { url: page.item.url, icon: page.item.icon, ...label(page) };
    byTab.set(tab, [...(byTab.get(tab) ?? []), row]);
  }
  const groups = [...byTab].map(([tab, list]) => ({ heading: t(tab), pages: list }));

  const go = (url: string) => {
    onGo();
    router.push(url);
  };

  return (
    <CommandList>
      <CommandEmpty>{tc('noResults')}</CommandEmpty>
      {groups.map(({ heading, pages }, i) => (
        <Fragment key={heading}>
          {i > 0 && <CommandSeparator />}
          <CommandGroup heading={heading}>
            {pages.map(({ url, icon: Icon, title, trail }) => (
              <CommandItem
                key={url}
                // unique, and matched on every title of the trail
                value={url}
                keywords={[title, ...trail]}
                onSelect={() => go(url)}
              >
                {Icon && <Icon />}
                <span>{title}</span>
                {trail.length > 1 && (
                  // as a shortcut: the item then shows no check mark
                  <CommandShortcut className="tracking-normal">
                    {joinTrail(trail.slice(1))}
                  </CommandShortcut>
                )}
              </CommandItem>
            ))}
          </CommandGroup>
        </Fragment>
      ))}
    </CommandList>
  );
}

/**
 * A box opening the search of NavSearchProvider, styled as a sidebar input:
 * its height, background and placeholder; Ctrl+K hinted.
 */
export function NavSearch({ className }: Readonly<{ className?: string }>) {
  const ts = useTranslations('Sidebar');
  const show = useContext(NavSearchContext);

  return (
    <Button
      type="button"
      variant="outline"
      onClick={show}
      className={cn(
        'text-muted-foreground bg-background h-8 w-full justify-start gap-2 px-2.5 font-normal shadow-none',
        className,
      )}
    >
      <Search className="size-4 shrink-0" aria-hidden />
      <span className="truncate">{ts('search')}</span>
      <kbd className="bg-muted text-muted-foreground pointer-events-none ml-auto hidden h-5 shrink-0 items-center gap-0.5 rounded border px-1.5 font-mono text-[10px] font-medium select-none sm:inline-flex">
        Ctrl K
      </kbd>
    </Button>
  );
}
