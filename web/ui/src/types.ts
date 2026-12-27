// These mirror the JSON of web/sheet, web/store/store.go and web/library/library.go.

export interface User {
  id: number
  name: string
  role: 'gm' | 'player'
}

export interface Session {
  user: User | null
  needsSetup: boolean
}

export interface Character {
  id: number
  ownerId: number
  ownerName: string
  name: string
  points: string
  updatedAt: string
  version: number
  kind: 'character' | 'loot'
  /** Whether all players can see it, which is only for loot. */
  shared: boolean
  canUndo: boolean
  canRedo: boolean
}

export interface Opened {
  character: Character
  sheet: Sheet
}

export interface Profile {
  name: string
  player: string
  title: string
  organization: string
  religion: string
  techLevel: string
  sizeModifier: number
  age: string
  birthday: string
  eyes: string
  hair: string
  skin: string
  handedness: string
  gender: string
  height: string
  weight: string
  portrait?: string
}

export interface Points {
  total: string
  unspent: string
  ancestry: string
  attributes: string
  advantages: string
  disadvantages: string
  quirks: string
  skills: string
  spells: string
}

export interface Attribute {
  id: string
  name: string
  fullName: string
  current: string
  maximum: string
  points: string
  state?: string
  stateTip?: string
  /** The maximum is only worked out from other attributes. */
  fixed: boolean
  /** A pool that counts up from its maximum, rather than down. */
  increasing: boolean
}

export interface Lift {
  basic: string
  oneHanded: string
  twoHanded: string
  shove: string
  runningShove: string
  carryOnBack: string
  shiftSlightly: string
}

export interface Encumbrance {
  level: number
  maxLoad: string
  move: number
  dodge: number
  current: boolean
}

export interface HitLocation {
  roll: string
  where: string
  penalty: number
  dr: string
  notes: string
  depth: number
}

export interface Modifier {
  total: string
  situation: string
  group: string
  sources: string[]
}

export interface Weapon {
  name: string
  notes: string
  usage: string
  level: string
  damage: string
  strength: string
}

export interface Melee extends Weapon {
  parry: string
  block: string
  reach: string
}

export interface Ranged extends Weapon {
  accuracy: string
  range: string
  rateOfFire: string
  shots: string
  bulk: string
  recoil: string
}

/** A modifier of a trait or a piece of equipment. */
export interface Option {
  id: string
  name: string
  depth: number
  container: boolean
  enabled: boolean
  /** Set for a container only one of whose options can be enabled. A mandatory one always keeps one, once picked. */
  choice: '' | 'mandatory' | 'optional'
}

export type FieldValue = string | number | boolean | Option[]

export interface Item {
  id: string
  depth: number
  container: boolean
  name: string
  modifiers: string
  notes: string
  problem: string
  pageRef: string
  tags: string[]
  /** What can be edited, or missing if another item put this one on the sheet. */
  fields?: Record<string, FieldValue>
}

export interface Trait extends Item {
  userNotes: string
  points: string
  disabled: boolean
}

export interface Skill extends Item {
  level: string
  relativeLevel: string
  difficulty: string
  points: string
}

export interface Spell extends Skill {
  class: string
  colleges: string[]
  cost: string
  maintain: string
  castingTime: string
  duration: string
  resist: string
}

export interface Equipment extends Item {
  quantity: string
  equipped: boolean
  uses: number
  maxUses: number
  techLevel: string
  legalityClass: string
  cost: string
  extendedCost: string
  weight: string
  extendedWeight: string
}

export interface Sheet {
  profile: Profile
  points: Points
  primary: Attribute[]
  secondary: Attribute[]
  pools: Attribute[]
  thrust: string
  swing: string
  lift: Lift
  encumbrance: Encumbrance[]
  body: { name: string; locations: HitLocation[] }
  reactions: Modifier[]
  conditionalModifiers: Modifier[]
  melee: Melee[]
  ranged: Ranged[]
  traits: Trait[]
  skills: Skill[]
  spells: Spell[]
  carried: Equipment[]
  other: Equipment[]
  carriedWeight: string
  carriedValue: string
  otherValue: string
  notes: Item[]
  pointsRecord: { when: string; points: string; reason: string }[]
  skillAttributes: { id: string; name: string }[]
}

