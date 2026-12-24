'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';
import { PlusIcon } from 'lucide-react';

import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import { Button } from '@sentinez/ui/components/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@sentinez/ui/components/dialog';
import { CardGrid } from '@/components/card-grid';
import { EmptyBox } from '@/components/empty-box';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { Pager } from '@/components/pager';
import { RefreshButton } from '@/components/refresh-button';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { deleteBot } from '@/lib/api/security';
import { Link } from '@/lib/navigation';
import { toast } from '@/lib/toast';
import { BotSearchInput, useBotPages } from '../components';
import { BotCard, BotCardSkeleton } from './components';

// Fills the rows of the grid at one, two and three columns
const PAGE_SIZE = 24;
const SKELETONS = 6;

/** The known bots, shared by every tenant; only a super admin writes them */
export default function View() {
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const superAdmin = useSuperAdmin();
  const [deleting, setDeleting] = useState<Bot | null>(null);

  const bots = useBotPages(PAGE_SIZE);

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        {superAdmin && (
          <Button size="sm" asChild>
            <Link href="./directory/new">
              <PlusIcon className="size-4" />
              {tc('create')}
            </Link>
          </Button>
        )}
      </PageLayoutHeader>

      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <BotSearchInput value={bots.search} onChange={bots.onSearch} />
            <RefreshButton loading={bots.loading} onRefresh={bots.refresh} />
          </PageLayoutToolbar>
          {!bots.loading && bots.items.length === 0 ? (
            <EmptyBox>{bots.query ? tc('noResults') : t('empty')}</EmptyBox>
          ) : (
            <CardGrid busy={bots.loading}>
              {bots.loading
                ? Array.from({ length: SKELETONS }, (_, i) => <BotCardSkeleton key={i} />)
                : bots.items.map((bot) => (
                    <BotCard
                      key={bot.id}
                      bot={bot}
                      onDelete={superAdmin ? setDeleting : undefined}
                    />
                  ))}
            </CardGrid>
          )}
          <Pager
            className="py-4"
            {...bots.pagination}
            total={bots.total}
            onPageChange={bots.onPageChange}
          />
        </div>
      </PageLayoutContent>

      <DeleteDialog bot={deleting} onClose={() => setDeleting(null)} onDeleted={bots.refresh} />
    </PageLayout>
  );
}

// Confirms the deletion of bot; closed without one
function DeleteDialog({
  bot,
  onClose,
  onDeleted,
}: {
  bot: Bot | null;
  onClose: () => void;
  onDeleted: () => void;
}) {
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const [busy, setBusy] = useState(false);

  const handleDelete = async () => {
    if (!bot) return;
    setBusy(true);
    try {
      await deleteBot({ id: bot.id });
      toast.success(t('deleted'));
      onClose();
      onDeleted();
    } catch {
      toast.error(t('deleteFailed'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={!!bot} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('deleteTitle')}</DialogTitle>
          <DialogDescription>{tc('deleteConfirm', { name: bot?.name ?? '' })}</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="secondary" onClick={onClose}>
            {tc('cancel')}
          </Button>
          <Button variant="destructive" disabled={busy} onClick={handleDelete}>
            {busy ? tc('deleting') : tc('delete')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
