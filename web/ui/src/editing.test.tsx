import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { readFileSync } from 'node:fs'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { forgetEditors } from './editor'
import { navigate } from './router'
import { changedFields, fieldSpecs, newItemFields, parentOf, places, profileSpecs, toggleOption } from './forms'
import { errors, t } from './strings'
import type { Edit, Item, Opened, Option, Sheet } from './types'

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
  done = new Set<string>()
  /** How each following request fails, or null for one that succeeds. The response of a lost one never arrives. */
  outcomes: (string | null)[] = []
  gate: Promise<void> = Promise.resolve()

  opened(): Opened {
    return {
      character: {
        id: 7, ownerId: 1, ownerName: '', name: 'Hero', points: '', updatedAt: '', version: this.version, kind: 'character',
        shared: false, canUndo: this.version > 1, canRedo: false,
      },
      sheet: sheet(this.hp),
    }
  }

  fetch = async (path: string, init: RequestInit) => {
    const user = { id: 1, name: 'GM', role: 'gm' }
    if (path === '/api/session') return new Response(JSON.stringify({ user, needsSetup: false }))
    if (path === '/api/characters') return new Response('[]')
    if (path === '/api/login') return new Response(JSON.stringify({ user }))
    if (init.method === 'POST') {
      const body = JSON.parse(init.body as string)
      this.requests.push({ path, ...body })
      await this.gate
      const outcome = this.outcomes.shift()
      if (outcome === 'network') throw new TypeError('offline')
      if (outcome && outcome !== 'lost') return new Response(JSON.stringify({ error: outcome, field: 'points' }), { status: 422 })
      if (!this.done.has(body.key)) {
        if (body.edit?.op === 'pool') this.hp += body.edit.delta ?? Number(body.edit.value) - this.hp
        this.version++
        if (body.key) this.done.add(body.key)
      }
      if (outcome === 'lost') throw new TypeError('offline')
    } else if (path.endsWith(`known=${this.version}`)) {
      return new Response(null, { status: 204 })
    }
    return new Response(JSON.stringify(this.opened()))
  }
}

let server: FakeServer

beforeEach(async () => {
  window.scrollTo = () => {}
  server = new FakeServer()
  vi.stubGlobal('fetch', server.fetch)
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true
  }
  navigate('/characters/7')
  render(<App />)
  await screen.findByRole('heading', { name: 'Hero' })
})

