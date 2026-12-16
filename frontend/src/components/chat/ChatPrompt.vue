<script setup lang="ts">
import { useId } from 'vue'

defineProps<{
  status: 'ready' | 'submitted' | 'streaming'
  disabled: boolean
  readonly: boolean
  accepted: boolean
  starting: boolean
  stopping: boolean
  reconnecting: boolean
  error?: string
  recovery?: 'reconnect' | 'retry'
}>()

const input = defineModel<string>({ required: true })
const emit = defineEmits<{ send: []; stop: []; reconnect: [] }>()
const helpId = useId()
</script>

<template>
  <div v-if="error" class="mb-2 rounded-lg bg-default/40 backdrop-blur-md dark:bg-default/60">
    <UAlert
      role="alert"
      color="error"
      variant="soft"
      :description="error"
      :actions="
        recovery
          ? [
              {
                label: recovery === 'reconnect' ? 'Reconnect' : 'Retry send',
                color: 'error',
                size: 'xs',
                class: 'ms-auto',
                variant: 'outline',
                onClick: () => (recovery === 'reconnect' ? emit('reconnect') : emit('send')),
              },
            ]
          : undefined
      "
    />
  </div>
  <p v-if="reconnecting || stopping" class="mb-2 text-sm text-muted" role="status">
    {{ stopping ? 'Stopping response…' : 'Reconnecting…' }}
  </p>
  <UChatPrompt
    v-model="input"
    :readonly="readonly"
    variant="outline"
    placeholder="Message the agent…"
    aria-label="Message the agent"
    :aria-describedby="helpId"
    :status="status"
    :autofocus="false"
    :rows="1"
    :maxrows="6"
    autoresize
    class="flex-row items-end bg-default/40 dark:bg-default/60 before:backdrop-blur-md -mx-[10px] w-[calc(100%_+_20px)] p-2"
    :ui="{
      body: 'min-w-0 flex-1',
      footer: 'shrink-0',
    }"
    :submit-on-enter="!disabled"
    @submit="
      () => {
        if (!disabled) emit('send')
      }
    "
  >
    <template #footer>
      <span :id="helpId" class="sr-only">Enter to send, Shift and Enter for a new line.</span>
      <UChatPromptSubmit
        color="primary"
        variant="solid"
        :status="accepted ? status : 'ready'"
        :disabled="disabled || !input.trim()"
        :loading="stopping || starting"
        @stop="emit('stop')"
      />
    </template>
  </UChatPrompt>
</template>
