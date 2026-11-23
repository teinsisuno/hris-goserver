<template>
  <div class="rounded-md border border-(--border-soft) overflow-hidden bg-(--bg-card)">
    <!-- Toolbar: cari alamat / pakai lokasi sendiri -->
    <div class="flex flex-wrap items-center gap-2 p-2 border-b border-(--border-soft)">
      <div class="relative flex-1 min-w-[200px]">
        <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
          <i class="bx bx-search text-lg"></i>
        </span>
        <input
          v-model="searchQuery"
          type="text"
          class="ui-input ui-input-icon"
          placeholder="Cari alamat, mis. Pabrik Kusmajalengka..."
          @keydown.enter.prevent="doSearch"
        />
      </div>
      <BaseButton variant="secondary" size="sm" :loading="searching" @click="doSearch">
        Cari
      </BaseButton>
      <BaseButton variant="secondary" size="sm" :loading="locating" @click="useMyLocation">
        <template #icon-left>
          <i class="bx bx-current-location text-lg"></i>
        </template>
        Lokasi Saya
      </BaseButton>
    </div>

    <!-- Hasil pencarian -->
    <div v-if="searchResults.length" class="max-h-44 overflow-auto border-b border-(--border-soft)">
      <button
        v-for="item in searchResults"
        :key="item.place_id"
        type="button"
        class="w-full flex gap-2 text-left px-3 py-2 text-sm text-(--text-muted) border-b border-(--border-soft) last:border-b-0 hover:bg-(--bg-elevated) hover:text-(--text-main) transition-colors"
        @click="selectResult(item)"
      >
        <i class="bx bx-map-pin text-(--primary) mt-0.5 shrink-0"></i>
        <span>{{ item.display_name }}</span>
      </button>
    </div>

    <!-- Peta -->
    <div ref="mapEl" class="map-canvas h-72 w-full bg-(--bg-elevated)"></div>

    <!-- Info koordinat -->
    <div class="p-3 border-t border-(--border-soft) bg-(--bg-elevated) flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2 mb-1.5">
          <span class="ui-badge ui-badge-neutral">
            <i class="bx bx-target-lock mr-1"></i> {{ latitude }}, {{ longitude }}
          </span>
          <span class="ui-badge ui-badge-neutral">
            <i class="bx bx-circle mr-1"></i> Radius {{ radius }} m
          </span>
        </div>
        <p class="text-xs text-(--text-main) leading-relaxed">
          <i class="bx bx-map-pin text-(--danger) mr-1"></i>{{ address || 'Memuat alamat...' }}
        </p>
        <p class="text-xs text-(--text-soft) mt-1">
          Klik peta atau geser pin untuk memindahkan titik. Lingkaran menunjukkan radius absensi.
        </p>
      </div>

      <div class="flex items-center gap-1 shrink-0">
        <button type="button" class="ui-row-action" title="Salin koordinat" @click="copyCoords">
          <i class="bx bx-copy text-lg"></i>
        </button>
        <button type="button" class="ui-row-action" title="Buka di Google Maps" @click="openInGoogleMaps">
          <i class="bx bxl-google text-lg"></i>
        </button>
        <button type="button" class="ui-row-action" title="Buka di OpenStreetMap" @click="openInOSM">
          <i class="bx bx-map text-lg"></i>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import BaseButton from './BaseButton.vue'
import { useNotificationStore } from '../Stores/notification'

// Vite tidak meniru resolusi path ikon bawaan Leaflet — tanpa ini marker-nya
// hilang dan yang tampil hanya bayangannya.
import markerIcon from 'leaflet/dist/images/marker-icon.png'
import markerIcon2x from 'leaflet/dist/images/marker-icon-2x.png'
import markerShadow from 'leaflet/dist/images/marker-shadow.png'

delete L.Icon.Default.prototype._getIconUrl
L.Icon.Default.mergeOptions({
  iconUrl: markerIcon,
  iconRetinaUrl: markerIcon2x,
  shadowUrl: markerShadow,
})

