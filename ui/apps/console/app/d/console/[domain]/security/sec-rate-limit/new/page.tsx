'use client';

import { useTranslations } from 'next-intl';
import { Button } from '@sentinez/ui/components/button';
import { useRouter } from '@/lib/navigation';
import { toast } from '@/lib/toast';
import {
  RateLimitFields,
  RateLimitFormValue,
  createEmptyRateLimitForm,
  rateLimitOf,
  validateRateLimitForm,
} from '../../components';
import { createSecRateLimit } from '@/lib/api/security';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useResourceId } from '@/hooks/use-resource-id';
import { useState } from 'react';

export default function CreateRateLimitPage() {
  const t = useTranslations('RateLimiter');
  const tc = useTranslations('Common');
  const tv = useTranslations('Validation');
  const router = useRouter();
  const [saving, setSaving] = useState(false);
  // The new row belongs to the resource of this domain
  const { resourceId, tenantId } = useResourceId();
  const [form, setForm] = useState<RateLimitFormValue>(createEmptyRateLimitForm);
  const patchForm = (patch: Partial<RateLimitFormValue>) => setForm((f) => ({ ...f, ...patch }));

  const handleCreate = async () => {
    const error = validateRateLimitForm(form, tv);
    if (error) {
      toast.error(error);
      return;
    }

    setSaving(true);
    try {
      await createSecRateLimit({
        secratelimit: { ...rateLimitOf(form), owner: { resourceId, tenantId } },
      });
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
          <Button disabled={saving || !resourceId} onClick={handleCreate}>
            {saving ? tc('saving') : tc('save')}
          </Button>
          <Button variant="secondary" onClick={() => router.back()}>
            {tc('cancel')}
          </Button>
        </div>
      </PageLayoutHeader>
      <PageLayoutContent size="md">
        <RateLimitFields value={form} onChange={patchForm} idPrefix="create" />
      </PageLayoutContent>
    </PageLayout>
  );
}
