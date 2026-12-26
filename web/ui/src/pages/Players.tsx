import { useState } from 'react'
import { api } from '../api'
import { t } from '../strings'
import type { User } from '../types'
import { ErrorMessage, Field, Form, LoadState, useLoad } from '../ui'

export function Players() {
  const { data, error, reload } = useLoad(api.users)
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [status, setStatus] = useState('')
  if (!data) return <main className="narrow"><LoadState error={error} reload={reload} /></main>
  return (
    <main className="narrow">
      <h1>{t.players}</h1>
      <ErrorMessage code={error} />
      <ul className="players">
        {data.map((user) => <Player key={user.id} user={user} onReset={() => setStatus(t.passwordSet(user.name))} />)}
      </ul>
      <h2>{t.addPlayer}</h2>
      <Form
        label={t.addPlayer}
        submit={async () => {
          const user = await api.addUser(name, password)
          setName('')
          setPassword('')
          setStatus(t.playerAdded(user.name))
          reload()
        }}
      >
        <Field label={t.name} value={name} onChange={setName} />
        <Field label={t.initialPassword} value={password} onChange={setPassword} autoComplete="new-password" />
      </Form>
      {status && <p role="status">{status}</p>}
    </main>
  )
}

function Player({ user, onReset }: { user: User; onReset: () => void }) {
  const [password, setPassword] = useState<string>()
  return (
    <li>
      <div className="player">
        <strong>{user.name}</strong>
        {user.role === 'gm'
          ? <span className="muted">{t.roles.gm}</span>
          : password === undefined && <button type="button" onClick={() => setPassword('')}>{t.resetPassword}</button>}
      </div>
      {password !== undefined && (
        <Form
          label={t.save}
          onCancel={() => setPassword(undefined)}
          submit={async () => {
            await api.resetPassword(user.id, password)
            setPassword(undefined)
            onReset()
          }}
        >
          <Field label={t.newPassword} value={password} onChange={setPassword} autoComplete="new-password" />
        </Form>
      )}
    </li>
  )
}
