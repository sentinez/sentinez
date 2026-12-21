'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';
import { Plus, Trash2 } from 'lucide-react';
import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';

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
import { deleteDomainRoute, setDomainRoute } from '@/lib/api/edges';
import {
  STEERING_POLICIES,
  type DomainRoute,
  type EdgeCluster,
  type SteeringPolicy,
} from '@/lib/type/edges';
import { FormDialog, useSubmit } from './form-dialog';

// The limit of the proto (SetDomainRouteRequest.targets)
const TARGETS_MAX = 32;

/** A target of the form: the numbers as typed */
type TargetForm = { clusterId: string; weight: string; priority: string };
type RouteForm = { policy: SteeringPolicy; targets: TargetForm[] };

type Translator = ReturnType<typeof useTranslations<'Edges.route'>>;

// The form of route, else a latency route to the first cluster
function routeFormOf(route: DomainRoute | undefined, clusters: EdgeCluster[]): RouteForm {
  if (!route) {
    const first = clusters[0];
    return {
      policy: 'latency',
      targets: first ? [{ clusterId: first.id, weight: '100', priority: '1' }] : [],
    };
  }
  return {
    policy: route.policy,
    targets: route.targets.map((t, i) => ({
      clusterId: t.clusterId,
      weight: String(t.weight ?? 0),
      priority: String(t.priority ?? i + 1),
    })),
  };
}

// The first error of form, as the service would answer it; null when valid
function validateRouteForm(form: RouteForm, t: Translator): string | null {
  const { policy, targets } = form;
  if (targets.length === 0) return t('targetsRequired');
  if (targets.length > TARGETS_MAX) return t('targetsTooMany', { max: TARGETS_MAX });
  if (targets.some((x) => !x.clusterId)) return t('clusterRequired');
  if (new Set(targets.map((x) => x.clusterId)).size !== targets.length) return t('clusterTwice');
  if (policy === 'weighted') {
    const weights = targets.map((x) => Number(x.weight));
    if (weights.some((w) => !Number.isInteger(w) || w < 0 || w > 100)) return t('weightInvalid');
    const sum = weights.reduce((a, b) => a + b, 0);
    if (sum !== 100) return t('weightSum', { sum });
  }
  if (policy === 'failover') {
    const priorities = targets.map((x) => Number(x.priority));
    if (priorities.some((p) => !Number.isInteger(p) || p < 1)) return t('priorityInvalid');
    if (new Set(priorities).size !== priorities.length) return t('priorityTwice');
  }
  return null;
}

/**
 * The form of the steering of a domain to the edge clusters, in a dialog:
 * its policy and its targets (a weight each when weighted, a priority when
 * failover); it replaces the route of the domain, or removes it. For the
 * super admins only, the service refuses anyone else.
 */
export function RouteDialog({
  resource,
  route,
  clusters,
  onClose,
  onSaved,
}: {
  resource: Resource;
  route?: DomainRoute;
  clusters: EdgeCluster[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const t = useTranslations('Edges.route');
  const tp = useTranslations('Edges.policies');
  const [form, setForm] = useState<RouteForm>(() => routeFormOf(route, clusters));
  const { saving, submit } = useSubmit();
  const { policy, targets } = form;

  const patchTarget = (i: number, patch: Partial<TargetForm>) =>
    setForm((f) => ({
      ...f,
      targets: f.targets.map((x, j) => (j === i ? { ...x, ...patch } : x)),
    }));
  const removeTarget = (i: number) =>
    setForm((f) => ({ ...f, targets: f.targets.filter((_, j) => j !== i) }));
  // the next cluster not targeted yet, the next priority
  const unused = clusters.filter((c) => !targets.some((x) => x.clusterId === c.id));
  const addTarget = () =>
    setForm((f) => ({
      ...f,
      targets: [
        ...f.targets,
        { clusterId: unused[0]?.id ?? '', weight: '0', priority: String(f.targets.length + 1) },
      ],
    }));

  // the server keeps only the weight or the priority the policy reads
  async function run(call: () => Promise<unknown>, success: string) {
    if (!(await submit(call, success))) return;
    onSaved();
    onClose();
  }

  const handleSave = () =>
    void run(
      () =>
        setDomainRoute({
          resourceId: resource.id,
          policy,
          targets: targets.map((x) => ({
            clusterId: x.clusterId,
            weight: Number(x.weight),
            priority: Number(x.priority),
          })),
        }),
      t('saved', { domain: resource.domain }),
    );

  const handleRemove = () =>
    void run(
      () => deleteDomainRoute({ resourceId: resource.id }),
      t('removed', { domain: resource.domain }),
    );

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={t('title', { domain: resource.domain })}
      description={t('description')}
      saving={saving}
      validate={() => validateRouteForm(form, t)}
      onSubmit={handleSave}
      footer={
        route && (
          <Button
            type="button"
            variant="destructive"
            className="mr-auto cursor-pointer"
            disabled={saving}
            onClick={handleRemove}
          >
            {t('remove')}
          </Button>
        )
      }
    >
      <div className="grid gap-2">
        <Label htmlFor="route-policy">{t('policy')}</Label>
        <Select
          value={policy}
          onValueChange={(v) => setForm((f) => ({ ...f, policy: v as SteeringPolicy }))}
        >
          <SelectTrigger id="route-policy" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper" align="start">
            {STEERING_POLICIES.map((p) => (
              <SelectItem key={p} value={p}>
                {tp(`${p}.name`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <p className="text-xs text-muted-foreground">{tp(`${policy}.description`)}</p>
      </div>
      <div className="grid gap-2">
        <Label>{t('targets')}</Label>
        {clusters.length === 0 && <p className="text-xs text-muted-foreground">{t('noCluster')}</p>}
        {targets.map((target, i) => (
          <div key={i} className="flex items-center gap-2">
            <Select
              value={target.clusterId}
              onValueChange={(v) => patchTarget(i, { clusterId: v })}
            >
              <SelectTrigger className="min-w-0 flex-1" aria-label={t('cluster')}>
                <SelectValue placeholder={t('cluster')} />
              </SelectTrigger>
              <SelectContent position="popper" align="start">
                {clusters.map((c) => (
                  <SelectItem
                    key={c.id}
                    value={c.id}
                    // a cluster targeted by another row
                    disabled={c.id !== target.clusterId && !unused.includes(c)}
                  >
                    {c.name} · {c.city || c.country}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {policy === 'weighted' && (
              <Input
                type="number"
                min={0}
                max={100}
                step={1}
                className="w-24"
                aria-label={t('weight')}
                title={t('weight')}
                value={target.weight}
                onChange={(e) => patchTarget(i, { weight: e.target.value })}
              />
            )}
            {policy === 'failover' && (
              <Input
                type="number"
                min={1}
                step={1}
                className="w-24"
                aria-label={t('priority')}
                title={t('priority')}
                value={target.priority}
                onChange={(e) => patchTarget(i, { priority: e.target.value })}
              />
            )}
            <Button
              type="button"
              size="icon"
              variant="ghost"
              className="shrink-0 cursor-pointer"
              aria-label={t('removeTarget')}
              title={t('removeTarget')}
              onClick={() => removeTarget(i)}
            >
              <Trash2 aria-hidden />
            </Button>
          </div>
        ))}
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="w-fit cursor-pointer"
          disabled={unused.length === 0 || targets.length >= TARGETS_MAX}
          onClick={addTarget}
        >
          <Plus aria-hidden />
          {t('addTarget')}
        </Button>
        <p className="text-xs text-muted-foreground">{t(`hint.${policy}`)}</p>
      </div>
    </FormDialog>
  );
}
