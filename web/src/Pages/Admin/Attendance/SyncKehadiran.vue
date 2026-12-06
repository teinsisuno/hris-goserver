<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Header -->
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Sync Kehadiran</h1>
        <p class="ui-page-sub">
          Sinkronisasi data fingerprint ke attendance prepare — review & approve per tanggal
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="secondary" @click="isSettingsOpen = true" title="Pengaturan tab group">
          <template #icon-left>
            <i class="bx bx-cog text-lg"></i>
          </template>
          Pengaturan
        </BaseButton>
        <BaseButton
          variant="primary"
          :loading="isSyncing"
          @click="!auth.canUpdate('attendances') ? null : handleSync()"
          :disabled="!auth.canUpdate('attendances')"
          :class="!auth.canUpdate('attendances') ? 'opacity-50 cursor-not-allowed' : ''"
        >
          <template #icon-left>
            <svg class="w-4 h-4" :class="{ 'animate-spin': isSyncing }" viewBox="0 0 24 24" fill="none"
              stroke="currentColor" stroke-width="2.5">
              <path d="M23 4v6h-6" />
              <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10" />
            </svg>
          </template>
          Sync
        </BaseButton>
        <BaseButton
          variant="secondary"
          :disabled="!auth.canUpdate('attendances') || !canLengkapiJkt || !activeWorkBaseId || !selectedPeriod"
          title="Lengkapi jam kehadiran karyawan group Jakarta dari jadwal shift"
          @click="openLengkapiJkt"
        >
          <template #icon-left>
            <i class="bx bx-check-double text-base"></i>
          </template>
          Lengkapi JKT
        </BaseButton>
        <BaseButton
          variant="secondary"
          :loading="isAuditing"
          @click="!auth.canUpdate('attendances') ? null : handleAudit()"
          :disabled="!auth.canUpdate('attendances')"
          :class="!auth.canUpdate('attendances') ? 'opacity-50 cursor-not-allowed' : ''"
        >
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
              <path d="M9 12l2 2 4-4" />
            </svg>
          </template>
          Audit Kehadiran
        </BaseButton>
        <BaseButton variant="secondary" :loading="isLocking" @click="!auth.canUpdate('attendances') ? null : handleKunci()" :disabled="!auth.canUpdate('attendances')">
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="3" y="11" width="18" height="11" rx="2" ry="2" />
              <path d="M7 11V7a5 5 0 0 1 10 0v4" />
            </svg>
          </template>
          Kunci
        </BaseButton>
      </div>
    </div>

    <!-- Status Banner -->
    <div v-if="syncResult || calculateResult" class="p-3 rounded-md text-sm font-medium"
      :class="(syncResult?.success || calculateResult?.success)
        ? 'bg-(--success)/10 border border-(--success)/30 text-(--success)'
        : 'bg-(--danger)/10 border border-(--danger)/30 text-(--danger)'">
      {{ syncResult?.message || calculateResult?.message }}
      <button class="ml-2 underline text-xs"
        @click="syncResult = null; calculateResult = null">Tutup</button>
    </div>

    <!-- Tab tampilan (buatan HR di Pengaturan → Group): muncul di atas tabel -->
    <PageTabs v-if="viewTabItems.length > 0" v-model="viewTab" :tabs="viewTabItems" />

    <!-- Stats Cards -->
    <div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
      <BaseCard v-for="stat in statsCards" :key="stat.label" padding="p-3" class="text-center">
        <p class="text-2xl font-bold" :class="stat.color">{{ stat.value }}</p>
        <p class="text-xs text-(--text-muted)">{{ stat.label }}</p>
      </BaseCard>
    </div>

    <!-- Toolbar: Period + Date Navigation -->
    <BaseCard>
      <div class="flex flex-col lg:flex-row lg:items-end lg:justify-between gap-4">
        <!-- Period Selector -->
        <div class="ui-field lg:max-w-xs">
          <label class="ui-label">Periode</label>
          <select v-model="selectedPeriod" class="ui-select" @change="onPeriodChange" :disabled="isLoading">
            <option v-for="p in payPeriods" :key="p.id" :value="p.id">{{ p.label }}</option>
          </select>
        </div>

        <!-- Date Navigation -->
        <div class="flex items-center gap-2">
          <button class="ui-btn ui-btn-secondary ui-btn-sm w-8 px-0 shrink-0"
            title="Tanggal sebelumnya" :disabled="dateWindowStart <= 0" @click="shiftWindow(-1)">
            <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <path d="M15 18l-6-6 6-6" />
            </svg>
          </button>

          <button v-for="d in visibleDates" :key="d.date"
            class="ui-btn ui-btn-sm w-10 px-0 font-mono font-semibold shrink-0"
            :class="d.date === activeDate ? 'ui-btn-primary' : 'ui-btn-secondary'" @click="activeDate = d.date">
            {{ d.day }}
          </button>

          <button class="ui-btn ui-btn-secondary ui-btn-sm w-8 px-0 shrink-0"
            title="Tanggal berikutnya" :disabled="dateWindowEnd >= allDates.length" @click="shiftWindow(1)">
            <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <path d="M9 18l6-6-6-6" />
            </svg>
          </button>

          <span class="text-xs text-(--text-muted) ml-2 hidden sm:inline">
            {{ formatDate(activeDate) }}
          </span>
        </div>
      </div>
    </BaseCard>

    <!-- Filter Bar -->
    <BaseCard padding="p-3">
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <div class="relative">
            <svg class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)" viewBox="0 0 24 24"
              fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="11" cy="11" r="8" />
              <path d="M21 21l-4.35-4.35" />
            </svg>
            <input v-model="searchQuery" type="text" placeholder="Cari karyawan..."
              class="ui-input ui-input-icon w-56" @input="filterData" />
          </div>
          <select v-model="filterDepartment" class="ui-select w-44" @change="filterData">
            <option value="">Semua Departemen</option>
            <option v-for="d in departments" :key="d" :value="d">{{ d }}</option>
          </select>
          <select v-model="filterStatus" class="ui-select w-40" @change="filterData">
            <option value="">Semua Status</option>
            <option value="hadir">Hadir</option>
            <option value="lembur">Lembur</option>
            <option value="absent">Absen</option>
            <option value="cek">Belum Lengkap</option>
          </select>
        </div>
        <div class="flex gap-2 items-center">
          <div v-if="isLoading" class="flex items-center gap-1 text-sm text-(--text-muted)">
            <svg class="w-4 h-4 animate-spin" viewBox="0 0 24 24" fill="none">
              <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="2" stroke-dasharray="31.4 31.4" />
            </svg>
            Memuat data...
          </div>
          <div class="text-sm text-(--text-muted)">
            <i class="bx bx-info-circle text-base align-middle mr-1"></i>
            Klik cell untuk edit absensi
          </div>
        </div>
      </div>
    </BaseCard>

    <!-- Table -->
    <BaseCard padding="p-0" class="overflow-hidden">
      <div class="overflow-auto" style="max-height: var(--table-max-h)">
        <table class="ui-table">
          <thead class="sticky top-0 z-20 shadow-sm">
            <tr>
              <th class="sticky left-0 z-30 min-w-[190px]">Nama</th>
              <th v-for="d in visibleDates" :key="d.date" class="text-center min-w-[110px]"
                :class="{ 'bg-(--bg-muted)': d.isWeekend, 'ring-2 ring-inset ring-(--primary)': d.date === activeDate }">
                <div>{{ d.dateDisplay }}</div>
                <div class="text-[10px]">{{ d.dayName }}</div>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="emp in filteredEmployees" :key="emp.id">
              <td class="sticky left-0 bg-(--bg-card) py-0 font-medium text-(--text-main) z-10">
                <div class="py-2">
                  <div class="text-sm font-semibold">{{ emp.name }}</div>
                  <div class="text-xs text-(--text-muted)">{{ emp.nip }}</div>
                  <div class="text-xs text-(--text-soft)">{{ emp.department }}</div>
                </div>
              </td>

              <!-- Date columns -->
              <td v-for="d in visibleDates" :key="d.date"
                class="px-2 py-0 text-center align-top transition border-l border-(--border-soft)/30"
                :class="[
                  { 'bg-(--bg-muted)/50': d.isWeekend },
                  !auth.canUpdate('attendances') ? 'cursor-not-allowed' : 'cursor-pointer hover:bg-(--bg-elevated)'
                ]"
                @click="!auth.canUpdate('attendances') ? null : openEdit(emp, d)"
              >
                <div class="py-2 space-y-1">
                  <!-- Check In -->
                  <div class="text-xs font-mono"
                    :class="getDayData(emp, d.date).checkIn ? 'text-(--text-main)' : 'text-(--text-muted)'">
                    <span class="text-[10px] text-(--text-soft) mr-0.5">in</span>{{ getDayData(emp, d.date).checkIn ||
                      '--:--'
                    }}
                  </div>
                  <!-- Check Out -->
                  <div class="text-xs font-mono"
                    :class="getDayData(emp, d.date).checkOut ? 'text-(--text-muted)' : 'text-(--text-muted)'">
                    <span class="text-[10px] text-(--text-soft) mr-0.5">out</span>{{ getDayData(emp, d.date).checkOut ||
                      '--:--' }}
                  </div>
                  <!-- Overtime -->
                  <div class="text-[10px]"
                    :class="getDayData(emp, d.date).overtime ? 'text-(--warning)' : 'text-(--text-muted)'">
                    {{ getDayData(emp, d.date).overtime || '-' }}
                  </div>
                  <!-- Status Badge -->
                  <span class="ui-badge h-4 px-1.5 text-[10px] font-semibold"
                    :class="statusBadgeClass(getDayData(emp, d.date).status)">
                    {{ getDayData(emp, d.date).statusLabel || statusLabel(getDayData(emp, d.date).status) }}
                  </span>
                  <!-- Review Status -->
                  <span v-if="getDayData(emp, d.date).reviewStatus"
                    class="ui-badge h-4 px-1.5 text-[10px] font-semibold"
                    :class="reviewBadgeClass(getDayData(emp, d.date).reviewStatus)">
                    {{ getDayData(emp, d.date).reviewStatusLabel || reviewLabel(getDayData(emp, d.date).reviewStatus) }}
                  </span>
                </div>
              </td>
            </tr>

            <tr v-if="filteredEmployees.length === 0">
              <td :colspan="visibleDates.length + 1">
                <div class="ui-empty">
                  <div v-if="isLoading" class="ui-spinner"></div>
                  <i v-else class="bx bx-inbox"></i>
                  <p>{{ isLoading ? 'Memuat data…' : 'Tidak ada data untuk ditampilkan' }}</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Pagination -->
    <div class="flex justify-between items-center text-sm text-(--text-muted)">
      <span>{{ isLoading ? 'Memuat...' : `Menampilkan ${filteredEmployees.length} karyawan` }}</span>
    </div>

    <!-- Edit Modal -->
    <BaseModal v-if="editingCell" :show="!!editingCell" title="Edit Absensi" size="lg" @close="closeEdit">
      <div class="p-3 bg-(--bg-elevated) rounded-md mb-4">
        <p class="text-sm font-semibold text-(--text-main)">{{ editingCell.employee.name }}</p>
        <p class="text-xs text-(--text-muted) mt-1">
          <i class="bx bx-calendar text-sm align-middle mr-1"></i>
          {{ formatDate(editingCell.date.date) }} — {{ editingCell.date.dayName }}
        </p>
      </div>

      <!-- Error alert -->
      <div v-if="editError"
        class="mb-4 p-3 rounded-md text-sm font-medium bg-(--danger)/10 border border-(--danger)/30 text-(--danger)">
        {{ editError }}
      </div>

      <!-- Hasil Audit Baris Ini -->
      <div v-if="editNotice"
        class="mb-4 p-3 rounded-md text-sm font-medium bg-(--success)/10 border border-(--success)/30 text-(--success)">
        {{ editNotice }}
      </div>

      <div class="space-y-4">
        <div class="grid grid-cols-2 gap-4">
          <div class="ui-field">
            <label class="ui-label">Check-in</label>
            <input v-model="editForm.checkIn" type="time" class="ui-input" :disabled="editForm.isLocked" />
          </div>
          <div class="ui-field">
            <label class="ui-label">Check-out</label>
            <input v-model="editForm.checkOut" type="time" class="ui-input" :disabled="editForm.isLocked" />
          </div>
        </div>

        <div class="ui-field">
          <label class="ui-label">Status</label>
          <select v-model="editForm.status" class="ui-select" :disabled="editForm.isLocked">
            <option value="hadir">Hadir</option>
            <option value="lembur">Lembur</option>
            <option value="absent">Absen</option>
            <option value="libur">Libur</option>
            <option value="off">Off</option>
            <optgroup label="Cuti / Izin / Sakit">
              <option v-for="lt in leaveTypeOptions" :key="lt.code" :value="lt.code">
                {{ lt.name }}
              </option>
            </optgroup>
          </select>
        </div>

        <div class="ui-field">
          <label class="ui-label">Catatan</label>
          <textarea v-model="editForm.notes" rows="2" class="ui-textarea" :disabled="editForm.isLocked"
            placeholder="Catatan..."></textarea>
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div class="ui-field">
            <label class="ui-label">Review</label>
            <input :value="reviewLabel(editForm.reviewStatus)" readonly class="ui-input opacity-60" />
          </div>
          <div class="ui-field">
            <label class="ui-label">Keterlambatan (menit)</label>
            <input :value="editForm.lateMinutes" readonly type="text" class="ui-input opacity-60" />
          </div>
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div class="ui-field">
            <label class="ui-label">Lembur (menit)</label>
            <input v-model.number="editForm.overtime" type="number" min="0" step="1" class="ui-input"
              :disabled="editForm.isLocked" />
          </div>
          <div class="ui-field">
            <label class="ui-label">LM (menit)</label>
            <input v-model.number="editForm.lm" type="number" min="0" step="1" class="ui-input"
              :disabled="editForm.isLocked" />
          </div>
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div class="ui-field">
            <label class="ui-label">Lembur Count (setelah multiplier)</label>
            <input v-model.number="editForm.overtimeCount" type="number" min="0" step="1" class="ui-input"
              :disabled="editForm.isLocked" />
          </div>
          <div class="ui-field">
            <label class="ui-label">LM Count (setelah multiplier)</label>
            <input v-model.number="editForm.lmCount" type="number" min="0" step="1" class="ui-input"
              :disabled="editForm.isLocked" />
          </div>
        </div>
      </div>

      <template #footer>
        <div class="flex gap-3 w-full">
          <BaseButton variant="secondary" @click="closeEdit">Tutup</BaseButton>
          <BaseButton variant="secondary" :loading="isAuditingRow"
            :disabled="!editForm.prepareId || editForm.isLocked || !auth.canUpdate('attendances')" @click="handleAuditRow">
            <template #icon-left>
              <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
                <path d="M9 12l2 2 4-4" />
              </svg>
            </template>
            Audit Baris Ini
          </BaseButton>
          <span class="flex-1"></span>
          <BaseButton variant="primary" :loading="isSaving" :disabled="editForm.isLocked" @click="handleSaveEdit">
            <template #icon-left>
              <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z" />
                <polyline points="17 21 17 13 7 13 7 21" />
                <polyline points="7 3 7 8 15 8" />
              </svg>
            </template>
            Simpan
          </BaseButton>
        </div>
      </template>
    </BaseModal>

    <!-- Audit Kehadiran Modal -->
    <BaseModal v-if="showAuditModal" :show="showAuditModal" title="Audit Kehadiran" size="lg"
      :closeable="!isAuditing" @close="closeAudit">
      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          Audit menilai ulang status dan review setiap baris kehadiran dengan aturan yang sama
          di seluruh aplikasi (pola kerja, cuti, Minggu/libur, dan durasi kerja). Baris terkunci
          dilewati. Setelah selesai, halaman hasil audit terbuka otomatis.
        </p>
        <p class="text-xs text-(--text-soft)">
          Lingkup: buku <span class="font-medium text-(--text-main)">{{ activeKey ?? '-' }}</span>
        </p>

        <div class="grid grid-cols-3 gap-3">
          <div class="ui-field">
            <label class="ui-label">Periode</label>
            <select v-model="auditPeriodId" class="ui-select" :disabled="isAuditing"
              @change="onAuditPeriodChange">
              <option v-for="p in payPeriods" :key="p.id" :value="p.id">{{ p.label }}</option>
            </select>
          </div>
          <div class="ui-field">
            <label class="ui-label">Dari Tanggal</label>
            <input v-model="auditStartDate" type="date" class="ui-input" :min="auditMinDate"
              :max="auditMaxDate" :disabled="isAuditing" />
          </div>
          <div class="ui-field">
            <label class="ui-label">Sampai Tanggal</label>
            <input v-model="auditEndDate" type="date" class="ui-input" :min="auditMinDate"
              :max="auditMaxDate" :disabled="isAuditing" />
          </div>
        </div>

        <label class="flex items-center gap-2 text-sm cursor-pointer select-none">
          <input v-model="auditAll" type="checkbox" class="ui-checkbox" :disabled="isAuditing" />
          <span class="text-(--text-main)">Audit seluruh karyawan pada periode ini</span>
        </label>

        <template v-if="!auditAll">
          <div class="flex items-center gap-2">
            <div class="relative flex-1">
              <svg class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft) pointer-events-none"
                viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <circle cx="11" cy="11" r="8" /><path d="M21 21l-4.35-4.35" />
              </svg>
              <input v-model="auditSearch" type="text" class="ui-input ui-input-icon"
                placeholder="Cari nama atau NIP..." :disabled="isAuditing" />
            </div>
            <BaseButton variant="secondary" size="sm"
              :disabled="isAuditing || filteredAuditEmployees.length === 0"
              @click="toggleAuditAllVisible">
              {{ auditAllVisibleSelected ? 'Kosongkan' : 'Pilih semua' }}
            </BaseButton>
          </div>

          <div class="rounded-md border border-(--border-soft) max-h-64 overflow-y-auto">
            <div v-if="auditLoadingEmployees" class="ui-empty">
              <div class="ui-spinner"></div>
              <p>Memuat karyawan…</p>
            </div>
            <div v-else-if="filteredAuditEmployees.length === 0" class="ui-empty">
              <i class="bx bx-user-x"></i>
              <p>Tidak ada karyawan Karyawan Periode di buku ini.</p>
            </div>
            <label v-for="emp in filteredAuditEmployees" :key="emp.id"
              class="flex items-center gap-3 px-3 py-2 border-b border-(--border-soft) last:border-b-0 cursor-pointer hover:bg-(--bg-elevated)">
              <input type="checkbox" class="ui-checkbox" :checked="auditSelectedIds.has(emp.id)"
                :disabled="isAuditing" @change="toggleAuditEmployee(emp.id)" />
              <span class="flex-1 text-sm text-(--text-main)">{{ emp.name }}</span>
              <span class="text-xs font-mono text-(--text-muted)">{{ emp.nip || '-' }}</span>
            </label>
          </div>
        </template>

        <p class="text-xs text-(--text-soft)">
          <template v-if="auditAll">
            Seluruh karyawan pada periode terpilih ({{ auditEmployees.length }} orang).
          </template>
          <template v-else>{{ auditSelectedIds.size }} karyawan dipilih.</template>
        </p>

        <p v-if="auditRangeError" class="ui-error">{{ auditRangeError }}</p>

        <div v-if="auditResult" class="p-3 rounded-md text-sm font-medium"
          :class="auditResult.success
            ? 'bg-(--success)/10 border border-(--success)/30 text-(--success)'
            : 'bg-(--danger)/10 border border-(--danger)/30 text-(--danger)'">
          {{ auditResult.message }}
        </div>

        <div v-if="isAuditing" class="rounded-md border border-(--border-soft) p-3 space-y-1">
          <p class="text-sm text-(--text-main)">
            <span class="font-medium">{{ auditStatusLabel(auditProgress?.status) }}</span>
            <span class="text-(--text-muted)">
              — {{ auditProgress?.processed ?? 0 }} /
              {{ auditProgress?.total || '?' }} baris
            </span>
          </p>
          <div class="h-1.5 rounded-full bg-(--bg-muted) overflow-hidden">
            <div class="h-full bg-(--primary) transition-all"
              :style="{ width: auditProgressPercent + '%' }"></div>
          </div>
          <p v-if="auditProgress?.message" class="text-xs text-(--text-soft)">
            {{ auditProgress.message }}
          </p>
        </div>
      </div>

      <template #footer>
        <div class="flex gap-3 w-full">
          <BaseButton variant="secondary" :disabled="isAuditing" @click="closeAudit">Batal</BaseButton>
          <span class="flex-1"></span>
          <BaseButton variant="primary" :loading="isAuditing"
            :disabled="!!auditRangeError || isAuditing || auditLoadingEmployees"
            @click="startAudit">
            <template #icon-left>
              <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
                <path d="M9 12l2 2 4-4" />
              </svg>
            </template>
            Jalankan Audit
          </BaseButton>
        </div>
      </template>
    </BaseModal>

    <!-- Sync Modal -->
    <BaseModal v-if="showSyncModal" :show="showSyncModal" title="Sync Kehadiran" size="sm"
      @close="showSyncModal = false">
      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          Pilih rentang tanggal untuk sinkronisasi data fingerprint ke attendance prepare.
        </p>
        <p class="text-xs text-(--text-soft)">
          Lingkup: buku <span class="font-medium text-(--text-main)">{{ activeKey ?? '-' }}</span>
        </p>
        <p class="text-xs text-(--text-soft)">
          Baris yang sudah dikunci tidak diubah. Kunci baris final sebelum sync ulang.
          Tanggal setelah hari ini tidak diproses.
        </p>
        <div class="grid grid-cols-2 gap-4">
          <div class="ui-field">
            <label class="ui-label">Dari Tanggal</label>
            <input v-model="processStartDate" type="date" class="ui-input" />
          </div>
          <div class="ui-field">
            <label class="ui-label">Sampai Tanggal</label>
            <input v-model="processEndDate" type="date" :max="todayIso" class="ui-input" />
          </div>
        </div>
        <div class="ui-field">
          <label class="ui-label">Karyawan (Opsional)</label>
          <select v-model="syncEmployeeId" class="ui-select">
            <option value="">Semua Karyawan (di buku ini)</option>
            <option v-for="emp in employees" :key="emp.id" :value="emp.id">
              {{ emp.name }} ({{ emp.nip }})
            </option>
          </select>
        </div>
      </div>
      <template #footer>
        <div class="flex gap-3 w-full">
          <BaseButton variant="secondary" @click="showSyncModal = false">Batal</BaseButton>
          <span class="flex-1"></span>
          <BaseButton variant="primary" :loading="isSyncing" @click="handleProceedSync">
            <template #icon-left>
              <svg class="w-4 h-4" :class="{ 'animate-spin': isSyncing }" viewBox="0 0 24 24" fill="none"
                stroke="currentColor" stroke-width="2.5">
                <path d="M23 4v6h-6" />
                <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10" />
              </svg>
            </template>
            Proses Sync
          </BaseButton>
        </div>
      </template>
    </BaseModal>

    <!-- Modal rentang tanggal Lengkapi JKT -->
    <LengkapiJktModal
      :show="isLengkapiJktOpen"
      :period-id="selectedPeriod"
      :work-base-id="activeWorkBaseId"
      :period-start="getPeriodDates().start"
      :period-end="getPeriodDates().end"
      :today="todayIso"
      @close="isLengkapiJktOpen = false"
      @processed="onLengkapiJktProcessed"
    />

    <!-- Offcanvas pengaturan tab group -->
    <SyncKehadiranSettingsOffcanvas
      :show="isSettingsOpen"
      @close="isSettingsOpen = false"
      @saved="onSettingsSaved"
    />

  </div>
