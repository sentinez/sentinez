'use client';

import { DomainEventExplorer } from '../domain-explorer';
import { useCDNRuleConfig } from '@/components/event-explorer/kinds/cdn-rule';

export default function View() {
  const config = useCDNRuleConfig();
  return <DomainEventExplorer config={config} />;
}
