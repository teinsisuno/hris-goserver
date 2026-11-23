<template>
  <div>
    <div v-if="showSearch || hasHeaderSlot" class="flex items-center justify-between mb-3">
      <div v-if="showSearch" class="relative w-64">
        <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
          <svg xmlns="http://www.w3.org/2000/svg" class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" />
          </svg>
        </div>
        <input
          v-model="searchQuery"
          type="text"
          placeholder="Cari..."
          class="w-full pl-10 pr-3 py-2 text-sm rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) placeholder:text-(--text-soft) focus:outline-none focus:ring-2 focus:ring-(--primary)/25 focus:border-(--primary) transition-colors"
        />
      </div>
      <div class="text-sm text-(--text-muted)">
        {{ filteredItems.length }} data
      </div>
    </div>

    <!-- Tinggi area scroll tabel = token --table-max-h (uistyle.md §10):
         di 1366 × 768 ≈ 512px, jadi 12–13 baris terlihat sekaligus. -->
    <div class="overflow-auto max-h-[var(--table-max-h)] relative">
      <table class="w-full border-collapse">
        <thead class="sticky top-0 z-10 bg-(--bg-elevated) shadow-sm">
          <tr>
            <th v-if="selectable" class="px-[var(--row-px)] py-[var(--row-py)] text-left text-xs font-semibold text-(--text-muted) uppercase tracking-wider w-10">
              <input
                type="checkbox"
                :checked="allSelected"
                @change="toggleAll"
                class="rounded border border-(--border-soft) text-(--primary) focus:ring-(--primary)"
              />
            </th>
            <th
              v-for="header in headers"
              :key="header.key"
              :class="headerClasses(header)"
              :style="header.width ? { width: header.width } : {}"
              @click="header.sortable !== false && handleSort(header)"
            >
              <slot :name="`header.${header.key}`" :header="header">
                <span :class="header.sortable !== false ? 'cursor-pointer select-none inline-flex items-center gap-1' : ''">
                  {{ header.label }}
                  <span v-if="header.sortable !== false" class="inline-flex flex-col">
                    <svg
                      :class="sortKey === header.key && sortDirection === 'asc' ? 'text-(--primary)' : 'text-(--text-soft)'"
                      xmlns="http://www.w3.org/2000/svg"
                      class="h-2.5 w-2.5 -mb-0.5"
                      viewBox="0 0 24 24"
                      fill="currentColor"
                      stroke="none"
                    >
                      <path d="M12 8l-6 6h12z" />
                    </svg>
                    <svg
                      :class="sortKey === header.key && sortDirection === 'desc' ? 'text-(--primary)' : 'text-(--text-soft)'"
                      xmlns="http://www.w3.org/2000/svg"
                      class="h-2.5 w-2.5"
                      viewBox="0 0 24 24"
                      fill="currentColor"
                      stroke="none"
                    >
                      <path d="M12 16l6-6H6z" />
                    </svg>
                  </span>
                </span>
              </slot>
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-if="loading">
            <tr v-for="i in 5" :key="'skeleton-' + i" class="border-b border-(--border-soft)">
              <td v-if="selectable" class="px-[var(--row-px)] py-[var(--row-py)]">
                <div class="h-4 w-4 bg-(--bg-elevated) rounded animate-pulse" />
              </td>
              <td v-for="header in headers" :key="header.key" class="px-[var(--row-px)] py-[var(--row-py)]">
                <div class="h-4 bg-(--bg-elevated) rounded animate-pulse w-3/4" />
              </td>
            </tr>
          </template>
          <template v-else-if="filteredItems.length === 0">
            <tr class="border-b border-(--border-soft)">
              <td :colspan="colspan" class="px-4 py-12 text-center">
                <div class="flex flex-col items-center justify-center text-(--text-muted)">
                  <svg xmlns="http://www.w3.org/2000/svg" class="h-10 w-10 mb-3 opacity-40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
                    <polyline points="14 2 14 8 20 8" />
                  </svg>
                  <span class="text-sm">{{ emptyText }}</span>
                </div>
              </td>
            </tr>
          </template>
          <template v-else>
            <template v-for="item in filteredItems" :key="item.id ?? item[headers[0]?.key]">
              <tr :class="rowClasses" @click="handleRowClick(item)">
                <td v-if="selectable" class="px-[var(--row-px)] py-[var(--row-py)]" @click.stop>
                  <input
                    type="checkbox"
                    :checked="isSelected(item)"
                    @change="toggleItem(item)"
                    class="rounded border border-(--border-soft) text-(--primary) focus:ring-(--primary)"
                  />
                </td>
                <td
                  v-for="header in headers"
                  :key="header.key"
                  :class="cellClasses(header)"
                >
                  <slot :name="`item.${header.key}`" :item="item" :value="item[header.key]">
                    {{ item[header.key] }}
                  </slot>
                </td>
              </tr>

              <!-- Baris anak: tabel berjenjang seperti ul > li (dokumen 03.5).
                   Tanpa prop `subItems`, blok ini tidak pernah dirender. -->
              <tr
                v-for="(sub, subIndex) in resolveSubItems(item)"
                :key="`sub-${item.id ?? item[headers[0]?.key]}-${sub.id ?? subIndex}`"
                :class="subRowClasses"
              >
                <td v-if="selectable" class="px-[var(--row-px)] py-1"></td>
                <td
                  v-for="header in headers"
                  :key="header.key"
                  :class="cellClasses(header)"
                >
                  <slot :name="`subrow.${header.key}`" :sub="sub" :item="item" :value="sub[header.key]">
                    {{ sub[header.key] }}
                  </slot>
                </td>
              </tr>
            </template>
          </template>
        </tbody>
      </table>
    </div>

    <!-- Pagination Controls -->
    <div v-if="pagination && pagination.last_page > 1" class="flex items-center justify-between px-3 py-2 border-t border-(--border-soft) bg-(--bg-card)">
      <div class="text-sm text-(--text-muted)">
        Halaman {{ pagination.current_page }} dari {{ pagination.last_page }} (Total: {{ pagination.total }} data)
      </div>
      <div class="flex gap-1">
        <button 
          @click="emit('page-change', pagination.current_page - 1)" 
          :disabled="pagination.current_page <= 1"
          class="px-3 py-1 text-sm border border-(--border-soft) rounded hover:bg-(--bg-elevated) disabled:opacity-50 disabled:cursor-not-allowed transition-colors text-(--text-main)">
          Sebelumnya
        </button>
        <button 
          @click="emit('page-change', pagination.current_page + 1)" 
          :disabled="pagination.current_page >= pagination.last_page"
          class="px-3 py-1 text-sm border border-(--border-soft) rounded hover:bg-(--bg-elevated) disabled:opacity-50 disabled:cursor-not-allowed transition-colors text-(--text-main)">
          Selanjutnya
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'