</template>

<script setup>
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseModal from '@/Components/BaseModal.vue'
import PageTabs from '@/Components/PageTabs.vue'
import SyncKehadiranSettingsOffcanvas from './Components/SyncKehadiranSettingsOffcanvas.vue'
import LengkapiJktModal from './Components/LengkapiJktModal.vue'
import { useWorkBaseStore } from '@/Stores/workBase'
import { useApi } from '../../../composables/useApi'
import { useAuth } from '../../../composables/useAuth'

const { get, post } = useApi()
const auth = useAuth()
const route = useRoute()
const router = useRouter()
const workBase = useWorkBaseStore()
const ready = ref(false)

// ── Konteks work_base ──
// Tab aktif hidup di alamat halaman (`?tab=CODE`), mengikuti pola Manual Sync &
// Data Karyawan. `ready` menahan daftar tab sampai work base selesai dimuat,
// supaya PageTabs tidak menormalkan URL ke daftar yang belum lengkap.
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

// ── Helpers tanggal ──
// Tanggal lokal dalam bentuk Y-m-d. Jangan memakai `toISOString()` untuk "hari ini":
// ia mengonversi ke UTC, sehingga di WIB (UTC+7) tanggalnya mundur sehari sebelum 07:00.
function localIsoDate(date = new Date()) {
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

// ── State ──
const isSyncing = ref(false)
const isAuditing = ref(false)
const isCalculating = ref(false)
const isLocking = ref(false)
const isLoading = ref(true)
const isSaving = ref(false)
const isAuditingRow = ref(false)
const syncResult = ref(null)
const calculateResult = ref(null)
const selectedPeriod = ref('current')
const activeDate = ref(localIsoDate())
const dateWindowStart = ref(0)
const searchQuery = ref('')
const filterDepartment = ref('')
const filterStatus = ref('')
const editingCell = ref(null)
const apiError = ref(null)
const showAuditModal = ref(false)
const showSyncModal = ref(false)
const showHitungLemburModal = ref(false)
const processStartDate = ref('')
const processEndDate = ref('')
const todayIso = localIsoDate()
const syncEmployeeId = ref('')
const editError = ref(null)
const editNotice = ref(null)
const isSettingsOpen = ref(false)
const canLengkapiJkt = computed(() => auth.canUpdate('attendances'))
const isLengkapiJktOpen = ref(false)
const jktGroupCodes = ref([])

// ── Audit Kehadiran ──
// Audit berjalan sebagai job latar belakang; halaman memantau progres lewat
// polling lalu pindah ke halaman hasil setelah selesai.
const auditPeriodId = ref('')
const auditStartDate = ref('')
const auditEndDate = ref('')
const auditSelectedIds = ref(new Set())
const auditSearch = ref('')
const auditAll = ref(true)
const auditProgress = ref(null)
const auditResult = ref(null)
const auditEmployees = ref([])
const auditLoadingEmployees = ref(false)
let auditPollTimer = null
// Di-set saat komponen dilepas: respons polling yang masih berjalan tidak boleh
// menjadwalkan ulang dirinya lalu memindahkan halaman dari komponen mati.
let auditDisposed = false

// Leave type options untuk edit modal
const leaveTypeOptions = ref([])

const editForm = ref({
  checkIn: '',
  checkOut: '',
  status: '',
  reviewStatus: '',
  lateMinutes: 0,
  overtime: 0,
  lm: 0,
  overtimeCount: 0,
  lmCount: 0,
  notes: '',
  isLocked: false,
})

// Data dari API
const employees = ref([])
const attendanceData = ref({})
const departments = ref([])
const employeeMasterGroups = ref({}) // { employee_id: [master_group_code] }

// ── Tab tampilan (buatan HR di Pengaturan → Group) ──
// Tampil di atas tabel. Bukan ?tab= (sudah dipakai pita work_base),
// melainkan state lokal per halaman — pola yang sama dengan Manual Sync.
const displayTabs = ref([])
const viewTab = ref(null)

const viewTabItems = computed(() =>
  displayTabs.value.map((t) => ({ key: t.id, label: t.name, icon: 'bx bx-group' })),
)

const activeViewTab = computed(() =>
  displayTabs.value.find((t) => t.id === viewTab.value) || null,
)

function syncViewTab() {
  if (!displayTabs.value.some((t) => t.id === viewTab.value)) {
    viewTab.value = displayTabs.value[0]?.id ?? null
  }
}

async function fetchDisplayConfig() {
  try {
    const res = await get('/api/v1/attendance/configs/sync-kehadiran')
    const cfg = res.data?.config || res.config || {}
    displayTabs.value = Array.isArray(cfg.display_tabs) ? cfg.display_tabs : []
    jktGroupCodes.value = Array.isArray(cfg.lengkapi_jkt_group_codes) ? cfg.lengkapi_jkt_group_codes : []
    syncViewTab()
  } catch {
    displayTabs.value = []
    jktGroupCodes.value = []
  }
}

// Pengaturan disimpan dari offcanvas → terapkan tab tampilan.
function onSettingsSaved(cfg) {
  if (Array.isArray(cfg?.display_tabs)) {
    displayTabs.value = cfg.display_tabs
    syncViewTab()
  }
  if (Array.isArray(cfg?.lengkapi_jkt_group_codes)) {
    jktGroupCodes.value = cfg.lengkapi_jkt_group_codes
  }
}

// ── Periode (dari pay_periods API) ──

const payPeriods = ref([])

async function fetchPayPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    const list = res.data || []
    payPeriods.value = list.map(p => ({
      id: p.id,
      name: p.name,
      start: p.start_date,
      end: p.end_date,
      label: `${p.name} (${p.start_date} - ${p.end_date})`,
    }))
    // Set selected ke periode berjalan (memuat hari ini); kalau tidak ada,
    // pakai yang terbaru (daftar sudah terurut terbaru-dulu dari API).
    if (payPeriods.value.length > 0
      && (selectedPeriod.value === 'current'
        || !payPeriods.value.some(p => p.id == selectedPeriod.value))) {
      const today = localIsoDate()
      selectedPeriod.value = payPeriods.value.find(p => p.start <= today && today <= p.end)?.id
        ?? payPeriods.value[0].id
    }
  } catch (e) {
    console.error('Gagal fetch pay periods:', e)
    payPeriods.value = []
  }
}

