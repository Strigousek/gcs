import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { api, setUnauthorizedHandler } from './api'
import { forgetEditors, subscribeUnsaved, unsavedEditors } from './editor'
import { Account } from './pages/Account'
import { Characters } from './pages/Characters'
import { LibraryPage } from './pages/LibraryPage'
import { Login, Setup } from './pages/Login'
import { LootPage } from './pages/LootPage'
import { Players } from './pages/Players'
import { SheetPage } from './pages/SheetPage'
import { Link, usePath } from './router'
import { t } from './strings'
import type { User } from './types'
import { ErrorMessage, LoadState, useLoad } from './ui'

export function App() {
  const { data, error, reload } = useLoad(api.session)
  // Undefined until this page logs in or out, which then overrides what the session was when it opened.
  const [changed, setChanged] = useState<User | null>()
  const loggedOut = useCallback(() => setChanged(null), [])
  const unsaved = useSyncExternalStore(subscribeUnsaved, unsavedEditors)
  const lastUser = useRef<number>(undefined)
  useEffect(() => {
    setUnauthorizedHandler(loggedOut)
    return () => setUnauthorizedHandler(() => {})
  }, [loggedOut])
  useEffect(() => {
    if (!unsaved.length) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [unsaved])
  const userID = (changed === undefined ? data?.user : changed)?.id
  useEffect(() => {
    if (userID === undefined) return
    if (lastUser.current !== undefined && lastUser.current !== userID) forgetEditors()
    lastUser.current = userID
  }, [userID])
  if (!data) return <main className="narrow"><LoadState error={error} reload={reload} /></main>
  const user = changed === undefined ? data.user : changed
  if (!user) {
    if (data.needsSetup && changed === undefined) return <Setup onLogin={setChanged} />
    return <Login onLogin={setChanged} notice={unsaved.length ? t.loginToSave : ''} />
  }
  return (
    <>
      <header className="topbar">
        <Link href="/" className="brand">{t.app}</Link>
        <nav>
          <Link href="/">{t.characters}</Link>
          <Link href="/library">{t.library.title}</Link>
          <Link href="/loot">{t.loot.title}</Link>
          {user.role === 'gm' && <Link href="/players">{t.players}</Link>}
          <Link href="/account">{user.name}</Link>
        </nav>
      </header>
      <UnsavedNotice />
      <Page
        key={user.id}
        user={user}
        onLogout={() => {
          forgetEditors()
          loggedOut()
        }}
      />
    </>
  )
}

/** Points to the sheets with changes that could not be saved, other than the open one, which shows them itself. */
function UnsavedNotice() {
  const path = usePath()
  const unsaved = useSyncExternalStore(subscribeUnsaved, unsavedEditors)
  const elsewhere = unsaved.map(({ id, state }) => ({
    href: `/characters/${id}`,
    name: state.opened?.character.name || t.unnamed,
  })).filter(({ href }) => href !== path)
  if (!elsewhere.length) return null
  return (
    <p className="unsaved" role="status">
      {t.unsavedElsewhere} {elsewhere.map(({ href, name }) => <Link key={href} href={href}>{name}</Link>)}
    </p>
  )
}

function Page({ user, onLogout }: { user: User; onLogout: () => void }) {
  const path = usePath()
  const id = /^\/characters\/(\d+)$/.exec(path)?.[1]
  if (id) return <SheetPage key={id} id={Number(id)} user={user} />
  if (path === '/') return <Characters user={user} />
  if (path === '/loot') return <LootPage user={user} />
  if (path === '/library') return <LibraryPage user={user} />
  if (path === '/players' && user.role === 'gm') return <Players />
  if (path === '/account') return <Account user={user} onLogout={onLogout} />
  return <main className="narrow"><ErrorMessage code="not_found" /></main>
}
