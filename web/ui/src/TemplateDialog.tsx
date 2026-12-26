import { useEffect, useRef, useState } from 'react'
import { api, errorCode } from './api'
import type { Editor } from './editor'
import { changedFields, fieldSpecs } from './forms'
import { Dialog, Fields, useApply } from './ItemForm'
import { Answer } from './LibraryDialog'
import { LibrarySearch } from './LibrarySearch'
import { t } from './strings'
import type { Answers, FieldValue, LibraryItem, ListName, Sheet, Template, TemplateEdit, TemplateRow } from './types'
import { ErrorMessage, Form } from './ui'

const typingPause = 250

/** Applies a template from the library to the character. */
export function TemplateDialog({ sheet, editor, onClose }: { sheet: Sheet; editor: Editor; onClose: () => void }) {
  const [picked, setPicked] = useState<LibraryItem>()
  return (
    <Dialog title={picked?.name ?? t.template.use} onClose={onClose}>
      {picked && <TemplateForm file={picked.file} sheet={sheet} editor={editor} onBack={() => setPicked(undefined)} onDone={onClose} />}
      {/* Kept to come back to the same results. */}
      <div hidden={!!picked}>
        <LibrarySearch list="templates" onPick={setPicked} />
        <div className="actions"><button type="button" onClick={onClose}>{t.cancel}</button></div>
      </div>
    </Dialog>
  )
}

/** What was decided, by the ID of the row. */
interface Decisions {
  picks: string[]
  skips: string[]
  values: Record<string, Record<string, FieldValue>>
  names: Record<string, Record<string, string>>
}

/** What the rows need to show and change what was decided. */
interface Deciding {
  list: ListName
  sheet: Sheet
  decisions: Decisions
  before: Record<string, Record<string, FieldValue>>
  decide: (change: Partial<Decisions>, typing?: boolean) => void
}

function TemplateForm(props: { file: string; sheet: Sheet; editor: Editor; onBack: () => void; onDone: () => void }) {
  const { file, sheet, editor, onBack, onDone } = props
  const [template, setTemplate] = useState<Template>()
  const [decisions, setDecisions] = useState<Decisions>({ picks: [], skips: [], values: {}, names: {} })
  const [replaceAncestry, setReplaceAncestry] = useState(true)
  const [error, setError] = useState('')
  /** The fields of each row as they are in the template. */
  const before = useRef<Record<string, Record<string, FieldValue>>>({})
  const latest = useRef(0)
  const timer = useRef(0)
  const apply = useApply(editor)

  function editOf({ picks, skips, values, names }: Decisions, force: boolean): TemplateEdit {
    const answers: Answers = {}
    for (const id of new Set([...Object.keys(values), ...Object.keys(names)])) {
      const fields = values[id] ? changedFields(before.current[id], values[id]) : {}
      const given = Object.fromEntries(Object.entries(names[id] ?? {}).filter(([, value]) => value.trim() !== ''))
      if (Object.keys(fields).length || Object.keys(given).length) answers[id] = { fields, names: given }
    }
    return { op: 'template', file, picks, skips, answers, force, replaceAncestry }
  }

  async function load(given: Decisions) {
    const request = ++latest.current
    try {
      const result = await api.template(editor.id, editOf(given, false))
      if (request !== latest.current) return
      for (const { rows } of result.sections) {
        eachRow(rows, ({ part }) => {
          if (part) before.current[part.id] = { ...part.fields, ...before.current[part.id] }
        })
      }
      setTemplate(result)
      setError('')
    } catch (reason) {
      if (request === latest.current) setError(errorCode(reason))
    }
  }

  useEffect(() => {
    void load(decisions)
    return () => {
      latest.current = -1
      window.clearTimeout(timer.current)
    }
    // The template stays the same for as long as the form is open.
  }, [])

  if (!template) {
    return (
      <>
        {error ? <ErrorMessage code={error} /> : <p className="muted">{t.loading}</p>}
        <div className="actions"><button type="button" onClick={onBack}>{t.library.back}</button></div>
      </>
    )
  }

  const decide = (change: Partial<Decisions>, typing = false) => {
    const all = { ...decisions, ...change }
    setDecisions(all)
    window.clearTimeout(timer.current)
    if (typing) timer.current = window.setTimeout(() => void load(all), typingPause)
    else void load(all)
  }
  const { notes, points, body, ancestry, sections, unmet, undecided } = template
  return (
    <Form
      submit={async () => {
        await apply([editOf(decisions, unmet > 0)])
        onDone()
      }}
      label={unmet ? t.template.applyAnyway : t.template.apply}
      onCancel={onBack}
      cancelLabel={t.library.back}
    >
      {notes && <p>{notes}</p>}
      <p>{t.template.points(points)} {body && t.template.body(body)}</p>
      {ancestry && (
        <label className="check">
          <input type="checkbox" checked={replaceAncestry} onChange={(event) => setReplaceAncestry(event.target.checked)} />
          {t.template.ancestry(ancestry)}
        </label>
      )}
      {sections.map(({ list, rows }) => (
        <section key={list} className="template">
          <h3>{t[list as 'traits']}</h3>
          <Rows rows={rows} deciding={{ list, sheet, decisions, before: before.current, decide }} />
        </section>
      ))}
      <ErrorMessage code={error} />
      <p role="status" className={unmet || undecided ? 'problem' : 'muted'}>
        {unmet > 0 && t.template.unmet(unmet)} {undecided > 0 && t.template.undecided(undecided)}
      </p>
    </Form>
  )
}