function getPeriodDates() {
  const p = payPeriods.value.find(p => p.id == selectedPeriod.value)
  if (p) return p
  // Fallback ke periode pertama jika selected invalid
  if (payPeriods.value.length > 0) return payPeriods.value[0]
  // Last resort: bulan berjalan (tanggal 1 s/d hari ini), memakai komponen tanggal lokal.
  const now = new Date()
  const start = localIsoDate(new Date(now.getFullYear(), now.getMonth(), 1))
  const end = localIsoDate(now)
  return { start, end }
}

// Generate all dates for period
const allDates = computed(() => {
  const { start, end } = getPeriodDates()
  const dates = []
  const current = new Date(start)
  const last = new Date(end)
  const dayNames = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab']
  const monthNames = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

  while (current <= last) {
    const d = new Date(current)
    const dateStr = d.toISOString().split('T')[0]
    dates.push({
      date: dateStr,
      day: d.getDate(),
      dayName: dayNames[d.getDay()],
      dateDisplay: `${d.getDate()} ${monthNames[d.getMonth()]}`,
      isWeekend: d.getDay() === 0 || d.getDay() === 6,
    })
    current.setDate(current.getDate() + 1)
  }
  return dates
})

// 5-date sliding window
const WINDOW_SIZE = 5
const dateWindowEnd = computed(() => Math.min(dateWindowStart.value + WINDOW_SIZE, allDates.value.length))

