import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { statusToJSON } from '@sentinez/proto/sentinez/types/v1/known';

/** The status of a resource as BadgeStatus takes it: STATUS_ACTIVE -> "active" */
export const resourceStatus = (r: Resource) =>
  statusToJSON(r.status).replace('STATUS_', '').toLowerCase();
