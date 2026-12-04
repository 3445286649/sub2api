import type { TicketPriority } from '@/api/tickets'

/** 优先级 → 徽章样式，工单列表与会话标题共用。 */
export function priorityBadgeClass(priority: TicketPriority): string {
  if (priority === 'urgent') return 'badge-danger'
  if (priority === 'high') return 'badge-warning'
  return 'badge-gray'
}

export function ticketDateLocale(locale: string): string {
  return locale === 'zh' ? 'zh-CN' : 'en-GB'
}

export function formatTicketDate(value: string, locale: string): string {
  return new Intl.DateTimeFormat(ticketDateLocale(locale), {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false
  }).format(new Date(value))
}

export function formatTicketShortDate(value: string, locale: string): string {
  return new Intl.DateTimeFormat(ticketDateLocale(locale), {
    month: '2-digit',
    day: '2-digit'
  }).format(new Date(value))
}