function eachRow(rows: TemplateRow[], visit: (row: TemplateRow) => void) {
  for (const row of rows) {
    visit(row)
    if (row.children) eachRow(row.children, visit)
  }
}

/** The rows inside a choice are given it, for picking one to leave the others if just one is asked for. */
function Rows({ rows, choice, deciding }: { rows: TemplateRow[]; choice?: TemplateRow; deciding: Deciding }) {
  return <ul>{rows.map((row) => <li key={row.id}><Row row={row} choice={choice} deciding={deciding} /></li>)}</ul>
}

function Row({ row, choice, deciding }: { row: TemplateRow; choice?: TemplateRow; deciding: Deciding }) {
  const { decisions: { picks, skips }, decide } = deciding
  const { id, name, notes, cost, option, children } = row
  // A group inside a choice only organizes the options in it.
  const organizing = !option && !!choice
  const taken = option ? picks.includes(id) : !skips.includes(id)
  const label = (
    <span>
      {row.container ? <b>{name}</b> : name}
      {cost && cost !== '0' && <span className="muted"> [{cost}]</span>}
    </span>
  )
  function toggle(on: boolean) {
    if (!option) {
      decide({ skips: on ? skips.filter((one) => one !== id) : [...skips, id] })
      return
    }
    let rest = picks.filter((one) => one !== id)
    const rule = choice?.choice
    if (on && choice?.children && rule?.kind === 'count' && rule.compare === 'is' && rule.target === '1') {
      const others = new Set<string>()
      const add = (rows: TemplateRow[]) => rows.forEach((one) => (one.option ? others.add(one.id) : add(one.children ?? [])))
      add(choice.children)
      rest = rest.filter((one) => !others.has(one))
    }
    decide({ picks: on ? [...rest, id] : rest })
  }
  return (
    <>
      {organizing ? <p>{label}</p> : (
        <label className="check">
          <input type="checkbox" checked={taken} onChange={(event) => toggle(event.target.checked)} />
          {label}
        </label>
      )}
      {row.choice && taken && (
        <p className={row.choice.met ? 'muted' : 'problem'}>
          {t.template.rule(row.choice.kind, row.choice.compare, row.choice.target)} – {t.template.total(row.choice.total)}
        </p>
      )}
      {notes && <p className="muted">{notes}</p>}
      {row.part && taken && <Decide row={row} deciding={deciding} />}
      {children && taken && (
        <Rows rows={children} choice={row.choice ? row : organizing ? choice : undefined} deciding={deciding} />
      )}
    </>
  )
}

function Decide({ row: { id, part, option, undecided }, deciding }: { row: TemplateRow; deciding: Deciding }) {
  const { list, sheet, decisions, before, decide } = deciding
  if (!part) return null
  const values = decisions.values[id] ?? before[id]
  const names = decisions.names[id] ?? {}
  const fields = (
      <Fields
        specs={fieldSpecs[list].filter(({ name }) => name in part.fields)}
        // Whether it has levels is not up to the user here.
        values={{ ...values, canLevel: true }}
        sheet={sheet}
        onChange={({ canLevel: _, ...changed }) =>
          decide({ values: { ...decisions.values, [id]: changed } }, changed.modifiers === values.modifiers)}
      />
  )
  return (
    <div className="part">
      {option || undecided ? fields : 'modifiers' in part.fields && (
        <details><summary>{t.fields.modifiers}</summary>{fields}</details>
      )}
      {part.questions.length > 0 && (
        <div className="fields">
          {part.questions.map((question) => (
            <Answer
              key={question.key}
              question={question}
              value={names[question.key] ?? question.value}
              onChange={(value) => decide({ names: { ...decisions.names, [id]: { ...names, [question.key]: value } } }, true)}
            />
          ))}
        </div>
      )}
    </div>
  )
}
