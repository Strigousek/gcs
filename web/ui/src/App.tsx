import { useCallback, useEffect, useState } from 'react'
import { api, setUnauthorizedHandler } from './api'
import { Account } from './pages/Account'
import { Characters } from './pages/Characters'
import { Login, Setup } from './pages/Login'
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
  useEffect(() => {
    setUnauthorizedHandler(loggedOut)
    return () => setUnauthorizedHandler(() => {})
  }, [loggedOut])
  if (!data) return <main className="narrow"><LoadState error={error} reload={reload} /></main>
  const user = changed === undefined ? data.user : changed
  if (!user) {
    return data.needsSetup && changed === undefined ? <Setup onLogin={setChanged} /> : <Login onLogin={setChanged} />
  }
  return (
    <>
      <header className="topbar">
        <Link href="/" className="brand">{t.app}</Link>
        <nav>
          <Link href="/">{t.characters}</Link>
          {user.role === 'gm' && <Link href="/players">{t.players}</Link>}
          <Link href="/account">{user.name}</Link>
        </nav>
      </header>
      <Page key={user.id} user={user} onLogout={loggedOut} />
    </>
  )
}

function Page({ user, onLogout }: { user: User; onLogout: () => void }) {
  const path = usePath()
  const id = /^\/characters\/(\d+)$/.exec(path)?.[1]
  if (id) return <SheetPage key={id} id={Number(id)} />
  if (path === '/') return <Characters user={user} />
  if (path === '/players' && user.role === 'gm') return <Players />
  if (path === '/account') return <Account user={user} onLogout={onLogout} />
  return <main className="narrow"><ErrorMessage code="not_found" /></main>
}
