<script setup lang="ts">
import { computed } from 'vue'
import type { DropdownMenuItem } from '@nuxt/ui'
import { useColorMode } from '@nuxt/ui/runtime/vue/stubs/base.js'

const props = defineProps<{ collapsed: boolean; canDelete: boolean }>()
const emit = defineEmits<{ deleteAll: [] }>()

const colorMode = useColorMode()
const modes = [
  { label: 'Light', icon: 'i-lucide-sun', value: 'light' },
  { label: 'Dark', icon: 'i-lucide-moon', value: 'dark' },
  { label: 'System', icon: 'i-lucide-monitor', value: 'system' },
] as const

const items = computed<DropdownMenuItem[][]>(() => [
  [
    { label: 'Profile', icon: 'i-lucide-user', disabled: true },
    {
      label: 'Appearance',
      icon: 'i-lucide-sun',
      ui: { content: 'min-w-40' },
      children: modes.map(({ label, icon, value }) => ({
        label,
        icon,
        type: 'checkbox',
        checked: colorMode.preference === value,
        onSelect(event) {
          event.preventDefault()
          colorMode.preference = value
        },
      })),
    },
  ],
  [
    {
      label: 'Delete all chats',
      icon: 'i-lucide-trash',
      color: 'error',
      disabled: !props.canDelete,
      onSelect: () => emit('deleteAll'),
    },
  ],
  [{ label: 'Log out', icon: 'i-lucide-log-out', disabled: true }],
])
</script>

<template>
  <UDropdownMenu
    :items="items"
    :content="{ side: 'top', align: 'start', collisionPadding: 8 }"
    :ui="{ content: 'min-w-68' }"
  >
    <UButton
      aria-label="User menu"
      color="neutral"
      variant="ghost"
      :block="!collapsed"
      :square="collapsed"
      :trailing-icon="collapsed ? undefined : 'i-lucide-chevrons-up-down'"
      class="min-w-0 data-[state=open]:bg-elevated"
      :class="collapsed ? 'size-9 justify-center p-1' : 'h-12 justify-start gap-2.5 p-2'"
      :ui="{ trailingIcon: 'text-muted' }"
    >
      <template #leading>
        <UAvatar
          icon="i-lucide-user"
          :size="collapsed ? 'sm' : 'md'"
          class="bg-primary"
          :ui="{ icon: 'text-inverted' }"
        />
      </template>

      <span v-if="!collapsed" class="flex min-w-0 flex-1 flex-col text-left">
        <span class="truncate text-sm font-medium leading-4"> User </span>

        <span class="truncate text-xs leading-4 text-muted"> Local account </span>
      </span>
    </UButton>
  </UDropdownMenu>
</template>
