import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import MonitorSortDialog from '../MonitorSortDialog.vue'

const { getOrder, saveOrder, success } = vi.hoisted(() => ({ getOrder: vi.fn(), saveOrder: vi.fn(), success: vi.fn() }))
vi.mock('@/api/admin/channelMonitor', () => ({ getSortOrder: getOrder, saveSortOrder: saveOrder }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: success }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('vue-draggable-plus', () => ({ VueDraggable: { template: '<div><slot /></div>', props: ['modelValue'] } }))

function render() {
  return mount(MonitorSortDialog, { props: { show: true }, global: { stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' } } } })
}
describe('MonitorSortDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getOrder.mockResolvedValue({ version: 'original', items: [
      { id: 1, name: 'First', provider: 'openai', enabled: true },
      { id: 2, name: 'Disabled second', provider: 'deepseek', enabled: false },
    ] })
    saveOrder.mockResolvedValue(undefined)
  })
  it('saves all reordered monitors including disabled ones with the version', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.get('button[aria-label="monitorCommon.moveUp Disabled second"]').trigger('click')
    await wrapper.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(saveOrder).toHaveBeenCalledWith([2, 1], 'original')
    expect(wrapper.emitted('saved')).toHaveLength(1)
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
  it('keeps a conflicting save open and allows reload', async () => {
    saveOrder.mockRejectedValue(new Error('conflict'))
    const wrapper = render()
    await flushPromises()
    await wrapper.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('saved')).toBeUndefined()
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(getOrder).toHaveBeenCalledTimes(2)
  })
  it('cancel does not write order', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === 'common.cancel')!.trigger('click')
    expect(saveOrder).not.toHaveBeenCalled()
  })
})
