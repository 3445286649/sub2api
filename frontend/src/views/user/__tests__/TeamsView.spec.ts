import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import en from '@/i18n/locales/en'
import TeamsView from '../TeamsView.vue'

const route = reactive({ params: { id: '1' }, query: {} as Record<string, string> })
const api = vi.hoisted(() => ({ enabled:vi.fn(),get:vi.fn(),members:vi.fn(),keys:vi.fn(),usage:vi.fn(),records:vi.fn(),mutate:vi.fn(),list:vi.fn(),mine:vi.fn(),ledger:vi.fn(),invitations:vi.fn(),revealKey:vi.fn(),rotateKey:vi.fn() }))
const navigation = vi.hoisted(() => ({push:vi.fn(),replace:vi.fn()}))
const clipboard = vi.hoisted(() => ({ copyToClipboard: vi.fn().mockResolvedValue(true) }))
vi.mock('vue-router', () => ({useRoute:()=>route,useRouter:()=>navigation}))
vi.mock('@/api/teams', () => ({teamsAPI:api}))
vi.mock('@/api/groups', () => ({userGroupsAPI:{getAvailable:vi.fn().mockResolvedValue([])}}))
vi.mock('@/stores/app', () => ({useAppStore:()=>({showError:vi.fn(),showSuccess:vi.fn()})}))
vi.mock('@/stores/auth', () => ({useAuthStore:()=>({user:{id:1,balance:5},refreshUser:vi.fn().mockResolvedValue({})})}))
vi.mock('@/composables/useClipboard', () => ({useClipboard:()=>clipboard}))
vi.mock('@/composables/useStepUp', () => ({useStepUp:()=>({run:async(fn:()=>Promise<unknown>)=>fn()})}))
vi.mock('@/components/layout/AppLayout.vue', () => ({default:{template:'<main><slot /></main>'}}))
vi.mock('@/components/common/BaseDialog.vue', () => ({default:{props:['show'],template:'<div v-if="show"><slot /><slot name="footer" /></div>'}}))
vi.mock('@/components/auth/TotpStepUpDialog.vue', () => ({default:{template:'<div />'}}))
enableAutoUnmount(afterEach)
const i18n = createI18n({ legacy: false, locale: 'zh', fallbackLocale: 'en', messages: { zh, en } })
const mountView = () => mount(TeamsView, { global: { plugins: [i18n], stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
const detail=(role='owner',name='团队一')=>({id:1,name,status:'active',my_role:role,my_quota_used:1,max_members:20,max_api_keys:50,member_count:1,allow_member_key_creation:true})
const key=(over:Record<string,unknown>={})=>({id:9,user_id:2,username:'alice',name:'CI',group_id:3,group_name:'标准',status:'active',quota:0,quota_used:0,key_hint:'stk_abcd…wxyz',revealable:true,...over})
beforeEach(()=>{
 vi.clearAllMocks();route.params.id='1';route.query={}
 api.enabled.mockResolvedValue(true);api.get.mockResolvedValue(detail());api.members.mockResolvedValue([]);api.keys.mockResolvedValue([]);api.usage.mockResolvedValue({requests:1,actual_cost:1,members:[]});api.records.mockResolvedValue({items:[],total:0});api.list.mockResolvedValue([]);api.mine.mockResolvedValue([])
 api.ledger.mockResolvedValue({items:[],total:0});api.invitations.mockResolvedValue([])
})
const button=(w:ReturnType<typeof mount>,label:string)=>w.findAll('button').find(b=>b.text()===label)!
const byLabel=(w:ReturnType<typeof mount>,label:string)=>w.findAll(`button[aria-label="${label}"]`)
describe('team workspace',()=>{
 it('shows small charges in totals and member summary',async()=>{
  api.usage.mockResolvedValue({requests:1,actual_cost:0.00000756,members:[{user_id:2,username:'small-member',requests:1,actual_cost:0.00000756}]})
  api.records.mockResolvedValue({items:[{id:2,user_id:2,model:'small-charge',actual_cost:0.00000756,input_tokens:15,output_tokens:1,created_at:'2026-12-01T00:00:00Z'}],total:1})
  const w=mountView();await flushPromises()
  expect(w.text()).toContain('$0.00000756')
  await button(w,'消费统计').trigger('click');await flushPromises()
  expect(w.text()).toContain('small-member');expect(w.text()).toContain('$0.00000756')
 })
 it('hides privileged wallet and invitation actions from members',async()=>{
  api.get.mockResolvedValue(detail('member'));const w=mountView();await flushPromises()
  expect(button(w,'钱包')).toBeUndefined();expect(button(w,'邀请')).toBeUndefined();expect(button(w,'邀请成员')).toBeUndefined()
  expect(button(w,'消费统计')).toBeDefined()
 })
 it('does not load team data while the feature is disabled',async()=>{
  api.enabled.mockResolvedValue(false);const w=mountView();await flushPromises()
  expect(w.text()).toContain('团队协作暂未开放');expect(api.get).not.toHaveBeenCalled()
 })
 it('navigates to unified records without loading an inline request list',async()=>{
  api.usage.mockResolvedValue({requests:1,actual_cost:1.25,members:[{user_id:2,username:'member',requests:1,actual_cost:1.25}]})
  const w=mountView();await flushPromises();await button(w,'消费统计').trigger('click');await flushPromises()
  expect(w.text()).toContain('成员用量汇总');expect(api.records).not.toHaveBeenCalled()
  await button(w,'查看使用记录').trigger('click')
  expect(navigation.push).toHaveBeenCalledWith(expect.objectContaining({path:'/usage',query:expect.objectContaining({team_id:1,view:'team'})}))
 })
 it('ignores a previous team response after switching teams',async()=>{
  let finish!:(v:ReturnType<typeof detail>)=>void
  api.get.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve})).mockResolvedValueOnce({...detail('member','团队二'),id:2})
  const w=mountView();await flushPromises();route.params.id='2';await flushPromises();finish(detail());await flushPromises()
  expect(w.text()).toContain('团队二');expect(w.text()).not.toContain('团队一')
 })
 it('shows a masked key and reveals and copies the full key on demand',async()=>{
  api.keys.mockResolvedValue([key()]);api.revealKey.mockResolvedValue({id:9,key:'stk_full_secret_value'})
  const w=mountView();await flushPromises();await button(w,'API Key').trigger('click');await flushPromises()
  expect(w.text()).toContain('stk_abcd…wxyz');expect(w.text()).not.toContain('stk_full_secret_value')
  await byLabel(w,'查看密钥')[0].trigger('click');await flushPromises()
  expect(api.revealKey).toHaveBeenCalledWith(1,9);expect(w.text()).toContain('stk_full_secret_value')
  await byLabel(w,'复制密钥')[0].trigger('click');await flushPromises()
  expect(api.revealKey).toHaveBeenCalledTimes(1);expect(clipboard.copyToClipboard).toHaveBeenCalledWith('stk_full_secret_value','已复制')
 })
 it('marks legacy keys and does not let admins view the owner key',async()=>{
  api.get.mockResolvedValue(detail('admin'))
  api.members.mockResolvedValue([{user_id:7,username:'boss',role:'owner',status:'active'},{user_id:1,username:'me',role:'admin',status:'active'}])
  api.keys.mockResolvedValue([key({id:5,user_id:7,username:'boss'}),key({id:6,user_id:1,revealable:false,key_hint:''})])
  const w=mountView();await flushPromises();await button(w,'API Key').trigger('click');await flushPromises()
  expect(byLabel(w,'查看密钥')).toHaveLength(0)
  expect(w.text()).toContain('旧密钥')
 })
})
