'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import { useRouter } from '@/lib/navigation';
import { toast } from '@/lib/toast';
import { getTrafficRule, updateTrafficRule } from '@/lib/api/delivery';
import type { UpdateMask } from '@/lib/api/mask';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useResource } from '@/components/resource-context';
import {
  TrafficRuleFields,
  createEmptyTrafficRuleForm,
  trafficRuleFormOf,
  trafficRuleOf,
  validateTrafficRuleForm,
  type TrafficRuleFormValue,
} from '../../components';

// the fields the form edits, in lowerCamelCase as the JSON of the mask
// names them: protojson rejects `*` and snake_case paths
const UPDATE_MASK: UpdateMask = [
  'name',
  'description',
  'expr',
  'status',
  'priority',
  'action',
  'actionParams',
];

export default function EditTrafficRulePage({ params }: { params: Promise<{ id: string }> }) {
  const t = useTranslations('TrafficRule');
  const tc = useTranslations('Common');
  const tv = useTranslations('Validation');
  const router = useRouter();
  const { resource } = useResource();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [id, setId] = useState<string | null>(null);
  const [form, setForm] = useState<TrafficRuleFormValue>(createEmptyTrafficRuleForm);
  const patchForm = (patch: Partial<TrafficRuleFormValue>) => setForm((f) => ({ ...f, ...patch }));

  useEffect(() => {
    async function load() {
      try {
        const { id } = await params;
        setId(id);
        const { trafficrule } = await getTrafficRule({ id });
        if (trafficrule) setForm(trafficRuleFormOf(trafficrule));
      } catch {
        toast.error(t('loadDetailFailed'));
      } finally {
        setLoading(false);
      }
    }
    load();
  }, [params, t]);

  const handleSave = async () => {
    if (!id) return;
    const error = validateTrafficRuleForm(form, tv);
    if (error) {
      toast.error(error);
      return;
    }

    setSaving(true);
    try {
      await updateTrafficRule({
        id,
        trafficrule: trafficRuleOf(form, id),
        updateMask: UPDATE_MASK,
      });
      toast.success(t('updated'));
      router.back();
    } catch {
      toast.error(t('saveFailed'));
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return <IsLoading />;
  }

  return (
    <PageLayout>
      <PageLayoutHeader title={t('editTitle')} subtitle={t('editSubtitle')}>
        <div className="flex justify-start gap-2">
          <Button disabled={saving} onClick={handleSave}>
            {saving ? tc('saving') : tc('save')}
          </Button>
          <Button variant="secondary" onClick={() => router.back()}>
            {tc('cancel')}
          </Button>
        </div>
      </PageLayoutHeader>
      <PageLayoutContent size="md">
        <TrafficRuleFields
          value={form}
          onChange={patchForm}
          idPrefix="edit"
          locations={resource?.locations.map((l) => l.location)}
        />
      </PageLayoutContent>
    </PageLayout>
  );
}
