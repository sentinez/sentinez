'use client';

import { useMemo, useState } from 'react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import { Resource } from '@sentinez/proto/sentinez/apps/console/v1/model';
import { updateResource } from '@/lib/api/console';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { toast } from '@/lib/toast';
import { ResourceUnavailable } from '../../../components/resource-unavailable';
import { useResource } from '../../resource-context';
import {
  WaitingRoomFields,
  waitingRoomOf,
  validateWaitingRoomForm,
  waitingRoomFormOf,
  type WaitingRoomFormValue,
} from '../components';

/**
 * The waiting room of the resource: at most a number of active visitors
 * per edge, the others waiting their turn behind a page refreshing itself.
 */
export default function View() {
  const { domain, resource, isLoading, error, refresh } = useResource();

  if (isLoading) {
    return <IsLoading />;
  }

  if (error || !resource) {
    return <ResourceUnavailable domain={domain} error={error} />;
  }

  // Keyed by the update time: a saved setting starts again from the stored one
  return (
    <WaitingRoomForm
      key={resource.metadata?.updatedAt?.getTime()}
      resource={resource}
      onSaved={refresh}
    />
  );
}

function WaitingRoomForm({
  resource,
  onSaved,
}: {
  resource: Resource;
  onSaved: () => Promise<void>;
}) {
  const t = useTranslations('WaitingRoom');
  const tc = useTranslations('Common');
  const tv = useTranslations('Validation');
  const initial = useMemo(() => waitingRoomFormOf(resource.waitingRoom), [resource.waitingRoom]);
  const [form, setForm] = useState<WaitingRoomFormValue>(initial);
  const [saving, setSaving] = useState(false);
  const changed = JSON.stringify(form) !== JSON.stringify(initial);

  const save = async () => {
    const invalid = validateWaitingRoomForm(form, tv);
    if (invalid) {
      toast.error(invalid);
      return;
    }

    setSaving(true);
    try {
      await updateResource({
        id: resource.id,
        resource: Resource.fromPartial({ waitingRoom: waitingRoomOf(form) }),
        updateMask: ['waitingRoom'],
      });
      toast.success(t('saved'));
      await onSaved();
    } catch {
      toast.error(t('saveFailed'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        <div className="flex justify-start gap-2">
          <Button disabled={saving || !changed} onClick={save}>
            {saving ? tc('saving') : tc('save')}
          </Button>
          <Button
            variant="secondary"
            disabled={saving || !changed}
            onClick={() => setForm(initial)}
          >
            {tc('cancel')}
          </Button>
        </div>
      </PageLayoutHeader>
      <PageLayoutContent size="md">
        <WaitingRoomFields
          value={form}
          onChange={(patch) => setForm((f) => ({ ...f, ...patch }))}
        />
      </PageLayoutContent>
    </PageLayout>
  );
}
