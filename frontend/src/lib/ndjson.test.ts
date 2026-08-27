import { describe, expect, it } from 'vitest'

import { readNDJSON, type NDJSONEvent } from './ndjson'

/** streamOf builds a Response whose body yields the given chunks in order. */
function streamOf(chunks: string[]): Response {
  const encoder = new TextEncoder()
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk))
      controller.close()
    },
  })
  return new Response(body)
}

async function collect(chunks: string[]): Promise<NDJSONEvent[]> {
  const events: NDJSONEvent[] = []
  await readNDJSON(streamOf(chunks), (e) => events.push(e))
  return events
}

describe('readNDJSON', () => {
  it('delivers each line in order', async () => {
    const events = await collect([
      '{"type":"delta","text":"甲"}\n{"type":"delta","text":"乙"}\n{"type":"done","result":{"answer":"甲乙"}}\n',
    ])
    expect(events.map((e) => e.type)).toEqual(['delta', 'delta', 'done'])
    expect(events[0]).toEqual({ type: 'delta', text: '甲' })
    expect(events[2]).toEqual({ type: 'done', result: { answer: '甲乙' } })
  })

  // The reason this file exists. A network chunk boundary lands wherever it lands,
  // routinely mid-line, and handing half an object to JSON.parse would throw on
  // perfectly good data.
  it('waits for a line split across two chunks', async () => {
    const events = await collect(['{"type":"delta","te', 'xt":"甲乙丙"}\n'])
    expect(events).toEqual([{ type: 'delta', text: '甲乙丙' }])
  })

  // A multi-byte character can be split too. TextDecoder({stream:true}) holds the
  // partial code point; without that flag it would emit U+FFFD.
  it('waits for a multi-byte character split across two chunks', async () => {
    const encoded = new TextEncoder().encode('{"type":"delta","text":"甲"}\n')
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(encoded.slice(0, 25))
        controller.enqueue(encoded.slice(25))
        controller.close()
      },
    })
    const events: NDJSONEvent[] = []
    await readNDJSON(new Response(body), (e) => events.push(e))
    expect(events).toEqual([{ type: 'delta', text: '甲' }])
  })

  it('delivers a final line with no trailing newline', async () => {
    const events = await collect(['{"type":"done","result":{"answer":"x"}}'])
    expect(events).toEqual([{ type: 'done', result: { answer: 'x' } }])
  })

  it('skips blank lines', async () => {
    const events = await collect(['\n{"type":"delta","text":"甲"}\n\n'])
    expect(events).toEqual([{ type: 'delta', text: '甲' }])
  })

  it('is a no-op for a response with no body', async () => {
    const events: NDJSONEvent[] = []
    await readNDJSON(new Response(null), (e) => events.push(e))
    expect(events).toEqual([])
  })
})
