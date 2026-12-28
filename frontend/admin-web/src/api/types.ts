export interface PageResult<T> {
  items: T[]
  page: number
  page_size: number
  total: number
}

export interface AuthSession {
  id: string
  user_agent: string
  created_at: string
  expires_at: string
  current: boolean
}

export interface UserAccount {
  id: string
  username: string
  display_name: string
  role_code: string
  status: string
  created_at: string
  updated_at: string
}

export interface Advertiser {
  id: string
  name: string
  status: string
  contact_name: string
  remark: string
  created_at: string
  updated_at: string
}

export interface Channel {
  id: string
  name: string
  status: string
  default_cost: string
  created_at: string
  updated_at: string
}

export interface Offer {
  id: string
  advertiser_id: string
  name: string
  status: string
  billing_type: string
  revenue_amount: string
  default_cost_amount: string
  currency: string
  daily_budget: string | null
  daily_click_cap: number | null
  daily_conversion_cap: number | null
  attribution_window_hours: number
  created_at: string
  updated_at: string
}

export interface Destination {
  id: string
  offer_id: string
  name: string
  target_url: string
  status: string
  priority: number
  weight: number
  geo_rules: Record<string, unknown>
  device_rules: Record<string, unknown>
  last_health_at: string | null
}

export interface DomainEndpoint {
  id: string
  hostname: string
  port: number
  tls_enabled: boolean
  status: string
  certificate_expires_at: string | null
  last_checked_at: string | null
}

export interface TrackingLink {
  id: string
  short_code: string
  channel_id: string
  offer_id: string | null
  rule_set_id: string | null
  link_type: string
  channel_name: string
  offer_name: string
  rule_set_name: string
  domain_endpoint_id: string
  status: string
  allowed_params: string[]
  config_version: number
  url: string
  fallback_url: string
  expires_at: string | null
  created_at: string
}

export interface RuleCondition {
  field: string
  operator: string
  values: string[]
}

export interface RuleTarget {
  id: string
  url: string
  weight: number
  priority: number
  enabled: boolean
  healthy: boolean
}

export interface RuleStream {
  name?: string
  selector?: string
  conditions?: RuleCondition[]
  destinations?: RuleTarget[]
}

export interface RuleConfig {
  streams?: RuleStream[]
  fallback_url?: string
}

export interface RuleSet {
  id: string
  name: string
  status: string
  published_version: number
  latest_version: number
  config: RuleConfig
}

export interface Conversion {
  id: string
  advertiser_id: string
  offer_id: string
  channel_id: string
  click_id: string
  order_id: string
  event_type: string
  status: string
  amount: string
  payout: string
  currency: string
  occurred_at: string
  received_at: string
}

export interface PostbackTemplate {
  id: string
  channel_id: string
  name: string
  http_method: string
  url_template: string
  status: string
  created_at: string
}

export interface PostbackDelivery {
  id: string
  conversion_id: string
  template_id: string
  status: string
  attempt_count: number
  next_attempt_at: string | null
  last_http_status: number | null
  last_error: string
  created_at: string
}

export interface ClickRow {
  occurred_at: string
  click_id: string
  channel_id: string
  offer_id: string
  link_id: string
  destination_id: string
  subject_id: string
  country: string
  device: string
  os: string
  browser: string
  referer: string
  sub1: string
  risk_score: number
  revenue: string
  cost: string
  status: string
  latency_ms: number
}

export interface TrendPoint {
  bucket: string
  clicks: number
  unique_visitors: number
  conversions: number
  revenue: string
  cost: string
  profit: string
}

export interface ReportOverview {
  clicks: number
  unique_visitors: number
  conversions: number
  revenue: string
  cost: string
  profit: string
  epc: string
  cvr: number
  roi: number
  risk_clicks: number
  from: string
  to: string
}

export interface RiskReview {
  disposition: string
  note: string
  reviewed_at: string
}

export interface RiskEvent {
  occurred_at: string
  click_id: string
  channel_id: string
  offer_id: string
  link_id: string
  subject_id: string
  device: string
  browser: string
  risk_score: number
  risk_reasons: string[]
  review?: RiskReview
}

export interface RiskListEntry {
  id: string
  list_type: string
  subject_type: string
  value_hash: string
  scope_type: string
  scope_id: string | null
  reason: string
  expires_at: string | null
  created_at: string
}

export interface ExportTask {
  id: string
  type: 'clicks' | 'conversions'
  status: string
  row_count: number
  error: string
  created_at: string
  expires_at: string | null
}

export interface BatchJob {
  id: string
  job_type: string
  status: string
  total_count: number
  success_count: number
  failed_count: number
  error_summary: string
  created_at: string
  updated_at: string
}

export interface BackupSet {
  id: string
  environment: string
  source_type: string
  backup_type: string
  object_key: string
  size_bytes: number
  sha256: string
  status: string
  verified_at: string | null
  pinned_at: string | null
  created_at: string
  completed_at: string | null
}

export interface RestoreJob {
  id: string
  backup_set_id: string
  target_environment: string
  status: string
  requested_by: string
  approved_by: string | null
  requested_at: string
  completed_at: string | null
  validation: string
}

export interface PrivacyDeletion {
  id: string
  subject_hash: string
  status: string
  reason: string
  requested_at: string
  completed_at: string | null
}

export interface AuditLog {
  id: string
  actor_id: string | null
  action: string
  resource_type: string
  resource_id: string
  created_at: string
  request_id?: string
}

export interface SystemStatus {
  dependencies: Record<string, boolean>
  checked_at?: string
}

export type DetailRecord = Record<string, unknown>