const props = defineProps({
  headers: { type: Array, required: true },
  items: { type: Array, required: true },
  loading: { type: Boolean, default: false },
  emptyText: { type: String, default: 'Tidak ada data' },
  selectable: { type: Boolean, default: false },
  selected: { type: Array, default: () => [] },
  showSearch: { type: Boolean, default: false },
  pagination: { type: Object, default: null },
  /**
   * Pengurutan dikerjakan **server** (mis. saat tabel berpaginasi di server):
   * tabel tetap menampilkan panah dan mengirim `sort`, tetapi **tidak** menyusun
   * ulang baris di peramban — yang tampil hanya satu halaman, jadi mengurutkannya
   * di sini akan mengurutkan halaman itu saja dan tampak tidak konsisten.
   */
  serverSort: { type: Boolean, default: false },
  /**
   * Baris anak per baris induk. Boleh nama kolom, array, atau fungsi
   * `(item) => []`. Dipakai tabel berjenjang (work base → lokasi absensi).
   */
  subItems: { type: [Function, String, Array], default: null },
})

const emit = defineEmits(['update:selected', 'sort', 'rowClick', 'page-change'])

const searchQuery = ref('')
const sortKey = ref('')
const sortDirection = ref('asc')

const colspan = computed(() => {
  return props.selectable ? props.headers.length + 1 : props.headers.length
})

