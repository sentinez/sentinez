'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { createBot } from '@/lib/api/security';
import { toast } from '@/lib/toast';
import {
  BotFields,
  botOf,
  createEmptyBotForm,
  validateBotForm,
  type BotFormValue,
} from '../components';

export default function CreateBotPage() {
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const router = useRouter();
  const superAdmin = useSuperAdmin();
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState<BotFormValue>(createEmptyBotForm);
  const patchForm = (patch: Partial<BotFormValue>) => setForm((f) => ({ ...f, ...patch }));

  const handleCreate = async () => {
    const error = validateBotForm(form, t);
    if (error) {
      toast.error(error);
      return;
    }

    setSaving(true);
    try {
      await createBot({ bot: botOf(form) });
      toast.success(t('created'));
      router.back();
    } catch {
      toast.error(t('createFailed'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <PageLayout>
      <PageLayoutHeader title={t('createTitle')} subtitle={t('createSubtitle')}>
        <div className="flex justify-start gap-2">
          <Button disabled={saving || !superAdmin} onClick={handleCreate}>
            {saving ? tc('saving') : tc('save')}
          </Button>
          <Button variant="secondary" onClick={() => router.back()}>
            {tc('cancel')}
          </Button>
        </div>
      </PageLayoutHeader>
      <PageLayoutContent size="sm">
        <BotFields value={form} onChange={patchForm} idPrefix="create" />
      </PageLayoutContent>
    </PageLayout>
  );
}
