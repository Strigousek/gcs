import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Editor } from './editor'
import { TemplateDialog } from './TemplateDialog'
import { t } from './strings'
import type { Sheet, Template, TemplateEdit, TemplateRow } from './types'

const row = (id: string, more: Partial<TemplateRow> = {}): TemplateRow => ({
  id, name: id, notes: '', cost: '5', container: false, option: false, picked: false, skipped: false, undecided: false, ...more,
})

/** A template that always brings Sight and lets one of Luck and Fit be picked. */
function template({ picks }: TemplateEdit): Template {
  const options = ['Luck', 'Fit'].map((id) => row(id, { option: true, picked: picks.includes(id) }))
  const met = picks.length === 1
  return {
    name: 'Elf', notes: 'Tall', points: '10', body: '', ancestry: 'Human', unmet: met ? 0 : 1, undecided: 0,
    sections: [{
      list: 'traits',
      rows: [
        row('Sight'),
        row('Choice', {
          container: true, choice: { kind: 'count', compare: 'is', target: '1', total: String(picks.length), met }, children: options,
        }),
      ],
    }],
  }
}

let applied: TemplateEdit[]

beforeEach(async () => {
  applied = []
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true
  }
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    if (path === '/api/library') return new Response(JSON.stringify({ busy: '', problem: '', books: [], items: 1, progress: 0 }))
    if (path.startsWith('/api/library/items?')) {
      return new Response(JSON.stringify({ items: [{ id: 'e', file: 'A/Elf.gct', list: 'templates', name: 'Elf' }], total: 1 }))
    }
    return new Response(JSON.stringify(template(JSON.parse(init.body as string))))
  })
  const editor = { id: 7, report: () => {}, apply: async (edit: TemplateEdit) => void applied.push(edit) } as unknown as Editor
  render(<TemplateDialog sheet={{} as Sheet} editor={editor} onClose={() => {}} />)
  fireEvent.change(await screen.findByLabelText(t.library.search), { target: { value: 'elf' } })
  fireEvent.click(await screen.findByRole('button', { name: 'Elf' }))
  await screen.findByText('Tall')
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const box = (name: string) => screen.getByLabelText<HTMLInputElement>(new RegExp(`^${name}`))

test('picking another option of a choice of one leaves the first', async () => {
  fireEvent.click(box('Luck'))
  await waitFor(() => expect(screen.queryByText(t.template.unmet(1), { exact: false })).toBeNull())
  fireEvent.click(box('Fit'))
  expect(box('Luck').checked).toBe(false)
  fireEvent.click(box('Sight'))
  fireEvent.click(screen.getByRole('button', { name: t.template.apply }))
  await waitFor(() => expect(applied).toHaveLength(1))
  expect(applied[0]).toEqual({
    op: 'template', file: 'A/Elf.gct', picks: ['Fit'], skips: ['Sight'], answers: {}, force: false, replaceAncestry: true,
  })
})

test('a template can be applied with a choice left open', async () => {
  expect(screen.getByText(t.template.unmet(1), { exact: false })).toBeTruthy()
  fireEvent.click(screen.getByLabelText(t.template.ancestry('Human')))
  fireEvent.click(screen.getByRole('button', { name: t.template.applyAnyway }))
  await waitFor(() => expect(applied).toHaveLength(1))
  expect(applied[0]).toMatchObject({ force: true, replaceAncestry: false })
})
