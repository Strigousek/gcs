import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { forgetEditors } from './editor'
import { profileSpecs } from './forms'
import { navigate } from './router'
import { errors, t } from './strings'
import type { Answers, LibraryItem, LibraryStatus, Part, Sheet } from './types'

const enemy: LibraryItem = {
  id: 'tEnemy', file: 'Basic Set/Traits.adq', list: 'traits', name: 'Enemy', group: '', notes: '', pageRef: 'B135', points: '-10',
  pointsPerLevel: '', difficulty: '', colleges: '', value: '', weight: '', techLevel: '', container: false, tags: [],
}

const modifier = (id: string, name: string, enabled: boolean) => ({ id, name, enabled, container: false, depth: 0, detail: '' })

function sheet(): Sheet {
  return {
    profile: { ...Object.fromEntries(profileSpecs.map(({ name }) => [name, ''])), name: 'Hero', sizeModifier: 0 },
    points: {}, lift: {}, body: { name: '', locations: [] }, primary: [], secondary: [], pools: [], encumbrance: [],
    reactions: [], conditionalModifiers: [], melee: [], ranged: [], traits: [], skills: [], spells: [], carried: [], other: [],
    notes: [], pointsRecord: [], skillAttributes: [],
  } as unknown as Sheet
}

interface Sent { path: string; key?: string; edit?: { op: string; answers: Answers }; answers?: Answers }

/** A server with one item in its library. Its modifier "Rival" asks a question of its own. */
class FakeServer {
  role = 'gm'
  status: LibraryStatus = { busy: '', problem: '', books: ['Basic Set', 'Magic'], items: 1, progress: 0, updatable: true }
  searches: URLSearchParams[] = []
  sent: Sent[] = []
  /** How each following edit fails, or null for one that succeeds. */
  outcomes: (string | null)[] = []

  parts(answers: Answers): Part[] {
    const modifiers = answers[enemy.id]?.fields.modifiers as Record<string, boolean> | undefined
    const rival = modifiers?.mRival
    const question = (key: string) => ({ key, label: key, tip: '', value: '', options: [], freeForm: true, required: false })
    return [{
      id: enemy.id,
      name: enemy.name,
      fields: { selfControl: 0, frequency: 0, levels: '', modifiers: [modifier('mRival', 'Rival', !!rival)] },
      questions: rival ? [question('Who'), question('Why')] : [question('Who')],
    }] as unknown as Part[]
  }

  fetch = async (path: string, init: RequestInit) => {
    const answer = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status })
    if (path === '/api/session') return answer({ user: { id: 1, name: 'Somebody', role: this.role }, needsSetup: false })
    if (path === '/api/library') return answer(this.status)
    if (path.startsWith('/api/library/items?')) {
      const query = new URL(path, 'http://server').searchParams
      this.searches.push(query)
      const items = enemy.name.toLowerCase().includes(query.get('q')!.toLowerCase()) ? [enemy] : []
      return answer({ items, total: items.length })
    }
    if (init.method === 'POST') {
      const body = JSON.parse(init.body as string)
      this.sent.push({ path, ...body })
      if (path === '/api/library/update') {
        this.status = { ...this.status, busy: 'downloading', progress: 0.5 }
        return new Response(null, { status: 202 })
      }
      if (path.endsWith('/parts')) return answer(this.parts(body.answers))
      const outcome = this.outcomes.shift()
      if (outcome === 'network') throw new TypeError('offline')
      if (outcome) return answer({ error: outcome, field: '' }, 422)
    }
    return answer({
      character: {
        id: 7, ownerId: 1, ownerName: '', name: 'Hero', points: '', updatedAt: '', version: 1, canUndo: false, canRedo: false,
      },
      sheet: sheet(),
    })
  }

  edits() {
    return this.sent.filter(({ path }) => path.endsWith('/edits'))
  }
}

let server: FakeServer

beforeEach(() => {
  window.scrollTo = () => {}
  server = new FakeServer()
  vi.stubGlobal('fetch', server.fetch)
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true
  }
})

afterEach(() => {
  cleanup()
  forgetEditors()
  vi.unstubAllGlobals()
})

