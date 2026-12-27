import { t } from './strings'

/** A part of an item in the JSON form character files have it in. What the forms don't know stays as it is. */
export type Json = Record<string, unknown>

export type DetailKind =
  | 'text' | 'long' | 'number' | 'flag' | 'attribute' | 'choice' | 'locations' | 'tags'
  | 'textMatch' | 'numberMatch' | 'weightMatch' | 'object' | 'features' | 'weapons' | 'defaults'

export interface DetailSpec {
  key: string
  kind: DetailKind
  label: string
  /** For a choice, by the values. */
  choices?: Record<string, string>
  /** For an object. */
  specs?: DetailSpec[]
  /** Whether it applies. */
  when?: (value: Json) => boolean
}

const d = t.details
const spec = (key: string, kind: DetailKind, label = d.fields[key], more: Partial<DetailSpec> = {}): DetailSpec => ({ key, kind, label, ...more })
const choice = (key: string, choices: Record<string, string>, label = d.fields[key], more: Partial<DetailSpec> = {}) => (
  spec(key, 'choice', label, { choices, ...more }))

const switchable = spec('switchable', 'flag')
const amount = [spec('amount', 'number'), spec('per_level', 'flag')]
const names = [spec('name', 'textMatch'), spec('tags', 'textMatch')]
const skillNames = [
  spec('name', 'textMatch'), spec('specialization', 'textMatch'), spec('optional_specialization', 'textMatch'), spec('tags', 'textMatch'),
]
const unlessThis = (specs: DetailSpec[], mine: string) => (
  specs.map((one) => ({ ...one, when: (value: Json) => value.selection_type !== mine })))

const spellBonus = [
  choice('match', d.spellMatches),
  spec('name', 'textMatch', d.fields.name, { when: (value) => value.match !== 'all_colleges' }), spec('tags', 'textMatch'),
  ...amount,
]
const situation = [spec('situation', 'text'), spec('group', 'text'), ...amount]
const weaponSelection = [
  choice('selection_type', d.weaponSelections),
  ...unlessThis([spec('name', 'textMatch'), spec('specialization', 'textMatch'), spec('tags', 'textMatch')], 'this_weapon'),
  spec('level', 'numberMatch', d.fields.relativeLevel, { when: (value) => value.selection_type === 'weapons_with_required_skill' }),
  spec('usage', 'textMatch'), spec('damage_type', 'textMatch'),
]
const maximumBonus = (own: string, choices: Record<string, string>) => [
  choice('selection_type', choices), ...unlessThis(names, own), spec('amount', 'text', d.fields.adjustment), spec('per_level', 'flag'),
]

const featureSpecs: Record<string, DetailSpec[]> = {
  attribute_bonus: [
    spec('attribute', 'attribute'), choice('limitation', d.limitations, d.fields.limitation, { when: (value) => value.attribute === 'st' }),
    ...amount, spec('multiply', 'flag'),
  ],
  dr_bonus: [spec('locations', 'locations'), spec('specialization', 'text', d.fields.drAgainst), ...amount],
  skill_bonus: [
    choice('selection_type', d.skillSelections), ...unlessThis(skillNames, 'this_weapon'), ...amount,
  ],
  skill_point_bonus: [...skillNames, ...amount],
  spell_bonus: spellBonus,
  spell_point_bonus: spellBonus,
  trait_bonus: [...names, ...amount],
  conditional_modifier: situation,
  reaction_bonus: situation,
  weapon_switch: [...weaponSelection, choice('switch_type', d.switches), spec('switch_type_value', 'flag')],
  weapon_bonus: [
    ...weaponSelection, spec('amount', 'number'), spec('dice', 'text'), spec('leveled', 'flag', d.fields.per_level), spec('per_die', 'flag'),
    spec('percent', 'flag'),
  ],
  cost_reduction: [spec('attribute', 'attribute'), spec('percentage', 'number')],
  contained_weight_reduction: [spec('reduction', 'text')],
  equipment_max_uses_bonus: maximumBonus('this_equipment', d.equipmentSelections),
  trait_max_level_bonus: maximumBonus('this_trait', d.traitSelections),
  title_note: [spec('text', 'text'), spec('before_built_in', 'flag')],
  selector_override: [
    choice('field', d.selectors), spec('value', 'text'), ...weaponSelection, spec('priority', 'number'),
  ],
}

/** The bonuses whose fields are those of the others for weapons. */
const otherWeaponBonus = [
  ...weaponSelection, spec('amount', 'number'), spec('leveled', 'flag', d.fields.per_level), spec('percent', 'flag'),
]

