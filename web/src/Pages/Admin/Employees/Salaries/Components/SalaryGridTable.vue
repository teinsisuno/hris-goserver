<script setup>
import { ref } from 'vue'

/**
 * Grid karyawan × komponen gaji — **hak** saja.
 *
 * Selnya centang, bukan isian angka: halaman ini menjawab "komponen apa yang
 * menjadi hak karyawan ini di periode ini", bukan "berapa nilainya". Angkanya
 * ditulis di halaman Gaji Karyawan, dan template komponen hanya menentukan dari
 * mana angka itu datang — karena itu template ditampilkan sebagai keterangan
 * kecil di header, bukan sebagai kolom tersendiri.
 *
 * Memakai `<table class="ui-table">` mentah, bukan `<DataTable>`: jumlah kolom
 * komponen datang dari API dan berubah setiap HR menambah komponen, sedangkan
 * slot `#item.<key>` di `DataTable` harus statis. `uistyle.md` §4.5.5 memang
 * menyediakan tabel mentah untuk sel yang berisi input — di sini checkbox.
 *
 * Konvensi `DataTable` tetap ditiru: header lengket, tinggi area scroll dari
 * `--table-max-h`, dan empty state yang jelas.
 *
 * Tiap kolom punya centang **"semua"** di header. Cakupannya bukan baris yang
 * tampil, melainkan seluruh karyawan yang cocok filter — karena itu keadaannya
 * dibaca dari `entitledCounts` (dihitung server untuk seluruh himpunan itu),
 * bukan dari baris yang kebetulan sedang dimuat.
 */
const props = defineProps({
  rows: { type: Array, default: () => [] },
  columns: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  editable: { type: Boolean, default: false },
  // Fungsi, bukan emit: sel perlu menunggu hasilnya sebelum melepas penanda
  // sibuk — emit tidak mengembalikan nilai, jadi kegagalan tidak bisa ditunggu.
  toggleValue: { type: Function, required: true },
  // Jumlah karyawan berhak per id komponen, untuk seluruh yang cocok filter.
  entitledCounts: { type: Object, default: () => ({}) },
  totalEmployees: { type: Number, default: 0 },
  toggleColumn: { type: Function, required: true },
})

/** Keterangan singkat: dari mana nilai komponen ini datang. */
const TEMPLATE_HINT = {
  nominal: 'nilai tetap',
  persentase: 'dihitung',
  hitungan: 'dihitung',
  konektor: 'nilai per karyawan',
}

/** Sel yang sedang menyimpan — dikunci sebentar supaya tidak dobel kirim. */
const busyCell = ref(null)

/**
 * Kolom yang centang "semua"-nya sedang diproses. Selama tidak null, **semua**
 * checkbox header dikunci: aksi kolom melewati dialog konfirmasi, dan tanpa
 * kunci itu HR bisa menumpuk dialog kedua di atas yang pertama.
 */
const busyColumn = ref(null)

function cellKey(row, column) {
  return `${row.id}:${column.id}`
}

async function onToggle(row, column, event) {
  busyCell.value = cellKey(row, column)

  try {
    await props.toggleValue(row, column, event.target.checked)
  } finally {
    busyCell.value = null
  }
}

function columnCount(column) {
  return Number(props.entitledCounts[column.id] ?? 0)
}

/** Seluruh karyawan yang cocok filter sudah berhak atas komponen ini. */
function columnAll(column) {
  return props.totalEmployees > 0 && columnCount(column) >= props.totalEmployees
}

/** Sebagian sudah berhak — centangnya tampil bergaris, bukan terisi penuh. */
function columnSome(column) {
  const count = columnCount(column)

  return count > 0 && count < props.totalEmployees
}

function columnHint(column) {
  return `${columnCount(column)} dari ${props.totalEmployees} karyawan yang cocok filter sudah berhak`
}

