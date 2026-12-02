import { apiClient } from './client'
import type { UsageQueryParams, TrendDataPoint, ModelStat, GroupStat, UserBreakdownItem } from '@/types'
export interface UsageChoice { id: number; name: string; team_id?: number; team_name?: string; user_id?: number; history_status?: 'former' | 'dissolved' }
export interface UsageOptions { keys: UsageChoice[]; teams: UsageChoice[]; members: UsageChoice[] }
export async function getUsageOptions(params: UsageQueryParams & { search?: string } = {}, admin = false): Promise<UsageOptions> {
  return (await apiClient.get<UsageOptions>(admin ? '/admin/usage/options' : '/usage/options', { params })).data
}
export async function getUsageCharts(params: UsageQueryParams & { part?: string; granularity?: string; model_source?: string }) {
  return (await apiClient.get<{ trend: TrendDataPoint[]; groups: GroupStat[]; models: ModelStat[]; users: UserBreakdownItem[] }>('/admin/usage/charts', { params })).data
}
