<script setup>
/**
 * Wadah gulir mendatar dengan palang gulir di **atas** isinya.
 *
 * Palang gulir bawaan browser selalu berada di bawah isi, jadi pada papan yang
 * lebih lebar daripada halaman ia baru terlihat setelah pengguna menggulir ke
 * dasar papan — padahal justru di situlah penanda bahwa masih ada kolom di
 * sebelah kanan. Komponen ini menggambar palangnya sendiri di atas isi dan
 * menyalin gulirannya dua arah dengan wadah yang sebenarnya.
 *
 * Palang bawaan disembunyikan supaya tidak ada dua palang; roda mouse, geser
 * dua jari, dan tombol panah (wadahnya `tabindex="0"`) tetap bekerja seperti
 * biasa. Karena itu palang di atas ditandai `aria-hidden` — ia pengulang
 * tampilan dari wadah yang sudah bisa digulir sendiri, bukan kontrol terpisah.
 *
 * Isi slot disusun mendatar dan tidak menyusut. Beri lebar tetap pada tiap
 * anaknya (mis. `w-60 shrink-0`), karena wadahnya selebar isi — bukan selebar
 * halaman.
 *
 * Selain palang di atas, tepi kiri/kanan papan berlaku sebagai **zona hover**:
 * menahan penunjuk di sana selama beberapa saat menggeser papan ke arah itu.
 * Zona ini sengaja tidak berupa elemen yang menutupi papan (gradiennya
 * `pointer-events-none`), karena lapisan penangkap hover akan memakan klik dan
 * awal geseran kartu di tepi kolom. Pendeteksiannya lewat `pointermove` pada
 * wadah gulir, jadi kartu di tepi tetap bisa diseret dan dicentang seperti biasa.
 *
 * Contoh:
 *   <HorizontalScroller>
 *     <Kolom v-for="item in items" :key="item.id" class="w-60 shrink-0" />
 *   </HorizontalScroller>
 */
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const props = defineProps({
    // Matikan bila halaman sudah punya kontrol gulir sendiri.
    edgeScroll: { type: Boolean, default: true },
})

const scroller = ref(null)
const content = ref(null)

const viewportWidth = ref(0)
const contentWidth = ref(0)
const scrollLeft = ref(0)
const dragging = ref(false)

// Tepi yang sedang ditahan penunjuk: `'left'`, `'right'`, atau `'none'`.
const hoverEdge = ref('none')
// Kedalaman penunjuk di dalam zona (0 = batas dalam, 1 = tepi) — makin dekat
// tepi makin cepat geserannya.
const edgeDepth = ref(0)

const overflowing = computed(() => contentWidth.value > viewportWidth.value + 1)

const maxScroll = () => Math.max(0, contentWidth.value - viewportWidth.value)

// Lebar thumb mengikuti porsi isi yang terlihat; minimum 3rem supaya tetap
// bisa digenggam walau isinya jauh lebih panjang daripada layar.
const thumbWidth = computed(() => {
    if (!overflowing.value) return 0
    return Math.max(48, (viewportWidth.value / contentWidth.value) * viewportWidth.value)
})

const thumbLeft = computed(() => {
    if (!overflowing.value) return 0
    const travel = viewportWidth.value - thumbWidth.value
    const limit = maxScroll()
    return limit > 0 ? (scrollLeft.value / limit) * travel : 0
})

function measure() {
    const el = scroller.value
    if (!el) return

    viewportWidth.value = el.clientWidth
    contentWidth.value = el.scrollWidth
    scrollLeft.value = el.scrollLeft
}

function onScroll() {
    if (scroller.value) scrollLeft.value = scroller.value.scrollLeft
}

// ── Menggeser palang ────────────────────────────────────────────────────

let origin = null

function startDrag(event) {
    const el = scroller.value
    if (!el || event.button !== 0) return

    origin = { x: event.clientX, scroll: el.scrollLeft }
    dragging.value = true
    window.addEventListener('pointermove', onDrag)
    window.addEventListener('pointerup', stopDrag)
}

function onDrag(event) {
    const el = scroller.value
    if (!el || !origin) return

    const travel = viewportWidth.value - thumbWidth.value
    if (travel <= 0) return

    el.scrollLeft = origin.scroll + ((event.clientX - origin.x) / travel) * maxScroll()
}

function stopDrag() {
    origin = null
    dragging.value = false
    window.removeEventListener('pointermove', onDrag)
    window.removeEventListener('pointerup', stopDrag)
}

/** Klik di rel (bukan di thumb) memindahkan tampilan ke titik yang diklik. */
function jumpTo(event) {
    const el = scroller.value
    if (!el) return

    const rect = event.currentTarget.getBoundingClientRect()
    const travel = rect.width - thumbWidth.value
    if (travel <= 0) return

    const ratio = (event.clientX - rect.left - thumbWidth.value / 2) / travel
    el.scrollLeft = Math.min(Math.max(ratio, 0), 1) * maxScroll()
}

// ── Pemantauan ukuran ───────────────────────────────────────────────────
// Lebar isi berubah saat kolom bertambah/berkurang (ganti tab, data selesai
// dimuat) dan lebar layar berubah saat jendela diubah. Keduanya harus diukur
// ulang, kalau tidak panjang palangnya salah.

