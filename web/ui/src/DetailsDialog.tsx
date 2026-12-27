import { type ReactNode, useCallback, useRef, useState } from 'react'
import { api, errorCode } from './api'
import {
  defaultSpecs, type DetailSpec, isGroup, type Json, newFeature, newPrereq, newWeapon, prereqSpecs, specsOfFeature, specsOfModifier,
  specsOfWeapon, summaryOfDefault, summaryOfFeature, summaryOfModifier, summaryOfWeapon, withValue,
} from './details'
import type { Editor } from './editor'
import { Choice, Dialog, useApply } from './ItemForm'
import { LibrarySearch } from './LibrarySearch'
import { t } from './strings'
import type { Details, LibraryItem, ListName, Sheet } from './types'
import { ErrorMessage, Form, LoadState, useLoad } from './ui'

const d = t.details

type Offered = Pick<Details, 'attributes' | 'locations'>

/** Edits the parts of an item that don't fit in a field: its modifiers, bonuses, weapons, defaults and prerequisites. */
export function DetailsDialog(props: { target: { list: ListName; id: string }; sheet: Sheet; editor: Editor; onClose: () => void }) {
  const { target: { list, id }, sheet, editor, onClose } = props
  const load = useCallback(() => api.details(editor.id, { list, id }), [editor, list, id])
  const { data, error, reload } = useLoad(load)
  const [changes, setChanges] = useState<Record<string, unknown>>({})
  const [picking, setPicking] = useState(false)
  const [failure, setFailure] = useState('')
  const apply = useApply(editor)
  const name = sheet[list].find((row) => row.id === id)?.name ?? ''
  if (!data) return <Dialog title={name} onClose={onClose}><LoadState error={error} reload={reload} /></Dialog>

  const fields = { ...data.fields, ...changes }
  const modifiers = fields.modifierTree as Json[] | undefined
  const part = <T,>(key: string, render: (value: T, onChange: (value: T) => void) => ReactNode) => (
    key in fields && render(fields[key] as T, (value) => setChanges((before) => ({ ...before, [key]: value }))))

  async function pick(item: LibraryItem) {
    setFailure('')
    try {
      const { fields: { modifier } } = await api.details(editor.id, { list: item.list, file: item.file, id: item.id })
      setChanges((before) => ({ ...before, modifierTree: [...(before.modifierTree as Json[] ?? modifiers), modifier] }))
      setPicking(false)
    } catch (reason) {
      setFailure(errorCode(reason))
    }
  }

  return (
    <Dialog title={name} onClose={onClose}>
      {picking && (
        <>
          <ErrorMessage code={failure} />
          <LibrarySearch list={list === 'traits' ? 'traitModifiers' : 'equipmentModifiers'} onPick={(item) => void pick(item)} />
          <div className="actions"><button type="button" onClick={() => setPicking(false)}>{d.back}</button></div>
        </>
      )}
      <div hidden={picking} className="details">
        <Form
          submit={async () => {
            const changed = Object.entries(changes).filter(([key, value]) => (
              JSON.stringify(value) !== JSON.stringify(data.fields[key])))
            if (changed.length) await apply([{ op: 'edit', list, id, fields: Object.fromEntries(changed) }])
            onClose()
          }}
          label={t.save}
          onCancel={onClose}
        >
          {part<Json[]>('modifierTree', (value, onChange) => (
            <Section title={t.fields.modifiers}>
              <Modifiers value={value} onChange={onChange} ofTrait={list === 'traits'} offered={data} />
              <button type="button" onClick={() => setPicking(true)}>{d.fromLibrary}</button>
            </Section>
          ))}
          {part<Json[]>('features', (value, onChange) => (
            <Section title={d.fields.features}><Features value={value} onChange={onChange} offered={data} /></Section>
          ))}
          {part<Json[]>('weapons', (value, onChange) => (
            <Section title={d.fields.weapons}><Weapons value={value} onChange={onChange} offered={data} /></Section>
          ))}
          {part<Json[]>('defaults', (value, onChange) => (
            <Section title={d.fields.defaults}><Defaults value={value} onChange={onChange} offered={data} /></Section>
          ))}
          {part<Json>('technique', (value, onChange) => (
            <Section title={d.technique}>
              <Values
                specs={defaultSpecs}
                value={value.default as Json}
                onChange={(base) => onChange({ ...value, default: base })}
                offered={data}
              />
              <Values specs={[{ key: 'limit', kind: 'number', label: d.fields.limit }]} value={value} onChange={onChange} offered={data} />
            </Section>
          ))}
          {part<Json>('prereqs', (value, onChange) => (
            <Section title={d.prereqs}><Prereqs value={value} onChange={onChange} offered={data} /></Section>
          ))}
        </Form>
      </div>
    </Dialog>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title}>
      <h3>{title}</h3>
      {children}
    </section>
  )
}

