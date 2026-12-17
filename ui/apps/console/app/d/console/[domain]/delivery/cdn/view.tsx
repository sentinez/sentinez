'use client';

import { RuleListView } from '@/components/rule-list-view';
import { deleteCDNRule, listCDNRules, type Pages } from '@/lib/api/delivery';

async function list(page: Pages, resourceId: string, signal: AbortSignal) {
  const res = await listCDNRules({ page, resourceIds: [resourceId] }, { signal });
  return { items: res.cdnrules, total: res.total };
}

const remove = (id: string) => deleteCDNRule({ id });

export default function View() {
  return <RuleListView namespace="CDNRule" path="cdn" list={list} remove={remove} />;
}