const visibleDates = computed(() => {
  return allDates.value.slice(dateWindowStart.value, dateWindowEnd.value)
})

function shiftWindow(dir) {
  const newStart = dateWindowStart.value + (dir * WINDOW_SIZE)
  if (newStart >= 0 && newStart < allDates.value.length) {
    dateWindowStart.value = newStart
    if (visibleDates.value.length > 0) {
      activeDate.value = visibleDates.value[0].date
    }
  }
}

function onPeriodChange() {
  dateWindowStart.value = 0
  if (allDates.value.length > 0) {
    activeDate.value = allDates.value[0].date
  }
  fetchData(true)
}

// ── API Calls ──

async function fetchEmployees() {
  try {
    const { start, end, id: periodId } = getPeriodDates()
    // Guard: jangan fetch kalau tanggal kosong (harusnya ga terjadi setelah perbaikan fallback)
    if (!start || !end) {
      console.error('fetchEmployees: start/end kosong, skip fetch')
      employees.value = []
      return
    }
    employees.value = await fetchEmployeesForRange(start, end, periodId)

    // Extract unique departments
    departments.value = [...new Set(employees.value.map(e => e.department).filter(Boolean))].sort()
  } catch (e) {
    console.error('Gagal fetch employees:', e)
    apiError.value = 'Gagal memuat data karyawan: ' + e.message
  }
}

