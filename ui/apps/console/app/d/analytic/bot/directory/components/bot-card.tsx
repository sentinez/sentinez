'use client';

import {
  Activity,
  BadgeCheck,
  Bot as BotIcon,
  Brain,
  Eye,
  MessagesSquare,
  MoreHorizontal,
  Search,
  ShieldCheck,
  Tag,
  type LucideIcon,
} from 'lucide-react';
import { useTranslations } from 'next-intl';

import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import { Badge } from '@sentinez/ui/components/badge';
import { Button } from '@sentinez/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@sentinez/ui/components/dropdown-menu';
import { Skeleton } from '@sentinez/ui/components/skeleton';
import { CARD_ACTION_CLASS, CARD_LINK_CLASS, CardCell } from '@/components/card-grid';
import { HoverLink } from '@/components/hover-link';

// The tags are free text: the usual ones get an icon of their own
const TAG_ICONS = new Map<string, LucideIcon>([
  ['search', Search],
  ['crawler', BotIcon],
  ['ai', Brain],
  ['training', Brain],
  ['agent', MessagesSquare],
  ['social', Eye],
  ['preview', Eye],
  ['monitoring', Activity],
  ['security', ShieldCheck],
]);

// The tags a card shows, the others counted
const MAX_TAGS = 4;

function BotTags({ tags }: { tags: string[] }) {
  if (tags.length === 0) return null;
  return (
    <div className="mt-auto flex flex-wrap gap-1.5 pt-3" title={tags.join(', ')}>
      {tags.slice(0, MAX_TAGS).map((tag) => {
        const Icon = TAG_ICONS.get(tag.toLowerCase()) ?? Tag;
        return (
          <Badge key={tag} variant="outline" className="max-w-full text-muted-foreground">
            <Icon aria-hidden />
            <span className="truncate">{tag}</span>
          </Badge>
        );
      })}
      {tags.length > MAX_TAGS && (
        <Badge variant="outline" className="text-muted-foreground">
          +{tags.length - MAX_TAGS}
        </Badge>
      )}
    </div>
  );
}

interface Props {
  bot: Bot;
  /** Missing for who may not delete a bot */
  onDelete?: (bot: Bot) => void;
}

/** A known bot; the whole card links to its page */
export function BotCard({ bot, onDelete }: Props) {
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');

  return (
    <CardCell interactive>
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <h2 className="truncate text-lg leading-snug font-medium" title={bot.name}>
              <HoverLink href={`./directory/${bot.id}`} className={CARD_LINK_CLASS}>
                {bot.name}
              </HoverLink>
            </h2>
            {bot.ips.length > 0 && (
              // above the link of the card, for its tooltip
              <span
                role="img"
                aria-label={t('verifiable')}
                title={t('verifiable')}
                className="relative shrink-0"
              >
                <BadgeCheck className="size-5 fill-blue-500 text-background" />
              </span>
            )}
          </div>
          <p className="truncate font-mono text-xs text-muted-foreground" title={bot.provider}>
            {bot.provider || '-'}
          </p>
        </div>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              className={CARD_ACTION_CLASS}
              aria-label={t('actions')}
            >
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => navigator.clipboard.writeText(bot.id)}>
              {t('copyId')}
            </DropdownMenuItem>
            {onDelete && (
              <DropdownMenuItem variant="destructive" onClick={() => onDelete(bot)}>
                {tc('delete')}
              </DropdownMenuItem>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <p className="line-clamp-3 text-sm leading-relaxed wrap-anywhere text-muted-foreground">
        {bot.description}
      </p>
      <BotTags tags={bot.tags} />
    </CardCell>
  );
}

/** Placeholder with the layout of a BotCard, shown while the bots load */
export function BotCardSkeleton() {
  return (
    <CardCell aria-hidden>
      <Skeleton className="h-5 w-2/5" />
      <Skeleton className="h-3 w-1/4" />
      <Skeleton className="h-4 w-full" />
      <Skeleton className="h-4 w-3/4" />
      <Skeleton className="mt-auto h-5 w-20 rounded-full" />
    </CardCell>
  );
}