afterEach(() => {
  cleanup()
  forgetEditors()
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

test('nothing is added to a change that may have been made already', async () => {
  server.outcomes = ['lost', 'network']
  hit()
  await screen.findByRole('alert')
  hit()
  await screen.findByText(t.notSaved(2))
  fireEvent.click(button(t.sendAgain))
  hit()
  hit()
  await waitFor(() => expect(screen.getByRole('status').textContent).toBe(t.saved))
  expect(server.hp).toBe(6)
  expect(hp().value).toBe('6')
})

test('changes that were not saved survive leaving the sheet and logging in again', async () => {
  server.outcomes = ['network', 'unauthorized']
  hit()
  await screen.findByRole('alert')
  fireEvent.click(screen.getByRole('link', { name: t.characters }))
  expect(screen.getByRole('status').textContent).toContain('Hero')
  fireEvent.click(screen.getByRole('link', { name: 'Hero' }))
  fireEvent.click(button(t.sendAgain))
  await screen.findByText(t.loginToSave)
  fireEvent.change(screen.getByLabelText(t.name), { target: { value: 'GM' } })
  fireEvent.change(screen.getByLabelText(t.password), { target: { value: 'secret' } })
  fireEvent.click(button(t.login))
  fireEvent.click(await screen.findByRole('button', { name: t.sendAgain }))
  await waitFor(() => expect(hp().value).toBe('9'))
  expect(server.hp).toBe(9)
})

test('undoing twice what can be undone once is no conflict', async () => {
  hit()
  await waitFor(() => expect(button(t.undo).disabled).toBe(false))
  fireEvent.click(button(t.undo))
  server.opened = ((opened) => () => {
    const result = opened()
    result.character.canUndo = false
    return result
  })(server.opened.bind(server))
  fireEvent.click(button(t.undo))
  await waitFor(() => expect(button(t.undo).disabled).toBe(true))
  await waitFor(() => expect(screen.getByRole('status').textContent).not.toBe(t.saving))
  expect(server.requests).toHaveLength(2)
  expect(screen.queryByRole('alert')).toBeNull()
})

test('submitting a form again after a lost response uses the same key, unless it was changed', async () => {
  fireEvent.click(button(t.edit))
  fireEvent.click(button(t.addPoints))
  const dialog = within(screen.getByRole('dialog'))
  const save = dialog.getByRole<HTMLButtonElement>('button', { name: t.save })
  const submit = async (value: string) => {
    fireEvent.change(dialog.getByLabelText(t.pointsAmount), { target: { value } })
    fireEvent.click(save)
    await waitFor(() => expect(save.disabled).toBe(false))
  }
  server.outcomes = ['lost', 'network', 'network']
  await submit('5')
  await submit('5')
  await submit('6')
  const keys = server.requests.map(({ key }) => key)
  expect(keys[1]).toBe(keys[0])
  expect(keys[2]).not.toBe(keys[0])
})

test('the sheet shows what a form that was closed could not save', async () => {
  let fail = () => {}
  server.gate = new Promise((resolve) => {
    fail = resolve
  })
  server.outcomes = ['network']
  fireEvent.click(button(t.edit))
  fireEvent.click(button(t.addPoints))
  const dialog = within(screen.getByRole('dialog'))
  fireEvent.change(dialog.getByLabelText(t.pointsAmount), { target: { value: '5' } })
  fireEvent.click(dialog.getByRole('button', { name: t.save }))
  fireEvent.click(dialog.getByRole('button', { name: t.cancel }))
  fail()
  fireEvent.click(await screen.findByRole('button', { name: t.sendAgain }))
  await waitFor(() => expect(server.requests).toHaveLength(2))
  expect(server.requests[1].key).toBe(server.requests[0].key)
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
  const option = (id: string, enabled: boolean) => ({ id, name: id, depth: 0, container: false, enabled, choice: '' as const })
  const before = { name: 'x', modifiers: [option('a', true), option('b', false)] }
  expect(changedFields(before, { ...before })).toEqual({})
  expect(changedFields(before, { name: 'x', modifiers: [option('a', true), option('b', true)] })).toEqual({ modifiers: { b: true } })
})

test('the forms know exactly the fields the server has, and each has a label', () => {
  const source = readFileSync('../sheet/fields.go', 'utf8').replaceAll('fieldPoints,', '"points",').replaceAll('fieldQuantity,', '"quantity",')
  const fields = (name: string) => {
    const body = new RegExp(`\\nfunc ${name}Fields\\([\\s\\S]*?\\n}`).exec(source)?.[0] ?? ''
    const names = [...body.matchAll(/(?:text|optionalText|amountText|tags|flag|integer|number|choice|newField)\("(\w+)"/g)].map((m) => m[1])
    if (body.includes('nodeFields(')) names.push('name', 'notes', 'tags', 'pageRef')
    if (body.includes('withSwitch(')) names.push('switchedOn')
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

test('a choice has one option at most, and a mandatory one keeps it', () => {
  const option = (id: string, depth: number, enabled: boolean, choice: Option['choice'] = '') => (
    { id, name: id, depth, container: choice !== '' || id === 'group', enabled, choice })
  const options = (choice: Option['choice']) => [
    option('pick', 0, false, choice), option('a', 1, true), option('group', 1, false), option('b', 2, false), option('c', 0, true),
  ]
  const enabled = (list: Option[]) => list.filter((one) => one.enabled).map((one) => one.id).join()
  expect(enabled(toggleOption(options('mandatory'), 'b', true))).toBe('b,c')
  expect(enabled(toggleOption(options('mandatory'), 'a', false))).toBe('a,c')
  expect(enabled(toggleOption(options('optional'), 'a', false))).toBe('c')
  expect(enabled(toggleOption(options('optional'), 'c', false))).toBe('a')
})
