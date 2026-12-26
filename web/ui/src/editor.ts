import { api, ApiError } from './api'
import type { Edit, Opened } from './types'

interface Job {
  run: () => Promise<Opened | undefined>
  edit?: Edit
  key: string
  /** Set for a job whose caller waits for the outcome. The editor itself reports the failure of any other. */
  settle?: (error?: unknown) => void
}

interface Failure {
  edit?: Edit
  key: string
  error: ApiError
}

export interface EditorState {
  opened?: Opened
  loadError: string
  /** The changes that were not saved. */
  failures: readonly Failure[]
  saving: boolean
}

/** Identifies what an edit changes by an amount or sets, for edits of the same thing to be taken together. */
function target(edit: Edit): string | undefined {
  if (edit.op === 'pool') return `pool ${edit.id}`
  if (edit.op === 'adjust') return `${edit.list} ${edit.id} ${edit.field}`
  return undefined
}

// Not crypto.randomUUID, which browsers only offer over HTTPS and on localhost.
function newKey(): string {
  return Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => n.toString(36)).join('')
}

/**
 * Holds an open character and saves the changes to it, one after another in the order they were made. The server
 * applies each to the latest state, and answers with the result.
 */
export class Editor {
  state: EditorState = { loadError: '', failures: [], saving: false }
  private queue: Job[] = []
  private listeners = new Set<() => void>()

  constructor(readonly id: number) {}

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  getState = () => this.state

  private update(change: Partial<EditorState>) {
    this.state = { ...this.state, ...change }
    for (const listener of this.listeners) listener()
  }

  async load() {
    try {
      this.update({ opened: await api.character(this.id), loadError: '' })
    } catch (error) {
      this.update({ loadError: toApiError(error).code })
    }
  }

  /** Shows what others have changed, unless there are changes of our own on the way. */
  async refresh() {
    const known = this.state.opened?.character.version
    if (known === undefined || this.queue.length) return
    try {
      const opened = await api.refresh(this.id, known)
      if (opened && !this.queue.length && this.state.opened?.character.version === known) this.update({ opened })
    } catch {
      // The next one may succeed, and a change reports it if the server can't be reached.
    }
  }

  /** Makes a change and reports a failure to the caller. */
  apply(edit: Edit): Promise<void> {
    return new Promise((resolve, reject) => {
      this.push(this.job(edit, newKey(), (error) => (error ? reject(error) : resolve())))
    })
  }

  /** Makes a change and shows a failure on the sheet. */
  send(edit: Edit) {
    const last = this.queue.at(-1)
    // The first one is on its way already.
    if (this.queue.length > 1 && last?.edit && !last.settle && 'delta' in last.edit && 'delta' in edit &&
      target(edit) && target(last.edit) === target(edit)) {
      const merged = { ...last.edit, delta: last.edit.delta + edit.delta }
      this.queue[this.queue.length - 1] = this.job(merged, last.key)
      this.update({})
      return
    }
    this.push(this.job(edit, newKey()))
  }

  undo() {
    this.push({ key: '', run: () => api.undo(this.id, this.version()) })
  }

  redo() {
    this.push({ key: '', run: () => api.redo(this.id, this.version()) })
  }

  sendFailedAgain() {
    const { failures } = this.state
    this.update({ failures: [] })
    for (const { edit, key } of failures) if (edit) this.push(this.job(edit, key))
  }

  dismissFailures() {
    this.update({ failures: [] })
    void this.refresh()
  }

  /** The number as it will be once the changes on their way are saved. */
  expected(what: Edit & { op: 'pool' | 'adjust' }, current: number): number {
    let value = current
    for (const { edit } of this.queue) {
      if (!edit || target(edit) !== target(what)) continue
      if ('delta' in edit) value += edit.delta
      else if (edit.op === 'pool' && Number.isFinite(Number(edit.value))) value = Number(edit.value)
    }
    return value
  }

  private version(): number {
    return this.state.opened?.character.version ?? 0
  }

  private job(edit: Edit, key: string, settle?: Job['settle']): Job {
    return { edit, key, settle, run: () => api.edit(this.id, key, edit) }
  }

  private push(job: Job) {
    this.queue.push(job)
    if (this.queue.length === 1) void this.work()
    else this.update({})
  }

  private async work() {
    while (this.queue.length) {
      const job = this.queue[0]
      this.update({ saving: true })
      let opened: Opened | undefined
      let error: ApiError | undefined
      try {
        opened = await job.run()
      } catch (reason) {
        error = toApiError(reason)
        // What is on screen is out of date, so show what is there now.
        if (error.code === 'conflict' || error.code === 'gone') opened = await api.character(this.id).catch(() => undefined)
      }
      this.queue.shift()
      const failures = error && !job.settle
        ? [...this.state.failures, { edit: job.edit, key: job.key, error }]
        : this.state.failures
      this.update({ opened: opened ?? this.state.opened, failures, saving: this.queue.length > 0 })
      job.settle?.(error)
    }
  }
}

function toApiError(error: unknown): ApiError {
  return error instanceof ApiError ? error : new ApiError('internal')
}
