import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AppToast from './AppToast.vue'
import { confirmDialog, toastState, useToast } from '../composables/useToast'

let wrapper = null

afterEach(() => {
  if (wrapper) wrapper.unmount()
  wrapper = null
  toastState.confirm = null
  toastState.toasts.splice(0, toastState.toasts.length)
  document.body.innerHTML = ''
})

describe('AppToast confirm dialog', () => {
  it('renders an alertdialog, focuses cancel, closes on Escape and restores focus', async () => {
    wrapper = mount(AppToast, { attachTo: document.body })
    const opener = document.createElement('button')
    opener.textContent = 'open'
    document.body.appendChild(opener)
    opener.focus()

    const result = confirmDialog({
      title: 'Delete feed',
      message: 'This cannot be undone',
      confirmText: 'Delete',
      cancelText: 'Cancel',
      danger: true,
    })
    await flushPromises()

    const dialog = document.querySelector('[role="alertdialog"]')
    expect(dialog).toBeTruthy()
    expect(dialog.getAttribute('aria-modal')).toBe('true')
    expect(dialog.getAttribute('aria-labelledby')).toBe('confirm-dialog-title')
    expect(dialog.getAttribute('aria-describedby')).toBe('confirm-dialog-message')
    expect(document.activeElement.textContent.trim()).toBe('Cancel')

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(await result).toBe(false)
    expect(document.querySelector('[role="alertdialog"]')).toBeNull()
    expect(document.activeElement).toBe(opener)
  })

  it('resolves true when the confirm button is clicked', async () => {
    wrapper = mount(AppToast, { attachTo: document.body })
    const result = confirmDialog({ title: 'Proceed', message: 'Continue?', confirmText: 'Yes', cancelText: 'No' })
    await flushPromises()
    const buttons = document.querySelectorAll('[role="alertdialog"] button')
    const confirmButton = Array.from(buttons).find(button => button.textContent.trim() === 'Yes')
    expect(confirmButton).toBeTruthy()
    confirmButton.click()
    await flushPromises()
    expect(await result).toBe(true)
    expect(document.querySelector('[role="alertdialog"]')).toBeNull()
  })
})

describe('AppToast action button', () => {
  it('runs the action callback and dismisses the toast', async () => {
    wrapper = mount(AppToast, { attachTo: document.body })
    const toast = useToast()
    let called = 0
    toast.action('Batch applied', { label: 'Undo', onClick: () => { called += 1 } })
    await flushPromises()

    const button = Array.from(document.querySelectorAll('button')).find(el => el.textContent.trim() === 'Undo')
    expect(button).toBeTruthy()
    button.click()
    await flushPromises()
    expect(called).toBe(1)
    expect(toastState.toasts.length).toBe(0)
  })
})
