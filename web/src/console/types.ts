export interface UsageSummary {
  range: string;
  scope: string;
  used_credits: number;
  available_credits: number;
  total_credits: number;
  usage_ratio: number;
  reset_at: string;
  active_users: number;
  active_user_peak: number;
  requests: number;
  daily_average: number;
  cache_hit_rate: number | null;
  low_peak_ratio: number | null;
  rate_limit_per_minute: number;
}

export interface UsageHeatPoint { day: string; requests: number; credits: number; active_users: number; }
export interface UsageMember { user_id: number; email: string; display_name: string; requests: number; credits: number; }
export interface UsageTrendPoint { timestamp: string; requests: number; credits: number; }

export interface UsageReport {
  summary: UsageSummary;
  heatmap: UsageHeatPoint[];
  members: UsageMember[];
  trend: UsageTrendPoint[];
}

export interface AnalysisItem {
  dimension_key: string;
  requests: number;
  error_requests: number;
  total_tokens: number;
  credits: number;
  average_latency_ms: number;
  rate_limit_hits: number;
}

export interface UserApiKey {
  id: number;
  name: string;
  key_prefix: string;
  key_type: string;
  rate_limit_per_minute: number;
  rate_limit_tpm: number;
  status: string;
  last_used_at: string | null;
}

export interface OrgMember {
  id: number;
  email: string;
  display_name: string;
  role: string;
  status: string;
  created_at: string;
}

export interface PlanWindow {
  period_type: string;
  total_micro: number;
  remaining_micro: number;
  reset_at: string | null;
}

export interface PlanSubscriptionVM {
  name: string;
  tier: string;
  status: string;
  expires_at: string | null;
}

export interface MySeatVM { seat_id: number; seat_key: string; seat_type: string; status: string; }

export interface ConsolePlanOverview {
  plan_type: string;
  is_org_admin: boolean;
  org_name?: string;
  subscription: PlanSubscriptionVM | null;
  my_seat: MySeatVM | null;
  allocated_seats: number;
  total_seats: number;
  windows: PlanWindow[];
}

export interface TeamUsagePoint { day: string; credits?: number; tokens?: number; users?: number; }
export interface TeamUsageModelDay { day: string; model: string; credits: number; tokens: number; }
export interface TeamUsageMember {
  user_id: number;
  name: string;
  email: string;
  rate_limited: boolean;
  credits: number;
  tokens: number;
  tokens_overage: number;
  mcp_overage: number;
  last_active: string | null;
  trend_percent: number;
}
export interface TeamUsageMetrics {
  credits_total: number;
  tokens_total: number;
  credits_daily_avg: number;
  cache_hit_rate: number;
  low_peak_ratio: number;
}
export interface TeamUsageReport {
  is_org_admin: boolean;
  org_name: string;
  range: string;
  from: string;
  to: string;
  activity: {
    total_active_users: number;
    daily_peak: number;
    peak_day: string;
    total_users: number;
    points: TeamUsagePoint[];
  };
  current: TeamUsageMetrics;
  previous: TeamUsageMetrics;
  days: TeamUsagePoint[];
  model_days: TeamUsageModelDay[];
  members: TeamUsageMember[];
}

export interface MyUsageActivity {
  total_tokens: number;
  peak_tokens: number;
  peak_day: string;
  total_duration_ms: number;
  current_streak_days: number;
  longest_streak_days: number;
  points: TeamUsagePoint[];
}

export interface MyUsageReport {
  range: string;
  from: string;
  to: string;
  activity: MyUsageActivity;
  current: TeamUsageMetrics;
  previous: TeamUsageMetrics;
  days: TeamUsagePoint[];
  model_days: TeamUsageModelDay[];
}

export interface OrgSeat {
  id: number;
  seat_key: string;
  seat_type: string;
  project_id: string;
  status: string;
  user_id: number;
  email: string;
  display_name: string;
  bound_at: string;
  unbound_at: string | null;
  expires_at: string | null;
}

export interface OrgSeatSubscription {
  type: string;
  tier: string;
  status: string;
  expires_at: string | null;
}

export interface OrgSeatOverview {
  subscription: OrgSeatSubscription | null;
  total_seats: number;
  allocated_seats: number;
  seats: OrgSeat[];
}

export interface UserOrganizationItem {
  organization: { id: number; code: string; name: string; status: string };
  role: string;
}
