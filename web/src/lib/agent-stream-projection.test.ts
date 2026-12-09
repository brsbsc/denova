import { describe, expect, it } from 'vitest'
import { AgentStreamProjection, applyAgentStreamUpdates } from './agent-stream-projection'
import { normalizeAgentUIMessages, type AgentUIMessage } from './agent-ui'
import { buildAgentMessageViews } from './agent-message-view'

describe('Agent display stream projection', () => {
  it('shows accepted guidance once between the original output and its continuation', () => {
    const projection = new AgentStreamProjection()
    projection.consume({ type: 'text-start', id: 'original' })
    projection.consume({ type: 'text-delta', id: 'original', delta: 'Original draft.' })
    projection.consume({ type: 'text-end', id: 'original' })
    const guidance = {
      type: 'data-agent-activity', id: 'guidance-input',
      data: { event: 'agent_guidance_delivered', message: 'Keep the ending.' },
    } as const
    projection.consume(guidance)
    projection.consume({ type: 'text-start', id: 'corrected' })
    projection.consume({ type: 'text-delta', id: 'corrected', delta: 'Ending preserved.' })
    projection.consume({ type: 'text-end', id: 'corrected' })
    let messages = applyAgentStreamUpdates([], projection.takeUpdates())
    projection.consume(guidance)
    messages = applyAgentStreamUpdates(messages, projection.takeUpdates())
    expect(messages.map(message => [message.role, message.parts[0]])).toEqual([
      ['assistant', expect.objectContaining({ text: 'Original draft.' })],
      ['user', expect.objectContaining({ text: 'Keep the ending.' })],
      ['assistant', expect.objectContaining({ text: 'Ending preserved.' })],
    ])
  })

  it('retains immutable completed tools while streaming subsequent large results', () => {
    const projection = new AgentStreamProjection()
    let messages: AgentUIMessage[] = []
    const body = 'chapter content '.repeat(4096)
    projection.consume({ type: 'start', messageId: 'run-1' })
    for (let index = 0; index < 100; index++) {
      const previous = messages
      const toolCallId = `call-${index}`
      projection.consume({ type: 'tool-input-start', toolCallId, toolName: 'read' })
      projection.consume({ type: 'tool-input-available', toolCallId, toolName: 'read', input: { path: 'chapter.md' }, toolMetadata: { input_text: '{ "path": "chapter.md" }' } })
      projection.consume({ type: 'tool-output-available', toolCallId, output: body })
      messages = applyAgentStreamUpdates(messages, projection.takeUpdates())
      expect(messages).toHaveLength(index + 1)
      for (let old = 0; old < previous.length; old++) expect(messages[old]).toBe(previous[old])
      expect(messages[index].parts).toHaveLength(1)
      expect(messages[index].parts[0]).toMatchObject({ output: body, toolMetadata: { input_text: '{ "path": "chapter.md" }' } })
    }
    projection.consume({ type: 'text-start', id: 'answer' })
    projection.consume({ type: 'text-delta', id: 'answer', delta: 'hel' })
    messages = applyAgentStreamUpdates(messages, projection.takeUpdates())
    const partial = messages.at(-1)
    projection.consume({ type: 'text-delta', id: 'answer', delta: 'lo' })
    projection.consume({ type: 'text-end', id: 'answer' })
    messages = applyAgentStreamUpdates(messages, projection.takeUpdates())
    expect(partial?.parts[0]).toMatchObject({ text: 'hel', state: 'streaming' })
    expect(messages.at(-1)?.parts[0]).toMatchObject({ text: 'hello', state: 'done' })
  })

  it('keeps interleaved root and delegated content and updates data by identity', () => {
    const projection = new AgentStreamProjection()
    projection.consume({ type: 'start', messageId: 'parent', messageMetadata: { run_id: 'root' } })
    projection.consume({ type: 'text-start', id: 'root-text', providerMetadata: { agent: { run_id: 'root', display_segment_id: 'root-text' } } })
    projection.consume({ type: 'text-start', id: 'child-text', providerMetadata: { agent: { run_id: 'child', display_segment_id: 'child-text', subagent: true, subagent_session_id: 'child-session' } } })
    projection.consume({ type: 'text-delta', id: 'root-text', delta: 'root' })
    projection.consume({ type: 'text-delta', id: 'child-text', delta: 'child' })
    projection.consume({ type: 'data-agent-ask', id: 'ask', data: { status: 'pending' } })
    let messages = applyAgentStreamUpdates([], projection.takeUpdates())
    projection.consume({ type: 'data-agent-ask', id: 'ask', data: { status: 'resolved' } })
    projection.consume({ type: 'finish' })
    messages = applyAgentStreamUpdates(messages, projection.takeUpdates())
    const views = buildAgentMessageViews(messages)
    expect(views.map(view => [view.content, view.metadata.run_id, view.streaming])).toEqual([
      ['root', 'root', false], ['child', 'child', false], ['', 'root', false],
    ])
    expect(messages).toHaveLength(3)
    expect(messages[2].parts[0]).toMatchObject({ data: { status: 'resolved' } })
  })

  it('keeps earlier retry discard_ids intact when a run retries twice', () => {
    const projection = new AgentStreamProjection()
    projection.consume({ type: 'start', messageId: 'run-1', messageMetadata: { run_id: 'run-1' } })
    projection.consume({ type: 'text-start', id: 'seg-1', providerMetadata: { agent: { run_id: 'run-1', display_segment_id: 'seg-1' } } })
    projection.consume({ type: 'text-delta', id: 'seg-1', delta: 'Broken draft 1' })
    projection.consume({ type: 'text-end', id: 'seg-1' })
    projection.consume({ type: 'tool-input-start', toolCallId: 'tool-1', toolName: 'write' })
    projection.consume({
      type: 'data-agent-activity',
      id: 'model_retry-run-1-o1-a1',
      data: { event: 'model_retry', run_id: 'run-1', response_ordinal: 1, attempt: 1, discard_ids: ['seg-1', 'tool-1'] },
    })
    let messages = applyAgentStreamUpdates([], projection.takeUpdates())

    projection.consume({ type: 'text-start', id: 'seg-2', providerMetadata: { agent: { run_id: 'run-1', display_segment_id: 'seg-2' } } })
    projection.consume({ type: 'text-delta', id: 'seg-2', delta: 'Broken draft 2' })
    projection.consume({ type: 'text-end', id: 'seg-2' })
    projection.consume({ type: 'tool-input-start', toolCallId: 'tool-2', toolName: 'write' })
    projection.consume({
      type: 'data-agent-activity',
      id: 'model_retry-run-1-o1-a2',
      data: { event: 'model_retry', run_id: 'run-1', response_ordinal: 1, attempt: 2, discard_ids: ['seg-2', 'tool-2'] },
    })
    messages = applyAgentStreamUpdates(messages, projection.takeUpdates())

    projection.consume({ type: 'text-start', id: 'seg-ok', providerMetadata: { agent: { run_id: 'run-1', display_segment_id: 'seg-ok' } } })
    projection.consume({ type: 'text-delta', id: 'seg-ok', delta: 'Recovered.' })
    projection.consume({ type: 'text-end', id: 'seg-ok' })
    projection.consume({ type: 'finish' })
    messages = applyAgentStreamUpdates(messages, projection.takeUpdates())

    const normalized = normalizeAgentUIMessages(messages)
    const views = buildAgentMessageViews(normalized)
    expect(
      views
        .filter(view => view.kind === 'assistant' || view.kind === 'reasoning' || view.kind === 'tool')
        .map(view => [view.kind, view.content]),
    ).toEqual([['assistant', 'Recovered.']])
  })
})