interface PartProps<T> {
  value: T
  onChange: (value: T) => void
  offered: Offered
}

function Features({ value, onChange, offered }: PartProps<Json[]>) {
  return (
    <List
      value={value}
      onChange={onChange}
      summary={summaryOfFeature}
      kinds={d.features}
      add={d.addFeature}
      // A granted item is a whole trait, skill or spell, which there is no form for here.
      create={newFeature}
      render={(one, change) => {
        const specs = specsOfFeature(one)
        return specs.length ? <Values specs={specs} value={one} onChange={change} offered={offered} /> : <p className="muted">{d.unknown}</p>
      }}
    />
  )
}

function Weapons({ value, onChange, offered }: PartProps<Json[]>) {
  return (
    <List
      value={value}
      onChange={onChange}
      summary={summaryOfWeapon}
      kinds={d.weapons}
      add={d.addWeapon}
      create={newWeapon}
      render={(one, change) => <Values specs={specsOfWeapon(one)} value={one} onChange={change} offered={offered} />}
    />
  )
}

function Defaults({ value, onChange, offered }: PartProps<Json[]>) {
  return (
    <List
      value={value}
      onChange={onChange}
      summary={(one) => summaryOfDefault(one, offered.attributes)}
      kinds={d.defaultKinds}
      add={d.addDefault}
      create={(type) => (type === 'skill' ? { type, name: { compare: 'is' }, modifier: -5 } : { type, modifier: -5 })}
      render={(one, change) => <Values specs={defaultSpecs} value={one} onChange={change} offered={offered} />}
    />
  )
}

function Modifiers({ value, onChange, offered, ofTrait }: PartProps<Json[]> & { ofTrait: boolean }) {
  return (
    <List
      value={value}
      onChange={onChange}
      summary={summaryOfModifier}
      kinds={d.modifierKinds}
      add={d.addModifier}
      create={(type) => ({ type, name: '' })}
      render={(one, change) => (
        <>
          <Values specs={specsOfModifier(one, ofTrait)} value={one} onChange={change} offered={offered} />
          {isGroup(one) && (
            <Modifiers
              value={(one.children ?? []) as Json[]}
              onChange={(children) => change({ ...one, children })}
              offered={offered}
              ofTrait={ofTrait}
            />
          )}
        </>
      )}
    />
  )
}

/** A list whose entries fold up, with a way to add one of each kind. */
function List(props: {
  value: Json[]
  onChange: (value: Json[]) => void
  summary: (one: Json) => string
  kinds: Record<string, string>
  add: string
  create: (kind: string) => Json
  render: (one: Json, onChange: (value: Json) => void) => ReactNode
}) {
  const { value, onChange, summary, kinds, add, create, render } = props
  // An entry is replaced with each change, but has to keep its place on the page for as long as it exists.
  const keys = useRef(new WeakMap<Json, number>())
  const last = useRef(0)
  const [added, setAdded] = useState<number>()
  const keyOf = (one: Json) => {
    const key = keys.current.get(one) ?? ++last.current
    keys.current.set(one, key)
    return key
  }
  return (
    <>
      {value.map((one, index) => {
        const key = keyOf(one)
        return (
          <details key={key} open={key === added || undefined}>
            <summary>{summary(one)}</summary>
            {render(one, (changed) => {
              keys.current.set(changed, key)
              onChange(value.with(index, changed))
            })}
            <button type="button" className="danger" onClick={() => onChange(value.toSpliced(index, 1))}>
              {t.remove}
            </button>
          </details>
        )
      })}
      <Add
        label={add}
        kinds={kinds}
        onAdd={(kind) => {
          const one = create(kind)
          setAdded(keyOf(one))
          onChange([...value, one])
        }}
      />
    </>
  )
}

function Add({ label, kinds, onAdd }: { label: string; kinds: Record<string, string>; onAdd: (kind: string) => void }) {
  return (
    <select className="adder" aria-label={label} value="" onChange={(event) => onAdd(event.target.value)}>
      <option value="" disabled>{label}</option>
      {Object.entries(kinds).map(([kind, name]) => <option key={kind} value={kind}>{name}</option>)}
    </select>
  )
}