/**
 * Peta penentu titik absensi (dokumen 03.5) — Leaflet + OpenStreetMap,
 * tanpa API key. Dipakai di modal Tambah/Edit Lokasi.
 */
const props = defineProps({
  latitude: { type: [String, Number], default: -6.833333 },
  longitude: { type: [String, Number], default: 108.233333 },
  radius: { type: [String, Number], default: 100 },
})

const emit = defineEmits(['update:coords'])

const notification = useNotificationStore()

// Titik awal peta = Kusmajalengka, supaya peta tidak mulai di tengah laut.
const DEFAULT_LAT = -6.833333
const DEFAULT_LNG = 108.233333

const mapEl = ref(null)
let map = null
let marker = null
let circle = null

const address = ref('')
const searching = ref(false)
const searchQuery = ref('')
const searchResults = ref([])
const locating = ref(false)

function toNum(value, fallback) {
  const n = parseFloat(value)
  return Number.isFinite(n) ? n : fallback
}

function getLatLng() {
  return [toNum(props.latitude, DEFAULT_LAT), toNum(props.longitude, DEFAULT_LNG)]
}

/** Alamat dari koordinat. Nominatim membatasi laju; kalau gagal, tampilkan koordinat saja. */
async function reverseGeocode(lat, lng) {
  try {
    const url = `https://nominatim.openstreetmap.org/reverse?format=json&lat=${lat}&lon=${lng}&zoom=18&addressdetails=1`
    const res = await fetch(url, { headers: { 'Accept-Language': 'id' } })
    if (!res.ok) throw new Error('reverse gagal')
    const data = await res.json()
    address.value = data.display_name || `${lat.toFixed(6)}, ${lng.toFixed(6)}`
  } catch {
    address.value = `${lat.toFixed(6)}, ${lng.toFixed(6)}`
  }
}

function emitCoords(lat, lng) {
  emit('update:coords', { lat: Number(lat).toFixed(6), lng: Number(lng).toFixed(6) })
}

function themeColor(name, fallback) {
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  return value || fallback
}

onMounted(() => {
  const [lat, lng] = getLatLng()

  map = L.map(mapEl.value, { zoomControl: true }).setView([lat, lng], 16)

  L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
    maxZoom: 19,
    attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
  }).addTo(map)

  const color = themeColor('--primary', '#2563eb')

  marker = L.marker([lat, lng], { draggable: true, autoPan: true }).addTo(map)
  circle = L.circle([lat, lng], {
    radius: toNum(props.radius, 100),
    color,
    fillColor: color,
    fillOpacity: 0.12,
    weight: 2,
  }).addTo(map)

  map.on('click', (e) => {
    marker.setLatLng(e.latlng)
    circle.setLatLng(e.latlng)
    emitCoords(e.latlng.lat, e.latlng.lng)
    reverseGeocode(e.latlng.lat, e.latlng.lng)
  })

  marker.on('dragend', () => {
    const p = marker.getLatLng()
    circle.setLatLng(p)
    emitCoords(p.lat, p.lng)
    reverseGeocode(p.lat, p.lng)
  })

  reverseGeocode(lat, lng)

  // Peta dirender di dalam modal, jadi ukurannya baru benar setelah modal selesai
  // tampil. Tanpa invalidateSize(), petanya tampak terpotong/abu-abu.
  setTimeout(() => map && map.invalidateSize(), 300)
  const observer = new ResizeObserver(() => map && map.invalidateSize())
  observer.observe(mapEl.value)
  map._sizeObserver = observer
})

onBeforeUnmount(() => {
  if (map) {
    map._sizeObserver?.disconnect()
    map.remove()
    map = null
  }
})

