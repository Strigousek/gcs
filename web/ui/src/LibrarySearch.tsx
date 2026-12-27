import { useCallback, useEffect, useState } from 'react'
import { api, errorCode } from './api'
import { t } from './strings'
import type { LibraryItem, LibraryStatus } from './types'
import { ErrorMessage, useLoad } from './ui'

const typingPause = 200
const statusInterval = 1500

/** Returns the state of the library, following it while it is being prepared. */
export function useLibrary() {
  const { data, error, reload } = useLoad(api.library)
  const busy = data?.busy
  useEffect(() => {
    if (!busy) return
    const timer = window.setInterval(reload, statusInterval)
    return () => window.clearInterval(timer)
  }, [busy, reload])
  return { library: data, error, reload }
}

export function LibraryState({ library }: { library: LibraryStatus }) {
  if (library.busy === 'downloading') {
    return (
      <p role="status">
        {t.library.downloading} <progress value={library.progress} aria-label={t.library.downloading} />
      </p>
    )
  }
  if (library.busy) return <p role="status">{t.library.reading}</p>
  if (library.problem) return <p className="error" role="alert">{t.library.failed}</p>
  return null
}

/** Finds items of a list in the library. Without onPick, it only shows them. */
export function LibrarySearch({ list, onPick }: { list: LibraryItem['list']; onPick?: (item: LibraryItem) => void }) {
  const { library, error: libraryError } = useLibrary()
  const [query, setQuery] = useState('')
  const [book, setBook] = useState('')
  const [found, setFound] = useState<{ items: LibraryItem[]; total: number }>()
  const [error, setError] = useState('')
  const search = useCallback((q: string, from: string) => api.searchLibrary(list === 'other' ? 'carried' : list, q, from), [list])
  const wanted = query.trim() !== '' || book !== ''
  const items = library?.items ?? 0

  useEffect(() => {
    if (!wanted || !items) {
      setFound(undefined)
      setError('')
      return
    }
    let current = true
    const timer = window.setTimeout(() => {
      search(query, book).then(
        (result) => {
          if (!current) return
          setFound(result)
          setError('')
        },
        (reason) => current && setError(errorCode(reason)),
      )
    }, typingPause)
    return () => {
      current = false
      window.clearTimeout(timer)
    }
  }, [search, query, book, wanted, items])

  if (!library) return libraryError ? <ErrorMessage code={libraryError} /> : <p className="muted">{t.loading}</p>
  if (!items) return library.busy || library.problem ? <LibraryState library={library} /> : <p>{t.library.empty}</p>
  return (
    <div className="library">
      <div className="fields">
        <label className="field">
          <span>{t.library.search}</span>
          <input type="search" autoFocus autoComplete="off" value={query} onChange={(event) => setQuery(event.target.value)} />
        </label>
        <label className="field">
          <span>{t.library.book}</span>
          <select value={book} onChange={(event) => setBook(event.target.value)}>
            <option value="">{t.library.anyBook}</option>
            {library.books.map((name) => <option key={name}>{name}</option>)}
          </select>
        </label>
      </div>
      <ErrorMessage code={error} />
      {!wanted && <p className="muted">{list === 'templates' ? t.template.hint : t.library.hint}</p>}
      {found && (
        <>
          <p className="muted" role="status">{t.library.found(found.items.length, found.total)}</p>
          <ul className="found">
            {found.items.map((item) => (
              <li key={`${item.file} ${item.id}`}>
                {onPick
                  ? <button type="button" className="link" onClick={() => onPick(item)}>{item.name || t.unnamed}</button>
                  : <b>{item.name || t.unnamed}</b>}
                {item.container && <span className="tag">{t.library.group}</span>}
                <span className="facts">{facts(item).join(' · ')}</span>
                {item.notes && <p>{item.notes}</p>}
                <p>{[(list === 'templates' ? item.file.replace(/\/[^/]*$/, '') : item.file.replace(/\.\w+$/, '')).replaceAll('/', ' / '), item.group, item.pageRef].filter(Boolean).join(' · ')}</p>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}

function facts(item: LibraryItem): string[] {
  const { points, pointsPerLevel, difficulty, colleges, value, weight, techLevel } = item
  return [
    pointsPerLevel ? t.library.perLevel(pointsPerLevel) : points && t.library.cost(points),
    difficulty, colleges, value && (item.list === 'carried' ? `$${value}` : value), weight, techLevel && `TL ${techLevel}`,
  ].filter(Boolean)
}