// Karyawan Karyawan Periode untuk satu rentang, dipakai halaman dan modal audit.
// Backend limits per_page to max 100, so paginate through all pages.
async function fetchEmployeesForRange(start, end, periodId = null) {
  let allEmployees = []
  let page = 1
  let hasMore = true

  while (hasMore) {
    const params = new URLSearchParams({
      period_start: start,
      period_end: end,
      per_page: '100',
      page: String(page),
    })
    // Batasi ke anggota Karyawan Periode untuk periode yang dipilih.
    if (periodId) {
      params.set('period_id', String(periodId))
    }
    // Buku kerja yang sedang dipegang — server menyaring lewat currentlyInWorkBase.
    if (activeWorkBaseId.value) {
      params.set('work_base_id', String(activeWorkBaseId.value))
    } else {
      // Alat sync memang lintas buku; nyatakan eksplisit.
      params.set('all_work_bases', '1')
    }
    const res = await get(`/api/v1/employees?${params}`)
    // EmployeeListResource::collection() returns { data: [...], links: {...}, meta: {...} }
    const empList = Array.isArray(res.data) ? res.data : (res.data?.data || [])
    allEmployees = allEmployees.concat(empList)

    // Check if there are more pages
    const meta = res.meta || {}
    const lastPage = meta.last_page || res.last_page || 1
    hasMore = page < lastPage
    page++
  }

  return allEmployees.map(e => ({
    id: e.id,
    name: e.name,
    nip: e.employee_code || '',
    department: e.department?.name || '',
    department_id: e.department?.id || null,
  }))
}

async function fetchEmployeeGroups() {
  try {
    const { start, end } = getPeriodDates()
    const res = await get(`/api/v1/attendance/prepare/employee-groups?start_date=${start}&end_date=${end}`)
    // Tab tampilan (master group, keanggotaan beririsan periode) untuk filter lokal.
    employeeMasterGroups.value = res.masters || {}
  } catch (e) {
    console.error('Gagal fetch employee groups:', e)
    employeeMasterGroups.value = {}
  }
}

async function fetchLeaveTypes() {
  try {
    const res = await get('/api/v1/leave/types?active_only=1')
    const types = Array.isArray(res.data) ? res.data : (res.data?.data || [])
    leaveTypeOptions.value = types.map(t => ({
      code: t.code?.toLowerCase() || '',
      name: t.name || t.code,
    }))
  } catch (e) {
    console.error('Gagal fetch leave types:', e)
    leaveTypeOptions.value = []
  }
}

function scopedParams(start, end) {
  const params = new URLSearchParams({ start_date: start, end_date: end })
  // Batasi ke anggota Karyawan Periode untuk periode yang dipilih.
  const { id: periodId } = getPeriodDates()
  if (periodId) {
    params.set('period_id', String(periodId))
  }
  // Urutan baku (S15): work_base dulu, lalu tab tampilan.
  if (activeWorkBaseId.value) {
    params.set('work_base_id', String(activeWorkBaseId.value))
  }
  const codes = activeViewTab.value?.codes || []
  codes.forEach((c) => params.append('group_codes[]', c))
  return params
}

async function fetchPrepareData({ preserveOnError = false } = {}) {
  const { start, end } = getPeriodDates()
  try {
    const base = scopedParams(start, end)
    let prepareList = []
    let page = 1
    let lastPage = 1
    do {
      const params = new URLSearchParams(base)
      params.set('per_page', '100')
      params.set('page', String(page))
      const res = await get(`/api/v1/attendance/prepare/list?${params}`)

      // Controller returns { data: <paginator>, meta: {...} }
      // Paginator serializes as { current_page, data: [...], ... }
      // So actual records are at res.data.data (paginator's inner data)
      let pageRecords = []
      if (res.data?.data && Array.isArray(res.data.data)) {
        pageRecords = res.data.data
      } else if (Array.isArray(res.data)) {
        pageRecords = res.data
      }
      prepareList = [...prepareList, ...pageRecords]
      lastPage = res.meta?.last_page || 1
      page++
    } while (page <= lastPage)

    // Build attendance data map: { [employee_id]: { [date]: { ... } } }
    const data = {}
    for (const p of prepareList) {
      const empId = p.employee_id
      if (!data[empId]) data[empId] = {}

      // Date comes as 'YYYY-MM-DD' from the cast
      const dateStr = p.date?.split('T')[0] || p.date

      data[empId][dateStr] = graphPrepareRow(p)
    }

    attendanceData.value = data
  } catch (e) {
    console.error('Gagal fetch prepare data:', e)
    // Don't set apiError here — might be empty if no sync has been run
    // Muat ulang pasca-simpan yang gagal tidak boleh mengosongkan tabel:
    // angka terakhir lebih baik daripada tabel kosong.
    if (!preserveOnError) {
      attendanceData.value = {}
    }
  }
}

async function fetchStats() {
  const { start, end } = getPeriodDates()
  try {
    const res = await get(`/api/v1/attendance/prepare/stats?${scopedParams(start, end)}`)
    // Controller returns { data: { total, hadir, ... } }
    const stats = res.data || res || {}

    // Store stats for computed
    statsData.value = {
      total: stats.total || 0,
      hadir: (stats.hadir || 0),
      absent: stats.absent || 0,
      leave: stats.leave || 0,
      libur: stats.libur || 0,
      off: stats.off || 0,
      cek: stats.cek || 0,
      lengkap: stats.lengkap || 0,
      locked: stats.locked || 0,
    }
  } catch (e) {
    console.error('Gagal fetch stats:', e)
    statsData.value = null
  }
}

const statsData = ref(null)

