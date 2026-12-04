import { describe, expect, it } from 'vitest'
import { groupSelfNavItems } from '../sidebarSections'

describe('self service sidebar sections', () => {
 it('groups visible user/admin personal entries and retains badges and custom links', () => {
  const support = { path: '/tickets', badge: 3 }
  const custom = { path: '/custom/42', externalUrl: 'https://example.com' }
  const grouped = groupSelfNavItems([support, { path: '/keys' }, custom, { path: '/purchase' }, { path: '/monitor' }, { path: '/usage' }])
  expect(grouped.map(group => group.id)).toEqual(['workspace', 'tools', 'billing', 'account', 'more'])
  expect(grouped[0].items.map(item => item.path)).toEqual(['/keys', '/usage'])
  expect(grouped[3].items[0]).toBe(support)
  expect(grouped[4].items[0]).toBe(custom)
 })
 it('hides sections whose entries are all disabled and does not invent routes', () => {
  const items = [{ path: '/keys' }, { path: '/profile' }]
  const grouped = groupSelfNavItems(items)
  expect(grouped.map(group => group.id)).toEqual(['workspace', 'account'])
  expect(grouped.flatMap(group => group.items)).toHaveLength(items.length)
  expect(groupSelfNavItems([])).toEqual([])
 })
})
