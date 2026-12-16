<script lang="ts">
import { computed, defineAsyncComponent, reactive, useId, watch } from 'vue'

const openById = reactive(new Map<string, boolean>())
</script>

<script setup lang="ts">
import { ProsePre } from '@nuxt/ui/components/prose'
import type { Artifact } from '@/chat/api'
import type { Block } from '@/chat/events'
import { getToolMeta } from '@/chat/tool-meta'

const props = defineProps<{
  messageId: string
  blocks: Block[]
  artifacts: ReadonlyMap<string, Artifact>
  streaming: boolean
  lastBlockId?: string
}>()

const emit = defineEmits<{ openArtifact: [ref: string, toolName: string, event: MouseEvent] }>()
const ChatMarkdown = defineAsyncComponent(() => import('./ChatMarkdown.vue'))

const grouped = computed(() => props.blocks.length > 1)
const groupKey = computed(() => `activity:${props.messageId}:${props.blocks[0]?.id}`)
const contentId = useId()
const toolCount = computed(() => props.blocks.filter((block) => block.type === 'tool').length)

const artifactLabels = { table: 'Table', chart: 'Chart', document: 'Document', unknown: 'JSON' }

function artifactLabel(ref: string) {
  const kind = props.artifacts.get(ref)?.kind
  return kind ? artifactLabels[kind] : 'Artifact'
}

function initializeOpen(key: string, open: boolean) {
  if (!openById.has(key)) openById.set(key, open)
}

watch(
  () => [props.messageId, props.streaming, props.blocks] as const,
  ([messageId, streaming, blocks]) => {
    initializeOpen(groupKey.value, streaming)

    for (const block of blocks) {
      if (block.type === 'thinking') {
        initializeOpen(`thought:${messageId}:${block.id}`, streaming)
      } else if (block.type === 'tool') {
        initializeOpen(`tool:${messageId}:${block.id}`, false)
      }
    }
  },
  { immediate: true },
)

const toolCodeBlock = {
  copy: { size: 'xs', variant: 'ghost' },
  ui: {
    root: 'my-0 min-w-0 rounded-md bg-muted',
    header: 'border-0 border-b border-default bg-transparent px-3 py-2',
    filename: 'text-xs text-muted',
    copy: 'end-1 top-1 lg:opacity-100',
    base: 'max-h-64 overflow-auto whitespace-pre wrap-normal border-0 bg-transparent p-3 font-mono text-xs text-default',
  },
} as const
</script>

<template>
  <UCollapsible
    class="min-w-0"
    :open="!grouped || openById.get(groupKey) === true"
    :unmount-on-hide="false"
    :ui="{
      content:
        'motion-reduce:data-[state=open]:animate-none motion-reduce:data-[state=closed]:animate-none',
    }"
    @update:open="grouped && openById.set(groupKey, $event)"
  >
    <template #default="{ open }">
      <Transition name="activity-heading" :css="streaming" :aria-controls="contentId">
        <UButton
          v-show="grouped"
          color="neutral"
          variant="link"
          icon="i-lucide-workflow"
          :trailing-icon="open ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'"
          class="px-0 hover:text-highlighted"
          :class="open ? 'text-default' : 'text-muted'"
        >
          Agent activity

          <span v-if="toolCount" class="text-xs text-muted">
            {{ toolCount }} {{ toolCount === 1 ? 'tool' : 'tools' }}
          </span>
        </UButton>
      </Transition>
    </template>

    <template #content>
      <div
        :id="contentId"
        class="relative space-y-4 before:pointer-events-none before:absolute before:start-0 before:top-3 before:bottom-0 before:border-s before:border-default"
        :class="[
          grouped ? 'ms-2 pt-3 ps-4 before:opacity-100' : 'before:opacity-0',
          streaming &&
            'motion-safe:transition-[margin-inline-start,padding-inline-start] motion-safe:duration-[180ms] motion-safe:before:transition-opacity motion-safe:before:duration-150',
        ]"
      >
        <template v-for="block in blocks" :key="block.id">
          <UChatReasoning
            v-if="block.type === 'thinking'"
            :text="block.text"
            :streaming="streaming && !block.completed && block.id === lastBlockId"
            :open="openById.get(`thought:${messageId}:${block.id}`)"
            :auto-open="false"
            :auto-close-delay="0"
            icon="i-lucide-brain-circuit"
            :ui="{ trigger: 'min-h-7' }"
            @update:open="openById.set(`thought:${messageId}:${block.id}`, $event)"
          />

          <UChatTool
            v-else-if="block.type === 'tool'"
            :text="getToolMeta(block.name).label"
            :icon="getToolMeta(block.name).icon"
            :loading="streaming && block.result === null"
            :streaming="streaming && block.result === null"
            :open="openById.get(`tool:${messageId}:${block.id}`)"
            :ui="
              block.artifact_ref || (block.result !== null && block.is_error === true)
                ? {
                    root: 'grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2',
                    trigger: 'col-start-1 row-start-1 min-h-7',
                    content: 'col-span-2 row-start-2 min-w-0',
                    actions: 'col-start-2 row-start-1 pt-0',
                    body: 'pt-3',
                  }
                : { trigger: 'min-h-7', body: 'pt-3' }
            "
            @update:open="openById.set(`tool:${messageId}:${block.id}`, $event)"
          >
            <div class="flex min-w-0 flex-col gap-3">
              <ChatMarkdown
                v-if="Object.keys(block.arguments).length > 0"
                :text="JSON.stringify(block.arguments, null, 2)"
                :code-block="{ ...toolCodeBlock, filename: 'Arguments · JSON' }"
              />

              <ProsePre
                v-if="block.result !== null"
                v-bind="toolCodeBlock"
                filename="Result · Text"
                :code="block.result"
              >
                {{ block.result }}
              </ProsePre>

              <p v-else class="text-sm text-muted">
                {{ streaming ? 'Executing tool…' : 'Result unavailable.' }}
              </p>
            </div>

            <template
              v-if="block.result !== null && (block.is_error === true || block.artifact_ref)"
              #actions
            >
              <span
                v-if="block.is_error === true"
                class="inline-flex items-center gap-1.5 text-xs text-error"
              >
                <UIcon name="i-lucide-circle-alert" class="size-4 shrink-0" aria-hidden="true" />
                Failed
              </span>
              <UButton
                v-else-if="block.artifact_ref"
                :label="artifactLabel(block.artifact_ref)"
                trailing-icon="i-lucide-arrow-up-right"
                color="primary"
                variant="link"
                size="sm"
                aria-haspopup="dialog"
                class="px-0"
                @click.stop="
                  block.artifact_ref && emit('openArtifact', block.artifact_ref, block.name, $event)
                "
              />
            </template>
          </UChatTool>
        </template>
      </div>
    </template>
  </UCollapsible>
</template>

<style scoped>
@media (prefers-reduced-motion: no-preference) {
  .activity-heading-enter-active,
  .activity-heading-leave-active {
    max-height: 2rem;
    overflow: hidden;
    transition:
      max-height 180ms ease-out,
      padding-block 180ms ease-out,
      opacity 180ms ease-out;
  }

  .activity-heading-enter-from,
  .activity-heading-leave-to {
    max-height: 0;
    padding-block: 0;
    opacity: 0;
  }
}
</style>
