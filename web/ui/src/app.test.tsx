import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { readFileSync, readdirSync } from 'node:fs'
import { App } from './App'
import { EditingContext } from './controls'
import { Editor } from './editor'
import { ItemTable } from './Table'
import { errors, errorText, t } from './strings'
import { visibleRows } from './tree'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  window.history.replaceState(null, '', '/')
})

function serve(routes: Record<string, [status: number, body: unknown]>) {
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    const [status, body] = routes[`${init.method} ${path}`] ?? [404, { error: 'not_found' }]
    return new Response(JSON.stringify(body), { status })
  })
}

const user = { id: 1, name: 'Jana', role: 'player' }

test('an expired session shows the login, not an empty page', async () => {
  window.history.replaceState(null, '', '/characters/7')
  serve({
    'GET /api/session': [200, { user, needsSetup: false }],
    'GET /api/characters/7': [401, { error: 'unauthorized' }],
  })
  render(<App />)
  expect(await screen.findByRole('button', { name: t.login })).toBeTruthy()
})

test('the first start asks for the GM account', async () => {
  serve({ 'GET /api/session': [200, { user: null, needsSetup: true }] })
  render(<App />)
  expect(await screen.findByLabelText(t.setupCode)).toBeTruthy()
})

test('the first start in the Windows application needs no code', async () => {
  window.history.replaceState(null, '', '/#setup=CODE')
  serve({ 'GET /api/session': [200, { user: null, needsSetup: true }] })
  render(<App />)
  expect(await screen.findByRole('button', { name: t.createGM })).toBeTruthy()
  expect(screen.queryByLabelText(t.setupCode)).toBeNull()
  window.history.replaceState(null, '', '/')
})

test('a failure can be retried', async () => {
  vi.stubGlobal('fetch', async () => { throw new TypeError('offline') })
  render(<App />)
  expect((await screen.findByRole('alert')).textContent).toBe(errors.network)
  serve({ 'GET /api/session': [200, { user, needsSetup: false }], 'GET /api/characters': [200, []] })
  fireEvent.click(screen.getByRole('button', { name: t.retry }))
  expect(await screen.findByText(t.noCharacters)).toBeTruthy()
})

const row = (id: string, depth: number, container = false) => ({
  id, depth, container, name: id, modifiers: '', notes: '', problem: '', pageRef: '', tags: [],
})
const rows = [row('a', 0, true), row('b', 1, true), row('c', 2), row('d', 1), row('e', 0)]

test('collapsing hides everything inside a container and nothing else', () => {
  const visible = (...ids: string[]) => visibleRows(rows, new Set(ids)).map((r) => r.id).join('')
  expect(visible()).toBe('abcde')
  expect(visible('a')).toBe('ae')
  expect(visible('b')).toBe('abde')
  expect(visible('a', 'b')).toBe('ae')
})

test('a container collapses on click', () => {
  render(
    <EditingContext value={{ editor: new Editor(1), full: false, readOnly: false, open: () => {} }}>
      <ItemTable list="skills" caption="x" rows={rows} columns={[]} />
    </EditingContext>,
  )
  fireEvent.click(screen.getByRole('button', { name: `${t.collapse}: a` }))
  expect(screen.queryByText('b')).toBeNull()
  expect(screen.getByText('e')).toBeTruthy()
})

test('every error code the server sends has a text', () => {
  const server = '../server'
  const source = readdirSync(server)
    .filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))
    .map((name) => readFileSync(`${server}/${name}`, 'utf8'))
    .join('')
  const codes = [
    ...source.matchAll(/fail\(http\.\w+, "(\w+)"\)/g),
    ...source.matchAll(/\n\tcode\w+\s+= "(\w+)"/g),
    ...readFileSync('../sheet/edit.go', 'utf8').matchAll(/\n\tCode\w+\s+= "(\w+)"/g),
  ].map((match) => match[1])
  expect(codes.length).toBeGreaterThan(22)
  for (const code of codes) expect(errors, code).toHaveProperty(code)
  expect(errorText('unknown')).toBe(errors.internal)
})
