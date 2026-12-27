import { createContext, type ReactNode, useContext, useState } from 'react'
import type { Editor } from './editor'
import type { FormTarget } from './ItemForm'
import { t } from './strings'
import type { Attribute, Edit, Item, ListName } from './types'

/** What the parts of a sheet need to change it. */
export interface Editing {
  editor: Editor
  /** Whether everything can be edited, rather than only what changes during play. */
  full: boolean
  /** Whether nothing can be changed. */
  readOnly: boolean
  open: (target: FormTarget) => void
}

export const EditingContext = createContext<Editing | null>(null)

export function useEditing(): Editing {
  const editing = useContext(EditingContext)
  if (!editing) throw new Error('no EditingContext')
  return editing
}

/** A number between the buttons that change it by one. */
export function Stepper(props: {
  label: string
  edit: Edit & { op: 'pool' | 'adjust'; delta: number }
  value: number
  minimum?: number
  maximum?: number
  children?: ReactNode
}) {
  const { editor } = useEditing()
  const { label, edit, minimum = -Infinity, maximum = Infinity } = props
  const value = editor.expected(edit, props.value)
  return (
    <span className="stepper">
      <button
        type="button"
        aria-label={`${t.less}: ${label}`}
        disabled={value <= minimum}
        onClick={() => editor.send({ ...edit, delta: -1 })}
      >
        −
      </button>
      {props.children ?? <b>{value}</b>}
      <button
        type="button"
        aria-label={`${t.more}: ${label}`}
        disabled={value >= maximum}
        onClick={() => editor.send({ ...edit, delta: 1 })}
      >
        +
      </button>
    </span>
  )
}

/** A field that saves what is typed into it on Enter or when it is left, and drops it on Escape. */
export function QuickField({ label, value, onSave }: { label: string; value: string; onSave: (value: string) => void }) {
  const [draft, setDraft] = useState<string>()
  return (
    <input
      className="quick"
      aria-label={label}
      autoComplete="off"
      value={draft ?? value}
      onFocus={(event) => event.target.select()}
      onChange={(event) => setDraft(event.target.value)}
      onBlur={() => {
        if (draft !== undefined && draft.trim() !== '' && draft.trim() !== value) onSave(draft.trim())
        setDraft(undefined)
      }}
      onKeyDown={(event) => {
        if (event.key === 'Enter') event.currentTarget.blur()
        if (event.key === 'Escape') setDraft(undefined)
      }}
    />
  )
}

export function Pool({ pool }: { pool: Attribute }) {
  const { editor, full } = useEditing()
  const name = pool.fullName || pool.name
  const edit = { op: 'pool', id: pool.id, delta: 0 } as const
  const current = String(editor.expected(edit, Number(pool.current)))
  return (
    <div className="pool" title={pool.stateTip}>
      <span className="name">{name}</span>
      <Stepper
        label={name}
        edit={edit}
        value={Number(pool.current)}
        minimum={pool.increasing ? Number(pool.maximum) : undefined}
        maximum={pool.increasing ? undefined : Number(pool.maximum)}
      >
        <QuickField
          label={`${t.currentValue}: ${name}`}
          value={current}
          onSave={(value) => editor.send({ op: 'pool', id: pool.id, value })}
        />
      </Stepper>
      <span>
        {t.outOf}{' '}
        {full && !pool.fixed ? (
          <QuickField
            label={`${t.maximumValue}: ${name}`}
            value={pool.maximum}
            onSave={(value) => editor.send({ op: 'attribute', id: pool.id, value })}
          />
        ) : pool.maximum}
      </span>
      {pool.state && <em>{pool.state}</em>}
    </div>
  )
}

/** The name of an item, which opens its form while everything can be edited. */
export function ItemName({ list, row }: { list: ListName; row: Item }) {
  const { editor, full, open } = useEditing()
  if (!full || !row.fields) return <span className="name">{row.name}</span>
  return (
    <span className="edit-name">
      <button type="button" className="name link" onClick={() => open({ type: 'item', list, id: row.id })}>
        {row.name || t.unnamed}
      </button>
      <button
        type="button"
        className="shift"
        aria-label={`${t.moveUp}: ${row.name}`}
        onClick={() => editor.send({ op: 'shift', list, id: row.id, delta: -1 })}
      >
        ↑
      </button>
      <button
        type="button"
        className="shift"
        aria-label={`${t.moveDown}: ${row.name}`}
        onClick={() => editor.send({ op: 'shift', list, id: row.id, delta: 1 })}
      >
        ↓
      </button>
    </span>
  )
}

export function AddButtons({ list, groupLabel }: { list: ListName; groupLabel: string }) {
  const { full, open } = useEditing()
  if (!full) return null
  return (
    <div className="actions add">
      <button type="button" onClick={() => open({ type: 'library', list })}>{t.library.add[list]}</button>
      <button type="button" onClick={() => open({ type: 'new', list, container: false })}>{t.addItem[list]}</button>
      <button type="button" onClick={() => open({ type: 'new', list, container: true })}>{groupLabel}</button>
      {list === 'skills' && <button type="button" onClick={() => open({ type: 'technique' })}>{t.details.addTechnique}</button>}
    </div>
  )
}
