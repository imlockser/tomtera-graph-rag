<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import type { Artifact } from '@/chat/api'
import { resolveArtifactData } from '@/chat/artifact-data'
import { getToolMeta } from '@/chat/tool-meta'
import ArtifactDocument from './ArtifactDocument.vue'
import ArtifactTable from './ArtifactTable.vue'
import ChartArtifactContent from './ChartArtifactContent.vue'

const props = defineProps<{
  open: boolean
  artifactRef?: string
  toolName?: string
  requestNumber?: number
  artifact?: Artifact
  loading: boolean
  canRetry: boolean
  artifacts: ReadonlyMap<string, Artifact>
  artifactRequests: ReadonlyMap<string, AbortController>
}>()

const emit = defineEmits<{
  close: []
  closed: []
  retry: []
  loadSource: [ref: string]
}>()

const ArtifactJson = defineAsyncComponent(() => import('./ArtifactJson.vue'))

const title = computed(() => (props.toolName ? getToolMeta(props.toolName).label : 'Artifact'))

const details = computed(() => {
  const parts: string[] = []

  if (props.requestNumber !== undefined) {
    parts.push(`Request ${props.requestNumber}`)
  }

  const number = props.artifactRef?.split('_')[1]?.slice(1)

  if (number) {
    parts.push(`Artifact ${number}`)
  }

  return parts.join(' · ')
})

const icons = {
  table: 'i-lucide-table',
  chart: 'i-lucide-chart-no-axes-column',
  document: 'i-lucide-file-text',
  unknown: 'i-lucide-braces',
}

const resolved = computed(() => {
  if (!props.artifact || props.artifact.kind === 'chart') return

  try {
    return { data: resolveArtifactData(props.artifact) }
  } catch (error) {
    return {
      error: error instanceof Error ? error.message : 'Invalid artifact data.',
    }
  }
})
</script>

<template>
  <UModal
    :open="open"
    portal
    :ui="{
      content: [
        'h-auto w-max min-w-[min(400px,95vw)] min-h-[min(200px,90dvh)]',
        artifact?.kind === 'chart'
          ? 'max-w-[min(1120px,95vw)] sm:max-w-[min(1120px,95vw)] max-h-[min(780px,90dvh)] sm:max-h-[min(780px,90dvh)]'
          : 'max-w-[95vw] max-h-[90dvh] sm:max-h-[90dvh]',
      ],
      header: 'shrink-0 pe-12 sm:pe-14',
      title: 'min-w-0',
      body: [
        'min-h-0 min-w-0 overflow-auto overscroll-contain',
        artifact?.kind === 'chart' ? 'chart-modal-body' : '',
      ],
    }"
    @update:open="!$event && emit('close')"
    @after:leave="emit('closed')"
  >
    <template #title>
      <span class="flex min-w-0 items-center gap-2">
        <UIcon
          :name="artifact ? icons[artifact.kind] : 'i-lucide-file'"
          class="size-4 shrink-0 text-muted"
          aria-hidden="true"
        />

        <span class="flex min-w-0 flex-col gap-x-1 sm:flex-row sm:items-baseline">
          <span class="min-w-0 max-w-[320px] truncate" :title="title">
            {{ title }}
          </span>

          <span v-if="details" class="shrink-0 font-normal text-muted sm:whitespace-nowrap">
            · {{ details }}
          </span>
        </span>
      </span>
    </template>

    <template #body>
      <UAlert
        v-if="resolved?.error"
        role="alert"
        color="error"
        variant="soft"
        :description="resolved.error"
      />

      <ArtifactTable
        v-else-if="artifact?.kind === 'table' && resolved?.data"
        :data="resolved.data"
      />

      <template v-else-if="artifact?.kind === 'document' && resolved?.data">
        <ArtifactDocument v-if="open" :key="artifactRef" :data="resolved.data" />
      </template>

      <ArtifactJson
        v-else-if="artifact?.kind === 'unknown' && resolved?.data"
        :data="resolved.data"
      />

      <template v-else-if="artifact?.kind === 'chart'">
        <ChartArtifactContent
          v-if="open && artifactRef"
          :artifact-ref="artifactRef"
          :artifacts="artifacts"
          :artifact-requests="artifactRequests"
          @load-artifact="emit('loadSource', $event)"
        />
      </template>

      <p v-else-if="loading" role="status" class="flex items-center gap-2 text-sm text-muted">
        <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" aria-hidden="true" />
        Loading artifact…
      </p>

      <UAlert
        v-else
        role="alert"
        color="error"
        variant="soft"
        description="Artifact unavailable."
        :actions="[
          {
            label: 'Retry',
            color: 'error',
            size: 'xs',
            class: 'ms-auto',
            variant: 'outline',
            disabled: !canRetry,
            onClick: () => emit('retry'),
          },
        ]"
      />
    </template>
  </UModal>
</template>
