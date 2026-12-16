<script setup lang="ts">
import { useChatStore } from '@/chat/store'
import ChartArtifactContent from './ChartArtifactContent.vue'

defineProps<{ artifactRef: string; title: string }>()
const chat = useChatStore()
const session = chat.current
</script>

<template>
  <figure data-chart-frame class="my-3 w-full min-w-0">
    <div
      data-chart-scroll
      class="mx-auto w-fit min-w-[min(280px,100%)] max-w-full max-h-[680px] overflow-auto overscroll-contain rounded-lg border border-default px-3 py-2"
    >
      <ChartArtifactContent
        :artifact-ref="artifactRef"
        :artifacts="session.artifacts"
        :artifact-requests="session.artifactRequests"
        inline
        @load-artifact="(ref, chartRef) => chat.loadArtifact(session, ref, chartRef)"
      >
        <template #caption>
          <div data-chart-caption class="mb-2 text-sm font-medium wrap-anywhere">
            {{ title.trim() || 'Chart' }}
          </div>
        </template>
      </ChartArtifactContent>
    </div>
  </figure>
</template>
