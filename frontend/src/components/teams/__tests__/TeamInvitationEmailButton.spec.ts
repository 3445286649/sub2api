import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import TeamInvitationEmailButton from '../TeamInvitationEmailButton.vue'
const api = vi.hoisted(() => ({ sendInvitationEmail: vi.fn() }))
vi.mock('@/api/teams', () => ({ teamsAPI: api }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))
enableAutoUnmount(afterEach)
const invitation = () => ({ id: 9, team_id: 7, invite_type: 'direct', role: 'member', status: 'pending', expires_at: new Date(Date.now() + 86400000).toISOString(), max_uses: 1, used_count: 0, invitee_email: 'member@example.invalid', email_available: true })
beforeEach(() => { vi.clearAllMocks(); api.sendInvitationEmail.mockResolvedValue({ sent: true }) })
describe('team invitation email', () => {
  it('sends to the saved invitation and prevents immediate repeated sends', async () => {
    const w = mount(TeamInvitationEmailButton, { props: { teamId: 7, invitation: invitation() } })
    await w.get('button').trigger('click'); await flushPromises()
    expect(api.sendInvitationEmail).toHaveBeenCalledWith(7, 9)
    expect(w.get('button').attributes('disabled')).toBeDefined()
    expect(w.get('[role="status"]').text()).toContain('teams.email.sent')
    await w.get('button').trigger('click'); expect(api.sendInvitationEmail).toHaveBeenCalledTimes(1)
  })
  it('reports delivery failure without displaying a successful send', async () => {
    api.sendInvitationEmail.mockRejectedValue(new Error('SMTP failed'))
    const w = mount(TeamInvitationEmailButton, { props: { teamId: 7, invitation: invitation() } })
    await w.get('button').trigger('click'); await flushPromises()
    expect(w.find('[role="status"]').exists()).toBe(false)
    expect(w.get('[role="alert"]').text()).toContain('teams.email.failed')
  })
  it.each([{ status: 'revoked' }, { status: 'accepted' }, { email_available: false }, { expires_at: '2020-01-01' }])('does not send an unavailable invitation %s', async extra => {
    const w = mount(TeamInvitationEmailButton, { props: { teamId: 7, invitation: { ...invitation(), ...extra } } })
    expect(w.find('button').exists()).toBe(false)
    expect(api.sendInvitationEmail).not.toHaveBeenCalled()
  })
})
