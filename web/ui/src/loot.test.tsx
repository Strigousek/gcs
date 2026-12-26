import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { EditingContext } from './controls'
import { Editor } from './editor'
import { t } from './strings'
import { TransferDialog } from './TransferDialog'
import type { Sheet } from './types'

let transfers: unknown[]

beforeEach(() => {
  transfers = []
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true
  }
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    if (path === '/api/characters') return new Response(JSON.stringify([{ id: 1, name: 'Hero', kind: 'character' }]))
    if (path === '/api/loot') return new Response(JSON.stringify([{ id: 7, name: 'Hoard', kind: 'loot' }]))
    if (path === '/api/transfers') {
      transfers.push(JSON.parse(init.body as string))
      return new Response(null, { status: 204 })
    }
    return new Response(JSON.stringify({ character: { id: 7, version: 2 }, sheet: {} }))
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test('takes some of the loot to the only other place', async () => {
  const onClose = vi.fn()
  const editor = new Editor(7)
  const sheet = { other: [{ id: 'coin', name: 'Coin', quantity: '10', container: false }] } as Sheet
  render(
    <EditingContext value={{ editor, full: false, readOnly: true, open: () => {} }}>
      <TransferDialog target={{ list: 'other', id: 'coin' }} sheet={sheet} editor={editor} onClose={onClose} />
    </EditingContext>,
  )
  expect((await screen.findByLabelText(t.loot.to)).textContent).toBe('Hero')
  fireEvent.change(screen.getByLabelText(t.fields.quantity), { target: { value: '4' } })
  fireEvent.click(screen.getByRole('button', { name: t.loot.take }))
  await waitFor(() => expect(onClose).toHaveBeenCalled())
  expect(transfers).toEqual([{ key: expect.any(String), from: 7, to: 1, list: 'other', id: 'coin', quantity: '4' }])
})