async function fetchScopedData() {
  await Promise.all([fetchPrepareData(), fetchStats()])
}

async function fetchData(forceEmployees = false) {
  isLoading.value = true
  apiError.value = null
  try {
    if (payPeriods.value.length === 0) {
      await fetchPayPeriods()
    }
    if (employees.value.length === 0 || forceEmployees) {
      await Promise.all([fetchEmployees(), fetchEmployeeGroups()])
    }
    if (leaveTypeOptions.value.length === 0) {
      await fetchLeaveTypes()
    }
    await fetchScopedData()
  } catch (e) {
    console.error('fetchData error:', e)
  } finally {
    isLoading.value = false
  }
}

// ── Sync ──

async function handleSync() {
  const { start, end } = getPeriodDates()
  processStartDate.value = start
  // R8: jangan pernah menawarkan tanggal setelah hari ini.
  processEndDate.value = end < todayIso ? end : todayIso
  showSyncModal.value = true
}

// ── Lengkapi JKT ──

function openLengkapiJkt() {
  if (!auth.canUpdate('attendances') || !canLengkapiJkt.value) return
  if (!activeWorkBaseId.value || !selectedPeriod.value) return
  if (jktGroupCodes.value.length === 0) {
    syncResult.value = {
      success: false,
      message: 'Group Jakarta belum diatur. Buka Pengaturan → Lengkapi JKT.',
    }
    return
  }
  syncResult.value = null
  isLengkapiJktOpen.value = true
}

async function onLengkapiJktProcessed(payload) {
  isLengkapiJktOpen.value = false
  await fetchData(true)
  syncResult.value = { success: true, message: payload.message }
}

async function handleProceedSync() {
  isSyncing.value = true
  syncResult.value = null
  showSyncModal.value = false

  try {
    const res = await post('/api/v1/attendance/prepare/sync', {
      start_date: processStartDate.value,
      end_date: processEndDate.value,
      employee_id: syncEmployeeId.value || null,
      work_base_id: activeWorkBaseId.value || null,
    })

    syncResult.value = {
      success: res.success,
      message: res.message || 'Sync selesai.',
    }

    await fetchData(true)
  } catch (e) {
    syncResult.value = {
      success: false,
      message: 'Sync gagal: ' + (e.message || 'Unknown error'),
    }
  } finally {
    isSyncing.value = false
  }
}

// ── Computed ──

const filteredEmployees = computed(() => {
  let result = employees.value

  // Tab tampilan (buatan HR): saring keanggotaan master group.
  const viewCodes = activeViewTab.value?.codes || []
  if (viewCodes.length > 0) {
    result = result.filter(e => {
      const codes = employeeMasterGroups.value[e.id] || []
      return viewCodes.some(gc => codes.includes(gc))
    })
  }

  if (searchQuery.value) {
    const q = searchQuery.value.toLowerCase()
    result = result.filter(e => e.name.toLowerCase().includes(q) || e.nip.toLowerCase().includes(q))
  }
  if (filterDepartment.value) {
    result = result.filter(e => e.department === filterDepartment.value)
  }

  // Filter by status on the active date
  if (filterStatus.value) {
    result = result.filter(e => {
      const dayData = getDayData(e, activeDate.value)
      if (filterStatus.value === 'cek') {
        return !dayData.checkIn || !dayData.checkOut
      }
      return dayData.status === filterStatus.value
    })
  }

  return result
})

const statsCards = computed(() => {
  const s = statsData.value
  if (!s) {
    return [
      { label: 'Total', value: '?', color: 'text-(--text-muted)' },
      { label: 'Hadir', value: '?', color: 'text-(--text-muted)' },
      { label: 'Absen', value: '?', color: 'text-(--text-muted)' },
      { label: 'Cuti/Izin/Sakit', value: '?', color: 'text-(--text-muted)' },
      { label: 'Belum Lengkap', value: '?', color: 'text-(--text-muted)' },
      { label: 'Terkunci', value: '?', color: 'text-(--text-muted)' },
    ]
  }

  return [
    { label: 'Total', value: s.total, color: 'text-(--text-main)' },
    { label: 'Hadir', value: s.hadir, color: 'text-(--success)' },
    { label: 'Absen', value: s.absent, color: 'text-(--danger)' },
    { label: 'Cuti/Izin/Sakit', value: s.leave, color: 'text-(--info)' },
    { label: 'Belum Lengkap', value: s.cek, color: 'text-(--warning)' },
    { label: 'Terkunci', value: s.locked, color: 'text-(--text-muted)' },
  ]
})

// ── Helpers ──

function getDayData(emp, dateStr) {
  return attendanceData.value[emp.id]?.[dateStr] || {
    checkIn: null,
    checkOut: null,
    overtime: null,
    status: 'absent',
    reviewStatus: '',
  }
}

function formatDate(dateStr) {
  if (!dateStr) return ''
  const d = new Date(dateStr)
  const monthNames = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']
  const dayNames = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu']
  return `${dayNames[d.getDay()]}, ${d.getDate()} ${monthNames[d.getMonth()]} ${d.getFullYear()}`
}

function statusLabel(status) {
  const map = {
    hadir: 'Hadir',
    lembur: 'Lembur',
    absent: 'Absen',
    libur: 'Libur',
    off: 'Off',
  }
  return map[status] || status || '-'
}

function statusBadgeClass(status) {
  const map = {
    hadir: 'ui-badge-success',
    lembur: 'ui-badge-warning',
    absent: 'ui-badge-danger',
    libur: 'ui-badge-neutral',
    off: 'ui-badge-neutral',
  }
  // Kode cuti/izin/sakit memakai kode LeaveType — bukan status dasar.
  return map[status] || 'ui-badge-primary'
}

function reviewLabel(status) {
  const map = {
    cek: 'Cek',
    perhatian: '!Perhatian',
    lengkap: 'Lengkap',
    tidak_lengkap: 'Tidak Lengkap',
    under_hour: 'Under Hour',
    over_hour: 'Over Hour',
  }
  return map[status] || status || ''
}

function reviewBadgeClass(status) {
  const map = {
    cek: 'ui-badge-warning',
    perhatian: 'ui-badge-danger',
    lengkap: 'ui-badge-success',
    tidak_lengkap: 'ui-badge-warning',
    under_hour: 'ui-badge-warning',
    over_hour: 'ui-badge-danger',
  }
  return map[status] || 'ui-badge-neutral'
}

// ── Edit Modal ──

function openEdit(emp, dateObj) {
  const dayData = getDayData(emp, dateObj.date)

  editingCell.value = { employee: emp, date: dateObj }
  editForm.value = {
    prepareId: dayData.id || null,
    employeeId: emp.id,
    date: dateObj.date,
    checkIn: dayData.checkIn || '',
    checkOut: dayData.checkOut || '',
    status: dayData.status || 'absent',
    reviewStatus: dayData.reviewStatus || 'cek',
    lateMinutes: dayData.lateMinutes || 0,
    overtime: dayData.overtimeRaw || 0,
    lm: dayData.lmRaw || 0,
    overtimeCount: dayData.overtimeCount || 0,
    lmCount: dayData.lmCount || 0,
    notes: dayData.notes || '',
    isLocked: dayData.isLocked || false,
  }
  editError.value = null
  editNotice.value = null
}

function closeEdit() {
  editingCell.value = null
}

