import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { type Json, newFeature, newPrereq, prereqSpecs, specsOfFeature, specsOfModifier, specsOfWeapon } from './details'
import { DetailsDialog } from './DetailsDialog'
import { Editor } from './editor'
import { t } from './strings'
import type { Sheet } from './types'

const d = t.details
const stored = {
  fields: {
    features: [{ type: 'dr_bonus', locations: ['skull'], amount: 2, later: 'kept' }],
    weapons: [],
    prereqs: { type: 'prereq_list', all: true },
  },
  attributes: [{ id: 'st', name: 'ST' }],
  locations: [{ id: 'skull', name: 'Skull' }, { id: 'torso', name: 'Torso' }],
}
let edits: { edit: { fields: Json } }[]

beforeEach(() => {
  edits = []
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true
  }
  vi.stubGlobal('fetch', async (path: string, init: RequestInit) => {
    if (path.endsWith('/details')) return new Response(JSON.stringify(stored))
    edits.push(JSON.parse(init.body as string))
    return new Response(JSON.stringify({ character: { id: 1, version: 2 }, sheet: {} }))
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test('changes only what was edited and keeps what the forms do not know', async () => {
  const onClose = vi.fn()
  const sheet = { traits: [{ id: 'a', name: 'Tough' }] } as Sheet
  render(<DetailsDialog target={{ list: 'traits', id: 'a' }} sheet={sheet} editor={new Editor(1)} onClose={onClose} />)
  fireEvent.click(await screen.findByLabelText('Torso'))
  fireEvent.change(screen.getByLabelText(d.fields.amount), { target: { value: '1,5' } })
  fireEvent.change(screen.getByLabelText(d.addPrereq), { target: { value: 'trait_prereq' } })
  fireEvent.change(screen.getByLabelText(d.fields.has), { target: { value: 'false' } })
  fireEvent.change(screen.getByLabelText(d.fields.name), { target: { value: 'Weak' } })
  fireEvent.click(screen.getByRole('button', { name: t.save }))
  await waitFor(() => expect(onClose).toHaveBeenCalled())
  expect(edits.map(({ edit }) => edit.fields)).toEqual([{
    features: [{ type: 'dr_bonus', locations: ['skull', 'torso'], amount: '1.5', later: 'kept' }],
    prereqs: {
      type: 'prereq_list', all: true, prereqs: [{ type: 'trait_prereq', name: { compare: 'is', qualifier: 'Weak' } }],
    },
  }])
})

test('has a form and labels for every kind of part', () => {
  const specs = [
    ...Object.keys(d.features).flatMap((type) => {
      const found = specsOfFeature(newFeature(type))
      expect(found.length, type).toBeGreaterThan(0)
      return found
    }),
    ...Object.keys(d.prereqKinds).flatMap((type) => (type === 'prereq_list' ? [] : prereqSpecs[String(newPrereq(type).type)])),
    ...specsOfWeapon({ type: 'melee_weapon' }), ...specsOfWeapon({ type: 'ranged_weapon' }),
    ...specsOfModifier({}, true), ...specsOfModifier({}, false),
  ]
  expect(specs.filter((one) => !one.label || (one.kind === 'choice' && !one.choices))).toEqual([])
})