let observer = null

onMounted(() => {
    measure()
    window.addEventListener('resize', measure)

    observer = new ResizeObserver(measure)
    if (scroller.value) observer.observe(scroller.value)
    if (content.value) observer.observe(content.value)
})

onBeforeUnmount(() => {
    stopDrag()
    stopEdgeScroll()
    window.removeEventListener('resize', measure)
    observer?.disconnect()
})

// ── Zona hover tepi kiri/kanan ──────────────────────────────────────────
//
// Lebar zona sengaja sedang (2,5rem): cukup untuk ditahan tanpa harus
// menempelkan kursor ke piksel terakhir, tetapi tidak memakan area baca kolom
// paling tepi. Kecepatan dasar 4px/frame supaya papan langsung bergerak begitu
// zona dimasuki — bukan menunggu penunjuk hampir menyentuh tepi.
const EDGE_ZONE = 40
const EDGE_MIN_SPEED = 4
const EDGE_MAX_SPEED = 18

let edgeFrame = null

function stopEdgeScroll() {
    hoverEdge.value = 'none'
    edgeDepth.value = 0

    if (edgeFrame !== null) {
        cancelAnimationFrame(edgeFrame)
        edgeFrame = null
    }
}

function onEdgePointerMove(event) {
    const el = scroller.value

    if (!props.edgeScroll || !overflowing.value || !el) return stopEdgeScroll()

    // Layar sentuh sudah punya geser dua jari; zona hover hanya untuk penunjuk.
    if (event.pointerType === 'touch') return stopEdgeScroll()

    const rect = el.getBoundingClientRect()
    if (rect.width === 0) return stopEdgeScroll()

    const x = event.clientX - rect.left
    const zone = Math.min(EDGE_ZONE, rect.width / 4)

    if (x <= zone) {
        hoverEdge.value = 'left'
        edgeDepth.value = 1 - Math.max(x, 0) / zone
    } else if (x >= rect.width - zone) {
        hoverEdge.value = 'right'
        edgeDepth.value = 1 - Math.max(rect.width - x, 0) / zone
    } else {
        return stopEdgeScroll()
    }

    if (edgeFrame === null) edgeFrame = requestAnimationFrame(tickEdgeScroll)
}

function tickEdgeScroll() {
    edgeFrame = null

    const el = scroller.value
    if (!el || hoverEdge.value === 'none') return stopEdgeScroll()

    const direction = hoverEdge.value === 'left' ? -1 : 1
    const speed = EDGE_MIN_SPEED + edgeDepth.value * (EDGE_MAX_SPEED - EDGE_MIN_SPEED)
    const before = el.scrollLeft

    el.scrollLeft = before + direction * speed

    // Sampai di ujung: gulirannya tidak bergerak lagi, jadi zona berhenti
    // berdenyut alih-alih berputar tanpa hasil.
    if (Math.abs(el.scrollLeft - before) < 1) return stopEdgeScroll()

    edgeFrame = requestAnimationFrame(tickEdgeScroll)
}
</script>

<template>
    <div class="space-y-2">
        <div
            v-if="overflowing"
            class="relative h-2 rounded-full bg-(--bg-elevated) cursor-pointer"
            aria-hidden="true"
            @pointerdown="jumpTo"
        >
            <div
                class="absolute inset-y-0 rounded-full touch-none transition-colors"
                :class="dragging ? 'bg-(--text-soft)' : 'bg-(--border-strong) hover:bg-(--text-soft)'"
                :style="{ width: `${thumbWidth}px`, transform: `translateX(${thumbLeft}px)` }"
                @pointerdown.stop="startDrag"
            />
        </div>

        <div class="relative">
            <div
                ref="scroller"
                class="no-native-bar overflow-x-auto focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-(--primary-glow)"
                tabindex="0"
                @scroll="onScroll"
                @pointermove="onEdgePointerMove"
                @pointerleave="stopEdgeScroll"
            >
                <div ref="content" class="flex w-max items-stretch gap-3">
                    <slot />
                </div>
            </div>

            <!-- Penanda zona tepi: hanya tampil selama penunjuk menahannya, dan
                 tidak pernah menangkap pointer (lihat catatan di atas). -->
            <div
                class="pointer-events-none absolute inset-y-0 left-0 flex w-10 items-center justify-center bg-gradient-to-r from-(--bg-main) to-transparent transition-opacity duration-150"
                :class="hoverEdge === 'left' ? 'opacity-100' : 'opacity-0'"
                aria-hidden="true"
            >
                <i class="bx bx-chevron-left text-2xl text-(--primary)"></i>
            </div>
            <div
                class="pointer-events-none absolute inset-y-0 right-0 flex w-10 items-center justify-center bg-gradient-to-l from-(--bg-main) to-transparent transition-opacity duration-150"
                :class="hoverEdge === 'right' ? 'opacity-100' : 'opacity-0'"
                aria-hidden="true"
            >
                <i class="bx bx-chevron-right text-2xl text-(--primary)"></i>
            </div>
        </div>
    </div>
</template>

<style scoped>
/* Palang bawaan disembunyikan — palang di atas yang menggantikannya. */
.no-native-bar {
    scrollbar-width: none;
}

.no-native-bar::-webkit-scrollbar {
    display: none;
}
</style>