async function openDialog() {
  navigate('/characters/7')
  render(<App />)
  fireEvent.click(await screen.findByRole('button', { name: t.edit }))
  fireEvent.click(screen.getByRole('button', { name: t.library.add.traits }))
}

async function pickEnemy() {
  await openDialog()
  fireEvent.change(await screen.findByLabelText(t.library.search), { target: { value: 'enem' } })
  fireEvent.click(await screen.findByRole('button', { name: 'Enemy' }))
  await screen.findByLabelText('Who')
}

const take = () => fireEvent.click(screen.getByRole('button', { name: t.library.take }))

test('adds an item with what was decided about it', async () => {
  await pickEnemy()
  fireEvent.change(screen.getByLabelText('Who'), { target: { value: 'The Guild' } })
  // The modifier brings another question, and the first answer stays.
  fireEvent.click(screen.getByLabelText(/Rival/))
  fireEvent.change(await screen.findByLabelText('Why'), { target: { value: 'Debt' } })
  expect(screen.getByLabelText<HTMLInputElement>('Who').value).toBe('The Guild')
  take()
  await screen.findByText(t.library.added('Enemy'))
  expect(server.edits()).toHaveLength(1)
  expect(server.edits()[0].edit).toEqual({
    op: 'take', list: 'traits', parent: '', file: enemy.file, id: enemy.id,
    answers: { [enemy.id]: { fields: { modifiers: { mRival: true } }, names: { Who: 'The Guild', Why: 'Debt' } } },
  })
  // The search is as it was, ready for the next item.
  expect(screen.getByLabelText<HTMLInputElement>(t.library.search).value).toBe('enem')
  expect(screen.getByRole('button', { name: 'Enemy' })).toBeTruthy()
})

test('leaves what was not decided to the library', async () => {
  await pickEnemy()
  take()
  await screen.findByText(t.library.added('Enemy'))
  expect(server.edits()[0].edit?.answers).toEqual({ [enemy.id]: { fields: {}, names: {} } })
})

test('shows why an item was refused and keeps the answers', async () => {
  await pickEnemy()
  server.outcomes = ['undecided']
  fireEvent.change(screen.getByLabelText('Who'), { target: { value: 'The Guild' } })
  take()
  await screen.findByText(errors.undecided)
  expect(screen.getByLabelText<HTMLInputElement>('Who').value).toBe('The Guild')
})

test('adding again after a lost response uses the same key', async () => {
  await pickEnemy()
  server.outcomes = ['network']
  take()
  await screen.findByText(errors.network)
  take()
  await screen.findByText(t.library.added('Enemy'))
  const [first, second] = server.edits()
  expect(first.key).toBeTruthy()
  expect(second.key).toBe(first.key)
})

test('searches a book, and says when nothing is there', async () => {
  await openDialog()
  fireEvent.change(await screen.findByLabelText(t.library.book), { target: { value: 'Magic' } })
  await screen.findByText(t.library.found(1, 1))
  expect(Object.fromEntries(server.searches[0])).toEqual({ list: 'traits', q: '', book: 'Magic' })
  fireEvent.change(screen.getByLabelText(t.library.search), { target: { value: 'nothing' } })
  await screen.findByText(t.library.found(0, 0))
})

test('says that the library is not ready', async () => {
  server.status = { ...server.status, items: 0, books: [], busy: 'downloading' }
  await openDialog()
  await screen.findByText(t.library.downloading)
  expect(screen.queryByLabelText(t.library.search)).toBeNull()
})

test('lets the GM update the library', async () => {
  navigate('/library')
  render(<App />)
  fireEvent.click(await screen.findByRole('button', { name: t.library.update }))
  await screen.findByText(t.library.downloading)
  expect(server.sent.map(({ path }) => path)).toEqual(['/api/library/update'])
})

test('lets players only search the library', async () => {
  server.role = 'player'
  server.status = { ...server.status, problem: 'failed' }
  navigate('/library')
  render(<App />)
  await screen.findByText(t.library.failed)
  expect(screen.queryByRole('button', { name: t.retry })).toBeNull()
  fireEvent.change(await screen.findByLabelText(t.library.search), { target: { value: 'enemy' } })
  await screen.findByText('Enemy')
  expect(screen.queryByRole('button', { name: 'Enemy' })).toBeNull()
})