function syncFromProps() {
  if (!marker) return

  const lat = toNum(props.latitude, null)
  const lng = toNum(props.longitude, null)
  if (lat === null || lng === null) return

  const current = marker.getLatLng()
  if (Math.abs(current.lat - lat) > 0.000001 || Math.abs(current.lng - lng) > 0.000001) {
    const ll = L.latLng(lat, lng)
    marker.setLatLng(ll)
    circle.setLatLng(ll)
    reverseGeocode(lat, lng)
  }
}

watch(() => [props.latitude, props.longitude], syncFromProps)

watch(() => props.radius, (value) => {
  circle?.setRadius(toNum(value, 100))
})

async function doSearch() {
  const q = searchQuery.value.trim()
  if (!q) {
    searchResults.value = []
    return
  }

  searching.value = true
  try {
    const url = `https://nominatim.openstreetmap.org/search?format=json&q=${encodeURIComponent(q)}&limit=5&addressdetails=1&countrycodes=id`
    const res = await fetch(url, { headers: { 'Accept-Language': 'id' } })
    const data = await res.json()
    searchResults.value = Array.isArray(data) ? data : []
    if (!searchResults.value.length) {
      notification.info('Alamat tidak ditemukan. Coba kata kunci lain.')
    }
  } catch {
    searchResults.value = []
    notification.error('Gagal mencari alamat. Periksa koneksi internet.')
  } finally {
    searching.value = false
  }
}

function selectResult(item) {
  const lat = parseFloat(item.lat)
  const lng = parseFloat(item.lon)

  map.setView([lat, lng], 17)
  marker.setLatLng([lat, lng])
  circle.setLatLng([lat, lng])
  emitCoords(lat, lng)

  address.value = item.display_name
  searchResults.value = []
  searchQuery.value = ''
}

function useMyLocation() {
  if (!navigator.geolocation) {
    notification.error('Browser ini tidak mendukung deteksi lokasi.')
    return
  }

  locating.value = true
  navigator.geolocation.getCurrentPosition(
    (pos) => {
      const { latitude: lat, longitude: lng } = pos.coords
      map.setView([lat, lng], 17)
      marker.setLatLng([lat, lng])
      circle.setLatLng([lat, lng])
      emitCoords(lat, lng)
      reverseGeocode(lat, lng)
      locating.value = false
    },
    (err) => {
      notification.error(`Gagal mendapat lokasi: ${err.message}`)
      locating.value = false
    },
    { enableHighAccuracy: true, timeout: 10000 }
  )
}

function copyCoords() {
  const [lat, lng] = getLatLng()
  navigator.clipboard
    ?.writeText(`${lat}, ${lng}`)
    .then(() => notification.success('Koordinat disalin.'))
    .catch(() => notification.error('Gagal menyalin koordinat.'))
}

function openInGoogleMaps() {
  const [lat, lng] = getLatLng()
  window.open(`https://www.google.com/maps?q=${lat},${lng}`, '_blank')
}

function openInOSM() {
  const [lat, lng] = getLatLng()
  window.open(`https://www.openstreetmap.org/?mlat=${lat}&mlon=${lng}#map=17/${lat}/${lng}`, '_blank')
}
</script>

<style scoped>
/* Kontrol Leaflet punya z-index internal sampai ~1000. Peta ini dipakai di dalam
   modal (z-50), jadi container-nya dibuat jadi stacking context sendiri supaya
   kontrol peta tidak menembus lapisan modal. */
.map-canvas {
  position: relative;
  z-index: 0;
}
</style>

<style>
/* Samakan tampilan atribusi & tombol zoom Leaflet dengan tema aplikasi. */
.leaflet-control-attribution {
  font-size: 10px !important;
  background: var(--bg-card) !important;
  color: var(--text-muted) !important;
}
.leaflet-control-attribution a {
  color: var(--primary) !important;
}
.leaflet-control-zoom a {
  background: var(--bg-card) !important;
  color: var(--text-main) !important;
  border-color: var(--border-soft) !important;
}
.leaflet-control-zoom a:hover {
  background: var(--bg-elevated) !important;
}
</style>
