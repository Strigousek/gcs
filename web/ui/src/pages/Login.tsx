import { useState } from 'react'
import { api } from '../api'
import { t } from '../strings'
import type { User } from '../types'
import { Field, Form } from '../ui'

export function Login({ onLogin, notice }: { onLogin: (user: User) => void; notice: string }) {
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  return (
    <main className="narrow">
      <h1>GURPS Character Sheet</h1>
      {notice && <p role="status">{notice}</p>}
      <Form label={t.login} submit={async () => onLogin((await api.login(name, password)).user)}>
        <Field label={t.name} value={name} onChange={setName} autoComplete="username" />
        <Field label={t.password} value={password} onChange={setPassword} type="password" autoComplete="current-password" />
      </Form>
    </main>
  )
}

export function Setup({ onLogin }: { onLogin: (user: User) => void }) {
  const [code, setCode] = useState('')
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  return (
    <main className="narrow">
      <h1>{t.setupTitle}</h1>
      <p>{t.setupIntro}</p>
      <Form label={t.createGM} submit={async () => onLogin((await api.setup(code, name, password)).user)}>
        <Field label={t.setupCode} value={code} onChange={setCode} />
        <Field label={t.name} value={name} onChange={setName} autoComplete="username" />
        <Field label={t.password} value={password} onChange={setPassword} type="password" autoComplete="new-password" />
      </Form>
    </main>
  )
}
