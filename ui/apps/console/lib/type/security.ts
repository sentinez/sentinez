import {
  Category,
  EngineMode,
  RuleState,
  CRSVersion,
  Provider,
  Setting,
} from '@sentinez/proto/sentinez/types/security/v1/ruleset_setting';
import {
  FieldSource,
  Operator,
  SecurityActionType,
  TrafficActionType,
} from '@sentinez/proto/sentinez/types/security/v1/rule';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';

// Labels and descriptions live in the "Enum" messages namespace; translate them
// with useSecurityOptions() from '@/hooks/use-security-options'.

/** Selectable field sources, in display order (key into Enum.fieldSource) */
export const FIELD_SOURCES = [
  { key: 'method', value: FieldSource.FIELD_SOURCE_METHOD },
  { key: 'host', value: FieldSource.FIELD_SOURCE_HOST },
  { key: 'path', value: FieldSource.FIELD_SOURCE_PATH },
  { key: 'header', value: FieldSource.FIELD_SOURCE_HEADER },
  { key: 'query', value: FieldSource.FIELD_SOURCE_QUERY },
  { key: 'body', value: FieldSource.FIELD_SOURCE_BODY },
  { key: 'ip', value: FieldSource.FIELD_SOURCE_IP },
  { key: 'ja4', value: FieldSource.FIELD_SOURCE_JA4 },
  { key: 'tls', value: FieldSource.FIELD_SOURCE_TLS },
  { key: 'tlsGroup', value: FieldSource.FIELD_SOURCE_TLS_GROUP },
  { key: 'tlsPqc', value: FieldSource.FIELD_SOURCE_TLS_PQC },
] as const;

export const OPERATOR_OPTIONS: { label: string; value: Operator }[] = [
  { label: '==', value: Operator.OPERATOR_EQ },
  { label: '!=', value: Operator.OPERATOR_NE },
  { label: '>', value: Operator.OPERATOR_GT },
  { label: '>=', value: Operator.OPERATOR_GTE },
  { label: '<', value: Operator.OPERATOR_LT },
  { label: '<=', value: Operator.OPERATOR_LTE },
  { label: 'contains', value: Operator.OPERATOR_CONTAINS },
  { label: 'prefix', value: Operator.OPERATOR_PREFIX },
  { label: 'suffix', value: Operator.OPERATOR_SUFFIX },
  { label: 'matches', value: Operator.OPERATOR_MATCHES },
  { label: 'in', value: Operator.OPERATOR_IN },
  { label: 'not in', value: Operator.OPERATOR_NOT_IN },
];

// ─── Enum → label / message key maps ─────────────────────────────────────────

/** Stable English names used by statusLabel() / BadgeStatus, not for display */
export const STATUS_LABEL: Record<Status, string> = {
  [Status.STATUS_UNSPECIFIED]: 'Unspecified',
  [Status.STATUS_ACTIVE]: 'Active',
  [Status.STATUS_DISABLE]: 'Disable',
  [Status.STATUS_PENDING]: 'Pending',
  [Status.UNRECOGNIZED]: 'Unknown',
};

/** Returns a lowercase label used by BadgeStatus ("active" | "disable" | …) */
export function statusLabel(status: Status | number | undefined): string {
  if (status === undefined) return 'disable';
  return (STATUS_LABEL[status as Status] ?? 'unknown').toLowerCase();
}

export const OPERATOR_LABEL: Record<Operator, string> = {
  [Operator.OPERATOR_UNSPECIFIED]: 'Unspecified',
  [Operator.OPERATOR_EQ]: '==',
  [Operator.OPERATOR_NE]: '!=',
  [Operator.OPERATOR_CONTAINS]: 'contains',
  [Operator.OPERATOR_MATCHES]: 'matches',
  [Operator.OPERATOR_IN]: 'in',
  [Operator.OPERATOR_PREFIX]: 'prefix',
  [Operator.OPERATOR_SUFFIX]: 'suffix',
  [Operator.OPERATOR_GT]: '>',
  [Operator.OPERATOR_GTE]: '>=',
  [Operator.OPERATOR_LT]: '<',
  [Operator.OPERATOR_LTE]: '<=',
  [Operator.OPERATOR_NOT_IN]: 'not in',
  [Operator.UNRECOGNIZED]: 'Unknown',
};

/** Key into Enum.actionType / Enum.actionTypeDescription */
export const ACTION_TYPE_KEY = {
  [SecurityActionType.SECURITY_ACTION_TYPE_UNSPECIFIED]: 'unspecified',
  [SecurityActionType.SECURITY_ACTION_TYPE_BLOCK]: 'block',
  [SecurityActionType.SECURITY_ACTION_TYPE_LOG]: 'log',
  [SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE]: 'challenge',
  [SecurityActionType.SECURITY_ACTION_TYPE_SET_TAG]: 'setTag',
  [SecurityActionType.SECURITY_ACTION_TYPE_RATE_LIMIT]: 'rateLimit',
  [SecurityActionType.UNRECOGNIZED]: 'unknown',
} as const satisfies Record<SecurityActionType, string>;