async function onToggleColumn(column, event) {
  busyColumn.value = column.id

  try {
    // Menyalakan dari keadaan bergaris langsung berarti "semua" — itu perilaku
    // bawaan checkbox indeterminate, jadi tidak perlu penanganan khusus.
    await props.toggleColumn(column, event.target.checked)
  } finally {
    busyColumn.value = null
  }
}
</script>

<template>
  <div class="overflow-auto max-h-[var(--table-max-h)]">
    <table class="ui-table">
      <thead class="sticky top-0 z-20 bg-(--bg-elevated)">
        <tr>
          <th
            class="sticky left-0 z-30 bg-(--bg-elevated) text-left whitespace-nowrap"
            style="min-width: 220px"
          >
            Karyawan
          </th>
          <th
            v-for="column in columns"
            :key="column.id"
            class="text-center whitespace-nowrap align-top"
          >
            <span class="block leading-tight">{{ column.name }}</span>
            <span class="block text-[10px] font-normal normal-case text-(--text-soft)">
              {{ TEMPLATE_HINT[column.template] || column.template }}
            </span>

            <!-- Aksi massal satu kolom. Sengaja berlabel "semua" + jumlahnya di
                 tooltip: cakupannya lebih luas dari tabel yang tampil, jadi HR
                 harus bisa memastikan sendiri sebelum mengklik. -->
            <label
              class="mt-1 inline-flex items-center gap-1 text-[10px] font-normal normal-case tracking-normal"
              :class="editable && totalEmployees > 0 ? 'text-(--text-muted) cursor-pointer' : 'text-(--text-soft) cursor-not-allowed'"
              :title="totalEmployees > 0
                ? `${column.name} — ${columnHint(column)}. Klik untuk menyalakan/mematikan bagi SEMUA karyawan yang cocok filter, bukan hanya halaman ini.`
                : `${column.name} — tidak ada karyawan yang cocok filter ini.`"
            >
              <input
                type="checkbox"
                class="ui-checkbox"
                :checked="columnAll(column)"
                :indeterminate="columnSome(column)"
                :disabled="!editable || busyColumn !== null || totalEmployees === 0"
                @change="(event) => onToggleColumn(column, event)"
              />
              semua
            </label>
          </th>
        </tr>
      </thead>

      <tbody>
        <!-- Memuat -->
        <tr v-if="loading">
          <td :colspan="Math.max(columns.length + 1, 2)" class="py-10 text-center text-(--text-muted)">
            Memuat data gaji…
          </td>
        </tr>

        <!-- Belum ada komponen sama sekali -->
        <tr v-else-if="!columns.length">
          <td colspan="2" class="py-10 text-center text-(--text-muted)">
            Belum ada komponen gaji aktif. Tambahkan lewat tombol
            <strong class="text-(--text-main)">Komponen Gaji</strong>.
          </td>
        </tr>

        <!-- Tidak ada karyawan -->
        <tr v-else-if="!rows.length">
          <td :colspan="columns.length + 1" class="py-10 text-center text-(--text-muted)">
            Tidak ada karyawan aktif yang cocok dengan filter ini.
          </td>
        </tr>

        <!-- Data -->
        <template v-else>
          <tr v-for="row in rows" :key="row.id" class="hover:bg-(--bg-elevated)/60">
            <td class="sticky left-0 z-10 bg-(--bg-card) whitespace-nowrap">
              <div class="font-medium text-(--text-main)">{{ row.name }}</div>
              <div class="text-xs text-(--text-muted)">
                {{ row.employee_code || row.nip || '—' }}
                <template v-if="row.work_base"> · {{ row.work_base }}</template>
              </div>
            </td>

            <td v-for="column in columns" :key="column.id" class="text-center">
              <input
                type="checkbox"
                class="ui-checkbox"
                :checked="row.entitled?.includes(column.id)"
                :disabled="!editable || busyCell === cellKey(row, column)"
                :title="`${column.name} — ${TEMPLATE_HINT[column.template] || column.template}`"
                @change="(event) => onToggle(row, column, event)"
              />
            </td>
          </tr>
        </template>
      </tbody>
    </table>
  </div>
</template>
