<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import type { Artifact } from '@/chat/api'
import type { Block, RunCompletion } from '@/chat/events'
import AgentActivity from './AgentActivity.vue'
import MessageFooter from './MessageFooter.vue'

const props = defineProps<{
  messageId: string
  text?: string
  missingPrompt?: boolean
  blocks?: Block[]
  artifacts: ReadonlyMap<string, Artifact>
  completion?: RunCompletion
  streaming: boolean
  historyLoading: boolean
}>()

defineEmits<{
  retryHistory: []
  openArtifact: [ref: string, toolName: string, event: MouseEvent]
}>()

const ChatMarkdown = defineAsyncComponent(() => import('./ChatMarkdown.vue'))

const sections = computed(() => {
  const ordered: (
    | Extract<Block, { type: 'answer' | 'notice' }>
    | { type: 'activity'; id: string; blocks: Block[] }
  )[] = []
  for (const block of props.blocks ?? []) {
    if ((block.type === 'thinking' || block.type === 'answer') && !block.text.trim()) continue

    if (block.type === 'answer' || block.type === 'notice') {
      ordered.push(block)
    } else {
      const previous = ordered.at(-1)
      if (previous?.type === 'activity') previous.blocks.push(block)
      else ordered.push({ type: 'activity', id: block.id, blocks: [block] })
    }
  }
  return ordered
})

const lastId = computed(() => props.blocks?.at(-1)?.id)
const inlineCharts = computed(
  () => !props.blocks?.some((block) => block.type === 'notice' && block.id === 'terminal'),
)

const response = computed(() => {
  const blocks = props.blocks ?? []
  if (
    !props.completion ||
    props.streaming ||
    blocks.some((block) => block.type === 'notice' && block.error)
  ) {
    return ''
  }

  return blocks
    .flatMap((block) => (block.type === 'answer' ? [block.text] : []))
    .join('\n\n')
})
</script>

<template>
  <p
    v-if="text !== undefined"
    class="whitespace-pre-wrap"
    :class="{ 'text-muted italic': missingPrompt }"
  >
    {{ text }}
  </p>

  <template v-for="section in sections" :key="`${messageId}:${section.id}`">
    <AgentActivity
      v-if="section.type === 'activity'"
      :message-id="messageId"
      :blocks="section.blocks"
      :artifacts="artifacts"
      :streaming="streaming"
      :last-block-id="lastId"
      @open-artifact="(ref, toolName, event) => $emit('openArtifact', ref, toolName, event)"
    />

    <ChatMarkdown
      v-else-if="section.type === 'answer'"
      :text="section.text"
      :streaming="streaming && section.id === lastId"
      :inline-charts="inlineCharts"
    />

    <UAlert
      v-else-if="section.error"
      role="alert"
      color="error"
      variant="soft"
      :description="section.text"
      :actions="
        section.id === 'unavailable'
          ? [
              {
                label: 'Retry',
                color: 'error',
                size: 'xs',
                class: 'ms-auto',
                variant: 'outline',
                disabled: historyLoading,
                onClick: () => $emit('retryHistory'),
              },
            ]
          : undefined
      "
    />

    <p v-else role="status" class="text-sm text-muted">{{ section.text }}</p>
  </template>

  <MessageFooter v-if="completion" :completion="completion" :response="response" />
</template>
