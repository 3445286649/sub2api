const SECTION_PATHS = [
  { id: 'workspace', paths: ['/dashboard', '/keys', '/usage', '/teams'] },
  { id: 'tools', paths: ['/studio', '/batch-image', '/available-channels', '/monitor', '/settings/mcp'] },
  { id: 'billing', paths: ['/subscriptions', '/purchase', '/orders', '/redeem', '/affiliate', '/acquisition'] },
  { id: 'account', paths: ['/support', '/profile'] },
] as const

// Call after feature/simple-mode filtering so empty sections disappear naturally.
export function groupSelfNavItems<T extends { path: string }>(items: T[]) {
  const sections = SECTION_PATHS.map(section => ({
    id: section.id as string,
    items: section.paths.flatMap(path => items.filter(item => item.path === path)),
  }))
  const known = new Set<string>(SECTION_PATHS.flatMap(section => [...section.paths]))
  sections.push({ id: 'more', items: items.filter(item => !known.has(item.path)) })
  return sections.filter(section => section.items.length > 0)
}
