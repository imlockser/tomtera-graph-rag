<script setup lang="ts">
import { computed } from 'vue'
import ChatMarkdown from './ChatMarkdown.vue'

const props = defineProps<{ data: Record<string, unknown> }>()
const json = computed(() => JSON.stringify(props.data, null, 2))
</script>

<template>
  <ChatMarkdown
    :text="json"
    :code-block="{
      copy: false,
      ui: {
        root: 'my-0',
        base: 'overflow-visible whitespace-pre wrap-normal font-mono',
      },
    }"
  />
</template>
