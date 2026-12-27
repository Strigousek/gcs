import { t } from './strings'
import type { FieldChanges, FieldValue, Item, ListName, Option, Sheet } from './types'

export type Kind = 'text' | 'long' | 'number' | 'flag' | 'attribute' | 'difficulty' | 'selfControl' | 'frequency' | 'modifiers'

export interface FieldSpec {
  name: string
  kind: Kind
  /** Whether a group has it as well. */
  group?: boolean
}

const text = (name: string, group = false): FieldSpec => ({ name, kind: 'text', group })
const long = (name: string, group = false): FieldSpec => ({ name, kind: 'long', group })
const number = (name: string): FieldSpec => ({ name, kind: 'number' })
const flag = (name: string, group = false): FieldSpec => ({ name, kind: 'flag', group })
const special = (kind: Kind, group = false): FieldSpec => ({ name: kind, kind, group })

const reference = [text('tags', true), text('pageRef', true)]

const equipment = [
  text('name', true), number('quantity'), text('weight'), text('value'), number('uses'), number('maxUses'),
  special('modifiers', true), long('notes', true), number('level'), number('ratedST'), text('techLevel'),
  text('legalityClass'), flag('switchedOn'), ...reference,
]

/** The fields of each list's items, in the order the form shows them. */
export const fieldSpecs: Record<ListName, FieldSpec[]> = {
  traits: [
    text('name', true), number('basePoints'), flag('canLevel'), number('levels'), number('pointsPerLevel'),
    special('modifiers', true), special('selfControl', true), special('frequency', true), long('notes', true),
    long('userNotes', true), flag('disabled', true), flag('switchedOn'), flag('roundDown'), ...reference,
  ],
  skills: [
    text('name', true), text('specialization'), text('optionalSpecialization'), special('attribute'),
    special('difficulty'), number('points'), text('techLevel'), long('notes', true), flag('switchedOn'), ...reference,
  ],
  spells: [
    text('name', true), special('attribute'), special('difficulty'), number('points'), text('colleges'),
    text('class'), text('cost'), text('maintain'), text('castingTime'), text('duration'), text('resist'),
    text('powerSource'), number('prereqCount'), text('techLevel'), long('notes', true), ...reference,
  ],
  carried: [equipment[0], flag('equipped', true), ...equipment.slice(1)],
  other: equipment,
  notes: [long('text', true), ...reference],
}

export const profileSpecs: FieldSpec[] = [
  'name', 'player', 'title', 'organization', 'religion', 'techLevel', 'gender', 'age', 'birthday', 'height', 'weight',
  'sizeModifier', 'eyes', 'hair', 'skin', 'handedness',
].map((name) => text(name))

/** What the server gives a new item, which the form for one starts with. */
export function newItemFields(list: ListName, container: boolean, sheet: Sheet): Record<string, FieldValue> {
  const fields: Record<string, FieldValue> = {}
  for (const { name, kind, group } of fieldSpecs[list]) {
    if (kind === 'modifiers' || name === 'switchedOn' || (container && !group && list !== 'carried' && list !== 'other')) continue
    fields[name] = kind === 'flag' ? false : kind === 'selfControl' || kind === 'frequency' ? 0 : ''
  }
  const defaults: Record<string, FieldValue> = {
    points: '1',
    quantity: '1',
    equipped: true,
    attribute: list === 'spells' ? 'iq' : 'dx',
    difficulty: list === 'spells' ? 'h' : 'a',
  }
  for (const name of Object.keys(defaults)) if (name in fields) fields[name] = defaults[name]
  if ('attribute' in fields && !sheet.skillAttributes.some((one) => one.id === fields.attribute)) {
    fields.attribute = sheet.skillAttributes[0]?.id ?? ''
  }
  return fields
}

/** Returns the fields whose value differs, in the form an edit takes them. */
export function changedFields(before: Record<string, FieldValue>, after: Record<string, FieldValue>): FieldChanges {
  const changes: FieldChanges = {}
  for (const [name, value] of Object.entries(after)) {
    if (!Array.isArray(value)) {
      if (value !== before[name]) changes[name] = value
      continue
    }
    const old = new Map((before[name] as Option[]).map((one) => [one.id, one.enabled]))
    const switched = value.filter((one) => one.enabled !== old.get(one.id))
    if (switched.length) changes[name] = Object.fromEntries(switched.map((one) => [one.id, one.enabled]))
  }
  return changes
}

/** Enables or disables an option, following the rules of the choice it belongs to. */
export function toggleOption(options: Option[], id: string, enabled: boolean): Option[] {
  const choiceOf = (index: number): Option | undefined => {
    let { depth } = options[index]
    for (let i = index - 1; i >= 0 && depth > 0; i--) {
      if (options[i].depth >= depth) continue
      depth = options[i].depth
      if (options[i].choice) return options[i]
    }
    return undefined
  }
  const choice = choiceOf(options.findIndex((one) => one.id === id))
  if (!enabled && choice?.choice === 'mandatory') return options
  return options.map((one, index) => {
    if (one.id === id) return { ...one, enabled }
    return enabled && choice && !one.container && choiceOf(index) === choice ? { ...one, enabled: false } : one
  })
}

export interface Place {
  list: ListName
  /** The container's ID, or empty for none. */
  parent: string
  label: string
}

/** Returns the ID of the container that holds the row, or an empty string. */
export function parentOf(rows: Item[], id: string): string {
  const index = rows.findIndex((row) => row.id === id)
  for (let i = index - 1; i >= 0; i--) if (rows[i].depth < rows[index].depth) return rows[i].id
  return ''
}

/** Returns everywhere the item, or a new one if there is none, can be put. */
export function places(sheet: Sheet, list: ListName, id?: string): Place[] {
  const lists: ListName[] = list === 'carried' || list === 'other' ? ['carried', 'other'] : [list]
  return lists.flatMap((name) => {
    const prefix = lists.length > 1 ? `${t[name as 'carried' | 'other']} – ` : ''
    const result: Place[] = [{ list: name, parent: '', label: prefix + t.topLevel.toLowerCase() }]
    let inside = Infinity // The depth of the item itself, while among what it holds
    for (const row of sheet[name] as Item[]) {
      if (row.depth <= inside) inside = Infinity
      if (row.id === id) inside = row.depth
      if (row.container && row.fields && inside === Infinity) {
        result.push({ list: name, parent: row.id, label: `${prefix}${'· '.repeat(row.depth)}${row.name}` })
      }
    }
    if (!prefix) result[0].label = t.topLevel
    return result
  })
}
