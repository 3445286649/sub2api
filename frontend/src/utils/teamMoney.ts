// Keep usage precision without hiding small charges or adding trailing zeroes.
export function formatTeamMoney(value?: number): string {
  const amount = Number(value || 0)
  if (amount !== 0 && Math.abs(amount) < 0.0000000001) {
    return amount < 0 ? '> -$0.0000000001' : '< $0.0000000001'
  }
  return `$${amount.toFixed(10).replace(/(\.\d{4}.*?)0+$/, '$1')}`
}
