<template>
  <div class="space-y-6">
    <!-- Pita work base: buku yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Header Section -->
    <div class="flex flex-col md:flex-row md:items-center md:justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Gaji Karyawan</h1>
        <p class="text-sm text-(--text-muted) mt-1">Rekap penggajian karyawan per periode</p>
      </div>
      
      <!-- Actions Toolbar -->
      <div class="flex flex-wrap items-center gap-3">
        <!-- Period Select -->
        <select
          v-model="selectedPeriodId"
          class="h-10 px-3 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:ring-2 focus:ring-(--primary) focus:border-transparent outline-none transition-all cursor-pointer"
          @change="onPeriodChange"
        >
          <option value="">Pilih Periode</option>
          <option v-for="p in periods" :key="p.id" :value="p.id">
            {{ p.name }}
          </option>
        </select>

        <!-- ⚠️ TOMBOL GENERATE AWAL DIHAPUS 2026-08-07 — digantikan alur Simpan/Finalisasi baru.
             Fungsi backend recapGenerate() sudah dihapus 2026-08-07 (diganti recapSave = snapshot on-the-fly). -->

        <!-- Export Button -->
        <BaseButton
          variant="success"
          :disabled="!selectedPeriodId || records.length === 0 || !canExport"
          @click="handleExport"
        >
          <template #icon-left>
            <IconDownload class="w-4 h-4" />
          </template>
          Export
        </BaseButton>

        <!-- Simpan: snapshot on_the_fly → pay_records (status draft) -->
        <BaseButton
          v-if="showSimpanButton"
          variant="primary"
          :loading="processingSimpan"
          :disabled="!selectedPeriodId || !canSimpan"
          @click="handleSimpan"
        >
          <template #icon-left>
            <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>
            </svg>
          </template>
          Simpan
        </BaseButton>

        <!-- Finalisasi: hitung ulang rumus final (muncul setelah end_date & sudah ada snapshot draft) -->
        <BaseButton
          v-if="showFinalisasiButton"
          variant="warning"
          :loading="processingFinalisasi"
          :disabled="!selectedPeriodId || !canFinalisasi"
          @click="handleFinalisasi"
        >
          Finalisasi
        </BaseButton>

        <!-- Lock: kunci payroll (hanya setelah finalisasi) -->
        <BaseButton
          v-if="showLockButton"
          variant="danger"
          :loading="processingLock"
          :disabled="!selectedPeriodId || !canLock"
          @click="handleLock"
        >
          Lock
        </BaseButton>

        <!-- Unlock: butuh password dari SystemSetting -->
        <BaseButton
          v-if="showUnlockButton"
          variant="secondary"
          :disabled="!selectedPeriodId || !canLock"
          @click="openUnlockModal"
        >
          Unlock
        </BaseButton>

        <!-- Update Data: tambah karyawan yang belum tercatat di pay_records -->
        <BaseButton
          variant="secondary"
          :disabled="!selectedPeriodId || !canSync"
          :loading="processingSync"
          title="Tambahkan karyawan yang belum tercatat di payroll periode ini"
          @click="openSyncModal"
        >
          Update Data
        </BaseButton>

        <!-- Setting Button — section tabel diatur di panel samping -->
        <button
          @click="showSettings = true"
          class="h-10 px-3 text-sm rounded-lg border border-(--border-soft) hover:bg-(--bg-hover) flex items-center gap-1.5 transition-colors"
          title="Pengaturan Section Tabel"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="3"></circle>
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path>
          </svg>
          <span class="hidden sm:inline">Setting</span>
        </button>
      </div>
    </div>

    <!-- Period Info Banner & Segment Switcher -->
    <div v-if="selectedPeriod" class="px-4 py-3 rounded-md bg-(--primary)/5 border border-(--primary)/20 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3 shadow-sm">
      <div class="flex flex-wrap items-center gap-4 text-sm">
        <span class="font-bold text-(--primary)">{{ selectedPeriod.name }}</span>
        <span class="text-(--text-muted) font-medium">{{ selectedPeriod.date_range }}</span>
        <Badge :variant="selectedPeriod.is_split ? 'warning' : 'success'">
          {{ selectedPeriod.is_split ? 'Split Periode' : 'Periode Normal' }}
        </Badge>
        <Badge v-if="isOnTheFly" variant="info">
          ESTIMASI — periode belum berakhir
        </Badge>
        <Badge v-if="recordStatus === 'draft'" variant="warning">Draft (snapshot)</Badge>
        <Badge v-else-if="recordStatus === 'generated'" variant="success">Generated</Badge>
        <Badge v-else-if="recordStatus === 'locked'" variant="danger">Terkunci</Badge>
        <span class="text-(--text-muted) font-medium">{{ records.length }} Karyawan</span>
      </div>

      <!-- Hint export: export selalu baca DB → HR disuruh Simpan dulu (#6) -->
      <p v-if="isOnTheFly && recordStatus === null" class="text-xs text-(--text-warning) font-medium">
        💡 Export membaca data tersimpan. Klik <strong>Simpan</strong> dulu sebelum export.
      </p>

      <!-- Segment selector (only if split) -->
      <div v-if="selectedPeriod.is_split" class="flex gap-2">
        <button
          v-for="seg in ['A', 'B']"
          :key="seg"
          @click="switchSegment(seg)"
          class="h-8 px-4 rounded-md text-xs font-semibold transition-all cursor-pointer"
          :class="activeSegment === seg
            ? 'bg-(--primary) text-white shadow-sm'
            : 'bg-(--bg-card) text-(--text-muted) hover:text-(--text-main) border border-(--border-soft)'"
        >
          Seg-{{ seg === 'A' ? '1' : '2' }}
        </button>
      </div>
    </div>

    <!-- Peringatan: karyawan anggota buku yang grupnya belum ditempatkan ke section
         tidak ikut payroll. Ditampilkan supaya pengurangan jumlah tidak diam-diam. -->
    <div
      v-if="excluded.count > 0"
      class="px-4 py-3 rounded-md bg-(--warning)/10 border border-(--warning)/30 text-sm text-(--text-main)"
    >
      <span class="font-semibold">{{ excluded.count }} karyawan tidak ikut payroll</span>
      — grup belum ditempatkan ke section:
      <span class="font-medium">{{ excluded.groups.join(', ') }}</span>.
      <span class="text-(--text-muted)">Atur penempatannya lewat tombol Setting.</span>
    </div>

    <!-- Summary Cards -->
    <div v-if="records.length > 0" class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-4">
      <!-- Take Home Pay Card -->
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 flex flex-col justify-between shadow-sm">
        <div class="flex items-center justify-between mb-2">
          <span class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Take Home Pay</span>
          <div class="w-7 h-7 rounded-md bg-(--primary)/10 text-(--primary) flex items-center justify-center">
            <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <line x1="12" y1="1" x2="12" y2="23"/>
              <path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/>
            </svg>
          </div>
        </div>
        <div>
          <p class="text-lg font-bold text-(--primary) tracking-tight">
            Rp {{ formatCurrency(totals.all_gaji_bersih, true) }}
          </p>
          <p class="text-[10px] text-(--text-soft) mt-0.5">Total Gaji Bersih</p>
        </div>
      </div>

      <!-- Gaji Pokok Card -->
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 flex flex-col justify-between shadow-sm">
        <div class="flex items-center justify-between mb-2">
          <span class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Gaji Pokok</span>
          <div class="w-7 h-7 rounded-md bg-(--info)/10 text-(--info) flex items-center justify-center">
            <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <rect x="2" y="2" width="20" height="8" rx="2" ry="2"/>
              <rect x="2" y="14" width="20" height="8" rx="2" ry="2"/>
              <line x1="6" y1="6" x2="6.01" y2="6"/>
              <line x1="6" y1="18" x2="6.01" y2="18"/>
            </svg>
          </div>
        </div>
        <div>
          <p class="text-lg font-bold text-(--text-main) tracking-tight">
            Rp {{ formatCurrency(totals.all_gaji_pokok, true) }}
          </p>
          <p class="text-[10px] text-(--text-soft) mt-0.5">Akumulasi Gapok</p>
        </div>
      </div>

      <!-- Lembur Card -->
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 flex flex-col justify-between shadow-sm">
        <div class="flex items-center justify-between mb-2">
          <span class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Lembur</span>
          <div class="w-7 h-7 rounded-md bg-(--warning)/10 text-(--warning) flex items-center justify-center">
            <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="10"/>
              <polyline points="12 6 12 12 16 14"/>
            </svg>
          </div>
        </div>
        <div>
          <p class="text-lg font-bold text-(--text-main) tracking-tight">
            Rp {{ formatCurrency(totals.all_upah_lembur, true) }}
          </p>
          <p class="text-[10px] text-(--text-soft) mt-0.5">Total Upah Lembur</p>
        </div>
      </div>

      <!-- BPJS Card -->
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 flex flex-col justify-between shadow-sm">
        <div class="flex items-center justify-between mb-2">
          <span class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">BPJS</span>
          <div class="w-7 h-7 rounded-md bg-(--success)/10 text-(--success) flex items-center justify-center">
            <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
            </svg>
          </div>
        </div>
        <div>
          <p class="text-lg font-bold text-(--text-main) tracking-tight">
            Rp {{ formatCurrency(totals.all_bpjs, true) }}
          </p>
          <p class="text-[10px] text-(--text-soft) mt-0.5">TK + KES + PEN</p>
        </div>
      </div>

      <!-- Potongan Card -->
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 flex flex-col justify-between shadow-sm">
        <div class="flex items-center justify-between mb-2">
          <span class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Potongan</span>
          <div class="w-7 h-7 rounded-md bg-(--danger)/10 text-(--danger) flex items-center justify-center">
            <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <line x1="18" y1="6" x2="6" y2="18"/>
              <line x1="6" y1="6" x2="18" y2="18"/>
            </svg>
          </div>
        </div>
        <div>
          <p class="text-lg font-bold text-(--danger) tracking-tight">
            Rp {{ formatCurrency(totals.all_potongan, true) }}
          </p>
          <p class="text-[10px] text-(--text-soft) mt-0.5">BPJS + Bon + PPh</p>
        </div>
      </div>

      <!-- Staff Card -->
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 flex flex-col justify-between shadow-sm">
        <div class="flex items-center justify-between mb-2">
          <span class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Total Staff</span>
          <div class="w-7 h-7 rounded-md bg-(--text-soft)/10 text-(--text-muted) flex items-center justify-center">
            <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/>
              <circle cx="9" cy="7" r="4"/>
              <path d="M23 21v-2a4 4 0 0 0-3-3.87"/>
              <path d="M16 3.13a4 4 0 0 1 0 7.75"/>
            </svg>
          </div>
        </div>
        <div>
          <p class="text-lg font-bold text-(--text-main) tracking-tight">
            {{ totals.all_employees }} Orang
          </p>
          <p class="text-[10px] text-(--text-soft) mt-0.5">Tercatat di Payroll</p>
        </div>
      </div>
    </div>

    <!-- Section Tables -->
    <template v-if="selectedPeriod && sections.length > 0">
      <!-- Search & Filter Controls (above sections) -->
      <BaseCard padding="p-0" class="overflow-hidden border border-(--border-soft) bg-(--bg-card) rounded-md shadow-sm">
        <div class="px-4 py-3 border-b border-(--border-soft) flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-3 bg-(--bg-main)/30">
          <div>
            <h3 class="text-sm font-semibold text-(--text-main)">Rincian Gaji Karyawan</h3>
            <p class="text-xs text-(--text-muted) mt-0.5">
              Menampilkan {{ filteredCount }} dari {{ records.length }} data gaji
            </p>
          </div>
          
          <div class="relative w-full sm:w-72">
            <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-soft)">
              <IconSearch class="h-4 w-4" />
            </span>
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Cari nama, NIP, departemen..."
              class="w-full h-10 pl-9 pr-3 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:ring-2 focus:ring-(--primary) focus:border-transparent outline-none transition-all"
            />
          </div>
        </div>

        <!-- Render per Section -->
        <template v-for="section in sections" :key="section.key">
          <!-- Section Label -->
          <div class="px-4 py-2.5 bg-(--primary)/5 border-b border-(--border-soft) font-bold text-sm text-(--text-main) uppercase flex items-center justify-between">
            <span>{{ section.label }}</span>
            <span class="text-xs font-normal text-(--text-muted)">{{ section.data.length }} Karyawan</span>
          </div>

          <!-- Table -->
          <div class="overflow-x-auto max-h-[calc(100vh-380px)] overflow-y-auto rounded-b-md">
            <table class="w-full text-xs">
              <thead class="sticky top-0 z-30">
                <tr class="bg-(--bg-elevated) text-(--text-main)">
                  <th rowspan="2" class="sticky-col z-20 border border-(--border-soft) px-2.5 py-3 text-center font-semibold" style="left:0; width:36px; min-width:36px;">No</th>
                  <th rowspan="2" class="sticky-col z-20 border border-(--border-soft) px-2.5 py-3 text-center font-semibold" style="left:36px; width:72px; min-width:72px;">ID No</th>
                  <th rowspan="2" class="sticky-col-last z-20 border border-(--border-soft) px-2.5 py-3 text-left font-semibold" style="left:108px; min-width:160px;">NAMA KARYAWAN</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-center font-semibold whitespace-nowrap">L/P</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-left font-semibold whitespace-nowrap min-w-[120px]">BAGIAN</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-left font-semibold whitespace-nowrap min-w-[120px]">JABATAN</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-center font-semibold whitespace-nowrap">THN MSK</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[90px]">PREMI</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[100px]">GAJI POKOK</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[90px]">TJ. MK</th>
                  <th :colspan="5" class="border border-(--border-soft) px-2.5 py-1.5 text-center font-bold text-(--primary) bg-(--primary)/5 whitespace-nowrap">
                    {{ periodLabel }}
                  </th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[90px]">REVISI</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[95px]">TUNJANGAN</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[90px]">PR. HADIR</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[90px]">INSENTIF</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold whitespace-nowrap min-w-[80px]">PBLT</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-bold whitespace-nowrap min-w-[110px]">TOTAL</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold text-(--danger) whitespace-nowrap min-w-[90px]">BPJS TK</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold text-(--danger) whitespace-nowrap min-w-[90px]">BPJS KES</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold text-(--danger) whitespace-nowrap min-w-[90px]">BPJS PEN</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold text-(--danger) whitespace-nowrap min-w-[90px]">CASH BON</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold text-(--danger) whitespace-nowrap min-w-[90px]">PPH</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold text-(--danger) whitespace-nowrap min-w-[90px]">POT. LAIN</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-right font-extrabold text-(--primary) bg-(--primary)/5 whitespace-nowrap min-w-[120px]">TRIMA</th>
                  <th rowspan="2" class="border border-(--border-soft) px-2.5 py-3 text-center font-semibold whitespace-nowrap w-[60px]">AKSI</th>
                </tr>
                <tr class="bg-(--bg-elevated) text-(--text-main)">
                  <th class="border border-(--border-soft) px-2 py-1.5 text-center font-semibold whitespace-nowrap">HK</th>
                  <th class="border border-(--border-soft) px-2 py-1.5 text-center font-semibold whitespace-nowrap">LM</th>
                  <th class="border border-(--border-soft) px-2 py-1.5 text-center font-semibold whitespace-nowrap">LBR JAM</th>
                  <th class="border border-(--border-soft) px-2 py-1.5 text-right font-semibold whitespace-nowrap min-w-[95px]">GAJI</th>
                  <th class="border border-(--border-soft) px-2 py-1.5 text-right font-semibold whitespace-nowrap min-w-[90px]">LEMBUR</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="section.data.length === 0">
                  <td :colspan="29" class="px-4 py-8 text-center text-(--text-muted) text-sm bg-(--bg-card)">
                    Tidak ada data di section ini
                  </td>
                </tr>
                <tr
                  v-for="(record, idx) in section.filtered"
                  :key="record.id"
                  class="hover-row transition-colors"
                  :class="idx % 2 === 0 ? 'bg-(--bg-card)' : 'bg-(--bg-main)/40'"
                >
                  <td class="sticky-col z-10 border border-(--border-soft) px-2 py-2 text-center text-(--text-muted)">{{ section.startNo + idx }}</td>
                  <td class="sticky-col z-10 border border-(--border-soft) px-2 py-2 text-center font-mono text-xs text-(--text-muted)">{{ record.employee_code }}</td>
                  <td class="sticky-col-last z-10 border border-(--border-soft) px-2.5 py-2 font-semibold text-(--text-main)">{{ record.name }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-center text-(--text-muted)">{{ record.gender }}</td>
                  <td class="border border-(--border-soft) px-2.5 py-2 text-(--text-main)">{{ record.department }}</td>
                  <td class="border border-(--border-soft) px-2.5 py-2 text-(--text-main)">{{ record.position }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-center text-(--text-muted)">{{ record.join_year }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.premi) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.gaji_pokok) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.tj_masa_kerja) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-center text-(--text-main) font-medium">{{ record.hari_kerja }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-center text-(--text-muted)">{{ record.lm > 0 ? (record.lm / 480).toFixed(1).replace('.', ',') : '-' }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-center text-(--text-muted)">{{ record.lembur_count > 0 ? (record.lembur_count / 60).toFixed(1).replace('.', ',') + 'j' : '-' }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.gaji) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.upah_lembur) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.revisi) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.tunjangan) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.premi_hadir) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.insentif) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.pblt) }}</td>
                  <td class="border border-(--border-soft) px-2.5 py-2 text-right font-mono font-bold text-(--text-main)">{{ formatCurrency(record.total) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--danger)/80">{{ formatCurrency(record.bpjs_tk) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--danger)/80">{{ formatCurrency(record.bpjs_ks) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--danger)/80">{{ formatCurrency(record.bpjs_pen) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--danger)/80">{{ formatCurrency(record.cashbon) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--danger)/80">{{ formatCurrency(record.pph) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--danger)/80">{{ formatCurrency(record.potongan_lain) }}</td>
                  <td class="border border-(--border-soft) px-2.5 py-2 text-right font-mono font-extrabold text-(--primary) bg-(--primary)/5">{{ formatCurrency(record.gaji_bersih) }}</td>
                  <td class="border border-(--border-soft) px-2 py-2 text-center">
                    <button
                      @click="canEditRecords ? openEditModal(record) : null"
                      :disabled="!canEditRecords"
                      :class="canEditRecords
                        ? 'text-(--primary) hover:text-(--primary-hover) hover:bg-(--primary)/10'
                        : 'text-(--text-soft) cursor-not-allowed'"
                      class="transition-colors p-1 rounded"
                      :title="canEditRecords ? 'Edit Upah Lembur' : (isOnTheFly ? 'Edit nonaktif di mode estimasi — klik Simpan dulu' : 'Payroll terkunci — unlock dulu untuk edit')"
                    >
                      <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                        <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7" />
                        <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z" />
                      </svg>
                    </button>
                  </td>
                </tr>
              </tbody>
              <!-- Section Total -->
              <tfoot v-if="section.data.length > 0">
                <tr class="bg-(--bg-elevated) font-bold text-(--text-main) border-t-2 border-(--border-soft)">
                  <td colspan="7" class="sticky-col-last z-10 border border-(--border-soft) px-2.5 py-3.5 text-right font-bold" style="left:0; min-width:160px;">TOTAL {{ section.label }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.premi, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.gaji_pokok, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.tj_masa_kerja, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-center font-bold">{{ section.totals.hari_kerja }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-center text-(--text-muted)">{{ section.totals.lm > 0 ? (section.totals.lm / 480).toFixed(1).replace('.', ',') : '-' }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-center text-(--text-muted)">{{ section.totals.lembur_count > 0 ? (section.totals.lembur_count / 60).toFixed(1).replace('.', ',') + 'j' : '-' }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.gaji, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.upah_lembur, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.revisi, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.tunjangan, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.premi_hadir, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.insentif, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(section.totals.pblt, true) }}</td>
                  <td class="border border-(--border-soft) px-2.5 py-3.5 text-right font-mono font-bold">{{ formatCurrency(section.totals.total, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono text-(--danger)">{{ formatCurrency(section.totals.bpjs_tk, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono text-(--danger)">{{ formatCurrency(section.totals.bpjs_ks, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono text-(--danger)">{{ formatCurrency(section.totals.bpjs_pen, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono text-(--danger)">{{ formatCurrency(section.totals.cashbon, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono text-(--danger)">{{ formatCurrency(section.totals.pph, true) }}</td>
                  <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono text-(--danger)">{{ formatCurrency(section.totals.potongan_lain, true) }}</td>
                  <td class="border border-(--border-soft) px-2.5 py-3.5 text-right font-mono text-(--primary) bg-(--primary)/5">{{ formatCurrency(section.totals.gaji_bersih, true) }}</td>
                  <td class="border border-(--border-soft) px-2.5 py-3.5"></td>
                </tr>
              </tfoot>
            </table>
          </div>
        </template>

        <!-- Grand Total -->
        <div v-if="sections.some(s => s.data.length > 0)" class="px-4 py-3 bg-(--primary)/5 border-t-2 border-(--primary) flex justify-end gap-6 text-sm font-bold">
          <span class="uppercase text-(--primary)">TOTAL KESELURUHAN</span>
          <span class="text-(--text-main)">{{ filteredCount }} Karyawan</span>
          <span class="text-(--text-main)">Rp {{ formatCurrency(grandTotals.gaji_bersih, true) }}</span>
        </div>
      </BaseCard>
    </template>

    <!-- Empty State for no table data -->
    <BaseCard v-else-if="selectedPeriod" padding="p-0" class="overflow-hidden border border-(--border-soft) bg-(--bg-card) rounded-md shadow-sm">
      <div class="px-4 py-3 border-b border-(--border-soft) bg-(--bg-main)/30">
        <h3 class="text-sm font-semibold text-(--text-main)">Rincian Gaji Karyawan</h3>
      </div>
      <div class="px-4 py-12 text-center text-(--text-muted) text-sm bg-(--bg-card)">
        <div v-if="isOnTheFly">
          Menampilkan estimasi gaji (on-the-fly) periode ini. Klik <strong>Simpan</strong> untuk membuat snapshot draft.
        </div>
        <div v-else-if="recordStatus === null">
          Belum ada data payroll tersimpan. Klik <strong>Simpan</strong> untuk membuat snapshot dari estimasi, lalu <strong>Finalisasi</strong> setelah periode berakhir.
        </div>
        <div v-else>
          Data payroll tersedia. Gunakan tombol di atas untuk <strong>Finalisasi</strong> / <strong>Lock</strong> / <strong>Unlock</strong>.
        </div>
      </div>
    </BaseCard>

    <!-- Empty State: No Period Selected -->
    <BaseCard v-else class="py-16 border border-(--border-soft) bg-(--bg-card) rounded-md shadow-sm">
      <div class="text-center space-y-4 max-w-sm mx-auto">
        <div class="w-16 h-16 mx-auto rounded-full bg-(--bg-elevated) flex items-center justify-center text-(--text-muted)">
          <IconFileInvoice class="w-8 h-8" />
        </div>
        <div>
          <h3 class="text-lg font-bold text-(--text-main)">Pilih Periode</h3>
          <p class="text-sm text-(--text-muted) mt-1">Pilih periode dari dropdown di atas untuk melihat rekap gaji karyawan</p>
        </div>
      </div>
    </BaseCard>

    <!-- Modal: Unlock Payroll -->
    <BaseModal :show="isUnlockModalOpen" @close="closeUnlockModal" title="Buka Kunci Payroll">
      <div class="space-y-4">
        <p class="text-sm text-(--text-main)">
          Payroll buku <strong>{{ activeWorkBaseLabel }}</strong> periode ini sedang <strong>terkunci</strong>.
          Masukkan password unlock untuk membukanya kembali (status: generated).
        </p>

        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Password Unlock</label>
          <input
            v-model="unlockPassword"
            type="password"
            class="w-full px-3 py-2 rounded-lg border border-(--border-soft) bg-(--bg-elevated) text-(--text-main) text-sm focus:outline-none focus:ring-1 focus:ring-(--primary) focus:border-(--primary)"
            placeholder="Masukkan password"
            @keyup.enter="handleUnlock"
          />
        </div>

        <div class="flex justify-end gap-3 mt-6">
          <BaseButton variant="ghost" @click="closeUnlockModal">Batal</BaseButton>
          <BaseButton variant="danger" :loading="processingUnlock" @click="handleUnlock">Unlock</BaseButton>
        </div>
      </div>
    </BaseModal>

    <!-- Panel samping: Pengaturan section tabel (pola Pengaturan Manual Sync) -->
    <GajiKaryawanSettingsOffcanvas
      :show="showSettings"
      :config="payrollConfig"
      :group-options="groupOptions"
      :updated-by="configUpdatedBy"
      :updated-at="configUpdatedAt"
      @close="showSettings = false"
      @saved="onSettingsSaved"
    />

    <!-- Modal: Konfirmasi Update Data (sync-missing) -->
    <BaseModal :show="showSyncModal" @close="showSyncModal = false" title="Konfirmasi Update Data">
      <div class="space-y-4">
        <p class="text-sm text-(--text-main)">
          Dengan klik tombol ini anda akan menambahkan record baru ke tabel payroll buku
          <strong class="text-(--primary)">{{ activeWorkBaseLabel }}</strong> periode
          <strong class="text-(--primary)">{{ selectedPeriodDisplay }}</strong>. Karyawan yang sudah ada akan
          diabaikan, hanya yang belum tercatat yang akan ditambahkan.
        </p>

        <div class="flex justify-end gap-3 mt-6">
          <BaseButton variant="ghost" @click="showSyncModal = false">Batal</BaseButton>
          <BaseButton variant="primary" :loading="processingSync" @click="handleSyncMissing">Yakin</BaseButton>
        </div>
      </div>
    </BaseModal>

    <!-- Modal: Edit Upah Lembur -->
    <BaseModal :show="isEditModalOpen" @close="closeEditModal" title="Edit Data Lembur">
      <div v-if="editingRecord" class="space-y-4">
        <div class="bg-(--bg-soft) rounded-lg p-3 space-y-1 text-sm">
          <p class="font-semibold text-(--text-main)">{{ editingRecord.name }}</p>
          <p class="text-(--text-muted) text-xs">{{ editingRecord.employee_code }} · {{ editingRecord.position }} · {{ editingRecord.department }}</p>
        </div>

        <div class="grid grid-cols-3 gap-3">
          <div>
            <label class="block text-xs font-medium text-(--text-muted) mb-1">LM (menit)</label>
            <input
              v-model.number="editLm"
              type="number"
              min="0"
              class="w-full px-2 py-2 rounded-lg border border-(--border-soft) bg-(--bg-elevated) text-(--text-main) text-sm focus:outline-none focus:ring-1 focus:ring-(--primary) focus:border-(--primary)"
              placeholder="0"
            />
          </div>
          <div>
            <label class="block text-xs font-medium text-(--text-muted) mb-1">LM Count (menit)</label>
            <input
              v-model.number="editLmCount"
              type="number"
              min="0"
              class="w-full px-2 py-2 rounded-lg border border-(--border-soft) bg-(--bg-elevated) text-(--text-main) text-sm focus:outline-none focus:ring-1 focus:ring-(--primary) focus:border-(--primary)"
              placeholder="0"
            />
          </div>
          <div>
            <label class="block text-xs font-medium text-(--text-muted) mb-1">LBR Count (menit)</label>
            <input
              v-model.number="editLemburCount"
              type="number"
              min="0"
              class="w-full px-2 py-2 rounded-lg border border-(--border-soft) bg-(--bg-elevated) text-(--text-main) text-sm focus:outline-none focus:ring-1 focus:ring-(--primary) focus:border-(--primary)"
              placeholder="0"
            />
          </div>
        </div>

        <hr class="border-(--border-soft)" />

        <!-- Cash Bon: dibaca dari menu Kasbon, bukan diisi di sini.
             Satu angka hanya punya satu tempat masuk (employee_kasbon). -->
        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">
            Cash Bon <span class="text-(--text-soft)">(potongan — dari menu Kasbon)</span>
          </label>
          <div class="flex items-center justify-between gap-3 px-3 h-9 rounded-md border border-(--border-soft) bg-(--bg-soft)">
            <span class="text-sm font-mono text-(--danger)">
              - Rp {{ formatCurrency(editingRecord?.cashbon, true) }}
            </span>
            <RouterLink
              v-if="permission.canView('kasbon')"
              to="/admin/kasbon"
              class="text-xs text-(--primary) underline"
            >
              Buka Kasbon
            </RouterLink>
          </div>
          <p class="text-xs text-(--text-soft) mt-1">
            Diubah di halaman Kasbon per periode; payroll hanya mengambil nilainya.
          </p>
        </div>

        <!-- Preview perhitungan -->
        <div v-if="editingRecord" class="bg-(--bg-soft) rounded-lg p-3 text-xs space-y-1 text-(--text-muted)">
          <div class="flex justify-between">
            <span>Gaji Kotor</span>
            <span class="font-mono">Rp {{ formatCurrency(editingRecord.total, true) }}</span>
          </div>
          <div class="flex justify-between">
            <span>Cash Bon</span>
            <span class="font-mono text-(--danger)">- Rp {{ formatCurrency(editingRecord.cashbon, true) }}</span>
          </div>
          <div class="flex justify-between pt-1 border-t border-(--border-soft) font-bold text-(--text-main)">
            <span>Perkiraan TRIMA</span>
            <span class="font-mono">Rp {{ formatCurrency(hitungPerkiraanTrima, true) }}</span>
          </div>
        </div>

        <p class="text-xs text-(--text-muted) italic">
          💡 Upah lembur diambil dari hasil <strong>Hitung Uang Makan &amp; Lembur</strong> (menu Hitung Lembur dan UM).
        </p>

        <hr class="border-(--border-soft)" />

        <div class="flex justify-end gap-3">
          <BaseButton variant="ghost" @click="closeEditModal">Batal</BaseButton>
          <BaseButton variant="primary" :loading="savingUpahLembur" @click="saveUpahLembur">Simpan</BaseButton>
        </div>
      </div>
    </BaseModal>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseModal from '@/Components/BaseModal.vue'
import Badge from '@/Components/Badge.vue'
import PageTabs from '@/Components/PageTabs.vue'
import { IconDownload, IconFileInvoice, IconSearch } from '@/Components/Icons/index.js'
import GajiKaryawanSettingsOffcanvas from './Components/GajiKaryawanSettingsOffcanvas.vue'
import { groupByPayrollSections, normalizePayrollSections } from '@/composables/usePayrollSections'
import { useApi } from '@/composables/useApi'
import { useNotificationStore } from '@/Stores/notification'
import { useWorkBaseStore } from '@/Stores/workBase'
import { usePermissionStore } from '@/Stores/permission'

const { get, post, put } = useApi()
const notification = useNotificationStore()
const route = useRoute()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()
const ready = ref(false)

// ── Konteks work_base ──
// Tab aktif hidup di alamat halaman (`?tab=CODE`), mengikuti pola Sync Kehadiran.
// `ready` menahan daftar tab sampai work base selesai dimuat, supaya PageTabs tidak
// menormalkan URL ke daftar yang belum lengkap.
const tabs = computed(() => {
  if (!ready.value) return []
  return workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw
  if (value && tabs.value.some((tab) => tab.key === value)) return value
  return tabs.value[0]?.key ?? null
})

const activeWorkBaseId = computed(() => workBase.findByCode(activeKey.value)?.id ?? null)
const activeWorkBaseLabel = computed(() => activeKey.value ?? '—')

const periods = ref([])
const selectedPeriodId = ref('')
const records = ref([])
// Karyawan anggota buku yang grupnya belum ditempatkan ke section — tidak ikut payroll.
const excluded = ref({ count: 0, groups: [] })
const activeSegment = ref(null)
const searchQuery = ref('')
const groupOptions = ref([])

// Mode & lifecycle (logic_payroll_baru.md): on_the_fly vs on_record; draft → generated → locked
const mode = ref('on_record')
const recordStatus = ref(null)
const processingSimpan = ref(false)
const processingFinalisasi = ref(false)
const processingLock = ref(false)
const isUnlockModalOpen = ref(false)
const unlockPassword = ref('')
const processingUnlock = ref(false)

// Settings state — section tabel disimpan di config payroll yang sama dengan
// halaman Laporan/Supervisor, jadi tidak ada daftar section kedua.
const showSettings = ref(false)
const payrollConfig = ref({
  sections: {
    A: ['ALL IN', 'AUTO SPV'],
    B: ['JAKARTA', 'PRODUKSI', 'SECURITY', 'DRIVER'],
  },
  section_labels: {
    A: 'A. KARYAWAN ALL IN',
    B: 'B. KARYAWAN BULANAN PRINT',
  },
})
const configUpdatedBy = ref('')
const configUpdatedAt = ref('')

// Update Data (sync-missing) state
const showSyncModal = ref(false)
const processingSync = ref(false)

// Edit Upah Lembur state
const isEditModalOpen = ref(false)
const editingRecord = ref(null)
const editLm = ref(0)
const editLmCount = ref(0)
const editLemburCount = ref(0)
const savingUpahLembur = ref(false)

const hitungPerkiraanTrima = computed(() => {
  if (!editingRecord.value) return 0
  const total = parseFloat(editingRecord.value.total) || 0
  const bpjsTk = parseFloat(editingRecord.value.bpjs_tk) || 0
  const bpjsKs = parseFloat(editingRecord.value.bpjs_ks) || 0
  const bpjsPen = parseFloat(editingRecord.value.bpjs_pen) || 0
  const pph = parseFloat(editingRecord.value.pph) || 0
  // Cash bon tidak dihitung dari state lokal: nilainya milik menu Kasbon.
  const cashbon = parseFloat(editingRecord.value.cashbon) || 0
  const beforeRound = total - bpjsTk - bpjsKs - bpjsPen - cashbon - pph
  return Math.ceil(beforeRound / 100) * 100
})

const selectedPeriod = computed(() => {
  return periods.value.find(p => p.id === selectedPeriodId.value)
})

const selectedPeriodDisplay = computed(() => {
  if (!selectedPeriod.value) return '—'
  if (selectedPeriod.value.name) return selectedPeriod.value.name
  return periodLabel.value
})

const periodLabel = computed(() => {
  if (!selectedPeriod.value) return ''
  const start = new Date(selectedPeriod.value.start_date)
  const end = new Date(selectedPeriod.value.end_date)
  const months = ['JANUARI', 'FEBRUARI', 'MARET', 'APRIL', 'MEI', 'JUNI', 'JULI', 'AGUSTUS', 'SEPTEMBER', 'OKTOBER', 'NOVEMBER', 'DESEMBER']
  return `${start.getDate()} ${months[start.getMonth()]} - ${end.getDate()} ${months[end.getMonth()]} ${end.getFullYear().toString().slice(-2)}`
})

// ─── Mode & lifecycle (logic_payroll_baru.md) ───

const isOnTheFly = computed(() => mode.value === 'on_the_fly')
const isLocked = computed(() => recordStatus.value === 'locked')
const canSimpan = computed(() => permission.canCreate('payroll_records') || permission.canUpdate('payroll_records'))
const canFinalisasi = computed(() => permission.canUpdate('payroll_records'))
const canLock = computed(() => permission.canUpdate('payroll_records'))
const canSync = computed(() => canSimpan.value)
const canExport = computed(() => permission.canView('payroll_export'))
const canEditRecords = computed(() => !isOnTheFly.value && !isLocked.value && permission.canUpdate('payroll_records'))

// Parse manual YYYY-MM-DD (hindari bug timezone `new Date(isoString)`)
const isPeriodEnded = computed(() => {
  if (!selectedPeriod.value?.end_date) return false
  const [y, m, d] = selectedPeriod.value.end_date.split('-').map(Number)
  return new Date() > new Date(y, m - 1, d)
})

// SIMPAN visible: setelah pilih periode & belum ada pay_records / masih draft
const showSimpanButton = computed(() => selectedPeriodId.value && (recordStatus.value === null || recordStatus.value === 'draft'))
// FINALISASI visible: periode berakhir dan sudah ada snapshot draft/generated.
// Status locked menutup finalisasi; generated boleh difinalisasi ulang supaya
// koreksi attendance/BPJS/PPh sebelum lock ikut masuk ke snapshot final.
const showFinalisasiButton = computed(() => selectedPeriodId.value && isPeriodEnded.value
  && (recordStatus.value === 'draft' || recordStatus.value === 'generated'))
// LOCK visible: sudah final (generated)
const showLockButton = computed(() => recordStatus.value === 'generated')
// UNLOCK visible: terkunci
const showUnlockButton = computed(() => recordStatus.value === 'locked')

const filteredRecords = computed(() => {
  if (!searchQuery.value) return records.value
  const q = searchQuery.value.toLowerCase()
  return records.value.filter(r => 
    r.name.toLowerCase().includes(q) || 
    r.employee_code.toLowerCase().includes(q) || 
    r.department.toLowerCase().includes(q) || 
    r.position.toLowerCase().includes(q)
  )
})

const filteredCount = computed(() => filteredRecords.value.length)

// ─── Sections ───
// Section, urutan, dan labelnya dari config (dinamis, diatur di panel Setting).
// Record masuk section pertama yang memuat kode grupnya; grup yang belum
// ditempatkan tidak ikut payroll (tidak masuk section mana pun).

const tableSections = computed(() => normalizePayrollSections(payrollConfig.value))

const sections = computed(() => {
  let startNo = 1

  return groupByPayrollSections(filteredRecords.value, tableSections.value).map((section) => {
    const item = {
      key: section.key,
      label: section.label,
      data: section.data,
      filtered: section.data,
      totals: computeSectionTotals(section.data),
      startNo,
    }

    startNo += section.data.length

    return item
  })
})

function computeSectionTotals(data) {
  const sum = (key) => data.reduce((acc, r) => acc + (parseFloat(r[key]) || 0), 0)
  return {
    hari_kerja: data.reduce((acc, r) => acc + (parseInt(r.hari_kerja) || 0), 0),
    lm: data.reduce((acc, r) => acc + (parseInt(r.lm) || 0), 0),
    lembur_count: data.reduce((acc, r) => acc + (parseInt(r.lembur_count) || 0), 0),
    gaji: sum('gaji'),
    upah_lembur: sum('upah_lembur'),
    revisi: sum('revisi'),
    tunjangan: sum('tunjangan'),
    premi_hadir: sum('premi_hadir'),
    insentif: sum('insentif'),
    pblt: sum('pblt'),
    total: sum('total'),
    bpjs_tk: sum('bpjs_tk'),
    bpjs_ks: sum('bpjs_ks'),
    bpjs_pen: sum('bpjs_pen'),
    cashbon: sum('cashbon'),
    pph: sum('pph'),
    potongan_lain: sum('potongan_lain'),
    gaji_bersih: sum('gaji_bersih'),
  }
}

const grandTotals = computed(() => {
  return computeSectionTotals(filteredRecords.value)
})

// ─── Overall Totals (for summary cards) ───

const totals = computed(() => {
  const sum = (key) => records.value.reduce((acc, r) => acc + (parseFloat(r[key]) || 0), 0)
  return {
    all_gaji_bersih: sum('gaji_bersih'),
    all_gaji_pokok: sum('gaji_pokok'),
    all_upah_lembur: sum('upah_lembur'),
    all_bpjs: sum('bpjs_tk') + sum('bpjs_ks') + sum('bpjs_pen'),
    all_potongan: sum('bpjs_tk') + sum('bpjs_ks') + sum('bpjs_pen') + sum('cashbon') + sum('pph') + sum('potongan_lain'),
    all_employees: records.value.length,
  }
})

// ─── Helpers ───

function formatCurrency(value, showZero = false) {
  if (!value && value !== 0) return '-'
  if (parseFloat(value) === 0 && !showZero) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 0, maximumFractionDigits: 0 }).format(value)
}

// ─── API: Periods ───

async function fetchPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    periods.value = res.data || []
  } catch (error) {
    console.error('Error fetching periods', error)
  }
}

// ─── API: Payroll Config ───

async function fetchPayrollConfig() {
  try {
    const res = await get('/api/v1/payroll/configs/gaji_karyawan')
    if (res.config) payrollConfig.value = res.config
    groupOptions.value = Array.isArray(res.group_options) ? res.group_options : []
    configUpdatedBy.value = res.updated_by || ''
    configUpdatedAt.value = res.updated_at || ''
  } catch (error) {
    console.error('Error fetching payroll config', error)
  }
}

// Panel Setting menyimpan sendiri; halaman cukup memakai config hasil simpan
// (dan menyegarkan jejak "diubah oleh/tanggal").
async function onSettingsSaved(config) {
  if (config) payrollConfig.value = config
  await fetchPayrollConfig()
}

// ─── API: Records ───

async function fetchRecords() {
  if (!selectedPeriodId.value || !activeWorkBaseId.value) {
    records.value = []
    return
  }
  try {
    let url = `/api/v1/payroll/gaji-karyawan?period_id=${selectedPeriodId.value}`
    // Buku yang sedang dipegang — server menolak 422 tanpa work_base_id.
    url += `&work_base_id=${activeWorkBaseId.value}`
    if (activeSegment.value) {
      url += `&segment=${activeSegment.value}`
    }
    const res = await get(url)
    records.value = res.data || []
    excluded.value = res.excluded ?? { count: 0, groups: [] }
    mode.value = res.mode || 'on_record'
    recordStatus.value = res.record_status ?? null
  } catch (error) {
    console.error('Error fetching records', error)
    records.value = []
    excluded.value = { count: 0, groups: [] }
  }
}

async function switchSegment(seg) {
  activeSegment.value = seg
  await fetchRecords()
}

async function onPeriodChange() {
  const period = periods.value.find(p => p.id === selectedPeriodId.value)
  activeSegment.value = period?.is_split ? 'A' : null
  searchQuery.value = ''
  await fetchRecords()
}

function handleExport() {
  const token = localStorage.getItem('token')
  const params = new URLSearchParams()
  if (selectedPeriodId.value) params.append('period_id', selectedPeriodId.value)
  if (activeWorkBaseId.value) params.append('work_base_id', activeWorkBaseId.value)
  if (activeSegment.value) params.append('segment', activeSegment.value)

  const url = `/api/v1/payroll/gaji-karyawan/export?${params.toString()}`
  
  notification.info('Sedang menyiapkan file Excel...')
  
  fetch(url, { headers: { 'Authorization': `Bearer ${token}` } })
    .then(r => {
      if (!r.ok) throw new Error('Gagal export Excel')
      return r.blob()
    })
    .then(blob => {
      const downloadUrl = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = downloadUrl
      link.setAttribute('download', `Laporan_Gaji_Karyawan_${activeSegment.value ? 'Segmen_'+activeSegment.value : 'Periode'}.xlsx`)
      document.body.appendChild(link)
      link.click()
      document.body.removeChild(link)
      URL.revokeObjectURL(downloadUrl)
    })
    .catch(err => {
      console.error(err)
      notification.error('Gagal export Excel')
    })
}

// ─── Lifecycle Payroll: Simpan → Finalisasi → Lock → Unlock ───

async function handleSimpan() {
  if (!selectedPeriodId.value || !activeWorkBaseId.value) return
  if (!confirm(`Simpan snapshot payroll buku ${activeWorkBaseLabel.value} · ${selectedPeriodDisplay.value} untuk ${records.value.length} karyawan?`)) return
  processingSimpan.value = true
  try {
    const res = await post('/api/v1/payroll/gaji-karyawan/simpan', {
      period_id: selectedPeriodId.value,
      segment: activeSegment.value,
      work_base_id: activeWorkBaseId.value,
    })
    notification.success(res.message || 'Snapshot berhasil disimpan.')
    await fetchRecords()
  } catch (error) {
    console.error('Error saving snapshot', error)
    notification.error(error.message || 'Gagal menyimpan snapshot.')
  } finally {
    processingSimpan.value = false
  }
}

async function handleFinalisasi() {
  if (!selectedPeriodId.value || !activeWorkBaseId.value) return
  const konfirmasi = recordStatus.value === 'generated'
    ? `Finalisasi ulang payroll buku ${activeWorkBaseLabel.value} · ${selectedPeriodDisplay.value}? Snapshot final akan dihitung ulang dari data terbaru dan menimpa hasil finalisasi sebelumnya.`
    : `Finalisasi payroll buku ${activeWorkBaseLabel.value} · ${selectedPeriodDisplay.value}? Status record buku ini akan menjadi generated.`
  if (!confirm(konfirmasi)) return
  processingFinalisasi.value = true
  try {
    const res = await post('/api/v1/payroll/gaji-karyawan/finalisasi', {
      period_id: selectedPeriodId.value,
      segment: activeSegment.value,
      work_base_id: activeWorkBaseId.value,
    })
    notification.success(res.message || 'Payroll berhasil difinalisasi.')
    await fetchRecords()
  } catch (error) {
    console.error('Error finalisasi', error)
    notification.error(error.message || 'Gagal finalisasi payroll.')
  } finally {
    processingFinalisasi.value = false
  }
}

async function handleLock() {
  if (!selectedPeriodId.value || !activeWorkBaseId.value) return
  if (!confirm(`Kunci payroll buku ${activeWorkBaseLabel.value} · ${selectedPeriodDisplay.value}? Record yang sudah dikunci tidak dapat diedit.`)) return
  processingLock.value = true
  try {
    const res = await post('/api/v1/payroll/gaji-karyawan/lock', {
      period_id: selectedPeriodId.value,
      segment: activeSegment.value,
      work_base_id: activeWorkBaseId.value,
    })
    notification.success(res.message || 'Payroll berhasil dikunci.')
    await fetchRecords()
  } catch (error) {
    console.error('Error lock', error)
    notification.error(error.message || 'Gagal mengunci payroll.')
  } finally {
    processingLock.value = false
  }
}

function openUnlockModal() {
  unlockPassword.value = ''
  isUnlockModalOpen.value = true
}

function closeUnlockModal() {
  isUnlockModalOpen.value = false
  unlockPassword.value = ''
}

async function handleUnlock() {
  if (!unlockPassword.value) {
    notification.warning('Masukkan password unlock dulu.')
    return
  }
  processingUnlock.value = true
  try {
    const res = await post('/api/v1/payroll/gaji-karyawan/unlock', {
      period_id: selectedPeriodId.value,
      segment: activeSegment.value,
      work_base_id: activeWorkBaseId.value,
      password: unlockPassword.value,
    })
    notification.success(res.message || 'Payroll berhasil dibuka kuncinya.')
    closeUnlockModal()
    await fetchRecords()
  } catch (error) {
    console.error('Error unlock', error)
    notification.error(error.message || 'Gagal membuka kunci payroll.')
  } finally {
    processingUnlock.value = false
  }
}

// ─── Update Data (sync-missing): tambah karyawan yang belum ada di pay_record ───

function openSyncModal() {
  if (!selectedPeriodId.value) {
    notification.warning('Pilih periode terlebih dahulu.')
    return
  }
  showSyncModal.value = true
}

async function handleSyncMissing() {
  if (!selectedPeriodId.value || !activeWorkBaseId.value) return
  processingSync.value = true
  try {
    const res = await post('/api/v1/payroll/gaji-karyawan/sync-missing', {
      period_id: selectedPeriodId.value,
      segment: activeSegment.value,
      work_base_id: activeWorkBaseId.value,
    })
    notification.success(res.message || 'Data berhasil diupdate.')
    showSyncModal.value = false
    await fetchRecords()
  } catch (error) {
    console.error('Error sync missing records', error)
    notification.error(error.message || 'Gagal update data.')
  } finally {
    processingSync.value = false
  }
}

// ─── Edit Upah Lembur ───

function openEditModal(record) {
  editingRecord.value = record
  editLm.value = record.lm || 0
  editLmCount.value = (record.lm_count ?? record.lm) || 0
  editLemburCount.value = record.lembur_count || 0
  isEditModalOpen.value = true
}

function closeEditModal() {
  isEditModalOpen.value = false
  editingRecord.value = null
  editLm.value = 0
  editLmCount.value = 0
  editLemburCount.value = 0
}

async function saveUpahLembur() {
  if (!editingRecord.value) return
  savingUpahLembur.value = true
  try {
    const res = await put(`/api/v1/payroll/gaji-karyawan/${editingRecord.value.id}/upah-lembur`, {
      lm: editLm.value || 0,
      lm_count: editLmCount.value || 0,
      lembur_count: editLemburCount.value || 0,
    })
    
    // Update local record
    const idx = records.value.findIndex(r => r.id === editingRecord.value.id)
    if (idx !== -1) {
      records.value[idx].lm = res.data.lm
      records.value[idx].lm_count = res.data.lm_count
      records.value[idx].lembur_count = res.data.lembur_count
      records.value[idx].cashbon = res.data.cashbon
      records.value[idx].upah_lembur = res.data.upah_lembur
      records.value[idx].pblt = res.data.pblt
      records.value[idx].total = res.data.total
      records.value[idx].gaji_bersih = res.data.gaji_bersih
    }
    
    notification.success(res.message || 'Data lembur berhasil diupdate.')
    closeEditModal()
  } catch (error) {
    console.error('Error updating lembur', error)
    notification.error(error.message || 'Gagal update data lembur.')
  } finally {
    savingUpahLembur.value = false
  }
}

// Ganti buku → muat ulang daftar. Periode tetap, tetapi data buku lama dibuang
// supaya tidak ada baris buku lain yang tertinggal di layar.
watch(activeWorkBaseId, () => {
  if (!ready.value) return
  records.value = []
  excluded.value = { count: 0, groups: [] }
  recordStatus.value = null
  searchQuery.value = ''
  fetchRecords()
})

onMounted(() => {
  // Tunggu work base selesai dimuat supaya fetch pertama langsung terlingkup.
  workBase.fetch().then(() => {
    ready.value = true
    fetchPeriods()
    fetchPayrollConfig()
  })
})
</script>

<style scoped>
.sticky-col {
  position: sticky;
  background-color: var(--bg-card);
}
.sticky-col-last {
  position: sticky;
  border-right: 2px solid var(--border-soft) !important;
  box-shadow: 4px 0 8px -4px rgba(0, 0, 0, 0.08);
  background-color: var(--bg-card);
}

tr:nth-child(even) .sticky-col,
tr:nth-child(even) .sticky-col-last {
  background-color: var(--bg-main) !important;
}
tr:hover .sticky-col,
tr:hover .sticky-col-last {
  background-color: var(--bg-elevated) !important;
}
thead tr .sticky-col,
thead tr .sticky-col-last {
  background-color: var(--bg-elevated) !important;
}

.hover-row:hover {
  background-color: rgba(var(--primary-glow), 0.05) !important;
}

::-webkit-scrollbar {
  height: 6.5px;
  width: 6.5px;
}
::-webkit-scrollbar-track {
  background: transparent;
}
::-webkit-scrollbar-thumb {
  background: var(--text-soft);
  border-radius: 3px;
}
::-webkit-scrollbar-thumb:hover {
  background: var(--text-muted);
}
</style>
