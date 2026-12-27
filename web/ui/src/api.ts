import { t } from './strings'
import type { Calculation, Character, Details, Edit, LibraryItem, LibraryStatus, Opened, Part, Session, Template, TemplateEdit, User } from './types'

export class ApiError extends Error {
  constructor(readonly code: string, readonly field = '') {
    super(code)
  }
}

let onUnauthorized = () => {}

/** Sets what to do when the server no longer knows who the user is. */
export function setUnauthorizedHandler(handler: () => void) {
  onUnauthorized = handler
}

async function request<T>(method: string, path: string, body?: BodyInit): Promise<T> {
  let response: Response
  let text: string
  try {
    response = await fetch(`/api${path}`, { method, body })
    text = await response.text()
  } catch {
    throw new ApiError('network')
  }
  if (response.ok) {
    return (text ? JSON.parse(text) : undefined) as T
  }
  let code = 'internal'
  let field = ''
  try {
    const body = JSON.parse(text)
    code = body.error ?? code
    field = body.field ?? ''
  } catch {
    // Something ahead of the server, such as a proxy, answered.
  }
  if (code === 'unauthorized') onUnauthorized()
  throw new ApiError(code, field)
}

const post = <T>(path: string, body: object) => request<T>('POST', path, JSON.stringify(body))

export const api = {
  session: () => request<Session>('GET', '/session'),
  setup: (code: string, name: string, password: string) => post<{ user: User }>('/setup', { code, name, password }),
  login: (name: string, password: string) => post<{ user: User }>('/login', { name, password }),
  logout: () => post<void>('/logout', {}),
  changePassword: (current: string, password: string) => post<void>('/password', { current, password }),
  users: () => request<User[]>('GET', '/users'),
  addUser: (name: string, password: string) => post<User>('/users', { name, password }),
  resetPassword: (id: number, password: string) => post<void>(`/users/${id}/password`, { password }),
  characters: () => request<Character[]>('GET', '/characters'),
  character: (id: number) => request<Opened>('GET', `/characters/${id}`),
  /** Returns nothing if the character is still at the known version. */
  refresh: (id: number, known: number) => request<Opened | undefined>('GET', `/characters/${id}?known=${known}`),
  newCharacter: (key: string, name: string, points: string) =>
    post<Character>('/characters/new', { key, name, points, reason: t.initialPoints }),
  /** The key identifies the edit, so that sending it again after a lost response does not repeat it. */
  edit: (id: number, key: string, edit: Edit) => post<Opened>(`/characters/${id}/edits`, { key, edit }),
  undo: (id: number, version: number) => post<Opened>(`/characters/${id}/undo`, { version }),
  redo: (id: number, version: number) => post<Opened>(`/characters/${id}/redo`, { version }),
  library: () => request<LibraryStatus>('GET', '/library'),
  updateLibrary: () => post<void>('/library/update', {}),
  searchLibrary: (list: string, q: string, book: string) =>
    request<{ items: LibraryItem[]; total: number }>('GET', `/library/items?${new URLSearchParams({ list, q, book })}`),
  /** Returns what there is to decide about the library item the edit takes, given the answers so far. */
  parts: (id: number, edit: Edit & { op: 'take' }) => post<Part[]>(`/characters/${id}/parts`, edit),
  /** Returns the parts of an item on the sheet or, given a file, of a modifier in the library. */
  details: (id: number, item: { list: string; id: string; file?: string }) => post<Details>(`/characters/${id}/details`, item),
  template: (id: number, edit: TemplateEdit) => post<Template>(`/characters/${id}/template`, edit),
  /** Inputs left out are taken from the character. */
  calculate: (id: number, calculator: string, inputs: Record<string, string>) =>
    post<Calculation>(`/characters/${id}/calculate`, { calculator, inputs }),
  exportTemplates: () => request<string[]>('GET', '/export-templates'),
  exportURL: (id: number, template: string) => `/api/characters/${id}/export?${new URLSearchParams({ template })}`,
  loot: () => request<Character[]>('GET', '/loot'),
  newLoot: (key: string, name: string) => post<Character>('/loot/new', { key, name }),
  uploadLoot: (file: File) => request<Character>('POST', '/loot', file),
  shareLoot: (id: number, shared: boolean) => post<void>(`/loot/${id}/shared`, { shared }),
  /** Moves equipment to another character or loot. All of it if there is no quantity. */
  transfer: (key: string, from: number, to: number, list: string, id: string, quantity: string) =>
    post<void>('/transfers', { key, from, to, list, id, quantity }),
  upload: (file: File) => request<Character>('POST', '/characters', file),
  remove: (id: number) => request<void>('DELETE', `/characters/${id}`),
  fileURL: (id: number) => `/api/characters/${id}/file`,
}

/** Returns a key for a request, which lets the server recognize it when it is repeated after a lost response. */
export function newKey(): string {
  // Not crypto.randomUUID, which browsers only offer over HTTPS and on localhost.
  return Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => n.toString(36)).join('')
}

export function toApiError(error: unknown): ApiError {
  return error instanceof ApiError ? error : new ApiError('internal')
}

export function errorCode(error: unknown): string {
  return error instanceof ApiError ? error.code : 'internal'
}
