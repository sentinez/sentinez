'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import { Textarea } from '@sentinez/ui/components/textarea';
import { Field, TextField } from '@/components/dashboard/editor-fields';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useDomain } from '@/hooks/use-domain';
import { useResourceId } from '@/hooks/use-resource-id';
import { createDashboard } from '@/lib/api/analytic';
import { useRouter } from '@/lib/navigation';
import { toast } from '@/lib/toast';

export default function CreateDashboardPage() {
  const t = useTranslations('Dashboard');
  const tc = useTranslations('Common');
  const router = useRouter();
  const domain = useDomain();
  const { resourceId } = useResourceId();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [saving, setSaving] = useState(false);

  const handleCreate = async () => {
    if (!name.trim()) {
      toast.error(t('nameRequired'));
      return;
    }
    setSaving(true);
    try {
      const { id } = await createDashboard({
        resourceId,
        name: name.trim(),
        description: description.trim(),
        layout: { panels: [] },
      });
      toast.success(t('created'));
      // an empty dashboard opens ready to be edited
      router.replace(`/d/console/${domain}/analytic/dashboards/${encodeURIComponent(id)}`);
    } catch {
      toast.error(t('createFailed'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <PageLayout>
      <PageLayoutHeader title={t('createTitle')} subtitle={t('createSubtitle')}>
        <Button disabled={saving || !resourceId} onClick={handleCreate}>
          {saving ? tc('saving') : tc('save')}
        </Button>
        <Button variant="secondary" onClick={() => router.back()}>
          {tc('cancel')}
        </Button>
      </PageLayoutHeader>
      <PageLayoutContent size="sm">
        <TextField
          label={t('name')}
          hint={t('nameHint')}
          value={name}
          placeholder={t('namePlaceholder')}
          onChange={setName}
        />
        <Field label={t('description')} hint={t('descriptionHint')}>
          {({ id, hintId }) => (
            <Textarea
              id={id}
              value={description}
              maxLength={500}
              aria-describedby={hintId}
              onChange={(e) => setDescription(e.target.value)}
            />
          )}
        </Field>
      </PageLayoutContent>
    </PageLayout>
  );
}
