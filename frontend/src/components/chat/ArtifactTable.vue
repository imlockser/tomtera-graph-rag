<script setup lang="ts">
import { computed } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import { record } from '@/chat/events'

const props = defineProps<{ data: Record<string, unknown> }>()

type Row = Record<string, unknown>

const table = computed(() => {
  const fields: unknown = record(props.data.schema)?.fields
  const source: unknown = props.data.data
  if (!Array.isArray(fields) || !fields.length || !Array.isArray(source)) return

  const names = new Set<string>()
  const columns: TableColumn<Row>[] = []
  for (const field of fields) {
    const column = record(field)
    if (
      typeof column?.name !== 'string' ||
      !column.name ||
      names.has(column.name) ||
      typeof column.type !== 'string' ||
      !column.type
    ) {
      return
    }

    const name = column.name
    columns.push({
      id: String(columns.length),
      header: () => name,
      accessorFn: (row) => (Object.hasOwn(row, name) ? row[name] : undefined),
      cell: ({ getValue }) => {
        const value = getValue()
        if (value === undefined) return ''
        return typeof value === 'string' ? value : JSON.stringify(value)
      },
    })
    names.add(name)
  }

  const rows = source.map(record)
  if (!rows.every((row): row is Row => row !== undefined)) return
  return { columns, rows }
})
</script>

<template>
  <UTable
    v-if="table"
    :data="table.rows"
    :columns="table.columns"
    empty="No rows."
    :ui="{ root: 'overflow-visible', th: 'whitespace-nowrap', td: 'whitespace-pre' }"
  />
  <UAlert v-else role="alert" color="error" variant="soft" description="Invalid table data." />
</template>
