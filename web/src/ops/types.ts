export interface ItemsResponse<T> {
  items: T[];
}

export interface ItemResponse<T> {
  item: T;
}

export interface OpsSummary {
  requests: number;
  requests_change: number;
  success_rate: number;
  success_rate_change: number;
  p95_latency_ms: number;
  p95_latency_change: number;
  active_organizations: number;
  active_organizations_change: number;
  credits_consumed: number;
  credits_change: number;
}

export interface OpsSeriesPoint {
  bucket: string;
  requests: number;
  success: number;
  errors: number;
  p95_latency_ms: number;
  credits: number;
}

export interface OpsModelMix {
  model: string;
  requests: number;
  credits: number;
  share: number;
}

export interface OpsTask {
  id: string;
  title: string;
  type: string;
  severity: 'success' | 'warning' | 'danger' | 'neutral';
  count: number;
  href: string;
  created_at: string;
}

export interface OpsDashboard {
  range: string;
  from: string;
  until: string;
  generated_at: string;
  summary: OpsSummary;
  series: OpsSeriesPoint[];
  model_mix: OpsModelMix[];
  tasks: OpsTask[];
}

export interface OpsRecentRequest {
  id: number;
  request_id: string;
  trace_id: string;
  organization: string;
  model: string;
  status: string;
  total_tokens: number;
  latency_ms: number;
  credits: number;
  created_at: string;
}

export interface OpsModel {
  id: number;
  name: string;
  status: 'active' | 'disabled';
  version: string;
  input_credits_per_1k: number;
  output_credits_per_1k: number;
  monthly_quota_tokens: number;
  monthly_tokens: number;
  requests_24h: number;
  error_rate: number;
  p95_latency_ms: number;
  channel_status: string;
  channel_name: string;
  updated_at: string;
}

export interface OpsOrganization {
  id: number;
  code: string;
  name: string;
  status: string;
  risk_level: string;
  health_score: number;
  member_count: number;
  plan_info: string;
  billing_mode: string;
  remaining_micro_credits: number;
  access_region: string;
  admin_email: string;
  created_at: string;
  updated_at: string;
}

export interface OpsOrganizationMember {
  user_id: number;
  email: string;
  display_name: string;
  role: string;
  status: string;
  last_active_at?: string;
  created_at: string;
}

export interface OpsUser {
  id: number;
  user_type: 'internal' | 'external';
  email: string;
  display_name: string;
  role: string;
  status: string;
  organization: string;
  department: string;
  last_active_at?: string;
  created_at: string;
}

export interface OpsAudit {
  id: number;
  actor_type: 'internal' | 'external';
  actor_user_id: number;
  target_type?: 'internal' | 'external';
  actor_display_name: string;
  target_user_id?: number;
  target_display_name?: string;
  resource_type: string;
  resource_id?: number;
  action: string;
  detail: Record<string, unknown>;
  created_at: string;
}

export interface PriceVersion {
  id: number;
  model: string;
  input_credits_per_1k: number;
  output_credits_per_1k: number;
  status: string;
  reason: string;
  created_at: string;
}

export interface OpsOrgSubscription {
  id: number;
  org_id: number;
  org_name: string;
  org_code: string;
  plan_name: string;
  plan_version_id: number;
  version_no: number;
  version_status: string;
  version_price_cny_micro: number;
  version_created_at: string | null;
  tier: string;
  seat_count: number;
  allocated_seats: number;
  external_id: string;
  status: string;
  effective_at: string;
  expires_at: string | null;
  synced_at: string;
  five_hour_credits_micro: number;
  weekly_credits_micro: number;
  monthly_credits_micro: number;
  org_balance_cny_micro: number;
}

export interface OpsSubscriptionSummary {
  customer_count: number;
  total_seats: number;
  total_allocated_seats: number;
}

export interface OpsSubscriptionListResponse {
  items: OpsOrgSubscription[];
  summary: OpsSubscriptionSummary;
}
