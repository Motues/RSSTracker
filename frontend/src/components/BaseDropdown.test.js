import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import BaseDropdown from './BaseDropdown.vue'

const options = [
  { value: 'newest', label: 'Newest' },
  { value: 'oldest', label: 'Oldest' },
]

let wrappers = []

const mountDropdown = props => {
  const wrapper = mount(BaseDropdown, {
    props: { options, modelValue: 'newest', ...props },
    attachTo: document.body,
  })
  wrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  wrappers.forEach(wrapper => wrapper.unmount())
  wrappers = []
  document.body.innerHTML = ''
})

describe('BaseDropdown', () => {
  it('generates unique element ids for every instance', async () => {
    const first = mountDropdown({ title: 'First' })
    const second = mountDropdown({ title: 'Second' })
    const firstTrigger = first.find('button[aria-haspopup="listbox"]')
    const secondTrigger = second.find('button[aria-haspopup="listbox"]')
    const firstId = firstTrigger.attributes('aria-controls')
    const secondId = secondTrigger.attributes('aria-controls')
    expect(firstId).toBeTruthy()
    expect(secondId).toBeTruthy()
    expect(firstId).not.toBe(secondId)

    await firstTrigger.trigger('click')
    await flushPromises()
    expect(document.getElementById(firstId)).toBeTruthy()
    expect(document.getElementById(secondId)).toBeNull()
  })

  it('supports keyboard open, navigation, selection and escape', async () => {
    const wrapper = mountDropdown()
    const trigger = wrapper.find('button[aria-haspopup="listbox"]')

    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(document.querySelectorAll('[role="option"]').length).toBe(2)

    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await trigger.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')).toEqual([['oldest']])
    expect(wrapper.emitted('change')).toEqual([['oldest']])
    expect(document.querySelector('[role="listbox"]')).toBeNull()
    expect(trigger.attributes('aria-expanded')).toBe('false')

    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    expect(trigger.attributes('aria-expanded')).toBe('true')
    await trigger.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(document.querySelector('[role="listbox"]')).toBeNull()
    expect(document.activeElement).toBe(trigger.element)
  })

  it('closes the menu on Tab', async () => {
    const wrapper = mountDropdown()
    const trigger = wrapper.find('button[aria-haspopup="listbox"]')
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    await trigger.trigger('keydown', { key: 'Tab' })
    await flushPromises()
    expect(document.querySelector('[role="listbox"]')).toBeNull()
  })
})
