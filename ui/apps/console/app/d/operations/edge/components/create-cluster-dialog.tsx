'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';
import { Plus } from 'lucide-react';

import { Button } from '@sentinez/ui/components/button';
import { Input } from '@sentinez/ui/components/input';
import { Label } from '@sentinez/ui/components/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@sentinez/ui/components/select';
import { Textarea } from '@sentinez/ui/components/textarea';
import { FieldGrid } from '@/components/field-grid';
import { createEdgeCluster } from '@/lib/api/edges';
import { CLUSTER_STATUSES, REGIONS, type ClusterStatus, type Region } from '@/lib/type/edges';
import { splitList } from '@/lib/utils';
import { FormDialog, useSubmit } from './form-dialog';

// The limits of the proto (sentinez.apps.platform.v1.EdgeCluster)
const NAME_MAX_LENGTH = 64;
const CITY_MAX_LENGTH = 128;
const ANYCAST_MAX = 16;
const COUNTRY = /^[A-Z]{2}$/;
const IPV4 = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/;
const IPV6 = /^[0-9a-f]*:[0-9a-f:.]*$/i;

type ClusterForm = {
  name: string;
  /** '' until one is picked */
  region: Region | '';
  status: ClusterStatus;
  city: string;
  country: string;
  nodes: string;
  /** The addresses, one per line or comma separated */
  anycast: string;
};

const EMPTY_FORM: ClusterForm = {
  name: '',
  region: '',
  status: 'healthy',
  city: '',
  country: '',
  nodes: '0',
  anycast: '',
};

type Translator = ReturnType<typeof useTranslations<'Edges.create'>>;

// The first error of form, as the service would answer it; null when valid
function validateClusterForm(form: ClusterForm, t: Translator): string | null {
  if (!form.name.trim()) return t('nameRequired');
  if (!form.region) return t('regionRequired');
  if (form.country && !COUNTRY.test(form.country)) return t('countryInvalid');
  const nodes = Number(form.nodes);
  if (!Number.isInteger(nodes) || nodes < 0) return t('nodesInvalid');
  const addresses = splitList(form.anycast);
  if (addresses.length > ANYCAST_MAX) return t('anycastTooMany', { max: ANYCAST_MAX });
  if (new Set(addresses).size !== addresses.length) return t('anycastDuplicate');
  const bad = addresses.find((a) => !IPV4.test(a) && !IPV6.test(a));
  if (bad) return t('anycastInvalid', { address: bad });
  return null;
}

/**
 * The button of the canvas that creates an edge cluster, and its form in a
 * dialog; for the super admins only, the service refuses anyone else
 */
export function CreateClusterDialog({ onCreated }: { onCreated: () => void }) {
  const t = useTranslations('Edges.create');
  const tr = useTranslations('Edges.regions');
  const ts = useTranslations('Edges.status');
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState<ClusterForm>(EMPTY_FORM);
  const { saving, submit } = useSubmit();
  const patchForm = (patch: Partial<ClusterForm>) => setForm((f) => ({ ...f, ...patch }));

  async function handleSubmit() {
    const { region } = form;
    if (!region) return;
    const name = form.name.trim();
    const created = await submit(
      () =>
        createEdgeCluster({
          name,
          region,
          status: form.status,
          city: form.city.trim(),
          country: form.country,
          nodes: Number(form.nodes),
          anycast: splitList(form.anycast),
        }),
      t('created', { name }),
    );
    if (!created) return;
    setForm(EMPTY_FORM);
    setOpen(false);
    onCreated();
  }

  return (
    <FormDialog
      open={open}
      onOpenChange={setOpen}
      trigger={
        <Button size="sm" variant="outline" className="cursor-pointer shadow-sm">
          <Plus aria-hidden />
          {t('button')}
        </Button>
      }
      title={t('title')}
      description={t('description')}
      submitLabel={t('submit')}
      saving={saving}
      validate={() => validateClusterForm(form, t)}
      onSubmit={() => void handleSubmit()}
    >
      <div className="grid gap-2">
        <Label htmlFor="cluster-name">{t('name')}</Label>
        <Input
          id="cluster-name"
          placeholder="us-east-1"
          value={form.name}
          maxLength={NAME_MAX_LENGTH}
          onChange={(e) => patchForm({ name: e.target.value })}
        />
      </div>
      <FieldGrid>
        <div className="grid gap-2">
          <Label htmlFor="cluster-region">{t('region')}</Label>
          <Select value={form.region} onValueChange={(v) => patchForm({ region: v as Region })}>
            <SelectTrigger id="cluster-region" className="w-full">
              <SelectValue placeholder={t('regionPlaceholder')} />
            </SelectTrigger>
            <SelectContent position="popper" align="start">
              {REGIONS.map((r) => (
                <SelectItem key={r} value={r}>
                  {tr(r)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="cluster-status">{t('status')}</Label>
          <Select
            value={form.status}
            onValueChange={(v) => patchForm({ status: v as ClusterStatus })}
          >
            <SelectTrigger id="cluster-status" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent position="popper" align="start">
              {CLUSTER_STATUSES.map((s) => (
                <SelectItem key={s} value={s}>
                  {ts(s)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </FieldGrid>
      <FieldGrid cols={3}>
        <div className="grid gap-2">
          <Label htmlFor="cluster-city">{t('city')}</Label>
          <Input
            id="cluster-city"
            placeholder="Ashburn"
            value={form.city}
            maxLength={CITY_MAX_LENGTH}
            onChange={(e) => patchForm({ city: e.target.value })}
          />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="cluster-country">{t('country')}</Label>
          <Input
            id="cluster-country"
            placeholder="US"
            value={form.country}
            maxLength={2}
            onChange={(e) => patchForm({ country: e.target.value.toUpperCase() })}
          />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="cluster-nodes">{t('nodes')}</Label>
          <Input
            id="cluster-nodes"
            type="number"
            min={0}
            step={1}
            value={form.nodes}
            onChange={(e) => patchForm({ nodes: e.target.value })}
          />
        </div>
      </FieldGrid>
      <div className="grid gap-2">
        <Label htmlFor="cluster-anycast">{t('anycast')}</Label>
        <Textarea
          id="cluster-anycast"
          placeholder={'203.0.113.10\n2001:db8:10::1'}
          value={form.anycast}
          onChange={(e) => patchForm({ anycast: e.target.value })}
        />
        <p className="text-xs text-muted-foreground">{t('anycastHint')}</p>
      </div>
    </FormDialog>
  );
}