async function handleSaveEdit() {
  isSaving.value = true
  editError.value = null
  try {
    const record = {
      id: editForm.value.prepareId || undefined,
      check_in: editForm.value.checkIn || null,
      check_out: editForm.value.checkOut || null,
      status: editForm.value.status,
      notes: editForm.value.notes,
      overtime: editForm.value.overtime,
      lm: editForm.value.lm,
      overtime_count: editForm.value.overtimeCount,
      lm_count: editForm.value.lmCount,
    }

    // Kalau record baru (belum ada id), kirim employee_id + date
    if (!editForm.value.prepareId) {
      record.employee_id = editForm.value.employeeId
      record.date = editForm.value.date
    }

    const res = await post('/api/v1/attendance/prepare/lengkapi', {
      records: [record],
    })

    if (res.success) {
      const empId = editingCell.value.employee.id
      const dateStr = editingCell.value.date.date

      // Review dihitung ulang oleh server dengan aturan Audit Kehadiran. Jangan
      // menebak hasilnya di klien: ambil baris yang tersimpan supaya tabel tidak
      // pernah berbeda dari server.
      try {
        const row = await fetchPrepareRow(empId, dateStr)
        if (row) {
          storePreparedRow(empId, dateStr, row)
        } else {
          await fetchPrepareData({ preserveOnError: true })
        }
      } catch (e) {
        console.error('Gagal memuat ulang baris setelah simpan:', e)
        await fetchPrepareData({ preserveOnError: true })
      }

      closeEdit()
    } else {
      editError.value = res.message || 'Gagal menyimpan.'
    }
  } catch (e) {
    console.error('Gagal simpan edit:', e)
    editError.value = e.message || 'Gagal menyimpan data.'
  } finally {
    isSaving.value = false
  }
}

// ── Baris prepare: konversi & muat ulang ──

// Nilai jam dari API bisa "HH:MM:SS" atau ISO datetime lengkap.
function timeFromValue(value) {
  if (!value) return ''
  const str = String(value)
  const timePart = str.includes('T') ? str.split('T')[1] : str
  return timePart.substring(0, 5)
}

// Bentuk satu baris prepare menjadi entri `attendanceData`.
function graphPrepareRow(row) {
  const totalOT = (row.overtime || 0) + (row.lm || 0)
  const overtimeStr = totalOT >= 60
    ? `${Math.floor(totalOT / 60)}j ${totalOT % 60}m`
    : (totalOT > 0 ? `${totalOT}m` : null)

  return {
    id: row.id,
    checkIn: timeFromValue(row.check_in),
    checkOut: timeFromValue(row.check_out),
    overtime: overtimeStr,
    overtimeRaw: row.overtime || 0,
    lmRaw: row.lm || 0,
    overtimeCount: row.overtime_count || 0,
    lmCount: row.lm_count || 0,
    lateMinutes: row.late_minutes || 0,
    status: row.status || 'absent',
    statusLabel: row.status_label || statusLabel(row.status),
    reviewStatus: row.review_status || 'cek',
    reviewStatusLabel: row.review_status_label || reviewLabel(row.review_status),
    isLocked: row.is_locked || false,
    notes: row.notes || '',
  }
}

function storePreparedRow(employeeId, date, row) {
  if (!attendanceData.value[employeeId]) attendanceData.value[employeeId] = {}
  attendanceData.value[employeeId][date] = graphPrepareRow(row)
}

// Ambil satu baris dari server — sumber kebenaran status & review setelah simpan.
async function fetchPrepareRow(employeeId, date) {
  const params = new URLSearchParams({
    employee_id: String(employeeId),
    start_date: date,
    end_date: date,
    per_page: '1',
  })
  if (activeWorkBaseId.value) params.set('work_base_id', String(activeWorkBaseId.value))

  const list = await get(`/api/v1/attendance/prepare/list?${params}`)
  return list.data?.data?.[0] || list.data?.[0] || null
}

function applyRowToEditForm(row) {
  editForm.value = {
    ...editForm.value,
    prepareId: row.id ?? editForm.value.prepareId,
    checkIn: timeFromValue(row.check_in),
    checkOut: timeFromValue(row.check_out),
    status: row.status || 'absent',
    reviewStatus: row.review_status || 'cek',
    lateMinutes: row.late_minutes || 0,
    overtime: row.overtime || 0,
    lm: row.lm || 0,
    overtimeCount: row.overtime_count || 0,
    lmCount: row.lm_count || 0,
    notes: row.notes || '',
    isLocked: row.is_locked || false,
  }
}

// ── Audit satu baris dari modal edit ──
// Menilai ulang baris dengan aturan audit yang sama dengan proses massal, lalu
// memperbarui modal + tabel dari baris yang dikembalikan server. Tombol Simpan
// tetap tersedia untuk koreksi manual.
async function handleAuditRow() {
  if (!editingCell.value || !editForm.value.prepareId || editForm.value.isLocked || !auth.canUpdate('attendances')) return

  isAuditingRow.value = true
  editError.value = null
  editNotice.value = null

  const employeeId = editForm.value.employeeId
  const date = editForm.value.date

  try {
    const row = await post('/api/v1/attendance/audit/row', {
      id: editForm.value.prepareId,
      work_base_id: activeWorkBaseId.value,
    })

    if (!row || row.id == null) {
      editError.value = 'Server tidak mengembalikan baris hasil audit.'
      return
    }

    applyRowToEditForm(row)
    storePreparedRow(employeeId, date, row)
    editNotice.value = `Baris diaudit ulang: ${row.status_label || statusLabel(row.status)} · ${row.review_status_label || reviewLabel(row.review_status)}.`
  } catch (e) {
    editError.value = e.message || 'Gagal mengaudit baris.'
  } finally {
    isAuditingRow.value = false
  }
}

// ── Audit Kehadiran (modal + polling + navigasi) ──

const auditPeriod = computed(() =>
  payPeriods.value.find(p => p.id == auditPeriodId.value) || null,
)
const auditMinDate = computed(() => auditPeriod.value?.start || '')
const auditMaxDate = computed(() => auditPeriod.value?.end || '')

// Daftar karyawan modal datang dari endpoint audit sendiri (work base → Karyawan
// Periode), bukan dari daftar karyawan halaman yang berbasis penempatan.
const filteredAuditEmployees = computed(() => {
  const q = auditSearch.value.trim().toLowerCase()
  if (!q) return auditEmployees.value
  return auditEmployees.value.filter(e =>
    (e.name || '').toLowerCase().includes(q) || (e.nip || '').toLowerCase().includes(q),
  )
})

const auditAllVisibleSelected = computed(() =>
  filteredAuditEmployees.value.length > 0
  && filteredAuditEmployees.value.every(e => auditSelectedIds.value.has(e.id)),
)

const auditRangeError = computed(() => {
  if (!auditStartDate.value || !auditEndDate.value) return 'Isi tanggal mulai dan tanggal selesai.'
  if (auditStartDate.value > auditEndDate.value) return 'Tanggal mulai harus sebelum atau sama dengan tanggal selesai.'
  if (auditMinDate.value && auditStartDate.value < auditMinDate.value) return 'Tanggal mulai berada di luar periode terpilih.'
  if (auditMaxDate.value && auditEndDate.value > auditMaxDate.value) return 'Tanggal selesai berada di luar periode terpilih.'
  if (!auditAll.value && auditSelectedIds.value.size === 0) return 'Pilih minimal satu karyawan, atau centang “Audit seluruh karyawan”.'
  return ''
})

const auditProgressPercent = computed(() => {
  const p = auditProgress.value
  if (!p) return 0
  if (p.status === 'completed') return 100
  if (!p.total) return 0
  return Math.min(100, Math.round(((p.processed || 0) / p.total) * 100))
})

function auditStatusLabel(status) {
  const map = {
    queued: 'Menunggu antrean',
    running: 'Memproses',
    processing: 'Memproses',
    completed: 'Selesai',
    failed: 'Gagal',
  }
  return map[status] || 'Memproses'
}

function defaultAuditEndDate(period) {
  if (!period) return todayIso
  // Rentang awal periode → hari ini, dibatasi akhir periode. Untuk periode masa
  // depan, `end` tidak boleh jatuh sebelum `start`.
  const end = period.end < todayIso ? period.end : todayIso
  return end < period.start ? period.start : end
}

