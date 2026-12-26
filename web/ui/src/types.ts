// These mirror the JSON of web/sheet/build.go and web/store/store.go.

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
}