export type ListName = 'traits' | 'skills' | 'spells' | 'carried' | 'other' | 'notes'

export type FieldChanges = Record<string, unknown>

/** A single change to a character. Mirrors the edit in web/sheet/edit.go. */
export type Edit =
  | { op: 'pool'; id: string; delta: number }
  | { op: 'pool' | 'attribute'; id: string; value: string }
  | { op: 'profile'; fields: FieldChanges }
  | { op: 'points'; value: string; reason: string }
  | { op: 'edit'; list: ListName; id: string; fields: FieldChanges }
  | { op: 'adjust'; list: ListName; id: string; field: string; delta: number }
  | { op: 'add'; list: ListName; parent: string; container: boolean; technique?: boolean; fields: FieldChanges }
  | { op: 'portrait'; value: string }
  | { op: 'delete'; list: ListName; id: string }
  | { op: 'shift'; list: ListName; id: string; delta: number }
  | { op: 'move'; list: ListName; id: string; to: ListName; parent: string }
  | TemplateEdit
  | { op: 'take'; list: ListName; parent: string; file: string; id: string; answers: Answers }

export interface TemplateEdit {
  op: 'template'
  file: string
  /** The IDs of what was picked from the template's choices. */
  picks: string[]
  /** The IDs of what to leave out, of what the template would bring otherwise. */
  skips: string[]
  answers: Answers
  /** Whether to apply it even if its choices are not made as they ask to be. */
  force: boolean
  replaceAncestry: boolean
}

/** What was decided about each part of a library item, by the part's ID. */
export type Answers = Record<string, { fields: FieldChanges; names: Record<string, string> }>

export interface LibraryStatus {
  updated?: string
  busy: '' | 'downloading' | 'reading'
  problem: string
  books: string[]
  items: number
  progress: number
  /** Whether it is one the server downloads. */
  updatable: boolean
}

export interface LibraryItem {
  id: string
  file: string
  list: ListName | 'templates' | 'traitModifiers' | 'equipmentModifiers'
  name: string
  group: string
  notes: string
  pageRef: string
  points: string
  pointsPerLevel: string
  difficulty: string
  colleges: string
  value: string
  weight: string
  techLevel: string
  tags: string[]
  container: boolean
}

/** The parts of an item that have forms of their own. Mirrors web/sheet/details.go. */
export interface Details {
  fields: Record<string, unknown>
  attributes: { id: string; name: string }[]
  locations: { id: string; name: string }[]
}

export interface Part {
  id: string
  name: string
  container: boolean
  fields: Record<string, FieldValue>
  questions: Question[]
}

/** What applying a template would do, given what has been decided so far. */
export interface Template {
  name: string
  notes: string
  points: string
  body: string
  /** The character's ancestries, if the template brings another. */
  ancestry: string
  sections: { list: ListName; rows: TemplateRow[] }[]
  unmet: number
  undecided: number
}

export interface TemplateRow {
  id: string
  name: string
  notes: string
  cost: string
  container: boolean
  /** Whether it is up to the user to pick it. */
  option: boolean
  picked: boolean
  skipped: boolean
  /** Whether one of its modifiers has to be picked. */
  undecided: boolean
  choice?: { kind: 'count' | 'points' | 'value' | 'weight'; compare: string; target: string; total: string; met: boolean }
  part?: Part
  children?: TemplateRow[]
}

/** What a calculator came to, with the inputs it used. Mirrors web/sheet/calculate.go. */
export interface Calculation {
  inputs: { key: string; kind: 'number' | 'weight' | 'dice' | 'check' | 'choice'; value: string; options?: string[] }[]
  results: { key: string; value: string }[]
  notes: string[]
  hours?: { kind: string; condition: string; elapsed: string; total: string; fpChange: string; fpLeft: string }[]
}

export interface Question {
  key: string
  label: string
  tip: string
  value: string
  options: string[]
  freeForm: boolean
  required: boolean
}
