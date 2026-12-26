import { useState } from 'react'
import { api } from '../api'
import { LibrarySearch, LibraryState, useLibrary } from '../LibrarySearch'
import { t } from '../strings'
import type { LibraryItem, User } from '../types'
import { Form, LoadState } from '../ui'

type List = LibraryItem['list']

const lists: List[] = ['traits', 'skills', 'spells', 'carried', 'notes', 'templates']
const dateFormat = new Intl.DateTimeFormat('cs', { dateStyle: 'medium' })

/** Shows what is in the library, and lets the GM update it. */
export function LibraryPage({ user }: { user: User }) {
  const { library, error, reload } = useLibrary()
  const [list, setList] = useState<List>('traits')
  if (!library) return <main className="narrow"><LoadState error={error} reload={reload} /></main>
  const { busy, items, updated } = library
  return (
    <main>
      <h1>{t.library.title}</h1>
      {items > 0 && (
        <p className="muted">
          {t.library.size(items)}{updated && ` ${t.library.updated(dateFormat.format(new Date(updated)))}`}
        </p>
      )}
      {/* Without any items, the search says the same. */}
      {items > 0 && <LibraryState library={library} />}
      {user.role === 'gm' && !busy && (library.updatable || library.problem) && (
        <Form
          label={library.problem ? t.retry : t.library.update}
          submit={async () => {
            await api.updateLibrary()
            // It takes a moment to start.
            window.setTimeout(reload, 300)
          }}
        >
          {null}
        </Form>
      )}
      <label className="field narrow">
        <span>{t.library.list}</span>
        <select value={list} onChange={(event) => setList(event.target.value as List)}>
          {lists.map((name) => <option key={name} value={name}>{name === 'carried' ? t.equipment : name === 'templates' ? t.template.many : t[name as 'traits']}</option>)}
        </select>
      </label>
      {/* It starts over once there are items, or other ones. */}
      <LibrarySearch key={`${items > 0} ${updated}`} list={list} />
    </main>
  )
}
