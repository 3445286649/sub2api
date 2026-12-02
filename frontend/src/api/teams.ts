import { apiClient } from "./client";

export type TeamRole = "owner" | "admin" | "member";
export interface Team {
  id: number;
  name: string;
  description: string;
  owner_user_id: number;
  status: string;
  my_role: TeamRole;
  my_status: string;
  member_count: number;
  balance?: number;
  frozen_balance?: number;
  my_quota_limit: number;
  my_quota_used: number;
  max_members: number;
  max_api_keys: number;
  allow_member_key_creation: boolean;
  daily_limit_usd?: number;
  daily_usage_usd?: number;
  monthly_limit_usd?: number;
  monthly_usage_usd?: number;
}
export interface TeamMember {
  user_id: number;
  username: string;
  email?: string;
  role: TeamRole;
  status: string;
  quota_limit?: number;
  quota_used?: number;
}
export interface TeamInvitation {
  invitee_email?: string;
  email_available?: boolean;
  email_status?: string;
  email_sent_at?: string;
  email_last_attempt_at?: string;
  id: number;
  team_id: number;
  team_name?: string;
  invite_type: string;
  role: TeamRole;
  status: string;
  expires_at: string;
  max_uses: number;
  used_count: number;
}
export interface TeamKey {
  id: number;
  user_id: number;
  username?: string;
  name: string;
  group_id: number;
  group_name?: string;
  status: string;
  quota: number;
  quota_used: number;
  key_hint?: string;
  revealable?: boolean;
  last_used_at?: string | null;
  created_at?: string;
}
export interface TeamKeySecret {
  id: number;
  key: string;
  revealable?: boolean;
}
export interface TeamUsageRecord {
  id: number;
  user_id: number;
  api_key_id: number;
  model: string;
  actual_cost: number;
  input_tokens: number;
  output_tokens: number;
  created_at: string;
  request_id: string;
}
export interface TeamLedger {
  id: number;
  actor_user_id: number;
  action: string;
  amount: number;
  team_balance_after: number;
  note: string;
  created_at: string;
}
export interface TeamUsage {
  requests: number;
  actual_cost: number;
  input_tokens: number;
  output_tokens: number;
  members: {
    user_id: number;
    username: string;
    status?: string;
    input_tokens?: number;
    output_tokens?: number;
    cache_tokens?: number;
    requests: number;
    actual_cost: number;
  }[];
}
export const teamsAPI = {
  async enabled() {
    return (await apiClient.get<{ enabled: boolean }>("/teams/feature")).data
      .enabled;
  },
  async list() {
    return (await apiClient.get<{ items: Team[] }>("/teams")).data.items;
  },
  async get(id: number) {
    return (await apiClient.get<Team>(`/teams/${id}`)).data;
  },
  async members(id: number) {
    return (
      await apiClient.get<{ items: TeamMember[] }>(`/teams/${id}/members`)
    ).data.items;
  },
  async keys(id: number) {
    return (await apiClient.get<TeamKey[]>(`/teams/${id}/api-keys`)).data;
  },
  async invitations(id: number) {
    return (
      await apiClient.get<{ items: TeamInvitation[] }>(
        `/teams/${id}/invitations`,
      )
    ).data.items;
  },
  async mine() {
    return (
      await apiClient.get<{ items: TeamInvitation[] }>(
        "/teams/invitations/mine",
      )
    ).data.items;
  },
  async ledger(id: number, page = 1) {
    return (
      await apiClient.get<{ items: TeamLedger[]; total: number }>(
        `/teams/${id}/wallet/ledger`,
        { params: { page, page_size: 20 } },
      )
    ).data;
  },
  async usage(id: number, start_date?: string, end_date?: string) {
    return (await apiClient.get<TeamUsage>(`/teams/${id}/usage/summary`, { params: { start_date, end_date } })).data;
  },
  async records(id: number, page = 1) {
    return (
      await apiClient.get<{ items: TeamUsageRecord[]; total: number }>(
        `/teams/${id}/usage`,
        { params: { page, page_size: 20 } },
      )
    ).data;
  },
  async sendInvitationEmail(teamId: number, invitationId: number) {
    return (await apiClient.post(`/teams/${teamId}/invitations/${invitationId}/email`)).data;
  },
  async revealKey(teamId: number, keyId: number) {
    return (
      await apiClient.post<TeamKeySecret>(
        `/teams/${teamId}/api-keys/${keyId}/reveal`,
      )
    ).data;
  },
  async rotateKey(teamId: number, keyId: number) {
    return (
      await apiClient.post<TeamKeySecret>(
        `/teams/${teamId}/api-keys/${keyId}/rotate`,
      )
    ).data;
  },
  async preview(token: string) {
    return (
      await apiClient.get<{
        team_name: string;
        team_id: number;
        expires_at?: string;
        valid: boolean;
        invalid_reason?: string;
        already_member?: boolean;
      }>("/teams/invitations/preview", { params: { token } })
    ).data;
  },
  async accept(token: string) {
    return (
      await apiClient.post<{ team_id: number }>("/teams/invitations/accept", {
        token,
      })
    ).data;
  },
  async mutate(
    method: "post" | "patch" | "delete",
    path: string,
    data: unknown = {},
  ) {
    return (await apiClient.request({ method, url: `/teams${path}`, data }))
      .data;
  },
};
