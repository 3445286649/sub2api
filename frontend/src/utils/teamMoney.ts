// Keep usage precision without hiding small charges or adding trailing zeroes.
export function formatTeamMoney(value?: number): string {
  const amount = Number(value || 0)
  if (amount !== 0 && Math.abs(amount) < 0.0000000001) {
    return amount < 0 ? '> -$0.0000000001' : '< $0.0000000001'
  }
  // Doubles carry ~15 significant digits; asking for more decimals on large
  // amounts prints binary noise (9980554.51 -> 9980554.5099999998).
  const integerDigits = Math.max(1, Math.floor(Math.log10(Math.abs(amount) || 1)) + 1)
  const decimals = Math.max(4, Math.min(10, 15 - integerDigits))
  return `$${amount.toFixed(decimals).replace(/(\.\d{4}.*?)0+$/, '$1')}`
}
