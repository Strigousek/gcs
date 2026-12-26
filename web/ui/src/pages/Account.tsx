import { useState } from 'react'
import { api } from '../api'
import { navigate } from '../router'
import { t } from '../strings'
import type { User } from '../types'
import { Field, Form } from '../ui'

export function Account({ user, onLogout }: { user: User; onLogout: () => void }) {
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [changed, setChanged] = useState(false)
  return (
    <main className="narrow">
      <h1>{user.name}</h1>
      <Form
        label={t.logout}
        submit={async () => {
          await api.logout()
          navigate('/')
          onLogout()
        }}
      >
        <p className="muted">{t.roles[user.role]}</p>
      </Form>
      <h2>{t.changePassword}</h2>
      <Form
        label={t.changePassword}
        submit={async () => {
          setChanged(false)
          await api.changePassword(current, password)
          setCurrent('')
          setPassword('')
          setChanged(true)
        }}
      >
        <Field label={t.currentPassword} value={current} onChange={setCurrent} type="password" autoComplete="current-password" />
        <Field label={t.newPassword} value={password} onChange={setPassword} type="password" autoComplete="new-password" />
      </Form>
      {changed && <p role="status">{t.passwordChanged}</p>}
    </main>
  )
}
