import type { GroupPlatform } from '@/types'

export type VendorIconName = 'bolt' | 'cube' | 'sparkles' | 'cloud' | 'swap' | 'globe'

export interface VendorBrandVisual {
  platform?: GroupPlatform
  icon?: VendorIconName
  accentClass?: string
}

const VENDOR_BRAND_MAP: Record<string, VendorBrandVisual> = {
  openai: { platform: 'openai' },
  anthropic: { platform: 'anthropic' },
  google_ai_studio: { platform: 'gemini' },
  google_vertex_ai: { platform: 'gemini' },
  google_gemini_app: { platform: 'gemini' },
  xai: { platform: 'grok' },
  deepseek: { platform: 'deepseek' },
  moonshot: { platform: 'kimi' },
  zhipu: { platform: 'zhipu' },
  mistral: { icon: 'bolt', accentClass: 'text-orange-500 dark:text-orange-400' },
  cohere: { icon: 'cube', accentClass: 'text-emerald-600 dark:text-emerald-400' },
  perplexity: { icon: 'sparkles', accentClass: 'text-cyan-600 dark:text-cyan-400' },
  aliyun: { icon: 'cloud', accentClass: 'text-orange-500 dark:text-orange-400' },
  baidu: { icon: 'cloud', accentClass: 'text-blue-600 dark:text-blue-400' },
  openrouter: { icon: 'swap', accentClass: 'text-indigo-500 dark:text-indigo-400' },
}

export function resolveVendorBrandVisual(vendorId: string): VendorBrandVisual {
  return VENDOR_BRAND_MAP[vendorId] ?? { icon: 'globe', accentClass: 'text-gray-400 dark:text-gray-500' }
}
