import { afterEach, describe, expect, it } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import en from '@/i18n/locales/en'
import TeamActionDialog from '../TeamActionDialog.vue'
import type { Group } from '@/types'

enableAutoUnmount(afterEach)
const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh, en } })
const group = (id: number, platform: string) => ({ id, platform, name: `Group ${id}`, subscription_type: 'standard', rate_multiplier: 1, description: `Description ${id}` } as Group)
const mountDialog = (groups: Group[] = []) => mount(TeamActionDialog, {
 props: { kind: 'key', target: null, team: null, members: [], groups, owner: false, busy: false, error: '', personalBalance: 0 },
 global: { plugins: [createPinia(), i18n], stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' } } },
})
describe('team key group selection', () => {
 it('handles asynchronously loaded groups and clears the old group when provider changes', async () => {
  const w = mountDialog(); await flushPromises()
  expect(w.find('button[type="submit"]').attributes('disabled')).toBeDefined()
  await w.setProps({ groups: [group(1, 'anthropic'), group(2, 'openai')] })
  expect(w.find('input[value="anthropic"]').element).toHaveProperty('checked', true)
  await w.find('#team-form-group').trigger('click'); await flushPromises()
  // Select teleports its accessible listbox to body.
  const option = document.body.querySelector('[role="option"]') as HTMLElement
  expect(option?.textContent).toContain('Group 1'); option.click(); await flushPromises()
  await w.find('#team-form-name').setValue('Team key')
  await w.find('form').trigger('submit')
  expect(w.emitted('submit')?.[0][0]).toMatchObject({ name: 'Team key', group_id: 1 })
  await w.find('input[value="openai"]').setValue(true)
  expect(w.find('button[type="submit"]').attributes('disabled')).toBeDefined()
  await w.find('form').trigger('submit')
  expect(w.emitted('submit')).toHaveLength(1)
  expect(w.find('input[value="domestic"]').attributes('disabled')).toBeDefined()
 })
 it('uses the first available provider and keeps the selector single-group', async () => {
  const w = mountDialog([group(2, 'openai')]); await flushPromises()
  expect(w.find('input[value="openai"]').element).toHaveProperty('checked', true)
  expect(w.find('select#team-form-group').exists()).toBe(false)
  expect(w.findAll('input[type="checkbox"]')).toHaveLength(0)
 })
})