/** shadcn Badge variant per action, used in rule tables */
export const ACTION_TYPE_BADGE_VARIANT: Record<
  SecurityActionType,
  'default' | 'secondary' | 'destructive' | 'outline'
> = {
  [SecurityActionType.SECURITY_ACTION_TYPE_UNSPECIFIED]: 'outline',
  [SecurityActionType.SECURITY_ACTION_TYPE_BLOCK]: 'destructive',
  [SecurityActionType.SECURITY_ACTION_TYPE_LOG]: 'secondary',
  [SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE]: 'secondary',
  [SecurityActionType.SECURITY_ACTION_TYPE_SET_TAG]: 'outline',
  [SecurityActionType.SECURITY_ACTION_TYPE_RATE_LIMIT]: 'destructive',
  [SecurityActionType.UNRECOGNIZED]: 'outline',
};

/** Key into Enum.actionType / Enum.actionTypeDescription, per traffic action */
export const TRAFFIC_ACTION_TYPE_KEY = {
  [TrafficActionType.TRAFFIC_ACTION_TYPE_UNSPECIFIED]: 'unspecified',
  [TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER]: 'modifyHeader',
  [TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT]: 'redirect',
  [TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO]: 'routeTo',
  [TrafficActionType.UNRECOGNIZED]: 'unknown',
} as const satisfies Record<TrafficActionType, string>;

/** shadcn Badge variant per traffic action, used in rule tables */
export const TRAFFIC_ACTION_TYPE_BADGE_VARIANT: Record<
  TrafficActionType,
  'default' | 'secondary' | 'destructive' | 'outline'
> = {
  [TrafficActionType.TRAFFIC_ACTION_TYPE_UNSPECIFIED]: 'outline',
  [TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER]: 'outline',
  [TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT]: 'secondary',
  [TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO]: 'default',
  [TrafficActionType.UNRECOGNIZED]: 'outline',
};

export interface SelectOption<T> {
  label: string;
  value: T;
  description: string;
}

/** Preset priorities (key into Enum.priority / Enum.priorityDescription) */
export const PRIORITIES = [
  { key: 'critical', value: 1 },
  { key: 'high', value: 10 },
  { key: 'medium', value: 50 },
  { key: 'low', value: 100 },
] as const;

/** Selectable statuses (key into Enum.status / Enum.statusDescription) */
export const STATUSES = [
  { key: 'active', value: Status.STATUS_ACTIVE },
  { key: 'disable', value: Status.STATUS_DISABLE },
] as const;

/** Selectable actions of a SecRule, in display order */
export const ACTION_TYPES: SecurityActionType[] = [
  SecurityActionType.SECURITY_ACTION_TYPE_BLOCK,
  SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE,
  SecurityActionType.SECURITY_ACTION_TYPE_LOG,
  SecurityActionType.SECURITY_ACTION_TYPE_SET_TAG,
];

/** Selectable actions of a traffic rule, in display order */
export const TRAFFIC_ACTION_TYPES: TrafficActionType[] = [
  TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT,
  TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER,
  TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO,
];

// ─── OWASP Core Rule Set ─────────────────────────────────────────────────────

/** Provider of a setting; unset is run as OWASP by the edge */
export const providerOf = (setting?: Setting) => setting?.provider || Provider.PROVIDER_OWASP;

export const isManagedProvider = (provider?: Provider) => provider === Provider.PROVIDER_MANAGED;

/** Source of a managed ruleset, outside the CRSVersion values */
export const MANAGED_SOURCE = -1;

/**
 * Source of a ruleset, picked in one select: the CRS version of an OWASP
 * ruleset, or MANAGED_SOURCE.
 */
export type RulesetSource = CRSVersion | typeof MANAGED_SOURCE;

export const sourceOf = (provider?: Provider, version?: CRSVersion): RulesetSource =>
  isManagedProvider(provider) ? MANAGED_SOURCE : (version ?? CRSVersion.CRS_VERSION_UNSPECIFIED);

/** Engine mode of the provider the setting uses */
export const modeOf = (setting?: Setting) =>
  (isManagedProvider(setting?.provider) ? setting?.managed?.mode : setting?.crs?.mode) ??
  EngineMode.ENGINE_MODE_UNSPECIFIED;

/** Selectable engine modes (key into Enum.engineMode / Enum.engineModeDescription) */
export const ENGINE_MODES = [
  { key: 'on', value: EngineMode.ENGINE_MODE_ON },
  { key: 'detectionOnly', value: EngineMode.ENGINE_MODE_DETECTION_ONLY },
  { key: 'off', value: EngineMode.ENGINE_MODE_OFF },
] as const;

