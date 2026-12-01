import { describe, expect, it } from 'vitest'
import { formatTeamMoney } from '../teamMoney'

describe('team money display', () => {
  it.each([
    [undefined, '$0.0000'], [0, '$0.0000'], [1.25, '$1.2500'],
    [0.00000756, '$0.00000756'], [-0.00000756, '$-0.00000756'],
    [1.00000756, '$1.00000756'], [0.0000000001, '$0.0000000001'],
    [0.00000000001, '< $0.0000000001'], [-0.00000000001, '> -$0.0000000001'],
    [9980554.51, '$9980554.5100'], [128.4375, '$128.4375'], [123456789.12345678, '$123456789.123457'],
  ])('formats %s as %s', (value, expected) => {
    expect(formatTeamMoney(value)).toBe(expected)
  })
})
