import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, shallowMount} from '@vue/test-utils'

const state = vi.hoisted(() => ({mobile: false, menuActive: true}))
vi.mock('@/composables/useProjects', () => ({useProjects: () => ({projectsArray: [{id: 1, max_permission: 2, is_archived: false}]})}))
vi.mock('@/stores/auth', () => ({useAuthStore: () => ({authUser: true, settings: {default_project_id: 1, frontend_settings: {}}})}))
vi.mock('@/stores/base', () => ({useBaseStore: () => ({currentProjectId: 1, menuActive: state.menuActive})}))
vi.mock('@/composables/useIsMobile', async () => {
	const {ref} = await import('vue')
	return {useIsMobile: () => ref(state.mobile)}
})
vi.mock('vue-router', () => ({useRoute: () => ({params: {projectId: '1'}})}))
vi.mock('vue-i18n', () => ({useI18n: () => ({t: (key: string) => key})}))
vi.mock('@/i18n', () => ({i18n: {global: {t: (key: string) => key}}}))

import FloatingTaskAdd from './FloatingTaskAdd.vue'
import Modal from '@/components/misc/Modal.vue'

enableAutoUnmount(afterEach)
beforeEach(() => { state.mobile = false; state.menuActive = true })
afterEach(() => vi.unstubAllGlobals())

describe('floating task creation', () => {
	it('stays available beside the normal desktop navigation', () => {
		const wrapper = shallowMount(FloatingTaskAdd, {props: {blocked: false}})
		expect(wrapper.find('[data-task-create-launcher]').isVisible()).toBe(true)
	})

	it('hides while another modal or the mobile navigation covers the workspace', () => {
		const blocked = shallowMount(FloatingTaskAdd, {props: {blocked: true}})
		// Custom-element stubs do not inherit visibility in jsdom.
		expect(blocked.find('[data-task-create-launcher]').element.parentElement?.style.display).toBe('none')
		state.mobile = true
		const mobile = shallowMount(FloatingTaskAdd, {props: {blocked: false}})
		expect(mobile.find('[data-task-create-launcher]').element.parentElement?.style.display).toBe('none')
	})

	it('opens the creation dialog from the workspace', async () => {
		const wrapper = shallowMount(FloatingTaskAdd, {props: {blocked: false}})
		await wrapper.find('[data-task-create-launcher]').trigger('click')
		expect(wrapper.findComponent(Modal).props('enabled')).toBe(true)
	})

	it('uses a keyboard-aware sheet on mobile', () => {
		state.mobile = true
		const wrapper = shallowMount(FloatingTaskAdd, {props: {blocked: false}})
		expect(wrapper.findComponent(Modal).props('variant')).toBe('sheet')
		expect(wrapper.findComponent(Modal).attributes('style')).toContain('--creation-viewport-height')
	})
 it('restores the launcher when the keyboard closes even if an input stays focused', async () => {
  state.mobile = true
  state.menuActive = false
  const viewport = Object.assign(new EventTarget(), {height:window.innerHeight-300,offsetTop:0})
  vi.stubGlobal('visualViewport',viewport)
  const input = document.createElement('input')
  document.body.append(input)
  input.focus()
  try {
   const wrapper=shallowMount(FloatingTaskAdd,{props:{blocked:false}})
   expect(wrapper.find('[data-task-create-launcher]').element.parentElement?.style.display).toBe('none')
   viewport.height=window.innerHeight
   viewport.dispatchEvent(new Event('resize'))
   await wrapper.vm.$nextTick()
   expect(wrapper.find('[data-task-create-launcher]').element.parentElement?.style.display).not.toBe('none')
  } finally { input.remove() }
 })

})
