import { type MouseEvent, type ReactNode, useEffect, useId, useRef, useState, useSyncExternalStore } from 'react'
import { ApiError, errorCode, newKey, toApiError } from './api'
import { useEditing } from './controls'
import type { Editor } from './editor'
import { changedFields, type FieldSpec, fieldSpecs, newItemFields, parentOf, places, profileSpecs, toggleOption } from './forms'
import { LibraryDialog } from './LibraryDialog'
import { t } from './strings'
import { TransferDialog } from './TransferDialog'
import { Calculators } from './Calculators'
import { DetailsDialog, TechniqueForm } from './DetailsDialog'
import { ExportDialog } from './ExportDialog'
import { TemplateDialog } from './TemplateDialog'
import type { Edit, FieldValue, Item, ListName, Option, Sheet } from './types'
import { ErrorMessage, Form } from './ui'

/** What the open form is for. */
export type FormTarget =
  | { type: 'item'; list: ListName; id: string }
  | { type: 'new'; list: ListName; container: boolean }
  | { type: 'technique' }
  | { type: 'details'; list: ListName; id: string }
  | { type: 'library'; list: ListName }
  | { type: 'template' }
  | { type: 'calculators' }
  | { type: 'export' }
  | { type: 'profile' }
  | { type: 'loot' }
  | { type: 'transfer'; list: 'carried' | 'other'; id: string }
  | { type: 'points' }

export function EditDialog(props: { target: FormTarget; sheet: Sheet; editor: Editor; onClose: () => void }) {
  const { target, sheet, editor, onClose } = props
  // Others may change the character while the form is open. It then only sends what was changed in it.
  const [initial] = useState(sheet)
  switch (target.type) {
    case 'profile': return <ProfileForm sheet={initial} editor={editor} onClose={onClose} />
    case 'library': return <LibraryDialog list={target.list} sheet={sheet} editor={editor} onClose={onClose} />
    case 'template': return <TemplateDialog sheet={sheet} editor={editor} onClose={onClose} />
    case 'calculators': return <Calculators id={editor.id} onClose={onClose} />
    case 'export': return <ExportDialog id={editor.id} onClose={onClose} />
    case 'loot': return <ProfileForm sheet={initial} editor={editor} loot onClose={onClose} />
    case 'transfer': return <TransferDialog target={target} sheet={sheet} editor={editor} onClose={onClose} />
    case 'technique': return <TechniqueForm sheet={initial} editor={editor} onClose={onClose} />
    case 'details': return <DetailsDialog key={target.id} target={target} sheet={sheet} editor={editor} onClose={onClose} />
    case 'points': return <PointsForm editor={editor} onClose={onClose} />
    default: return <ItemForm target={target} sheet={initial} editor={editor} onClose={onClose} />
  }
}

export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleID = useId()
  useEffect(() => {
    const dialog = ref.current
    if (dialog && !dialog.open) dialog.showModal()
  }, [])
  return (
    <dialog ref={ref} aria-labelledby={titleID} onClose={onClose}>
      <h2 id={titleID}>{title}</h2>
      {children}
    </dialog>
  )
}

/**
 * Returns a function that makes a form's changes in order and throws if one fails. Submitting the same changes again
 * then repeats none that the server has made after all. If the form has been closed meanwhile, the sheet shows the
 * failure instead.
 */
export function useApply(editor: Editor): (edits: Edit[]) => Promise<void> {
  const sent = useRef(new Map<string, { content: string; key: string }>())
  const closed = useRef(false)
  useEffect(() => {
    closed.current = false
    return () => {
      closed.current = true
    }
  }, [])
  return async (edits) => {
    const keyed = edits.map((edit) => {
      const content = JSON.stringify(edit)
      const before = sent.current.get(edit.op)
      const key = before?.content === content ? before.key : newKey()
      sent.current.set(edit.op, { content, key })
      return { edit, key }
    })
    for (const [index, { edit, key }] of keyed.entries()) {
      try {
        await editor.apply(edit, key)
      } catch (reason) {
        const error = toApiError(reason)
        if (closed.current) editor.report(keyed.slice(index).map((one) => ({ ...one, error })))
        throw error
      }
    }
  }
}

