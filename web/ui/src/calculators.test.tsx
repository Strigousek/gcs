import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { Calculators } from './Calculators'
import { errorText, t } from './strings'

let requests: { calculator: string; inputs: Record<string, string> }[]

beforeEach(() => {
  requests = []
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true
  }
  vi.stubGlobal('fetch', async (_: string, init: RequestInit) => {
    const request = JSON.parse(init.body as string)
    requests.push(request)
    const { runningStart = '0' } = request.inputs
    if (runningStart === 'x') return new Response(JSON.stringify({ error: 'bad_number', field: 'runningStart' }), { status: 422 })
    return new Response(JSON.stringify({
      inputs: [{ key: 'runningStart', kind: 'number', value: runningStart }],
      results: [{ key: 'highJump', value: `${runningStart} ft` }],
      notes: [],
    }))
  })
  render(<Calculators id={7} onClose={() => {}} />)
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

test('recalculates when an input changes and says what is wrong with it', async () => {
  const input = await screen.findByLabelText(t.calculators.inputs.runningStart)
  expect(screen.getByText('0 ft')).toBeTruthy()
  fireEvent.change(input, { target: { value: '4' } })
  await screen.findByText('4 ft')
  fireEvent.change(input, { target: { value: 'x' } })
  await screen.findByText(errorText('bad_number', 'runningStart'))
})

test('another calculator starts from what the character has', async () => {
  fireEvent.change(await screen.findByLabelText(t.calculators.inputs.runningStart), { target: { value: '4' } })
  fireEvent.change(screen.getByLabelText(t.calculators.choose), { target: { value: 'fall' } })
  await waitFor(() => expect(requests.at(-1)).toEqual({ calculator: 'fall', inputs: {} }))
})
