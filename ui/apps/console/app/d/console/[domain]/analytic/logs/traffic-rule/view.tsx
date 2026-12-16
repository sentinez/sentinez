'use client';

import { DomainEventExplorer } from '../domain-explorer';
import { useTrafficRuleConfig } from '@/components/event-explorer/kinds/traffic-rule';

export default function View() {
  const config = useTrafficRuleConfig();
  return <DomainEventExplorer config={config} />;
}