const hasHeaderSlot = computed(() => {
  return false
})

const filteredItems = computed(() => {
  let items = [...props.items]

  if (searchQuery.value) {
    const q = searchQuery.value.toLowerCase()
    // Baris induk ikut tampil bila salah satu baris anaknya cocok.
    items = items.filter((item) => matchesSearch(item, q) || resolveSubItems(item).some((sub) => matchesSearch(sub, q)))
  }

  if (sortKey.value && ! props.serverSort) {
    items.sort((a, b) => {
      const aVal = a[sortKey.value]
      const bVal = b[sortKey.value]
      if (aVal == null) return 1
      if (bVal == null) return -1
      const compare = aVal < bVal ? -1 : aVal > bVal ? 1 : 0
      return sortDirection.value === 'desc' ? -compare : compare
    })
  }

  return items
})

function matchesSearch(row, query) {
  if (! row) return false
  return props.headers.some((header) => {
    const val = row[header.key]
    return val != null && String(val).toLowerCase().includes(query)
  })
}

function resolveSubItems(item) {
  const source = props.subItems
  if (! source) return []

  const value = typeof source === 'function'
    ? source(item)
    : (Array.isArray(source) ? source : item?.[source])

  return Array.isArray(value) ? value : []
}

const allSelected = computed(() => {
  if (filteredItems.value.length === 0) return false
  return filteredItems.value.every((item) => isSelected(item))
})

const rowClasses = computed(() => {
  return 'border-b border-(--border-soft) hover:bg-(--bg-elevated)/50 transition-colors'
})

const subRowClasses = computed(() => {
  return 'border-b border-(--border-soft) bg-(--bg-elevated)/40 text-(--text-muted)'
})

function isSelected(item) {
  return props.selected.some((s) => {
    if (s.id !== undefined && item.id !== undefined) return s.id === item.id
    return JSON.stringify(s) === JSON.stringify(item)
  })
}

function toggleAll() {
  if (allSelected.value) {
    emit('update:selected', [])
  } else {
    emit('update:selected', [...filteredItems.value.map((item) => ({ ...item }))])
  }
}

function toggleItem(item) {
  const current = [...props.selected]
  if (isSelected(item)) {
    emit('update:selected', current.filter((s) => {
      if (s.id !== undefined && item.id !== undefined) return s.id !== item.id
      return JSON.stringify(s) !== JSON.stringify(item)
    }))
  } else {
    current.push({ ...item })
    emit('update:selected', current)
  }
}

function handleSort(header) {
  if (header.sortable === false) return
  if (sortKey.value === header.key) {
    sortDirection.value = sortDirection.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = header.key
    sortDirection.value = 'asc'
  }
  emit('sort', { key: sortKey.value, direction: sortDirection.value })
}

function handleRowClick(item) {
  emit('rowClick', item)
}

function headerClasses(header) {
  const base = 'px-[var(--row-px)] py-[var(--row-py)] text-left text-xs font-semibold text-(--text-muted) uppercase tracking-wider'
  const align = header.align ? `text-${header.align}` : 'text-left'
  const sortable = header.sortable !== false ? 'cursor-pointer select-none' : ''
  return `${base} ${align} ${sortable}`
}

function cellClasses(header) {
  const base = 'px-[var(--row-px)] py-[var(--row-py)] text-sm text-(--text-main)'
  const align = header.align ? `text-${header.align}` : 'text-left'
  return `${base} ${align}`
}
</script>
