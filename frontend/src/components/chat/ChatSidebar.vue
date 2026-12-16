<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { errorMessage, useChatStore } from '@/chat/store'
import type { Conversation } from '@/chat/api'
import ChatUserMenu from './ChatUserMenu.vue'

const props = defineProps<{ mobile: boolean }>()
const chat = useChatStore()
const router = useRouter()
const route = useRoute()
type Action =
  { kind: 'rename' | 'delete'; conversation: Conversation } | { kind: 'delete-all'; ids?: string[] }

const action = ref<Action>()
const dialogOpen = ref(false)
const open = ref(false)
const tab = ref<string | number>('chats')
const tabs = [
  { value: 'chats', label: 'Chats', icon: 'i-lucide-messages-square', slot: 'chats' as const },
  { value: 'artifacts', label: 'Artifacts', icon: 'i-lucide-layers', slot: 'artifacts' as const },
]
const menu = { title: 'Tomtera', 'onAfter:leave': finishMenuClose }
let afterMenuClose: (() => void) | undefined
const title = ref('')
const error = ref('')
const saving = ref(false)
let dialogTrigger: HTMLElement | null = null

watch(open, (isOpen) => {
  if (isOpen) tab.value = 'chats'
})
watch(
  () => props.mobile,
  (mobile) => {
    if (!mobile) open.value = false
  },
)

function closeMobileMenu(action: () => void) {
  const session = chat.current
  afterMenuClose = () => {
    if (chat.current === session) action()
  }
  open.value = false
}

function finishMenuClose() {
  const action = afterMenuClose
  afterMenuClose = undefined
  if (action) void nextTick(action)
}

function updateChatTitle(event: PointerEvent, title: string) {
  const link = event.currentTarget
  if (!(link instanceof HTMLElement)) return

  const label = link.querySelector('[data-slot="label"]')
  if (label && label.scrollWidth > label.clientWidth) {
    link.title = title
  } else {
    link.removeAttribute('title')
  }
}

async function begin(operation: Action) {
  if (action.value) return
  const triggerId = document.activeElement
    ?.closest('[role="menu"]')
    ?.getAttribute('aria-labelledby')
  dialogTrigger = triggerId ? document.getElementById(triggerId) : null
  if (open.value) {
    open.value = false
    await nextTick()
  }
  title.value = operation.kind === 'rename' ? operation.conversation.title : ''
  error.value = ''
  action.value = operation
  dialogOpen.value = true
}

function finishClose() {
  action.value = undefined
  if (dialogTrigger?.getClientRects().length) dialogTrigger.focus({ preventScroll: true })
  dialogTrigger = null
}

async function removeConversation(id: string) {
  await chat.remove(id)
  if (router.currentRoute.value.params.id === id) await router.replace({ name: 'new-chat' })
}

