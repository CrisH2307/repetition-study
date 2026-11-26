import { expect, test, vi } from 'vitest'
import { parseSSE } from './api'
import { renderMath } from './Math'

test('parseSSE keeps a partial event for the next chunk', () => {
  const a = parseSSE('event: token\ndata: {"text":"Hi"}\n\nevent: do')
  expect(a.events).toEqual([{ event: 'token', data: { text: 'Hi' } }])
  const b = parseSSE(a.rest + 'ne\ndata: {}\n\n')
  expect(b.events).toEqual([{ event: 'done', data: {} }])
})

test('formulas render and bad ones do not crash', () => {
  expect(renderMath('a $x^2$ b')).toContain('katex')
  expect(() => renderMath('$\\badcommand{$')).not.toThrow()
  expect(renderMath('<b>')).toContain('&lt;b&gt;')
})

test('a turn sent to a sleeping host waits for /healthz, then is sent once more', async () => {
  const { sendTurn } = await import('./api')
  const calls: string[] = []
  const stream = 'event: token\ndata: {"text":"Why?"}\n\nevent: done\ndata: {}\n\n'
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    calls.push(url)
    if (url === '/healthz') return new Response('ok')
    return calls.length === 1 ? new Response('', { status: 503 }) : new Response(stream)
  }))
  let woke = false
  const got: string[] = []
  await sendTurn('s', 'hi', (e) => { if (e.event === 'token') got.push(e.data.text) }, () => { woke = true })
  expect(woke).toBe(true)
  expect(calls).toEqual(['/v1/teach/sessions/s/turns', '/healthz', '/v1/teach/sessions/s/turns'])
  expect(got).toEqual(['Why?'])
  vi.unstubAllGlobals()
})

test('a turn sends the text once, not as both transcript and latex', async () => {
  const { sendTurn } = await import('./api')
  const bodies: string[] = []
  vi.stubGlobal('fetch', vi.fn(async (_u: string, init: RequestInit) => {
    bodies.push(String(init.body))
    return new Response('event: done\ndata: {}\n\n')
  }))
  await sendTurn('s', 'x = $y$', () => {})
  expect(JSON.parse(bodies[0])).toEqual({ transcript: 'x = $y$', latex: '' })
  vi.unstubAllGlobals()
})