function ItemForm(props: {
  target: Extract<FormTarget, { type: 'item' | 'new' }>
  sheet: Sheet
  editor: Editor
  onClose: () => void
}) {
  const { target, sheet, editor, onClose } = props
  const { list } = target
  const rows: Item[] = sheet[list]
  const item = target.type === 'item' ? rows.find((row) => row.id === target.id) : undefined
  const container = item ? item.container : target.type === 'new' && target.container
  const [before] = useState(() => item?.fields ?? newItemFields(list, container, sheet))
  const [values, setValues] = useState(before)
  // Loot has just one list of equipment.
  const [options] = useState(() => places(sheet, list, item?.id).filter((one) => !editor.isLoot || one.list === list))
  const [initialPlace] = useState(() => {
    const parent = item ? parentOf(rows, item.id) : ''
    return Math.max(0, options.findIndex((one) => one.list === list && one.parent === parent))
  })
  const [place, setPlace] = useState(initialPlace)
  const apply = useApply(editor)
  const { open } = useEditing()
  const next = useRef<'details' | 'transfer'>(undefined)

  /** Opens another form for the item, once what was changed in this one is saved. */
  const goTo = (type: 'details' | 'transfer') => (event: MouseEvent<HTMLButtonElement>) => {
    next.current = type
    event.currentTarget.form?.requestSubmit()
  }

  async function submit() {
    const { list: to, parent } = options[place]
    const then = next.current
    next.current = undefined
    if (!item) {
      const fields = changedFields({}, values)
      if (to !== 'carried') delete fields.equipped
      if (fields.uses === '') fields.uses = fields.maxUses // Nobody wants a new item to be used up
      await apply([{ op: 'add', list: to, parent, container, fields }])
    } else {
      const fields = changedFields(before, values)
      const edits: Edit[] = []
      if (Object.keys(fields).length) edits.push({ op: 'edit', list, id: item.id, fields })
      if (place !== initialPlace) edits.push({ op: 'move', list, id: item.id, to, parent })
      await apply(edits)
    }
    if (!item || !then) onClose()
    else if (then === 'details') open({ type: then, list: to, id: item.id })
    else open({ type: then, list: to as 'carried' | 'other', id: item.id })
  }

  return (
    <Dialog title={item ? (list === 'notes' ? t.edit : item.name) : container ? groupLabel(list) : t.addItem[list]} onClose={onClose}>
      <Form submit={submit} label={item ? t.save : t.create} onCancel={onClose}>
        <Fields specs={fieldSpecs[list]} values={values} onChange={setValues} sheet={sheet} />
        {options.length > 1 && (
          <label className="field">
            <span>{t.place}</span>
            <select value={place} onChange={(event) => setPlace(Number(event.target.value))}>
              {options.map((one, index) => <option key={`${one.list} ${one.parent}`} value={index}>{one.label}</option>)}
            </select>
          </label>
        )}
        {item && hasDetails(list, item) && (
          <p>
            <button type="button" onClick={goTo('details')}>
              {list === 'skills' ? t.details.skillTitle : list === 'spells' ? t.details.spellTitle : t.details.title}
            </button>
          </p>
        )}
        {item && (list === 'carried' || list === 'other') && (
          <p><button type="button" onClick={goTo('transfer')}>{t.loot.transfer}</button></p>
        )}
        {item && (
          <button
            type="button"
            className="danger"
            onClick={() => {
              editor.send({ op: 'delete', list, id: item.id })
              onClose()
            }}
          >
            {t.remove}
          </button>
        )}
      </Form>
    </Dialog>
  )
}

/** Groups have none, other than those of traits. */
function hasDetails(list: ListName, item: Item): boolean {
  if (list === 'carried' || list === 'other') return item.fields?.quantity !== undefined
  return list === 'traits' || (list !== 'notes' && !item.container)
}

export function groupLabel(list: ListName): string {
  return list === 'carried' || list === 'other' ? t.addContainer : t.addGroup
}

/** Loot is kept as a character, and has its location and session where a character has a title and an organization. */
const lootLabels: Record<string, string> = { name: t.name, title: t.loot.location, organization: t.loot.session }
const lootSpecs = profileSpecs.filter(({ name }) => name in lootLabels)

