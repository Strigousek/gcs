import { useState } from 'react'
import { api, newKey } from './api'
import { useEditing } from './controls'
import type { Editor } from './editor'
import { Dialog } from './ItemForm'
import { t } from './strings'
import type { Sheet } from './types'
import { Field, Form, LoadState, useLoad } from './ui'

const targets = async () => (await Promise.all([api.characters(), api.loot()])).flat()

/** Moves equipment to another character or loot. */
export function TransferDialog(props: {
  target: { list: 'carried' | 'other'; id: string }
  sheet: Sheet
  editor: Editor
  onClose: () => void
}) {
  const { target: { list, id }, sheet, editor, onClose } = props
  const { data, error, reload } = useLoad(targets)
  const [item] = useState(() => sheet[list].find((row) => row.id === id))
  const [quantity, setQuantity] = useState(item?.quantity ?? '')
  const [chosen, setChosen] = useState('')
  const [key] = useState(newKey)
  const others = data?.filter((one) => one.id !== editor.id)
  const to = chosen || String(others?.[0]?.id ?? '')
  const { readOnly } = useEditing()
  const label = readOnly ? t.loot.take : t.loot.transfer
  return (
    <Dialog title={`${label}: ${item?.name ?? ''}`} onClose={onClose}>
      {!others ? <LoadState error={error} reload={reload} /> : !others.length ? <p>{t.loot.noTarget}</p> : (
        <Form
          submit={async () => {
            await api.transfer(key, editor.id, Number(to), list, id, item?.container ? '' : quantity)
            await editor.load()
            onClose()
          }}
          label={label}
          onCancel={onClose}
        >
          <label className="field">
            <span>{t.loot.to}</span>
            <select value={to} onChange={(event) => setChosen(event.target.value)}>
              {others.map((one) => (
                <option key={one.id} value={one.id}>
                  {one.name || t.unnamed}{one.kind === 'loot' ? ` (${t.loot.title.toLowerCase()})` : ''}
                </option>
              ))}
            </select>
          </label>
          {item?.container ? <p>{t.loot.all}</p> : <Field label={t.fields.quantity} value={quantity} onChange={setQuantity} />}
          <p className="muted">{t.loot.undoHint}</p>
        </Form>
      )}
    </Dialog>
  )
}
