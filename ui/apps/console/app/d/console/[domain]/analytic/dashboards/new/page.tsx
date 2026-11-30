'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import { Textarea } from '@sentinez/ui/components/textarea';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useDomain } from '@/hooks/use-domain';
import { useResourceId } from '@/hooks/use-resource-id';
import { createDashboard } from '@/lib/api/analytic';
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
        <div className="grid gap-2">
          <Label htmlFor="name">{t('name')}</Label>
          <Input id="name" value={name} maxLength={120} onChange={(e) => setName(e.target.value)} />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="description">{t('description')}</Label>
          <Textarea
            id="description"
            value={description}
            maxLength={500}
            onChange={(e) => setDescription(e.target.value)}
          />
        </div>
      </PageLayoutContent>
    </PageLayout>
  );
}
