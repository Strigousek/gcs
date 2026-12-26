import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { readFileSync } from 'node:fs'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { SheetPage } from './pages/SheetPage'
import { changedFields, fieldSpecs, newItemFields, parentOf, places, profileSpecs } from './forms'
import { errors, t } from './strings'
import type { Edit, Item, Opened, Sheet } from './types'

const row = (id: string, depth: number, more: object = {}) => ({
  id, depth, container: false, name: id, modifiers: '', notes: '', problem: '', pageRef: '', tags: [], fields: {}, ...more,
})

function sheet(hp: number): Sheet {
  const pool = { id: 'hp', name: 'HP', fullName: 'Hit Points', current: String(hp), maximum: '10', points: '0', fixed: false, increasing: false }
  const profile = Object.fromEntries(profileSpecs.map(({ name }) => [name, '']))
  return {
    profile: { ...profile, name: 'Hero', sizeModifier: 0 },
    points: {}, lift: {}, body: { name: '', locations: [] }, primary: [], secondary: [], pools: [pool], encumbrance: [],
    reactions: [], conditionalModifiers: [], melee: [], ranged: [], traits: [], spells: [], other: [], notes: [], pointsRecord: [],
    skills: [row('Sword', 0, { points: '1', level: '10', fields: { name: 'Sword', points: '1', attribute: 'dx', difficulty: 'a' } })],
    carried: [
      row('Bag', 0, { container: true }), row('Rope', 1), row('Box', 1, { container: true }), row('Gem', 2), row('Hat', 0),
    ],
    skillAttributes: [{ id: 'dx', name: 'DX' }, { id: 'iq', name: 'IQ' }],
  } as unknown as Sheet
}

/** A server that keeps only the hit points. */
class FakeServer {
  hp = 10
  version = 1
  requests: { path: string; key?: string; edit?: Edit; version?: number }[] = []
  /** How each following request fails, or null for one that succeeds. */
  outcomes: (string | null)[] = []
  gate: Promise<void> = Promise.resolve()

  opened(): Opened {
    return {
      character: {
        id: 7, ownerId: 1, ownerName: '', name: 'Hero', points: '', updatedAt: '', version: this.version, canUndo: this.version > 1,
        canRedo: false,
      },
      sheet: sheet(this.hp),
    }
  }

  fetch = async (path: string, init: RequestInit) => {
    if (init.method === 'POST') {
      const body = JSON.parse(init.body as string)
      this.requests.push({ path, ...body })
      await this.gate
      const outcome = this.outcomes.shift()
      if (outcome === 'network') throw new TypeError('offline')
      if (outcome) return new Response(JSON.stringify({ error: outcome, field: 'points' }), { status: 422 })
      if (body.edit?.op === 'pool') this.hp += body.edit.delta ?? Number(body.edit.value) - this.hp
      this.version++
    } else if (path.endsWith(`known=${this.version}`)) {
      return new Response(null, { status: 204 })
    }
    return new Response(JSON.stringify(this.opened()))
  }
}

let server: FakeServer