function ProfileForm({ sheet, editor, loot, onClose }: { sheet: Sheet; editor: Editor; loot?: boolean; onClose: () => void }) {
  const [before] = useState(() => Object.fromEntries(
    profileSpecs.map(({ name }) => [name, String(sheet.profile[name as keyof Sheet['profile']] ?? '')]),
  ) as Record<string, FieldValue>)
  const [values, setValues] = useState(before)
  const apply = useApply(editor)
  async function submit() {
    const fields = changedFields(before, values)
    if (Object.keys(fields).length) await apply([{ op: 'profile', fields }])
    onClose()
  }
  return (
    <Dialog title={loot ? t.loot.details : t.editProfile} onClose={onClose}>
      <Form submit={submit} label={t.save} onCancel={onClose}>
        <Fields
          specs={loot ? lootSpecs : profileSpecs}
          values={values}
          onChange={setValues}
          sheet={sheet}
          labels={loot ? lootLabels : { name: t.name }}
        />
        {!loot && <Portrait editor={editor} />}
      </Form>
    </Dialog>
  )
}

/** The longer side of a portrait, which is part of the character file. */
const portraitSize = 512

async function readPortrait(file: File): Promise<string> {
  const image = await createImageBitmap(file).catch(() => {
    throw new ApiError('bad_image')
  })
  const scale = Math.min(1, portraitSize / Math.max(image.width, image.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(image.width * scale))
  canvas.height = Math.max(1, Math.round(image.height * scale))
  const context = canvas.getContext('2d')
  if (!context) throw new ApiError('bad_image')
  context.fillStyle = '#fff' // JPEG has no transparency
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.drawImage(image, 0, 0, canvas.width, canvas.height)
  return canvas.toDataURL('image/jpeg', 0.85).replace(/^.*,/, '')
}

/** Changes the portrait right away, apart from the form it is in. */
function Portrait({ editor }: { editor: Editor }) {
  const input = useRef<HTMLInputElement>(null)
  const [error, setError] = useState('')
  const { opened } = useSyncExternalStore(editor.subscribe, editor.getState)
  const portrait = opened?.sheet.profile.portrait
  async function change(read: () => Promise<string>) {
    setError('')
    try {
      await editor.apply({ op: 'portrait', value: await read() }, newKey())
    } catch (reason) {
      setError(errorCode(reason))
    }
  }
  return (
    <div className="choose-portrait">
      {portrait && <img src={portrait} alt="" className="portrait" />}
      <button type="button" onClick={() => input.current?.click()}>{t.portrait.change}</button>
      {portrait && <button type="button" onClick={() => void change(async () => '')}>{t.portrait.remove}</button>}
      <input
        ref={input}
        type="file"
        accept="image/*"
        hidden
        onChange={(event) => {
          const file = event.target.files?.[0]
          event.target.value = ''
          if (file) void change(() => readPortrait(file))
        }}
      />
      <ErrorMessage code={error} />
    </div>
  )
}

function PointsForm({ editor, onClose }: { editor: Editor; onClose: () => void }) {
  const [value, setValue] = useState('')
  const [reason, setReason] = useState('')
  const apply = useApply(editor)
  return (
    <Dialog title={t.addPoints} onClose={onClose}>
      <Form
        submit={async () => {
          await apply([{ op: 'points', value, reason }])
          onClose()
        }}
        label={t.save}
        onCancel={onClose}
      >
        <label className="field">
          <span>{t.pointsAmount}</span>
          <input required value={value} onChange={(event) => setValue(event.target.value)} />
        </label>
        <label className="field">
          <span>{t.reason}</span>
          <input value={reason} onChange={(event) => setReason(event.target.value)} />
        </label>
      </Form>
    </Dialog>
  )
}

export function Fields(props: {
  specs: FieldSpec[]
  values: Record<string, FieldValue>
  onChange: (values: Record<string, FieldValue>) => void
  sheet: Sheet
  labels?: Record<string, string>
}) {
  const { specs, values, onChange, sheet, labels } = props
  return (
    <div className="fields">
      {specs.filter(({ name }) => name in values && isRelevant(name, values)).map((spec) => (
        <FieldInput
          key={spec.name}
          spec={spec}
          label={labels?.[spec.name] ?? t.fields[spec.name]}
          value={values[spec.name]}
          onChange={(value) => onChange({ ...values, [spec.name]: value })}
          sheet={sheet}
        />
      ))}
    </div>
  )
}

function isRelevant(name: string, values: Record<string, FieldValue>): boolean {
  if (name === 'levels' || name === 'pointsPerLevel') return values.canLevel === true
  if (name === 'modifiers') return (values.modifiers as Option[]).length > 0
  return true
}

function FieldInput(props: {
  spec: FieldSpec
  label: string
  value: FieldValue
  onChange: (value: FieldValue) => void
  sheet: Sheet
}) {
  const { spec, label, value, onChange, sheet } = props
  switch (spec.kind) {
    case 'flag':
      return (
        <label className="check">
          <input type="checkbox" checked={value as boolean} onChange={(event) => onChange(event.target.checked)} />
          {label}
        </label>
      )
    case 'modifiers':
      return (
        <fieldset className="wide">
          <legend>{label}</legend>
          {(value as Option[]).map((one) => (one.container
            ? <p key={one.id} style={{ paddingInlineStart: `${one.depth * 1.1}rem` }}>{one.name}{one.choice && ` – ${t.choices[one.choice]}`}</p>
            : (
              <label key={one.id} className="check" style={{ paddingInlineStart: `${one.depth * 1.1}rem` }}>
                <input
                  type="checkbox"
                  checked={one.enabled}
                  onChange={(event) => onChange(toggleOption(value as Option[], one.id, event.target.checked))}
                />
                {one.name}
              </label>
            )))}
        </fieldset>
      )
    case 'attribute':
      return (
        <Choice
          label={label}
          value={value as string}
          onChange={onChange}
          choices={sheet.skillAttributes.map(({ id, name }) => [id, name])}
          unknown={t.unknownAttribute(value as string)}
        />
      )
    case 'difficulty':
      return <Choice label={label} value={value as string} onChange={onChange} choices={Object.entries(t.difficulties)} />
    case 'selfControl':
      return <Roll label={label} value={value as number} onChange={onChange} names={t.selfControls} rolls={[6, 7, 8, 9, 10, 11, 12, 13, 14, 15]} />
    case 'frequency':
      return <Roll label={label} value={value as number} onChange={onChange} names={t.frequencies} rolls={[6, 9, 12, 15]} />
    case 'long':
      return (
        <label className="field wide">
          <span>{label}</span>
          <textarea rows={4} value={value as string} onChange={(event) => onChange(event.target.value)} />
        </label>
      )
    default:
      return (
        <label className={spec.name === 'name' ? 'field wide' : 'field'}>
          <span>{label}</span>
          <input
            required={spec.name === 'name'}
            // Not type="number", which would refuse the decimal comma or the decimal point, depending on the browser.
            inputMode={spec.kind === 'number' ? 'decimal' : undefined}
            autoComplete="off"
            value={value as string}
            onChange={(event) => onChange(event.target.value)}
          />
        </label>
      )
  }
}

export function Choice(props: {
  label: string
  value: string
  onChange: (value: string) => void
  choices: [value: string, label: string][]
  unknown?: string
}) {
  const known = props.choices.some(([value]) => value === props.value)
  return (
    <label className="field">
      <span>{props.label}</span>
      <select value={props.value} onChange={(event) => props.onChange(event.target.value)}>
        {!known && <option value={props.value}>{props.unknown ?? props.value}</option>}
        {props.choices.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </select>
    </label>
  )
}

function Roll(props: {
  label: string
  value: number
  onChange: (value: number) => void
  names: Record<number, string>
  rolls: number[]
}) {
  const values = [...Object.keys(props.names).map(Number), ...props.rolls].sort((a, b) => a - b)
  return (
    <Choice
      label={props.label}
      value={String(props.value)}
      onChange={(value) => props.onChange(Number(value))}
      choices={values.map((n) => [String(n), props.names[n] ?? t.rollUnder(n)])}
    />
  )
}
