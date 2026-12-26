import type { Character, Session, Sheet, User } from './types'

export class ApiError extends Error {
  constructor(readonly code: string) {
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
  try {
    code = JSON.parse(text).error ?? code
  } catch {
    // Something ahead of the server, such as a proxy, answered.
  }
  if (code === 'unauthorized') onUnauthorized()
  throw new ApiError(code)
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
  character: (id: number) => request<{ character: Character; sheet: Sheet }>('GET', `/characters/${id}`),
  upload: (file: File) => request<Character>('POST', '/characters', file),
  remove: (id: number) => request<void>('DELETE', `/characters/${id}`),
  fileURL: (id: number) => `/api/characters/${id}/file`,
}

export function errorCode(error: unknown): string {
  return error instanceof ApiError ? error.code : 'internal'
}
