import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

/**
 * 工单页配色回归。
 *
 * 深色主题一开始就没问题，浅色主题里 --brand / --accent-* 直接当文字用时只有
 * 3.2–3.7:1，低于 WCAG AA 的 4.5:1。这里把「文字色 = 品牌色与正文色按比例混合」
 * 这条约定固化成测试：比例从 CSS 里读，改了比例或改了 token 都会失败。
 */

const root = resolve(__dirname, '../../..')
const globalCss = readFileSync(resolve(root, 'src/style.css'), 'utf8')
const ticketCss = readFileSync(resolve(root, 'src/styles/tickets.css'), 'utf8')

type RGB = [number, number, number]

/** 剥掉注释后把样式表拆成「选择器 → 声明体」，会递归进 @media / @layer */
function blocks(source: string): Array<{ selector: string; body: string }> {
  const clean = source.replace(/\/\*[\s\S]*?\*\//g, '')
  const out: Array<{ selector: string; body: string }> = []
  const walk = (from: number, to: number) => {
    let cursor = from
    let segment = from
    while (cursor < to) {
      if (clean[cursor] === '}') {
        cursor += 1
        segment = cursor
        continue
      }
      if (clean[cursor] !== '{') {
        cursor += 1
        continue
      }
      const selector = clean.slice(segment, cursor).trim().replace(/\s+/g, ' ')
      let depth = 1
      let end = cursor + 1
      while (end < to && depth > 0) {
        if (clean[end] === '{') depth += 1
        else if (clean[end] === '}') depth -= 1
        end += 1
      }
      const body = clean.slice(cursor + 1, end - 1)
      if (selector.startsWith('@')) walk(cursor + 1, end - 1)
      else out.push({ selector, body })
      cursor = end
      segment = end
    }
  }
  walk(0, clean.length)
  return out
}

const globalBlocks = blocks(globalCss)
const ticketBlocks = blocks(ticketCss)

function declarations(source: Array<{ selector: string; body: string }>, selector: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const block of source.filter(b => b.selector === selector)) {
    for (const decl of block.body.split(';')) {
      const [name, ...rest] = decl.split(':')
      if (!name?.trim().startsWith('--')) continue
      out[name.trim()] = rest.join(':').trim()
    }
  }
  return out
}

/** 取某个选择器下所有声明了文字的规则块（含媒体查询里的变体） */
function colorRules(source: Array<{ selector: string; body: string }>, selector: string): string[] {
  const matches = source.filter(b => b.selector === selector && /(^|[;\s])color:/.test(b.body))
  if (!matches.length) throw new Error(`找不到声明颜色的规则：${selector}`)
  return matches.map(b => b.body)
}

function hex(value: string): RGB {
  const raw = String(value || '').trim().replace('#', '')
  const full = raw.length === 3 ? raw.split('').map(c => c + c).join('') : raw
  return [0, 2, 4].map(i => parseInt(full.slice(i, i + 2), 16)) as RGB
}

function luminance([r, g, b]: RGB): number {
  const channel = (v: number) => {
    const s = v / 255
    return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

function contrast(a: RGB, b: RGB): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

function mix(fg: RGB, weight: number, bg: RGB): RGB {
  return fg.map((v, i) => v * weight + bg[i] * (1 - weight)) as RGB
}

/** 从 `color-mix(in srgb, var(--brand) 75%, var(--text))` 的取值里读出百分比 */
function weightOf(value: string): number {
  const match = String(value || '').match(/color-mix\(in srgb, var\(--[a-z-]+\) (\d+)%/)
  return match ? Number(match[1]) / 100 : 1
}

const light = { ...declarations(globalBlocks, ':root'), ...declarations(ticketBlocks, '.tickets-page') }
const dark = {
  ...light,
  ...declarations(globalBlocks, '.dark'),
  ...declarations(ticketBlocks, '.dark .tickets-page')
}

/** 把 --t-accent-text 这类派生色还原成 RGB；深色主题直接就是品牌色 */
function derived(theme: Record<string, string>, token: string, brandToken: string): RGB {
  const raw = theme[token]
  if (!raw || !raw.startsWith('color-mix')) return hex(theme[brandToken])
  return mix(hex(theme[brandToken]), weightOf(raw), hex(theme['--text']))
}

const surfaces = ['--surface', '--surface-2', '--surface-3'] as const
const themes: Array<[string, Record<string, string>]> = [['浅色', light], ['深色', dark]]

describe('工单页对比度', () => {
  it.each(themes)('%s主题：正文与次要文字在三种面板上都过 AA', (_name, theme) => {
    for (const surface of surfaces) {
      expect(contrast(hex(theme['--text']), hex(theme[surface])), `--text on ${surface}`).toBeGreaterThanOrEqual(4.5)
      expect(contrast(hex(theme['--muted']), hex(theme[surface])), `--muted on ${surface}`).toBeGreaterThanOrEqual(4.5)
    }
  })

  it.each(themes)('%s主题：品牌色当文字用时被压到 AA', (_name, theme) => {
    const accentText = derived(theme, '--t-accent-text', '--brand')
    const tinted = mix(hex(theme['--brand']), weightOf(theme['--t-accent-soft']), hex(theme['--surface-3']))
    expect(contrast(accentText, hex(theme['--surface'])), 'accent-text on surface').toBeGreaterThanOrEqual(4.5)
    expect(contrast(accentText, tinted), 'accent-text on accent-soft').toBeGreaterThanOrEqual(4.5)
  })

  it.each(themes)('%s主题：承载浅色字的实心徽标过 AA', (_name, theme) => {
    const fill = derived(theme, '--t-accent-strong', '--brand')
    expect(contrast(hex(theme['--t-on-accent']), fill)).toBeGreaterThanOrEqual(4.5)
  })

  it.each(themes)('%s主题：状态色与警示色文字过 AA', (_name, theme) => {
    const okTint = mix(hex(theme['--accent-ok']), 0.12, hex(theme['--surface']))
    const warnTint = mix(hex(theme['--accent-warn']), 0.14, hex(theme['--surface']))
    const quotaTint = mix(hex(theme['--accent-warn']), 0.07, hex(theme['--surface']))
    expect(contrast(derived(theme, '--t-ok-text', '--accent-ok'), okTint)).toBeGreaterThanOrEqual(4.5)
    expect(contrast(derived(theme, '--t-warn-text', '--accent-warn'), warnTint)).toBeGreaterThanOrEqual(4.5)
    expect(contrast(derived(theme, '--t-warn-text', '--accent-warn'), quotaTint)).toBeGreaterThanOrEqual(4.5)
  })

  it('会渲染文字的元素不再直接使用 --t-accent / --t-warn', () => {
    // 这些规则里的文字都是 10–13px，必须走压暗后的 token
    const accentTextRules = [
      '.tickets-unread-summary',
      '.ticket-text-button',
      '.tickets-quota-action',
      '.ticket-context-avatar',
      '.ticket-composer-drop-hint',
      '.tickets-status-tabs button.active span'
    ]
    for (const selector of accentTextRules) {
      for (const body of colorRules(ticketBlocks, selector)) {
        expect(body, selector).toContain('color: var(--t-accent-text)')
      }
    }
    for (const body of colorRules(ticketBlocks, '.ticket-context-status.is-active')) {
      expect(body).toContain('color: var(--t-ok-text)')
    }
    for (const selector of ['.tickets-quota-used', '.ticket-character-count.is-full']) {
      for (const body of colorRules(ticketBlocks, selector)) {
        expect(body, selector).toContain('color: var(--t-warn-text)')
      }
    }
  })
})
