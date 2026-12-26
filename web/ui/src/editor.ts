import { api, ApiError, newKey, toApiError } from './api'
import type { Edit, Opened } from './types'

interface Job {
  run: () => Promise<Opened | undefined>
  edit?: Edit
  key: string
  /** Whether the server may have done it already, so that nothing can be added to it. */
  repeated?: boolean
  /** Set for a job whose caller waits for the outcome. The editor itself reports the failure of any other. */
  settle?: (error?: unknown) => void
}

export interface Failure {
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
    changed()
  }

  /** Whether it is loot, which only has other equipment and notes. */
  get isLoot(): boolean {
    return this.character()?.kind === 'loot'
  }

  get unsaved(): boolean {
    return this.queue.length > 0 || this.state.failures.length > 0
  }

  async load() {
    try {
      const opened = await api.character(this.id)
      // A change may have been saved meanwhile.
      const latest = opened.character.version >= this.version() ? opened : this.state.opened
      this.update({ opened: latest, loadError: '' })
    } catch (error) {
      const { code } = toApiError(error)
      this.update({ opened: code === 'not_found' ? undefined : this.state.opened, loadError: code })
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

  /** Makes a change and reports a failure to the caller, who can repeat it with the same key. */
  apply(edit: Edit, key: string): Promise<void> {
    return new Promise((resolve, reject) => {
      this.push(this.job(edit, key, (error) => (error ? reject(error) : resolve())))
    })
  }

  /** Makes a change and shows a failure on the sheet. */
  send(edit: Edit) {
    const last = this.queue.at(-1)
    // The first one is on its way already.
    if (this.queue.length > 1 && last?.edit && !last.settle && !last.repeated && 'delta' in last.edit && 'delta' in edit &&
      target(edit) && target(last.edit) === target(edit)) {
      const merged = { ...last.edit, delta: last.edit.delta + edit.delta }
      this.queue[this.queue.length - 1] = this.job(merged, last.key)
      this.update({})
      return
    }
    this.push(this.job(edit, newKey()))
  }

  undo() {
    this.push({ key: '', run: async () => (this.character()?.canUndo ? api.undo(this.id, this.version()) : undefined) })
  }

  redo() {
    this.push({ key: '', run: async () => (this.character()?.canRedo ? api.redo(this.id, this.version()) : undefined) })
  }

  sendFailedAgain() {
    const { failures } = this.state
    this.update({ failures: [] })
    for (const { edit, key } of failures) if (edit) this.push({ ...this.job(edit, key), repeated: true })
  }

  /** Shows failures of changes whose caller is gone. */
  report(failures: Failure[]) {
    this.update({ failures: [...this.state.failures, ...failures] })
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

  private character() {
    return this.state.opened?.character
  }

  private version(): number {
    return this.character()?.version ?? 0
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

// The editors outlive the pages that show them, so that leaving a page or logging in again loses no changes.
const editors = new Map<number, Editor>()
const unsavedListeners = new Set<() => void>()
let unsaved: readonly Editor[] = []

export function editorFor(id: number): Editor {
  const editor = editors.get(id) ?? new Editor(id)
  editors.set(id, editor)
  return editor
}

/** Drops everything, for the next user not to see it. */
export function forgetEditors() {
  editors.clear()
  changed()
}

/** Returns the editors with changes that are not saved. */
export function unsavedEditors(): readonly Editor[] {
  return unsaved
}

export function subscribeUnsaved(listener: () => void) {
  unsavedListeners.add(listener)
  return () => {
    unsavedListeners.delete(listener)
  }
}

function changed() {
  const now = [...editors.values()].filter((editor) => editor.unsaved)
  if (now.length === unsaved.length && now.every((editor, index) => editor === unsaved[index])) return
  unsaved = now
  for (const listener of unsavedListeners) listener()
}
