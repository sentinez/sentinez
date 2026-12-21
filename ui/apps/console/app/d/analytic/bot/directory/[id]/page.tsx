'use client';

import { use, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useApi } from '@/hooks/use-api';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import type { UpdateMask } from '@/lib/api/mask';
import { getBot, updateBot } from '@/lib/api/security';
import { toast } from '@/lib/toast';
import { BotFields, botFormOf, botOf, validateBotForm, type BotFormValue } from '../components';

// the fields the form edits, in lowerCamelCase as the JSON of the mask
// names them
const UPDATE_MASK: UpdateMask = [
  'name',
  'provider',
  'description',
  'url',
  'tags',
  'userAgents',
  'ips',
];

/** A known bot: a form for the super admins, read-only for the others */
export default function BotPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const router = useRouter();
  const superAdmin = useSuperAdmin();
  const { data, isLoading } = useApi(getBot, { id });
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState<BotFormValue | null>(null);
  const patchForm = (patch: Partial<BotFormValue>) => setForm((f) => f && { ...f, ...patch });

  useEffect(() => {
    if (data?.bot) setForm(botFormOf(data.bot));
  }, [data]);

  const handleSave = async () => {
    if (!form) return;
    const error = validateBotForm(form, t);
    if (error) {
      toast.error(error);
      return;
    }

    setSaving(true);
    try {
      await updateBot({ id, bot: botOf(form, id), updateMask: UPDATE_MASK });
      toast.success(t('updated'));
      router.back();
    } catch {
      toast.error(t('saveFailed'));
    } finally {
      setSaving(false);
    }
  };

  if (isLoading) {
    return <IsLoading />;
  }

  return (
    <PageLayout>
      <PageLayoutHeader title={data?.bot?.name || t('title')} subtitle={t('detailSubtitle')}>
        {superAdmin && (
          <div className="flex justify-start gap-2">
            <Button disabled={saving || !form} onClick={handleSave}>
              {saving ? tc('saving') : tc('save')}
            </Button>
            <Button variant="secondary" onClick={() => router.back()}>
              {tc('cancel')}
            </Button>
          </div>
        )}
      </PageLayoutHeader>
      <PageLayoutContent size="sm">
        {form && (
          <BotFields value={form} onChange={patchForm} idPrefix="edit" readOnly={!superAdmin} />
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}
