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

/** The setup code the Windows application passes on, as its user can't see what the server prints. */
const givenCode = () => new URLSearchParams(window.location.hash.slice(1)).get('setup') ?? ''

export function Setup({ onLogin }: { onLogin: (user: User) => void }) {
  const [given] = useState(givenCode)
  const [code, setCode] = useState(given)
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  return (
    <main className="narrow">
      <h1>{t.setupTitle}</h1>
      <p>{t.setupIntro}</p>
      <Form label={t.createGM} submit={async () => onLogin((await api.setup(code, name, password)).user)}>
        {!given && <Field label={t.setupCode} value={code} onChange={setCode} />}
        <Field label={t.name} value={name} onChange={setName} autoComplete="username" />
        <Field label={t.password} value={password} onChange={setPassword} type="password" autoComplete="new-password" />
      </Form>
    </main>
  )
}