function handleAudit() {
  const period = payPeriods.value.find(p => p.id == selectedPeriod.value) || null
  auditPeriodId.value = period?.id ?? selectedPeriod.value
  auditStartDate.value = period?.start || getPeriodDates().start
  auditEndDate.value = defaultAuditEndDate(period)
  auditSelectedIds.value = new Set()
  auditSearch.value = ''
  auditAll.value = true
  auditProgress.value = null
  auditResult.value = null
  auditEmployees.value = []
  showAuditModal.value = true
  loadAuditEmployees()
}

function closeAudit() {
  // Polling hanya berhenti saat selesai/gagal; jangan biarkan HR menutup modal
  // lalu dikejutkan oleh perpindahan halaman.
  if (isAuditing.value) return
  showAuditModal.value = false
}

async function onAuditPeriodChange() {
  const period = auditPeriod.value
  auditStartDate.value = period?.start || ''
  auditEndDate.value = defaultAuditEndDate(period)
  auditSelectedIds.value = new Set()
  auditSearch.value = ''
  auditResult.value = null

  await loadAuditEmployees()
}

async function loadAuditEmployees() {
  const workBaseId = activeWorkBaseId.value
  const periodId = auditPeriodId.value

  if (!workBaseId || !periodId) {
    auditEmployees.value = []
    return
  }

  // Kosongkan dulu supaya daftar periode sebelumnya tidak sempat dipakai.
  auditEmployees.value = []
  auditLoadingEmployees.value = true

  try {
    const res = await get(
      `/api/v1/attendance/audit/employees?work_base_id=${workBaseId}&period_id=${periodId}`,
    )

    // Respons yang datang terlambat (periode sudah berganti) dibuang.
    if (periodId != auditPeriodId.value) return

    auditEmployees.value = (res.data || []).map(e => ({
      id: e.id,
      name: e.name,
      nip: e.employee_code || e.nip || '',
      department: '',
      department_id: null,
    }))
  } catch (e) {
    if (periodId != auditPeriodId.value) return
    console.error('Gagal fetch karyawan audit:', e)
    auditEmployees.value = []
    auditResult.value = { success: false, message: e.message || 'Gagal memuat karyawan periode.' }
  } finally {
    if (periodId == auditPeriodId.value) {
      auditLoadingEmployees.value = false
    }
  }
}

function toggleAuditEmployee(id) {
  const next = new Set(auditSelectedIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  auditSelectedIds.value = next
}

function toggleAuditAllVisible() {
  const next = new Set(auditSelectedIds.value)
  const select = !auditAllVisibleSelected.value
  filteredAuditEmployees.value.forEach(e => {
    if (select) next.add(e.id)
    else next.delete(e.id)
  })
  auditSelectedIds.value = next
}

function stopAuditPolling() {
  if (auditPollTimer) {
    clearTimeout(auditPollTimer)
    auditPollTimer = null
  }
}

async function startAudit() {
  if (auditRangeError.value) return
  if (!activeWorkBaseId.value) {
    auditResult.value = { success: false, message: 'Buku kerja belum dipilih.' }
    return
  }
  // Daftar picker belum siap → jangan biarkan HR mengirim pilihan yang salah.
  if (auditLoadingEmployees.value) return

  isAuditing.value = true
  auditResult.value = null
  auditProgress.value = { status: 'queued', processed: 0, total: 0 }

  try {
    const res = await post('/api/v1/attendance/audit', {
      work_base_id: activeWorkBaseId.value,
      period_id: auditPeriodId.value,
      start_date: auditStartDate.value,
      end_date: auditEndDate.value,
      employee_ids: auditAll.value ? [] : [...auditSelectedIds.value],
    })

    if (!res.audit_id) throw new Error('Server tidak mengembalikan ID audit.')

    pollAudit(res.audit_id)
  } catch (e) {
    isAuditing.value = false
    auditResult.value = { success: false, message: e.message || 'Gagal memulai audit.' }
  }
}

// Polling progres tiap 1500 ms sampai `completed` (pindah ke halaman hasil) atau
// `failed` (pesan tampil di modal). Komponen yang sudah dilepas tidak boleh
// menjadwalkan ulang polling maupun memindahkan halaman.
function pollAudit(auditId) {
  stopAuditPolling()
  auditPollTimer = setTimeout(async () => {
    if (auditDisposed) return

    try {
      const res = await get(`/api/v1/attendance/audit/${auditId}`)

      // `await` memberi kesempatan komponen dilepas; jangan sentuh state/route lagi.
      if (auditDisposed) return

      auditProgress.value = {
        status: res.status,
        processed: res.processed ?? 0,
        total: res.total ?? 0,
        message: res.message || '',
      }

      if (res.status === 'completed') {
        stopAuditPolling()
        isAuditing.value = false

        // Audit selesai tetapi lingkupnya kosong: jangan buka halaman hasil kosong.
        if (res.success === false) {
          auditResult.value = {
            success: false,
            message: res.message || 'Audit tidak menemukan data dalam lingkup ini.',
          }
          return
        }

        showAuditModal.value = false

        const query = { audit: auditId }
        if (activeKey.value) query.tab = activeKey.value
        router.push({ name: 'attendance.audit', query })
        return
      }

      if (res.status === 'failed') {
        stopAuditPolling()
        isAuditing.value = false
        auditResult.value = {
          success: false,
          message: res.message || 'Audit gagal dijalankan.',
        }
        return
      }

      pollAudit(auditId)
    } catch (e) {
      if (auditDisposed) return
      stopAuditPolling()
      isAuditing.value = false
      auditResult.value = { success: false, message: e.message || 'Gagal memantau progres audit.' }
    }
  }, 1500)
}

onBeforeUnmount(() => {
  auditDisposed = true
  stopAuditPolling()
})

// ── Kunci ──
async function handleKunci() {
  const { start, end } = getPeriodDates()
  if (!confirm(`Kunci semua data kehadiran buku ${activeKey.value ?? '-'} untuk periode ${start} s/d ${end}? Record yang sudah dikunci tidak dapat diedit.`)) return

  isLocking.value = true
  syncResult.value = null

  try {
    // Collect all IDs that are not already locked
    const ids = []
    for (const empId in attendanceData.value) {
      for (const dateStr in attendanceData.value[empId]) {
        const record = attendanceData.value[empId][dateStr]
        if (record.id && !record.isLocked) {
          ids.push(record.id)
        }
      }
    }

    if (ids.length === 0) {
      syncResult.value = {
        success: true,
        message: 'Semua record sudah terkunci.',
      }
      return
    }

    const res = await post('/api/v1/attendance/prepare/lock', { ids, lock: true })
    syncResult.value = {
      success: res.success,
      message: res.message || `${ids.length} record berhasil dikunci.`,
    }

    if (res.success) {
      await fetchData()
    }
  } catch (e) {
    const msg = e?.response?.data?.message || e.message || 'Unknown error'
    syncResult.value = {
      success: false,
      message: 'Kunci gagal: ' + msg,
    }
  } finally {
    isLocking.value = false
  }
}

function filterData() { /* computed handles this */ }

// ── Init & watchers ──

// Ganti buku → muat ulang penuh (karyawan + data).
watch(activeWorkBaseId, () => {
  if (!ready.value) return
  employees.value = []
  syncEmployeeId.value = ''
  fetchData(true)
})

// Ganti tab tampilan → muat ulang data + stats (karyawan tetap).
watch(viewTab, () => {
  if (!ready.value || !selectedPeriod.value) return
  fetchScopedData()
})

// Muat awal menunggu work base supaya fetch pertama langsung terlingkup.
fetchDisplayConfig()
workBase.fetch().then(() => { ready.value = true; fetchData(true) })
</script>
