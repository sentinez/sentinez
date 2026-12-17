'use client';

import { DomainEventExplorer } from '../domain-explorer';
import { useWaitingRoomConfig } from '@/components/event-explorer/kinds/waiting-room';

export default function View() {
  const config = useWaitingRoomConfig();
  return <DomainEventExplorer config={config} />;
}
