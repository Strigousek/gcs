import { type FormEvent, type ReactNode, useCallback, useEffect, useState } from 'react'
import { ApiError, errorCode } from './api'
import { errorText, t } from './strings'

export function ErrorMessage({ code, field }: { code: string; field?: string }) {
  return code ? <p className="error" role="alert">{errorText(code, field)}</p> : null
}

/** Loads data when the page opens. The load function must keep its identity between renders. */
export function useLoad<T>(load: () => Promise<T>) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    let current = true
    load().then(
      (value) => {
        if (!current) return
        setData(value)
        setError('')
      },
      (reason) => current && setError(errorCode(reason)),
    )
    return () => {
      current = false
    }
  }, [load, attempt])
  const reload = useCallback(() => setAttempt((n) => n + 1), [])
  return { data, error, reload }
}

export function LoadState({ error, reload }: { error: string; reload: () => void }) {
  if (!error) return <p className="muted">{t.loading}</p>
  return (
    <div>
      <ErrorMessage code={error} />
      <button type="button" onClick={reload}>{t.retry}</button>
    </div>
  )
}

/** A form that shows why its submission failed and cannot be submitted twice at once. */
export function Form(props: {
  submit: () => Promise<void>
  label: string
  children: ReactNode
  onCancel?: () => void
  cancelLabel?: string
}) {
  const [error, setError] = useState<ApiError>()
  const [busy, setBusy] = useState(false)
  async function onSubmit(event: FormEvent) {
    event.preventDefault()
    if (busy) return
    setBusy(true)
    setError(undefined)
    try {
      await props.submit()
    } catch (reason) {
      setError(reason instanceof ApiError ? reason : new ApiError('internal'))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form onSubmit={onSubmit}>
      {props.children}
      {error && <ErrorMessage code={error.code} field={error.field} />}
      <div className="actions">
        <button type="submit" className="primary" disabled={busy}>{props.label}</button>
        {props.onCancel && <button type="button" onClick={props.onCancel}>{props.cancelLabel ?? t.cancel}</button>}
      </div>
    </form>
  )
}

export function Field(props: {
  label: string
  value: string
  onChange: (value: string) => void
  type?: string
  autoComplete?: string
}) {
  return (
    <label className="field">
      <span>{props.label}</span>
      <input
        required
        type={props.type ?? 'text'}
        autoComplete={props.autoComplete ?? 'off'}
        value={props.value}
        onChange={(event) => props.onChange(event.target.value)}
      />
    </label>
  )
}