async function confirm() {
  const operation = action.value
  if (!operation || saving.value || (operation.kind === 'rename' && !title.value.trim())) return
  saving.value = true
  error.value = ''
  try {
    if (operation.kind === 'delete-all') {
      await chat.loadList()
      if (chat.listError) {
        error.value = chat.listError
        return
      }
      const ids = chat.conversations
        .map(({ id }) => id)
        .filter((id) => !operation.ids || operation.ids.includes(id))

      const failed: string[] = []
      for (const id of ids) {
        try {
          await removeConversation(id)
        } catch {
          failed.push(id)
        }
      }
      if (failed.length) {
        const deleted = ids.length - failed.length
        operation.ids = failed
        error.value = `${deleted} deleted. ${failed.length} could not be deleted.`
        return
      }
    } else if (operation.kind === 'rename') {
      await chat.rename(operation.conversation.id, title.value.trim())
    } else {
      await removeConversation(operation.conversation.id)
    }
    dialogOpen.value = false
  } catch (reason) {
    error.value = errorMessage(reason)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UDashboardSidebar
    id="conversations"
    v-model:open="open"
    collapsible
    :collapsed-size="4"
    toggle-side="right"
    :menu="menu"
    class="w-(--nova-sidebar-width) bg-muted/40 data-[collapsed=true]:w-(--width) motion-safe:transition-[width] motion-safe:duration-200"
    :ui="{
      header: 'min-w-0 justify-center gap-2 sm:px-4',
      body: 'min-h-0 gap-0 overflow-hidden sm:px-4',
      footer: 'h-16 min-w-0 p-0 sm:px-0',
      content: 'divide-y-0',
    }"
  >
    <template #header="{ collapsed }">
      <div v-if="!collapsed" class="flex min-w-0 items-center gap-2.5">
        <UIcon name="i-lucide-sparkles" class="size-7 shrink-0 text-primary" />

        <span class="truncate text-xl font-semibold tracking-tight text-highlighted">
          Tomtera
        </span>
      </div>

      <UTooltip v-if="!mobile" :text="collapsed ? 'Expand sidebar' : 'Collapse sidebar'">
        <UDashboardSidebarCollapse square class="shrink-0" :class="{ 'ms-auto': !collapsed }" />
      </UTooltip>
    </template>

    <template #default="{ collapsed }">
      <UTabs
        :model-value="mobile ? tab : 'chats'"
        :items="tabs"
        variant="pill"
        color="primary"
        :unmount-on-hide="false"
        class="min-h-0 flex-1 items-stretch gap-0 lg:contents"
        :ui="{
          list: 'mb-4 shrink-0 lg:hidden',
          trigger: 'flex-1',
          content: 'flex min-h-0 flex-1 flex-col data-[state=inactive]:hidden lg:contents',
        }"
        @update:model-value="tab = $event"
      >
        <template #chats>
          <div class="flex shrink-0 justify-center">
            <UTooltip text="New chat" :disabled="!collapsed">
              <UButton
                :to="{ name: 'new-chat' }"
                icon="i-lucide-plus"
                :label="collapsed ? undefined : 'New chat'"
                aria-label="New chat"
                color="primary"
                size="lg"
                :variant="mobile ? 'ghost' : 'solid'"
                :block="!collapsed"
                :square="collapsed"
                class="shrink-0 overflow-hidden"
                :class="mobile && 'justify-start gap-2 px-2 text-sm font-medium'"
                :ui="{ label: 'truncate' }"
                @click="open = false"
              />
            </UTooltip>
          </div>

          <template v-if="!collapsed">
            <p
              v-if="chat.conversations.length"
              class="mt-6 mb-2 truncate px-2.5 text-xs font-medium text-muted"
            >
              Recent chats
            </p>
            <div
              class="min-h-0 flex-1 overflow-y-auto overscroll-contain lg:-me-4 lg:pe-4"
              :class="{ 'pt-6': chat.listError && !chat.conversations.length }"
            >
              <UAlert
                v-if="chat.listError"
                role="alert"
                color="error"
                variant="soft"
                :description="chat.listError"
                :actions="[
                  {
                    label: 'Retry',
                    color: 'error',
                    size: 'xs',
                    class: 'ms-auto',
                    variant: 'outline',
                    onClick: () => chat.loadList(),
                  },
                ]"
              />
              <div
                v-if="chat.listLoading && !chat.conversations.length"
                aria-label="Loading conversations"
                class="space-y-1"
              >
                <USkeleton v-for="line in 3" :key="line" class="h-9" />
              </div>
              <div
                v-else-if="!chat.listError && !chat.conversations.length"
                class="mt-6 flex flex-col items-center gap-2 text-sm text-muted"
              >
                <UIcon name="i-lucide-messages-square" class="size-5" aria-hidden="true" />
                <p>No chats yet</p>
              </div>

              <nav
                v-if="chat.conversations.length"
                aria-label="Conversations"
                :class="{ 'mt-2': chat.listError }"
              >
                <ul class="space-y-1">
                  <li
                    v-for="item in chat.conversations"
                    :key="item.id"
                    class="group relative flex min-w-0 items-center overflow-hidden rounded-md transition-colors hover:bg-elevated focus-within:bg-elevated has-aria-[current=page]:bg-elevated"
                  >
                    <UButton
                      :to="{ name: 'chat', params: { id: item.id } }"
                      :label="item.title"
                      :aria-current="route.params.id === item.id ? 'page' : undefined"
                      color="neutral"
                      size="lg"
                      variant="ghost"
                      active-variant="ghost"
                      class="min-w-0 flex-1 justify-start bg-transparent ps-2.5 pe-9 hover:bg-transparent focus-visible:-outline-offset-2"
                      :ui="{ label: 'truncate' }"
                      @pointerenter="updateChatTitle($event, item.title)"
                      @click="open = false"
                    />
                    <div class="absolute end-1 grid place-items-center">
                      <span
                        v-if="chat.activeRuns.has(item.id.toLowerCase())"
                        class="pointer-events-none absolute inset-0 grid place-items-center group-hover:opacity-0 group-has-[:focus-visible]:opacity-0 group-has-data-[state=open]:opacity-0"
                      >
                        <UIcon
                          name="i-lucide-loader-circle"
                          class="size-4 shrink-0 animate-spin text-primary"
                          aria-hidden="true"
                        />
                        <span class="sr-only">Agent is working</span>
                      </span>
                      <UDropdownMenu
                        :modal="false"
                        :items="[
                          {
                            label: 'Rename',
                            icon: 'i-lucide-pencil',
                            onSelect: () => begin({ kind: 'rename', conversation: item }),
                          },
                          {
                            label: 'Delete',
                            icon: 'i-lucide-trash',
                            color: 'error',
                            onSelect: () => begin({ kind: 'delete', conversation: item }),
                          },
                        ]"
                        :content="{ align: 'start' }"
                        :ui="{ content: 'min-w-40' }"
                      >
                        <UButton
                          icon="i-lucide-ellipsis"
                          :aria-label="`Actions for ${item.title}`"
                          color="neutral"
                          variant="ghost"
                          size="sm"
                          class="group-hover:translate-x-0 group-hover:opacity-100 group-has-[:focus-visible]:translate-x-0 group-has-[:focus-visible]:opacity-100 data-[state=open]:translate-x-0 data-[state=open]:opacity-100 focus-visible:-outline-offset-2 motion-safe:transition-[translate,opacity] hover:bg-transparent active:bg-transparent"
                          :class="
                            chat.activeRuns.has(item.id.toLowerCase())
                              ? 'opacity-0'
                              : 'opacity-100 [@media(hover:hover)]:translate-x-full [@media(hover:hover)]:opacity-0'
                          "
                        />
                      </UDropdownMenu>
                    </div>
                  </li>
                </ul>
              </nav>
            </div>
          </template>
        </template>

        <template #artifacts>
          <slot
            v-if="mobile"
            name="artifacts"
            :active="open && tab === 'artifacts'"
            :close="closeMobileMenu"
          />
        </template>
      </UTabs>
    </template>

    <template #footer="{ collapsed }">
      <div class="flex w-full min-w-0 justify-center" :class="collapsed ? 'px-2' : 'px-4'">
        <ChatUserMenu
          :collapsed="collapsed"
          :can-delete="chat.conversations.length > 0 && !saving"
          @delete-all="begin({ kind: 'delete-all' })"
        />
      </div>
    </template>
  </UDashboardSidebar>

  <UModal
    :open="dialogOpen"
    :title="
      action?.kind === 'rename'
        ? 'Rename conversation'
        : action?.kind === 'delete-all'
          ? 'Delete all chats?'
          : 'Delete conversation?'
    "
    :description="
      action?.kind === 'rename'
        ? 'Enter a new title.'
        : action?.kind === 'delete-all'
          ? 'Permanently delete your conversations and their saved messages.'
          : action?.conversation.title || 'Confirm deletion.'
    "
    :dismissible="!saving"
    :close="{ disabled: saving }"
    @after:leave="finishClose"
    @update:open="
      (open) => {
        if (!open && !saving) dialogOpen = false
      }
    "
  >
    <template #body>
      <form class="space-y-4" @submit.prevent="confirm">
        <UFormField v-if="action?.kind === 'rename'" label="Title">
          <UInput v-model="title" autofocus required class="w-full" />
        </UFormField>
        <p v-else-if="action?.kind === 'delete'" class="text-sm text-muted">
          The conversation and its saved messages will be deleted.
        </p>
        <UAlert v-if="error" role="alert" color="error" variant="soft" :description="error" />
        <div class="flex justify-end gap-2">
          <UButton
            label="Cancel"
            color="neutral"
            variant="ghost"
            :disabled="saving"
            @click="dialogOpen = false"
          />
          <UButton
            type="submit"
            :label="
              action?.kind === 'rename'
                ? 'Save'
                : action?.kind === 'delete-all'
                  ? 'Delete all chats'
                  : 'Delete'
            "
            :color="action?.kind === 'rename' ? 'primary' : 'error'"
            variant="solid"
            :loading="saving"
            :disabled="action?.kind === 'rename' && !title.trim()"
          />
        </div>
      </form>
    </template>
  </UModal>
</template>
