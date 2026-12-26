import { useEffect, useState } from 'react'
import { api, toApiError, type ApiError } from './api'
import { Dialog } from './ItemForm'
import { t } from './strings'
import type { Calculation } from './types'
import { ErrorMessage } from './ui'

const typingPause = 250
const text = t.calculators

/** Works out what the rules say about the character in some situations. Nothing in it changes the character. */
export function Calculators({ id, onClose }: { id: number; onClose: () => void }) {
  const [calculator, setCalculator] = useState('jump')
  return (
    <Dialog title={text.title} onClose={onClose}>
      <label className="field">
        <span>{text.choose}</span>
        <select value={calculator} onChange={(event) => setCalculator(event.target.value)}>
          {Object.entries(text.names).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
        </select>
      </label>
      <Calculator key={calculator} id={id} calculator={calculator} />
      <div className="actions"><button type="button" onClick={onClose}>{t.export.close}</button></div>
    </Dialog>
  )
}

function Calculator({ id, calculator }: { id: number; calculator: string }) {
  const [changed, setChanged] = useState<Record<string, string>>({})
  const [result, setResult] = useState<Calculation>()
  const [error, setError] = useState<ApiError>()
  useEffect(() => {
    let current = true
    const timer = window.setTimeout(() => {
      api.calculate(id, calculator, changed).then(
        (value) => {
          if (!current) return
          setResult(value)
          setError(undefined)
        },
        (reason) => current && setError(toApiError(reason)),
      )
    }, Object.keys(changed).length ? typingPause : 0)
    return () => {
      current = false
      window.clearTimeout(timer)
    }
  }, [id, calculator, changed])
  if (!result) return error ? <ErrorMessage code={error.code} /> : <p className="muted">{t.loading}</p>
  const change = (key: string, value: string) => setChanged((before) => ({ ...before, [key]: value }))
  return (
    <section>
      <div className="fields">
        {result.inputs.map((input) => {
          const { key, kind, options = [] } = input
          const value = changed[key] ?? input.value
          const label = text.inputs[key] ?? key
          if (kind === 'check') {
            return (
              <label key={key} className="check wide">
                <input type="checkbox" checked={!!value} onChange={(event) => change(key, event.target.checked ? 'yes' : '')} />
                {label}
              </label>
            )
          }
          return (
            <label key={key} className="field">
              <span>{label}</span>
              {kind === 'choice' ? (
                <select value={value} onChange={(event) => change(key, event.target.value)}>
                  {options.map((option) => (
                    <option key={option} value={option}>{text.inputOptions[key]?.[option] ?? text.options[option] ?? option}</option>
                  ))}
                </select>
              ) : (
                <input
                  inputMode={kind === 'number' ? 'decimal' : undefined}
                  autoComplete="off"
                  value={value}
                  onChange={(event) => change(key, event.target.value)}
                />
              )}
            </label>
          )
        })}
      </div>
      {error ? <ErrorMessage code={error.code} field={error.field} /> : <Results result={result} />}
    </section>
  )
}

function Results({ result: { results, notes, hours } }: { result: Calculation }) {
  const cols = text.hourCols
  return (
    <>
      <div className="results" role="status">
        <dl>
          {results.map(({ key, value }) => [
            <dt key={key}>{text.results[key] ?? key}</dt>,
            <dd key={`${key} value`}>{value}</dd>,
          ])}
        </dl>
        {notes.map((note) => <p key={note}>{text.notes[note] ?? note}</p>)}
      </div>
      {hours && hours.length > 0 && (
        <details>
          <summary>{text.hours}</summary>
          <table>
            <thead>
              <tr>
                <th scope="col" className="text">{cols.elapsed}</th>
                <th scope="col">{cols.total}</th>
                <th scope="col">{cols.fpChange}</th>
                <th scope="col">{cols.fpLeft}</th>
                <th scope="col">{cols.condition}</th>
              </tr>
            </thead>
            <tbody>
              {hours.map((hour, index) => (
                <tr key={index}>
                  <th scope="row" className="text">{text.hourKinds[hour.kind] ?? hour.elapsed}</th>
                  <td>{hour.total}</td>
                  <td>{hour.fpChange}</td>
                  <td>{hour.fpLeft}</td>
                  <td>{text.conditions[hour.condition]}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </details>
      )}
    </>
  )
}
