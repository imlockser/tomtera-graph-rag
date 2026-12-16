import { test } from 'node:test'
import assert from 'node:assert/strict'
import { applyEvent, parseEvent } from '../src/chat/events.ts'

function createStream() {
  const target = {
    blocks: [],
    attempts: {},
    failure: '',
  }

  let id = 0

  const receive = (kind, fields = {}, round = 1, attempt_id = `a${round}`) => {
    const event = parseEvent(
      kind,
      JSON.stringify({
        kind,
        round,
        attempt_id,
        ...fields,
      }),
    )

    applyEvent(target, event, ++id)
  }

  return { target, receive }
}

test('agent lifecycle preserves chronological blocks', () => {
  const { target, receive } = createStream()

  const tool = {
    name: 'query_table',
    call_id: 'call_1',
    arguments: {},
  }

  receive('round_started')

  receive('thinking', { text: 'Checking' })
  receive('thinking', { text: ' available data' })

  assert.equal(target.blocks[0].completed, false)

  receive('answer', { text: 'Retrieving data.' })
  receive('thinking_done')

  assert.equal(target.blocks[0].text, 'Checking available data')

  assert.equal(target.blocks[0].completed, true)
  const answer = target.blocks[1]
  assert.equal(answer.text, 'Retrieving data.')

  receive('round_resolved', {
    has_tool_calls: true,
  })

  assert.equal(target.blocks[1], answer)

  receive('tool_started', tool)

  const toolBlock = target.blocks[2]

  assert.equal(toolBlock.result, null)

  receive('tool_call', {
    ...tool,
    result: '24 rows',
    artifact_ref: 'r1_a1',
    is_error: false,
  })

  assert.equal(target.blocks[2], toolBlock)
  assert.equal(toolBlock.result, '24 rows')
  assert.equal(toolBlock.artifact_ref, 'r1_a1')
  assert.equal(toolBlock.is_error, false)

  receive('round_started', {}, 2)

  receive('answer', { text: '**Final' }, 2)
  receive('answer', { text: ' answer**' }, 2)

  receive(
    'round_resolved',
    {
      has_tool_calls: false,
    },
    2,
  )

  assert.deepEqual(
    target.blocks.map((block) => block.type),
    ['thinking', 'answer', 'tool', 'answer'],
  )

  assert.equal(target.blocks[3].text, '**Final answer**')
})

test('superseded attempts do not affect current blocks', () => {
  const { target, receive } = createStream()

  receive('round_started', {}, 1, 'old')

  receive(
    'thinking',
    {
      text: 'Discarded reasoning',
    },
    1,
    'old',
  )

  receive(
    'answer',
    {
      text: 'Discarded answer',
    },
    1,
    'old',
  )

  receive('round_started', {}, 1, 'new')

  receive(
    'answer',
    {
      text: 'Late event',
    },
    1,
    'old',
  )

  receive('thinking_done', {}, 1, 'old')

  receive(
    'round_resolved',
    {
      has_tool_calls: true,
    },
    1,
    'old',
  )

  receive(
    'answer',
    {
      text: 'Correct answer',
    },
    1,
    'new',
  )

  receive(
    'round_resolved',
    {
      has_tool_calls: false,
    },
    1,
    'new',
  )

  assert.equal(target.blocks.length, 1)
  assert.equal(target.blocks[0].text, 'Correct answer')
  assert.equal(target.attempts[1], 'new')
})

test('tool result requires a corresponding tool_started', () => {
  const { target, receive } = createStream()

  receive('round_started')

  receive('round_resolved', {
    has_tool_calls: true,
  })

  assert.throws(
    () =>
      receive('tool_call', {
        name: 'lookup',
        call_id: 'call_1',
        arguments: {},
        result: 'OK',
        artifact_ref: null,
        is_error: false,
      }),
    /without tool_started/,
  )

  assert.equal(target.blocks.length, 0)
})

test('terminal payloads are independent of agent attempts', () => {
  assert.deepEqual(parseEvent('done', '{"usage":null,"rounds":1,"duration_sec":1}'), {
    kind: 'done',
    usage: null,
    rounds: 1,
    duration_sec: 1,
  })

  assert.deepEqual(parseEvent('cancelled', '{"run_id":"run"}'), {
    kind: 'cancelled',
    run_id: 'run',
  })

  assert.deepEqual(parseEvent('run_failed', '{"run_id":"run"}'), {
    kind: 'run_failed',
    run_id: 'run',
  })
})

test('agent events validate their payloads', () => {
  const attempt = {
    round: 1,
    attempt_id: 'a1',
  }

  assert.throws(() => parseEvent('answer', '{"kind":"answer","text":"Missing attempt"}'))

  assert.throws(() =>
    parseEvent(
      'round_resolved',
      JSON.stringify({
        ...attempt,
        kind: 'round_resolved',
        has_tool_calls: 'true',
      }),
    ),
  )

  assert.throws(() =>
    parseEvent(
      'tool_call',
      JSON.stringify({
        ...attempt,
        kind: 'tool_call',
        name: 'lookup',
        call_id: 'call_1',
        arguments: {},
        result: null,
        artifact_ref: null,
        is_error: false,
      }),
    ),
  )
})