/** Returns the fields of a feature, or nothing for one that can only be removed. */
export function specsOfFeature({ type }: Json): DetailSpec[] {
  const kind = String(type)
  if (kind.startsWith('grant_')) return [spec('amount', 'number')]
  const specs = featureSpecs[kind] ?? (kind.startsWith('weapon_') && kind in d.features ? otherWeaponBonus : [])
  return kind === 'title_note' || !specs.length ? specs : [...specs, switchable]
}

export function newFeature(type: string): Json {
  const is = { compare: 'is' }
  const first = { type, amount: 1 }
  switch (type) {
    case 'attribute_bonus': return { ...first, attribute: 'st' }
    case 'dr_bonus': return { ...first, locations: ['torso'] }
    case 'skill_bonus': return { ...first, selection_type: 'skills_with_name', name: is }
    case 'spell_bonus': case 'spell_point_bonus': return { ...first, match: 'all_colleges' }
    case 'skill_point_bonus': case 'trait_bonus': return { ...first, name: is }
    case 'cost_reduction': return { type, attribute: 'st', percentage: 40 }
    case 'contained_weight_reduction': return { type, reduction: '0%' }
    case 'equipment_max_uses_bonus': return { type, selection_type: 'this_equipment', amount: '+1' }
    case 'trait_max_level_bonus': return { type, selection_type: 'this_trait', amount: '+1' }
    case 'title_note': return { type, text: '' }
    case 'selector_override':
      return { type, field: 'weapon_damage_type', value: '', selection_type: 'weapons_with_required_skill', name: is }
    case 'weapon_switch':
      return { ...first, selection_type: 'weapons_with_required_skill', name: is, switch_type: 'can_parry', switch_type_value: true }
    default: return type.startsWith('weapon_') ? { ...first, selection_type: 'weapons_with_required_skill', name: is } : first
  }
}

const has = choice('has', d.has)

/** The fields of each kind of prerequisite other than a list of them. */
export const prereqSpecs: Record<string, DetailSpec[]> = {
  trait_prereq: [has, spec('name', 'textMatch'), spec('level', 'numberMatch'), spec('notes', 'textMatch'), spec('tags', 'textMatch')],
  attribute_prereq: [
    has, spec('which', 'attribute', d.fields.attribute), spec('combined_with', 'attribute'), spec('qualifier', 'numberMatch', d.fields.value),
  ],
  skill_prereq: [has, spec('name', 'textMatch'), spec('specialization', 'textMatch'), spec('level', 'numberMatch'), spec('tags', 'textMatch')],
  spell_prereq: [
    has, spec('quantity', 'numberMatch'), choice('sub_type', d.spellKinds),
    spec('qualifier', 'textMatch', d.fields.what, { when: (value) => value.sub_type !== 'any' && value.sub_type !== 'college_count' }),
  ],
  contained_weight_prereq: [has, spec('qualifier', 'weightMatch', d.fields.weight)],
  contained_quantity_prereq: [has, spec('qualifier', 'numberMatch', d.fields.quantity)],
  equipped_equipment: [spec('not', 'flag'), ...names],
  carried_equipment: [spec('not', 'flag'), ...names],
  script_prereq: [spec('name', 'text'), spec('script', 'long')],
}

export function newPrereq(type: string): Json {
  const is = { compare: 'is' }
  const atLeast = (qualifier: unknown) => ({ compare: 'at_least', qualifier })
  switch (type) {
    case 'prereq_list': return { type, all: false, prereqs: [] }
    case 'attribute_prereq': return { type, has: true, which: 'st', qualifier: atLeast(10) }
    case 'spell_prereq': return { type, has: true, sub_type: 'name', qualifier: is, quantity: atLeast(1) }
    case 'contained_weight_prereq': return { type, has: true, qualifier: { compare: 'at_most', qualifier: '5 lb' } }
    case 'contained_quantity_prereq': return { type, has: true, qualifier: { compare: 'at_most', qualifier: 1 } }
    case 'equipped_equipment': case 'carried_equipment': return { type, name: is }
    case 'script_prereq': return { type, script: '' }
    default: return { type, has: true, name: is }
  }
}

const usesName = ({ type }: Json) => ['skill', 'spell', 'parry', 'block'].includes(String(type))

export const defaultSpecs = [
  spec('type', 'attribute', d.fields.from), spec('name', 'textMatch', d.fields.name, { when: usesName }),
  spec('specialization', 'textMatch', d.fields.specialization, { when: (value) => usesName(value) && value.type !== 'spell' }),
  spec('modifier', 'number'),
]

const damageSpecs = [
  choice('st', d.strengthDamage), spec('base', 'text'), spec('type', 'text', d.fields.damageType), spec('base_leveled', 'text'),
  spec('armor_divisor', 'number'), spec('modifier_per_die', 'number'), spec('fragmentation', 'text'),
  spec('fragmentation_type', 'text', d.fields.fragmentation_type, { when: (value) => !!value.fragmentation }),
]