beforeEach(async () => {
  server = new FakeServer()
  vi.stubGlobal('fetch', server.fetch)
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true
  }
  render(<SheetPage id={7} />)
  await screen.findByRole('heading', { name: 'Hero' })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const button = (name: string) => screen.getByRole<HTMLButtonElement>('button', { name })
const hp = () => screen.getByRole<HTMLInputElement>('textbox', { name: `${t.currentValue}: Hit Points` })
const hit = () => fireEvent.click(button(`${t.less}: Hit Points`))

test('hits in quick succession show at once and are sent together', async () => {
  let open = () => {}
  server.gate = new Promise((resolve) => {
    open = resolve
  })
  for (let i = 0; i < 5; i++) hit()
  expect(hp().value).toBe('5')
  expect(screen.getByRole('status').textContent).toBe(t.saving)
  open()
  await waitFor(() => expect(screen.getByRole('status').textContent).toBe(t.saved))
  expect(hp().value).toBe('5')
  expect(server.hp).toBe(5)
  expect(server.requests.map(({ edit }) => (edit as { delta: number }).delta)).toEqual([-1, -4])
})

test('a pool is set by typing, and Escape drops what was typed', async () => {
  fireEvent.change(hp(), { target: { value: '3' } })
  fireEvent.keyDown(hp(), { key: 'Escape' })
  expect(hp().value).toBe('10')
  fireEvent.blur(hp())
  expect(server.requests).toHaveLength(0)
  fireEvent.change(hp(), { target: { value: '-2' } })
  fireEvent.blur(hp())
  await waitFor(() => expect(server.hp).toBe(-2))
  await waitFor(() => expect(hp().value).toBe('-2'))
})

test('a change that did not get through is sent again under the same key', async () => {
  server.outcomes = ['network']
  hit()
  expect((await screen.findByRole('alert')).textContent).toContain(errors.network)
  expect(hp().value).toBe('10')
  fireEvent.click(button(t.sendAgain))
  await waitFor(() => expect(hp().value).toBe('9'))
  expect(screen.queryByRole('alert')).toBeNull()
  expect(server.requests).toHaveLength(2)
  expect(server.requests[1].key).toBe(server.requests[0].key)
  expect(server.requests[0].key).toBeTruthy()
})

test('undo sends the version it is based on, and a conflict shows the latest state', async () => {
  hit()
  await waitFor(() => expect(button(t.undo).disabled).toBe(false))
  server.outcomes = ['conflict']
  server.hp = 4
  fireEvent.click(button(t.undo))
  expect((await screen.findByRole('alert')).textContent).toContain(errors.conflict)
  expect(server.requests[1]).toEqual({ path: '/api/characters/7/undo', version: 2 })
  expect(hp().value).toBe('4')
  expect(screen.queryByRole('button', { name: t.sendAgain })).toBeNull()
})

test('returning to the page shows what others changed', async () => {
  server.hp = 1
  server.version = 5
  fireEvent(document, new Event('visibilitychange'))
  await waitFor(() => expect(hp().value).toBe('1'))
})

test('a form sends only what was changed, and stays open with the reason when that fails', async () => {
  fireEvent.click(button(t.edit))
  fireEvent.click(button('Sword'))
  const dialog = within(screen.getByRole('dialog'))
  fireEvent.change(dialog.getByLabelText(t.fields.points), { target: { value: 'x' } })
  server.outcomes = ['bad_number']
  fireEvent.click(dialog.getByRole('button', { name: t.save }))
  expect((await dialog.findByRole('alert')).textContent).toBe(`${t.fields.points}: ${errors.bad_number}`)
  fireEvent.change(dialog.getByLabelText(t.fields.points), { target: { value: '4' } })
  fireEvent.click(dialog.getByRole('button', { name: t.save }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(server.requests[1].edit).toEqual({ op: 'edit', list: 'skills', id: 'Sword', fields: { points: '4' } })
})

test('an item is moved into the container that is chosen', async () => {
  fireEvent.click(button(t.edit))
  fireEvent.click(button('Hat'))
  const dialog = within(screen.getByRole('dialog'))
  const place = dialog.getByLabelText<HTMLSelectElement>(t.place)
  const box = [...place.options].find((option) => option.text.endsWith('Box'))
  fireEvent.change(place, { target: { value: box?.value } })
  fireEvent.click(dialog.getByRole('button', { name: t.save }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(server.requests.map(({ edit }) => edit)).toEqual([{ op: 'move', list: 'carried', id: 'Hat', to: 'carried', parent: 'Box' }])
})

test('an item can be put anywhere but into itself', () => {
  const rows = sheet(10).carried as Item[]
  expect(['Bag', 'Rope', 'Gem', 'Hat'].map((id) => parentOf(rows, id))).toEqual(['', 'Bag', 'Box', ''])
  const into = (id: string) => places(sheet(10), 'carried', id).map(({ list, parent }) => `${list} ${parent}`)
  expect(into('Bag')).toEqual(['carried ', 'other '])
  expect(into('Box')).toEqual(['carried ', 'carried Bag', 'other '])
  expect(into('Hat')).toEqual(['carried ', 'carried Bag', 'carried Box', 'other '])
})

test('only modifiers that were switched count as changed', () => {
  const option = (id: string, enabled: boolean) => ({ id, name: id, depth: 0, container: false, enabled })
  const before = { name: 'x', modifiers: [option('a', true), option('b', false)] }
  expect(changedFields(before, { ...before })).toEqual({})
  expect(changedFields(before, { name: 'x', modifiers: [option('a', true), option('b', true)] })).toEqual({ modifiers: { b: true } })
})

test('the forms know exactly the fields the server has, and each has a label', () => {
  const source = readFileSync('../sheet/fields.go', 'utf8').replaceAll('fieldPoints,', '"points",')
  const fields = (name: string) => {
    const body = new RegExp(`\\nfunc ${name}Fields\\([\\s\\S]*?\\n}`).exec(source)?.[0] ?? ''
    const names = [...body.matchAll(/(?:text|optionalText|amountText|tags|flag|integer|number|choice|newField)\("(\w+)"/g)].map((m) => m[1])
    if (body.includes('nodeFields(')) names.push('name', 'notes', 'tags', 'pageRef')
    if (body.includes('options(')) names.push('modifiers')
    if (body.includes('difficultyFields(')) names.push('attribute', 'difficulty')
    return names.sort()
  }
  const forms = Object.fromEntries(Object.entries(fieldSpecs).map(([list, specs]) => [list, specs.map(({ name }) => name).sort()]))
  expect(forms.traits).toEqual(fields('trait'))
  expect(forms.skills).toEqual(fields('skill'))
  expect(forms.spells).toEqual(fields('spell'))
  expect(forms.carried).toEqual(fields('equipment'))
  expect(forms.notes).toEqual(fields('note'))
  expect(profileSpecs.map(({ name }) => name).sort()).toEqual(fields('profile'))
  for (const name of [...Object.values(forms).flat(), ...profileSpecs.map((one) => one.name)]) expect(t.fields, name).toHaveProperty(name)
})

test('a new item starts with an attribute the sheet has', () => {
  const custom = { ...sheet(10), skillAttributes: [{ id: 'body', name: 'Body' }] }
  expect(newItemFields('skills', false, custom).attribute).toBe('body')
  expect(newItemFields('skills', false, sheet(10)).attribute).toBe('dx')
  expect(newItemFields('skills', true, sheet(10))).not.toHaveProperty('attribute')
})
