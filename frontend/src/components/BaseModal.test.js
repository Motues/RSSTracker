import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import BaseModal from './BaseModal.vue'

const Wrapper = defineComponent({
  components: { BaseModal },
  setup() {
    const open = ref(false)
    return { open }
  },
  template: `
    <div>
      <button id="open-btn" type="button" @click="open = true">open</button>
      <BaseModal :open="open" title="Test modal" @close="open = false">
        <input id="auto-input" autofocus />
        <button id="last-btn" type="button">last</button>
      </BaseModal>
    </div>
  `,
})

let wrapper = null

afterEach(() => {
  if (wrapper) wrapper.unmount()
  wrapper = null
  document.body.innerHTML = ''
  document.body.style.overflow = ''
})

const openModal = async () => {
  wrapper = mount(Wrapper, { attachTo: document.body })
  const opener = wrapper.find('#open-btn')
  opener.element.focus()
  await opener.trigger('click')
  await flushPromises()
  return opener
}

describe('BaseModal', () => {
  it('focuses initially, locks body scroll and restores focus on close', async () => {
    const opener = await openModal()
    const panel = document.querySelector('[role="dialog"]')
    expect(panel).toBeTruthy()
    expect(document.body.style.overflow).toBe('hidden')
    expect(document.activeElement.id).toBe('auto-input')

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(document.body.style.overflow).toBe('')
    expect(document.activeElement).toBe(opener.element)
  })

  it('traps Tab and Shift+Tab inside the modal', async () => {
    await openModal()
    const panel = document.querySelector('[role="dialog"]')
    const focusable = Array.from(panel.querySelectorAll('button:not([disabled]), input:not([disabled])'))
    const first = focusable[0]
    const last = focusable[focusable.length - 1]

    last.focus()
    last.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.activeElement).toBe(first)

    first.focus()
    first.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.activeElement).toBe(last)
  })
})
