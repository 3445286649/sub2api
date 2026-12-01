import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import TeamsView from '../TeamsView.vue'

const route = reactive({ params: { id: '1' } })
const api = vi.hoisted(() => ({ enabled:vi.fn(),get:vi.fn(),members:vi.fn(),keys:vi.fn(),usage:vi.fn(),records:vi.fn(),mutate:vi.fn(),list:vi.fn(),mine:vi.fn() }))
vi.mock('vue-router', () => ({useRoute:()=>route,useRouter:()=>({push:vi.fn()})}))
vi.mock('@/api/teams', () => ({teamsAPI:api}))
vi.mock('@/api/groups', () => ({userGroupsAPI:{getAvailable:vi.fn().mockResolvedValue([])}}))
vi.mock('@/stores/app', () => ({useAppStore:()=>({showError:vi.fn(),showSuccess:vi.fn()})}))
vi.mock('@/composables/useStepUp', () => ({useStepUp:()=>({run:async(fn:()=>Promise<unknown>)=>fn()})}))
vi.mock('@/components/layout/AppLayout.vue', () => ({default:{template:'<main><slot /></main>'}}))
vi.mock('@/components/common/BaseDialog.vue', () => ({default:{props:['show'],template:'<div v-if="show"><slot /><slot name="footer" /></div>'}}))
vi.mock('@/components/auth/TotpStepUpDialog.vue', () => ({default:{template:'<div />'}}))
enableAutoUnmount(afterEach)
const detail=(role='owner',name='团队一')=>({id:1,name,status:'active',my_role:role,my_quota_used:1,max_members:20,max_api_keys:50,member_count:1,allow_member_key_creation:true})
beforeEach(()=>{
 vi.clearAllMocks();route.params.id='1'
 api.enabled.mockResolvedValue(true);api.get.mockResolvedValue(detail());api.members.mockResolvedValue([]);api.keys.mockResolvedValue([]);api.usage.mockResolvedValue({requests:1,actual_cost:1,members:[]});api.records.mockResolvedValue({items:[],total:0});api.list.mockResolvedValue([]);api.mine.mockResolvedValue([])
})
const button=(w:ReturnType<typeof mount>,label:string)=>w.findAll('button').find(b=>b.text()===label)!
describe('team workspace',()=>{
 it('shows small charges in both totals and request records',async()=>{
  api.usage.mockResolvedValue({requests:1,actual_cost:0.00000756,members:[]})
  api.records.mockResolvedValue({items:[{id:2,user_id:2,model:'small-charge',actual_cost:0.00000756,input_tokens:15,output_tokens:1,created_at:'2026-12-01T00:00:00Z'}],total:1})
  const w=mount(TeamsView,{global:{stubs:{RouterLink:true}}});await flushPromises()
  expect(w.text()).toContain('$0.00000756')
  await button(w,'消费统计').trigger('click');await flushPromises()
  expect(w.text()).toContain('small-charge');expect(w.text()).toContain('$0.00000756')
 })
 it('hides privileged wallet and invitation actions from members',async()=>{
  api.get.mockResolvedValue(detail('member'));const w=mount(TeamsView,{global:{stubs:{RouterLink:true}}});await flushPromises()
  expect(button(w,'钱包')).toBeUndefined();expect(button(w,'邀请')).toBeUndefined();expect(button(w,'邀请成员')).toBeUndefined()
  expect(button(w,'消费统计')).toBeDefined()
 })
 it('does not load team data while the feature is disabled',async()=>{
  api.enabled.mockResolvedValue(false);const w=mount(TeamsView,{global:{stubs:{RouterLink:true}}});await flushPromises()
  expect(w.text()).toContain('团队协作暂未开放');expect(api.get).not.toHaveBeenCalled()
 })
 it('shows request records returned by the scoped endpoint',async()=>{
  api.records.mockResolvedValue({items:[{id:2,user_id:2,model:'scoped-model',actual_cost:1.25,input_tokens:5,output_tokens:10,created_at:'2026-12-01T00:00:00Z'}],total:1})
  const w=mount(TeamsView,{global:{stubs:{RouterLink:true}}});await flushPromises();await button(w,'消费统计').trigger('click');await flushPromises()
  expect(w.text()).toContain('scoped-model');expect(w.text()).toContain('$1.2500');expect(api.records).toHaveBeenCalledWith(1,1)
 })
 it('ignores a previous team response after switching teams',async()=>{
  let finish!:(v:ReturnType<typeof detail>)=>void
  api.get.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve})).mockResolvedValueOnce({...detail('member','团队二'),id:2})
  const w=mount(TeamsView,{global:{stubs:{RouterLink:true}}});await flushPromises();route.params.id='2';await flushPromises();finish(detail());await flushPromises()
  expect(w.text()).toContain('团队二');expect(w.text()).not.toContain('团队一')
 })
})