function Prereqs({ value, onChange, offered }: PartProps<Json>) {
  const inside = (value.prereqs ?? []) as Json[]
  const setInside = (prereqs: Json[]) => onChange({ ...value, prereqs })
  return (
    <div className="prereqs">
      {inside.length > 1 && (
        <Choice label={d.howMany} value={String(value.all)} choices={Object.entries(d.all)} onChange={(all) => onChange({ ...value, all: all === 'true' })} />
      )}
      {inside.map((one, index) => {
        const type = String(one.type)
        const change = (changed: Json) => setInside(inside.with(index, changed))
        return (
          // They hold no state of their own, so that it does not matter which is which.
          <fieldset key={index}>
            <legend>{d.prereqKinds[type] ?? type}</legend>
            {type === 'prereq_list'
              ? <Prereqs value={one} onChange={change} offered={offered} />
              : <Values specs={prereqSpecs[type] ?? []} value={one} onChange={change} offered={offered} />}
            <button type="button" className="danger" onClick={() => setInside(inside.toSpliced(index, 1))}>{t.remove}</button>
          </fieldset>
        )
      })}
      <Add label={d.addPrereq} kinds={d.prereqKinds} onAdd={(kind) => setInside([...inside, newPrereq(kind)])} />
    </div>
  )
}

function Values({ specs, value, onChange, offered }: PartProps<Json> & { specs: DetailSpec[] }) {
  return (
    <div className="fields">
      {specs.filter(({ when }) => !when || when(value)).map((spec) => (
        <Value
          key={spec.key}
          spec={spec}
          value={value[spec.key]}
          onChange={(changed) => onChange(withValue(value, spec.key, changed))}
          offered={offered}
        />
      ))}
    </div>
  )
}

function Value({ spec, value, onChange, offered }: PartProps<unknown> & { spec: DetailSpec }) {
  const { kind, label } = spec
  const nested = (content: ReactNode) => <fieldset className="wide"><legend>{label}</legend>{content}</fieldset>
  switch (kind) {
    case 'flag':
      return (
        <label className="check">
          <input type="checkbox" checked={value === true} onChange={(event) => onChange(event.target.checked)} />
          {label}
        </label>
      )
    case 'choice': {
      const choices = Object.entries(spec.choices ?? {})
      const isBoolean = 'true' in (spec.choices ?? {})
      return (
        <Choice
          label={label}
          value={String(value ?? (isBoolean ? 'false' : choices[0][0]))}
          choices={choices}
          onChange={(chosen) => onChange(isBoolean ? chosen === 'true' : chosen)}
        />
      )
    }
    case 'attribute': {
      const choices = offered.attributes.map(({ id, name }): [string, string] => [id, name])
      if (spec.key === 'type') choices.push(...Object.entries(d.itemDefaults))
      if (spec.key === 'combined_with') choices.unshift(['', d.nothing])
      return <Choice label={label} value={String(value ?? '')} choices={choices} onChange={onChange} />
    }
    case 'locations': {
      const chosen = (value ?? []) as string[]
      const all = [{ id: 'all', name: d.everywhere }, ...offered.locations]
      const unknown = chosen.filter((id) => !all.some((one) => one.id === id)).map((id) => ({ id, name: id }))
      return nested(
        <div className="fields">
          {[...all, ...unknown].map(({ id, name }) => (
            <label key={id} className="check">
              <input
                type="checkbox"
                checked={chosen.includes(id)}
                onChange={(event) => onChange(event.target.checked ? [...chosen, id] : chosen.filter((one) => one !== id))}
              />
              {name}
            </label>
          ))}
        </div>,
      )
    }
    case 'textMatch':
      return <Match label={label} value={value} onChange={onChange} compares={d.textCompares} />
    case 'numberMatch':
      return <Match label={label} value={value} onChange={onChange} compares={d.numberCompares} number />
    case 'weightMatch':
      return <Match label={label} value={value} onChange={onChange} compares={d.numberCompares} />
    case 'object':
      return nested(<Values specs={spec.specs ?? []} value={(value ?? {}) as Json} onChange={onChange} offered={offered} />)
    case 'features':
      return nested(<Features value={(value ?? []) as Json[]} onChange={onChange} offered={offered} />)
    case 'weapons':
      return nested(<Weapons value={(value ?? []) as Json[]} onChange={onChange} offered={offered} />)
    case 'defaults':
      return nested(<Defaults value={(value ?? []) as Json[]} onChange={onChange} offered={offered} />)
    case 'long':
      return (
        <label className="field wide">
          <span>{label}</span>
          <textarea rows={2} value={String(value ?? '')} onChange={(event) => onChange(event.target.value)} />
        </label>
      )
    default:
      return (
        <label className="field">
          <span>{label}</span>
          <Entry number={kind === 'number'} value={value} onChange={onChange} />
        </label>
      )
  }
}

