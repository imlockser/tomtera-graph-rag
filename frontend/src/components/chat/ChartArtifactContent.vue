<script setup lang="ts">
import { computed, defineAsyncComponent, watch } from 'vue'
import type { Artifact } from '@/chat/api'
import { resolveArtifactData } from '@/chat/artifact-data'
import { isArtifactRef, record } from '@/chat/events'

const props = defineProps<{
  artifactRef: string
  artifacts: ReadonlyMap<string, Artifact>
  artifactRequests: ReadonlyMap<string, AbortController>
  inline?: boolean
}>()
const emit = defineEmits<{ loadArtifact: [ref: string, chartRef?: string] }>()
const ArtifactChart = defineAsyncComponent(() => import('./ArtifactChart.vue'))

const chart = computed(() => {
  const artifact = props.artifacts.get(props.artifactRef)
  if (!artifact) return
  if (artifact.kind !== 'chart') return { error: 'This artifact is not a chart.' }
  try {
    const { artifact_ref, spec } = resolveArtifactData(artifact)
    const specification = record(spec)
    if (!isArtifactRef(artifact_ref) || !specification) return { error: 'Invalid chart data.' }
    return { ref: artifact_ref, spec: specification }
  } catch (error) {
    return { error: error instanceof Error ? error.message : 'Invalid chart data.' }
  }
})

const source = computed(() => {
  const ref = chart.value?.ref
  const table = ref && props.artifacts.get(ref)
  if (!table) return
  if (table.kind !== 'table') return { error: 'The chart source must be a table artifact.' }
  try {
    const { data: rows } = resolveArtifactData(table)
    if (
      !Array.isArray(rows) ||
      !rows.every((row: unknown): row is Record<string, unknown> => record(row) !== undefined)
    ) {
      return { error: 'Invalid chart source rows.' }
    }
    return { rows }
  } catch (error) {
    return { error: error instanceof Error ? error.message : 'Invalid chart source data.' }
  }
})

const pendingRef = computed(() => chart.value?.ref ?? props.artifactRef)

function retry() {
  const sourceRef = chart.value?.ref
  if (sourceRef) emit('loadArtifact', sourceRef, props.artifactRef)
  else if (isArtifactRef(props.artifactRef)) emit('loadArtifact', props.artifactRef)
}

watch(
  [() => props.artifactRef, () => chart.value?.ref],
  ([ref, sourceRef], [previousRef]) => {
    if (sourceRef && !props.artifacts.has(sourceRef)) retry()
    else if (props.inline && ref !== previousRef && !props.artifacts.has(ref)) retry()
  },
  { immediate: true },
)
</script>

<template>
  <slot v-if="inline && !chart?.spec?.title" name="caption" />
  <UAlert
    v-if="chart?.error || source?.error"
    role="alert"
    color="error"
    variant="soft"
    :description="chart?.error || source?.error"
  />
  <ArtifactChart
    v-else-if="chart?.spec && source?.rows"
    :spec="chart.spec"
    :rows="source.rows"
    :inline="inline"
  />
  <p
    v-else-if="artifactRequests.has(pendingRef)"
    role="status"
    class="flex items-center gap-2 text-sm text-muted"
  >
    <UIcon name="i-lucide-loader-circle" class="size-4 animate-spin" aria-hidden="true" />
    {{ chart?.ref ? 'Loading source table…' : 'Loading chart…' }}
  </p>
  <UAlert
    v-else
    role="alert"
    color="error"
    variant="soft"
    :description="chart?.ref ? 'Source table unavailable.' : 'Chart unavailable.'"
    :actions="[
      {
        label: 'Retry',
        color: 'error',
        variant: 'outline',
        size: 'xs',
        class: 'ms-auto',
        onClick: retry,
      },
    ]"
  />
</template>
