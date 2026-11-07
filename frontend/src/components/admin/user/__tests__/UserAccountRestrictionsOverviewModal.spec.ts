import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import UserAccountRestrictionsOverviewModal from '../UserAccountRestrictionsOverviewModal.vue'

const api = vi.hoisted(() => ({ list: vi.fn(), remove: vi.fn(), success: vi.fn(), error: vi.fn() }))
vi.mock('@/api/admin', () => ({
  adminAPI: { users: { listAccountRestrictionOverview: api.list, removeAccountRestrictions: api.remove } }
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: api.success, showError: api.error }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const stubs = {
  BaseDialog: { props: ['show'], template: `<div v-if='show'><slot/><slot name='footer'/></div>` }
}

const entry = (user: number, account: number, stale = false) => ({
  user_id: user, user_email: `u${user}@example.com`, user_status: 'active',
  group_id: 1, group_name: 'G', group_platform: 'openai',
  account_id: account, account_name: `acc${account}`, account_platform: 'openai',
  account_status: 'active', account_schedulable: true, stale, created_at: '2026-11-07T00:00:00Z'
})

async function open() {
  const wrapper = mount(UserAccountRestrictionsOverviewModal, { props: { show: true }, global: { stubs } })
  await flushPromises()
  return wrapper
}
function buttons(wrapper: Awaited<ReturnType<typeof open>>, key: string) {
  return wrapper.findAll('button').filter(b => b.text() === key)
}

beforeEach(() => {
  vi.clearAllMocks()
  api.list.mockResolvedValue({ items: [entry(7, 11), entry(8, 12, true)], total: 2, page: 1, page_size: 50 })
  api.remove.mockResolvedValue({ removed: 1, affected_user_ids: [7] })
})

describe('UserAccountRestrictionsOverviewModal', () => {
  it('lists restrictions and marks stale leftovers', async () => {
    const wrapper = await open()
    expect(wrapper.findAll('[data-test=restriction-row]')).toHaveLength(2)
    expect(wrapper.text()).toContain('u7@example.com')
    expect(wrapper.text()).toContain('admin.users.restrictionOverview.stale')
    wrapper.unmount()
  })

  it('restores a single restriction and reloads the list', async () => {
    const wrapper = await open()
    await buttons(wrapper, 'admin.users.restrictionOverview.restore')[0].trigger('click')
    await flushPromises()
    expect(api.remove).toHaveBeenCalledWith([{ user_id: 7, group_id: 1, account_id: 11 }])
    expect(api.success).toHaveBeenCalled()
    expect(api.list).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('restores only the selected rows', async () => {
    const wrapper = await open()
    const rowBoxes = wrapper.findAll('[data-test=restriction-row] input[type=checkbox]')
    await rowBoxes[1].setValue(true)
    await buttons(wrapper, 'admin.users.restrictionOverview.restoreSelected')[0].trigger('click')
    await flushPromises()
    expect(api.remove).toHaveBeenCalledWith([{ user_id: 8, group_id: 1, account_id: 12 }])
    wrapper.unmount()
  })

  it('keeps the restore-selected button disabled until something is selected', async () => {
    const wrapper = await open()
    expect(buttons(wrapper, 'admin.users.restrictionOverview.restoreSelected')[0].attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('passes the stale-only filter to the API', async () => {
    const wrapper = await open()
    await wrapper.find('input[type=checkbox]').setValue(true)
    await flushPromises()
    expect(api.list.mock.calls.at(-1)?.[0].stale_only).toBe(true)
    wrapper.unmount()
  })

  it('shows an error and keeps the list empty when loading fails', async () => {
    api.list.mockRejectedValueOnce(new Error('offline'))
    const wrapper = await open()
    expect(wrapper.find('[role=alert]').exists()).toBe(true)
    expect(wrapper.findAll('[data-test=restriction-row]')).toHaveLength(0)
    wrapper.unmount()
  })

  it('reports a failed restore without dropping the list', async () => {
    api.remove.mockRejectedValueOnce(new Error('offline'))
    const wrapper = await open()
    await buttons(wrapper, 'admin.users.restrictionOverview.restore')[0].trigger('click')
    await flushPromises()
    expect(api.error).toHaveBeenCalled()
    expect(wrapper.findAll('[data-test=restriction-row]')).toHaveLength(2)
    wrapper.unmount()
  })
})