function Entry({ value, onChange, number, label }: { value: unknown; onChange: (value: string) => void; number?: boolean; label?: string }) {
  return (
    <input
      aria-label={label}
      autoComplete="off"
      inputMode={number ? 'decimal' : undefined}
      value={String(value ?? '')}
      onChange={(event) => onChange(number ? event.target.value.replace(',', '.').replace('−', '-') : event.target.value)}
    />
  )
}

/** What a text or number has to be like. Without a comparison, anything goes. */
function Match(props: {
  label: string
  value: unknown
  onChange: (value: unknown) => void
  compares: Record<string, string>
  number?: boolean
}) {
  const { label, value, onChange, compares, number } = props
  const match = (value ?? {}) as Json
  const compare = String(match.compare ?? '')
  return (
    <div className="field match">
      <span>{label}</span>
      <select
        aria-label={`${label}: ${d.compare}`}
        value={compare}
        onChange={(event) => onChange(event.target.value ? { ...match, compare: event.target.value } : undefined)}
      >
        {Object.entries(compares).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
      </select>
      {compare && <Entry label={label} number={number} value={match.qualifier} onChange={(qualifier) => onChange(withValue(match, 'qualifier', qualifier))} />}
    </div>
  )
}

/** Adds a technique, whose level comes from a skill. */
export function TechniqueForm({ sheet, editor, onClose }: { sheet: Sheet; editor: Editor; onClose: () => void }) {
  const [values, setValues] = useState<Json>({ difficulty: 'a', points: '1' })
  const apply = useApply(editor)
  const { name, difficulty, points, limit, ...base } = values
  const text = (key: string, label: string, more: { required?: boolean; number?: boolean; list?: string } = {}) => (
    <label className={key === 'name' ? 'field wide' : 'field'}>
      <span>{label}</span>
      <input
        required={more.required}
        list={more.list}
        inputMode={more.number ? 'decimal' : undefined}
        autoComplete="off"
        value={String(values[key] ?? '')}
        onChange={(event) => setValues((before) => ({ ...before, [key]: event.target.value }))}
      />
    </label>
  )
  const number = (value: unknown) => String(value).replace(',', '.').replace('−', '-')
  return (
    <Dialog title={d.addTechnique} onClose={onClose}>
      <Form
        submit={async () => {
          const technique = {
            default: {
              type: 'skill',
              name: { compare: 'is', qualifier: base.skill },
              ...(base.specialization ? { specialization: { compare: 'is', qualifier: base.specialization } } : {}),
              modifier: number(base.modifier || 0),
            },
            ...(limit ? { limit: number(limit) } : {}),
          }
          await apply([{
            op: 'add', list: 'skills', parent: '', container: false, technique: true,
            fields: { name: String(name), difficulty: String(difficulty), points: String(points), technique },
          }])
          onClose()
        }}
        label={t.create}
        onCancel={onClose}
      >
        <div className="fields">
          {text('name', t.fields.name, { required: true })}
          {text('skill', d.fromSkill, { required: true, list: 'known-skills' })}
          <datalist id="known-skills">
            {sheet.skills.filter((one) => !one.container).map((one) => <option key={one.id} value={String(one.fields?.name ?? one.name)} />)}
          </datalist>
          {text('specialization', d.fields.specialization)}
          {text('modifier', d.fields.modifier, { number: true })}
          {text('limit', d.fields.limit, { number: true })}
          <Choice
            label={t.fields.difficulty}
            value={String(difficulty)}
            choices={[['a', t.difficulties.a], ['h', t.difficulties.h]]}
            onChange={(chosen) => setValues((before) => ({ ...before, difficulty: chosen }))}
          />
          {text('points', t.fields.points, { number: true })}
        </div>
      </Form>
    </Dialog>
  )
}
