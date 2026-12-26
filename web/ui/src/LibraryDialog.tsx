import { useEffect, useId, useRef, useState } from 'react'
import { api, errorCode } from './api'
import type { Editor } from './editor'
import { changedFields, fieldSpecs, places } from './forms'
import { Dialog, Fields, useApply } from './ItemForm'
import { LibrarySearch } from './LibrarySearch'
import { t } from './strings'
import type { Answers, FieldValue, LibraryItem, ListName, Part, Question, Sheet } from './types'
import { ErrorMessage, Form } from './ui'

/** What is worth deciding while adding an item. The rest can be changed on the sheet. */
const fieldsToDecide = ['levels', 'points', 'quantity', 'modifiers', 'selfControl', 'frequency']

/** Adds items from the library to the sheet, one after another. */
export function LibraryDialog(props: { list: ListName; sheet: Sheet; editor: Editor; onClose: () => void }) {
  const { list, sheet, editor, onClose } = props
  const [picked, setPicked] = useState<LibraryItem>()
  const [added, setAdded] = useState('')
  return (
    <Dialog title={picked?.name || t.library.add[list]} onClose={onClose}>
      {picked && (
        <TakeForm
          item={picked}
          list={list}
          sheet={sheet}
          editor={editor}
          onBack={() => setPicked(undefined)}
          onAdded={() => {
            setAdded(picked.name)
            setPicked(undefined)
          }}
        />
      )}
      {/* Kept while an item is being added, to come back to the same results. */}
      <div hidden={!!picked}>
        {added && <p className="added" role="status">{t.library.added(added)}</p>}
        <LibrarySearch
          list={list}
          onPick={(item) => {
            setAdded('')
            setPicked(item)
          }}
        />
        <div className="actions">
          <button type="button" onClick={onClose}>{t.done}</button>
        </div>
      </div>
    </Dialog>
  )
}

type Values = Record<string, FieldValue>

function TakeForm(props: {
  item: LibraryItem
  list: ListName
  sheet: Sheet
  editor: Editor
  onBack: () => void
  onAdded: () => void
}) {
  const { item, list, sheet, editor, onBack, onAdded } = props
  const [parts, setParts] = useState<Part[]>()
  /** The fields of each part, by its ID, as they are in the library and as they were changed. */
  const [before, setBefore] = useState<Record<string, Values>>({})
  const [values, setValues] = useState<Record<string, Values>>({})
  const [names, setNames] = useState<Record<string, Record<string, string>>>({})
  const [error, setError] = useState('')
  const [options] = useState(() => places(sheet, list).filter((one) => !editor.isLoot || one.list === list))
  const [place, setPlace] = useState(() => Math.max(0, options.findIndex((one) => one.list === list)))
  const latest = useRef(0)
  const apply = useApply(editor)

  function answers(changed: Record<string, Values>): Answers {
    const result: Answers = {}
    for (const { id } of parts ?? []) {
      result[id] = {
        fields: changedFields(before[id], changed[id]),
        names: Object.fromEntries(Object.entries(names[id] ?? {}).filter(([, value]) => value.trim() !== '')),
      }
    }
    return result
  }

  async function load(given: Answers) {
    const request = ++latest.current
    try {
      const result = await api.parts(editor.id, { op: 'take', list, parent: '', file: item.file, id: item.id, answers: given })
      if (request !== latest.current) return
      const original = Object.fromEntries(result.map((part) => [part.id, part.fields]))
      setParts(result)
      setBefore((known) => ({ ...original, ...known }))
      setValues((known) => ({ ...original, ...known }))
      setError('')
    } catch (reason) {
      if (request === latest.current) setError(errorCode(reason))
    }
  }

  useEffect(() => {
    void load({})
    return () => {
      latest.current = -1
    }
    // The item stays the same for as long as the form is open.
  }, [])

  if (!parts) {
    return (
      <>
        {error ? <ErrorMessage code={error} /> : <p className="muted">{t.loading}</p>}
        <div className="actions"><button type="button" onClick={onBack}>{t.library.back}</button></div>
      </>
    )
  }

  async function submit() {
    const { list: to, parent } = options[place]
    await apply([{ op: 'take', list: to, parent, file: item.file, id: item.id, answers: answers(values) }])
    onAdded()
  }

  return (
    <Form submit={submit} label={t.library.take} onCancel={onBack} cancelLabel={t.library.back}>
      {parts.map((part, index) => (
        <div key={part.id} className="part">
          {index > 0 && <h3>{part.name}</h3>}
          <Fields
            specs={fieldSpecs[list].filter(({ name }) => isToDecide(name, index === 0, before[part.id]))}
            values={values[part.id]}
            sheet={sheet}
            onChange={(changed) => {
              const all = { ...values, [part.id]: changed }
              setValues(all)
              // A modifier may bring questions of its own.
              if (changed.modifiers !== values[part.id].modifiers) void load(answers(all))
            }}
          />
          {part.questions.length > 0 && (
            <div className="fields">
              {part.questions.map((question) => (
                <Answer
                  key={question.key}
                  question={question}
                  value={names[part.id]?.[question.key] ?? question.value}
                  onChange={(value) => setNames({ ...names, [part.id]: { ...names[part.id], [question.key]: value } })}
                />
              ))}
            </div>
          )}
        </div>
      ))}
      {options.length > 1 && (
        <label className="field">
          <span>{t.place}</span>
          <select value={place} onChange={(event) => setPlace(Number(event.target.value))}>
            {options.map((one, index) => <option key={`${one.list} ${one.parent}`} value={index}>{one.label}</option>)}
          </select>
        </label>
      )}
      <ErrorMessage code={error} />
    </Form>
  )
}

function isToDecide(name: string, isMain: boolean, fields: Values): boolean {
  if (name === 'modifiers') return true
  // A trait that has no such roll does not need one.
  if (name === 'selfControl' || name === 'frequency') return isMain && fields[name] !== 0
  return isMain && fieldsToDecide.includes(name)
}

export function Answer({ question, value, onChange }: { question: Question; value: string; onChange: (value: string) => void }) {
  const { label, tip, options, freeForm, required } = question
  const listID = useId()
  return (
    <label className="field">
      <span>{label}</span>
      {freeForm ? (
        <>
          <input
            required={required}
            autoComplete="off"
            list={options.length ? listID : undefined}
            value={value}
            onChange={(event) => onChange(event.target.value)}
          />
          {options.length > 0 && <datalist id={listID}>{options.map((one) => <option key={one} value={one} />)}</datalist>}
        </>
      ) : (
        <select required={required} value={value} onChange={(event) => onChange(event.target.value)}>
          <option value="">{t.library.open}</option>
          {options.map((one) => <option key={one}>{one}</option>)}
        </select>
      )}
      {tip && <small className="muted">{tip}</small>}
    </label>
  )
}
