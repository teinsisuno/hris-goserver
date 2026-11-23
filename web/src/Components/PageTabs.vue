<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

/**
 * Tab halaman — dipasang **di atas judul halaman** (sebelum `ui-page-head`).
 *
 * Ukuran dari token `app.css` (uistyle.md §4.10), jangan ditulis manual:
 *   --tab-h        40px (h-10) — tinggi pita tab
 *   --tab-btn-h    48px (h-12) — tinggi tombol tab, tepi bawahnya = garis pita
 *   --tab-border    2px        — border/indikator tombol tab
 *   --tab-strip-h  40px        — tinggi pita + tombol pada varian `strip`
 *
 * Tab aktif bisa dikelola dua cara:
 *   1. `v-model` — disimpan di state halaman (tab murni tampilan).
 *   2. `query`   — hidup di alamat halaman, mis. `?tab=ringkasan`. Dipakai bila
 *      tab harus ikut tautan yang dibagikan & selamat dari muat ulang
 *      (pola sama dengan tab work_base — dokumen 02 §4.6).
 *
 * Bentuk pita dipilih lewat prop `variant`. Yang `strip` untuk tab yang
 * jumlahnya banyak dan tiap tab adalah halaman sendiri (mis. tab per work base
 * di Data Karyawan): pitanya rata tepi di bawah topbar dan ikut menempel saat
 * digulir. Halaman tab lain tidak ikut berubah karena varian ini opt-in.
 *
 * Contoh bentuk `tabs`:
 *   ['Ringkasan', 'Detail']
 *   [{ key: 'ringkasan', label: 'Ringkasan', icon: 'bx bx-list-ul', count: 12 }]
 */
const props = defineProps({
  tabs: { type: Array, default: () => [] },
  modelValue: { type: [String, Number], default: null },
  // Nama query di alamat halaman, mis. 'tab'. Kosong = tab tidak ditulis ke URL.
  query: { type: String, default: null },
  ariaLabel: { type: String, default: 'Tab halaman' },
  // 'default' = pita dalam alur halaman; 'strip' = pita penuh (uistyle.md §4.10).
  variant: { type: String, default: 'default' },
})

const emit = defineEmits(['update:modelValue', 'change'])

const route = useRoute()
const router = useRouter()

// Bentuk ringkas (`['Ringkasan']`) dan bentuk objek disamakan di sini.
const items = computed(() =>
  props.tabs.map((tab, index) => {
    const raw = tab !== null && typeof tab === 'object' ? tab : { key: tab, label: tab }
    const key = String(raw.key ?? raw.value ?? index)

    return {
      key,
      label: raw.label ?? raw.title ?? key,
      icon: raw.icon ?? null,
      count: raw.count ?? null,
      disabled: Boolean(raw.disabled),
    }
  }),
)

const urlKey = computed(() => {
  if (!props.query) return null
  const value = route.query[props.query]
  const single = Array.isArray(value) ? value[0] : value
  return single == null || single === '' ? null : String(single)
})

const activeKey = computed(() => {
  if (urlKey.value && items.value.some((item) => item.key === urlKey.value)) return urlKey.value
  if (props.modelValue != null) {
    const model = String(props.modelValue)
    if (items.value.some((item) => item.key === model)) return model
  }
  return items.value.find((item) => !item.disabled)?.key ?? null
})

function select(item) {
  if (item.disabled || item.key === activeKey.value) return

  if (props.query) {
    router.replace({ query: { ...route.query, [props.query]: item.key } })
  }

  emit('update:modelValue', item.key)
  emit('change', item.key)
}

// Tab pertama jadi tab aktif saat alamat halaman belum menyebut tab apa pun,
// supaya `?tab=` di URL dan yang tampil tidak pernah berbeda.
watch(
  () => [items.value.map((item) => item.key).join('|'), urlKey.value, props.query],
  () => {
    if (!props.query || !activeKey.value || urlKey.value === activeKey.value) return
    router.replace({ query: { ...route.query, [props.query]: activeKey.value } })
  },
  { immediate: true },
)

// Referensi tombol untuk navigasi papan tuts (←/→/Home/End).
const tabRefs = new Map()
const setTabRef = (el, index) => {
  if (el) tabRefs.set(index, el)
  else tabRefs.delete(index)
}

function onKeydown(event, index) {
  const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
  const isEdge = event.key === 'Home' || event.key === 'End'
  if (!step && !isEdge) return

  const enabled = items.value
    .map((item, position) => ({ item, position }))
    .filter(({ item }) => !item.disabled)
  if (!enabled.length) return

  event.preventDefault()

  const current = enabled.findIndex(({ position }) => position === index)
  const target =
    event.key === 'Home'
      ? enabled[0]
      : event.key === 'End'
        ? enabled[enabled.length - 1]
        : enabled[(current + step + enabled.length) % enabled.length]

  tabRefs.get(target.position)?.focus()
  select(target.item)
}
</script>

<template>
  <div v-if="items.length" class="ui-tabs" :class="{ 'ui-tabs-strip': variant === 'strip' }">
    <div class="ui-tabs-track" role="tablist" :aria-label="ariaLabel">
      <button
        v-for="(item, index) in items"
        :key="item.key"
        :ref="(el) => setTabRef(el, index)"
        type="button"
        role="tab"
        class="ui-tab"
        :class="{ 'ui-tab-active': item.key === activeKey }"
        :aria-selected="item.key === activeKey"
        :disabled="item.disabled"
        :title="item.label"
        @click="select(item)"
        @keydown="onKeydown($event, index)"
      >
        <i v-if="item.icon" :class="[item.icon, 'text-base']" aria-hidden="true"></i>
        <span>{{ item.label }}</span>
        <span v-if="item.count != null" class="ui-tab-count">{{ item.count }}</span>
      </button>
    </div>

    <!-- Aksi kanan (mis. Refresh) — di luar `tablist` supaya isinya tetap murni tab. -->
    <div v-if="$slots.actions" class="ui-tabs-actions ml-3 flex flex-none items-center gap-3">
      <slot name="actions" />
    </div>
  </div>
</template>