/** shadcn Badge variant per engine mode, used in the rulesets table */
export const ENGINE_MODE_BADGE_VARIANT: Record<EngineMode, 'default' | 'secondary' | 'outline'> = {
  [EngineMode.ENGINE_MODE_UNSPECIFIED]: 'outline',
  [EngineMode.ENGINE_MODE_OFF]: 'outline',
  [EngineMode.ENGINE_MODE_DETECTION_ONLY]: 'secondary',
  [EngineMode.ENGINE_MODE_ON]: 'default',
  [EngineMode.UNRECOGNIZED]: 'outline',
};

/** Pinned CRS versions, newest first; CRS_VERSION_UNSPECIFIED means "latest supported" */
export const CRS_VERSIONS = [
  { label: '4.17.0', value: CRSVersion.CRS_VERSION_V4_17_0 },
  { label: '4.16.0', value: CRSVersion.CRS_VERSION_V4_16_0 },
] as const;

/** CRS rule groups in rule-ID order (key into Enum.crsCategory); `code` is the ID prefix */
export const CRS_CATEGORIES = [
  { key: 'commonExceptions', code: 905, value: Category.CATEGORY_COMMON_EXCEPTIONS },
  { key: 'methodEnforcement', code: 911, value: Category.CATEGORY_METHOD_ENFORCEMENT },
  { key: 'scannerDetection', code: 913, value: Category.CATEGORY_SCANNER_DETECTION },
  { key: 'protocolEnforcement', code: 920, value: Category.CATEGORY_PROTOCOL_ENFORCEMENT },
  { key: 'protocolAttack', code: 921, value: Category.CATEGORY_PROTOCOL_ATTACK },
  { key: 'multipartAttack', code: 922, value: Category.CATEGORY_MULTIPART_ATTACK },
  { key: 'lfi', code: 930, value: Category.CATEGORY_LFI },
  { key: 'rfi', code: 931, value: Category.CATEGORY_RFI },
  { key: 'rce', code: 932, value: Category.CATEGORY_RCE },
  { key: 'php', code: 933, value: Category.CATEGORY_PHP },
  { key: 'generic', code: 934, value: Category.CATEGORY_GENERIC },
  { key: 'xss', code: 941, value: Category.CATEGORY_XSS },
  { key: 'sqli', code: 942, value: Category.CATEGORY_SQLI },
  { key: 'sessionFixation', code: 943, value: Category.CATEGORY_SESSION_FIXATION },
  { key: 'java', code: 944, value: Category.CATEGORY_JAVA },
  { key: 'dataLeakages', code: 950, value: Category.CATEGORY_DATA_LEAKAGES },
  { key: 'dataLeakagesSql', code: 951, value: Category.CATEGORY_DATA_LEAKAGES_SQL },
  { key: 'dataLeakagesJava', code: 952, value: Category.CATEGORY_DATA_LEAKAGES_JAVA },
  { key: 'dataLeakagesPhp', code: 953, value: Category.CATEGORY_DATA_LEAKAGES_PHP },
  { key: 'dataLeakagesIis', code: 954, value: Category.CATEGORY_DATA_LEAKAGES_IIS },
  { key: 'webShells', code: 955, value: Category.CATEGORY_WEB_SHELLS },
  { key: 'dataLeakagesRuby', code: 956, value: Category.CATEGORY_DATA_LEAKAGES_RUBY },
] as const;

/** HTTP methods offered for RequestPolicy.allowed_methods */
export const HTTP_METHODS = [
  'GET',
  'HEAD',
  'POST',
  'PUT',
  'PATCH',
  'DELETE',
  'OPTIONS',
  'CONNECT',
  'TRACE',
];

/** Rule groups from this ID prefix on inspect the response */
export const CRS_RESPONSE_CODE = 950;

/** Selectable rule states (key into Enum.ruleState / Enum.ruleStateDescription) */
export const RULE_STATES = [
  { key: 'disabled', value: RuleState.RULE_STATE_DISABLED },
  { key: 'detectionOnly', value: RuleState.RULE_STATE_DETECTION_ONLY },
  { key: 'enabled', value: RuleState.RULE_STATE_ENABLED },
] as const;

/** Bounds of a CRS rule ID (buf.validate on ExclusionTarget.rule_id / RuleOverride.id) */
export const CRS_RULE_ID_MIN = 900000;
export const CRS_RULE_ID_MAX = 999999;

/** Expression sources the edge cannot translate to SecLang for a scoped exclusion / override */
export const CRS_UNSUPPORTED_SOURCES: FieldSource[] = [
  FieldSource.FIELD_SOURCE_BODY,
  FieldSource.FIELD_SOURCE_JA4,
  FieldSource.FIELD_SOURCE_TLS,
  FieldSource.FIELD_SOURCE_TLS_GROUP,
  FieldSource.FIELD_SOURCE_TLS_PQC,
];