/** The kind of a weapon or modifier is in the first letter of its ID, or in the type of one that has no ID yet. */
export function isMelee({ id, type }: Json): boolean {
  return id ? String(id).startsWith('w') : type === 'melee_weapon'
}

export function isGroup({ id, type }: Json): boolean {
  return id ? /^[MF]/.test(String(id)) : type === 'modifier_container'
}

export function specsOfWeapon(weapon: Json): DetailSpec[] {
  return [
    spec('usage', 'text'), spec('damage', 'object', d.fields.damage, { specs: damageSpecs }), spec('strength', 'text'),
    ...(isMelee(weapon) ? ['reach', 'parry', 'block'] : ['accuracy', 'range', 'rate_of_fire', 'shots', 'bulk', 'recoil'])
      .map((key) => spec(key, 'text')),
    spec('usage_notes', 'long'), spec('hide', 'flag'), spec('defaults', 'defaults'),
  ]
}

export function newWeapon(type: string): Json {
  const more = type === 'melee_weapon'
    ? { damage: { type: 'cr', st: 'thr' }, reach: '1', parry: '0' }
    : { damage: { type: 'cr', base: '1d' }, rate_of_fire: '1' }
  // Without the version, it would be converted from what the first version of the files had.
  return { type, sv: 1, ...more, defaults: [{ type: 'dx' }] }
}

const modifierParts = [spec('features', 'features'), spec('weapons', 'weapons')]
const reference = [spec('local_notes', 'long'), spec('reference', 'text')]

export function specsOfModifier(modifier: Json, ofTrait: boolean): DetailSpec[] {
  const name = spec('name', 'text', d.fields.modifierName)
  if (isGroup(modifier)) return [name, ...reference]
  return [
    name, spec('disabled', 'flag'),
    ...(ofTrait
      ? [
          spec('cost_adj', 'text'), choice('affects', d.affects), spec('levels', 'number'), spec('use_level_from_trait', 'flag'),
        ]
      : [
          choice('cost_type', d.costTypes), spec('cost', 'text'), choice('weight_type', d.weightTypes),
          spec('weight', 'text', d.fields.weightChange), spec('tech_level', 'text'),
        ]),
    ...reference, ...modifierParts,
  ]
}

/** Returns the object without what is empty, which is how files leave out what they don't need. */
export function withValue(object: Json, key: string, value: unknown): Json {
  const { [key]: _, ...others } = object
  return value === '' || value === false || value === undefined ? others : { ...object, [key]: value }
}

function matchText(match: unknown): string {
  const { qualifier } = (match ?? {}) as { qualifier?: unknown }
  return qualifier === undefined ? '' : String(qualifier)
}

function signed(amount: unknown): string {
  const text = String(amount ?? 0)
  return /^[-+x]/.test(text) ? text : `+${text}`
}

export function summaryOfFeature(feature: Json): string {
  const { type, amount: value, attribute, locations, situation: when, skill, trait, spell, text } = feature
  const granted = (skill ?? trait ?? spell) as Json | undefined
  const target = [
    attribute && String(attribute).toUpperCase(), (locations as string[] | undefined)?.join(', '), when, matchText(feature.name),
    granted?.name, text, feature.value,
  ].filter(Boolean).join(' ')
  const label = d.features[String(type)] ?? String(type)
  const size = type === 'cost_reduction' ? `${feature.percentage}%` : feature.reduction ?? (value === undefined ? '' : signed(value))
  return [label, target].filter(Boolean).join(': ') + (type === 'weapon_switch' || type === 'title_note' || size === '' ? '' : ` ${size}`)
}

export function summaryOfWeapon(weapon: Json): string {
  const { st, base, type } = (weapon.damage ?? {}) as Record<string, string | undefined>
  const damage = [[st && (d.strengthDamage[st] ?? st), base].filter(Boolean).join(' '), type].filter(Boolean).join(' ')
  return [weapon.usage || d.weapons[isMelee(weapon) ? 'melee_weapon' : 'ranged_weapon'], damage].join(' – ')
}

export function summaryOfDefault(one: Json, attributes: { id: string; name: string }[]): string {
  const { type, modifier } = one
  const from = usesName(one) && matchText(one.name)
    ? [matchText(one.name), type === 'parry' || type === 'block' ? type : ''].filter(Boolean).join(' ')
    : attributes.find(({ id }) => id === type)?.name ?? d.itemDefaults[String(type)] ?? String(type)
  return Number(modifier ?? 0) ? `${from} ${signed(modifier)}` : from
}

export function summaryOfModifier(modifier: Json): string {
  const { name, cost_adj: adjustment, cost, weight, disabled } = modifier
  const facts = [adjustment, cost, weight].filter(Boolean).join(', ')
  return `${name || t.unnamed}${facts && ` (${facts})`}${disabled ? ` – ${t.disabled}` : ''}`
}
