<template>
  <div class="space-y-6">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`).
         Wajib anak pertama root — varian `strip` memakai margin negatif untuk membatalkan
         padding halaman (uistyle.md §4.10). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Tab kategori: Cuti & Sakit (leave) / Izin (permit), sesuai modul_cuti.md §3. -->
    <div class="flex items-center gap-2">
      <button
        v-for="ct in categoryTabs"
        :key="ct.key"
        @click="setCategoryTab(ct.key)"
        class="px-4 py-2 text-sm font-medium rounded-md border transition-all"
        :class="categoryTab === ct.key
          ? 'bg-(--primary) text-white border-transparent'
          : 'bg-(--bg-card) text-(--text-muted) border-(--border-soft) hover:text-(--text-main)'"
      >
        <i class="bx mr-1.5" :class="ct.icon"></i>{{ ct.label }}
      </button>
    </div>

    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Pengajuan Cuti</h1>
        <p class="text-sm text-(--text-muted) mt-1">Kelola pengajuan cuti, approval, dan ekspor data.</p>
      </div>
      <div class="w-72 flex items-center gap-2">
        <label class="text-sm font-medium text-(--text-main) shrink-0">Periode:</label>
        <select
          v-model="selectedPeriodId"
          class="w-full px-3 py-2 pr-10 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft) focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all duration-300 h-10 appearance-none text-sm"
          @change="onPeriodFilterChange"
        >
          <option v-if="loadingPeriods" value="" disabled>Memuat periode...</option>
          <option v-else-if="periods.length === 0" value="" disabled>Tidak ada periode</option>
          <option v-for="period in periods" :key="period.id" :value="period.id">
            {{ period.name }} ({{ period.status }})
          </option>
        </select>
      </div>
    </div>

    <!-- Stats -->
    <div class="grid grid-cols-2 md:grid-cols-5 gap-4 mb-6">
      <BaseCard>
        <div class="flex items-center gap-3">
          <div class="w-10 h-10 rounded-md bg-(--primary)/10 flex items-center justify-center">
            <i class="bx bx-list-ol text-xl text-(--primary)"></i>
          </div>
          <div>
            <p class="text-2xl font-bold text-(--text-main)">{{ stats.total }}</p>
            <p class="text-xs text-(--text-muted)">Total Pengajuan</p>
          </div>
        </div>
      </BaseCard>
      <BaseCard>
        <div class="flex items-center gap-3">
          <div class="w-10 h-10 rounded-md bg-(--warning)/10 flex items-center justify-center">
            <i class="bx bx-time text-xl text-(--warning)"></i>
          </div>
          <div>
            <p class="text-2xl font-bold text-(--text-main)">{{ stats.pending }}</p>
            <p class="text-xs text-(--text-muted)">Pending</p>
          </div>
        </div>
      </BaseCard>
      <BaseCard>
        <div class="flex items-center gap-3">
          <div class="w-10 h-10 rounded-md bg-(--success)/10 flex items-center justify-center">
            <i class="bx bx-check-circle text-xl text-(--success)"></i>
          </div>
          <div>
            <p class="text-2xl font-bold text-(--text-main)">{{ stats.approved }}</p>
            <p class="text-xs text-(--text-muted)">Disetujui</p>
          </div>
        </div>
      </BaseCard>
      <BaseCard>
        <div class="flex items-center gap-3">
          <div class="w-10 h-10 rounded-md bg-(--danger)/10 flex items-center justify-center">
            <i class="bx bx-x-circle text-xl text-(--danger)"></i>
          </div>
          <div>
            <p class="text-2xl font-bold text-(--text-main)">{{ stats.rejected }}</p>
            <p class="text-xs text-(--text-muted)">Ditolak</p>
          </div>
        </div>
      </BaseCard>
      <BaseCard>
        <div class="flex items-center gap-3">
          <div class="w-10 h-10 rounded-md bg-(--bg-elevated) flex items-center justify-center">
            <i class="bx bx-x text-xl text-(--text-muted)"></i>
          </div>
          <div>
            <p class="text-2xl font-bold text-(--text-main)">{{ stats.cancelled }}</p>
            <p class="text-xs text-(--text-muted)">Dibatalkan</p>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- Filter & Action Bar -->
    <div class="flex flex-col md:flex-row md:items-center justify-between gap-4 mb-4">
      <div class="flex flex-wrap gap-2 flex-1">
        <button
          v-for="opt in statusFilterOptions"
          :key="opt.value"
          @click="setStatusFilter(opt.value)"
          class="px-3 py-1.5 text-xs font-medium rounded-full transition-all border h-8 focus:outline-none"
          :class="[
            filters.status === opt.value
              ? 'bg-(--primary) text-white border-transparent'
              : 'bg-(--bg-card) text-(--text-muted) border-(--border-soft) hover:text-(--text-main)'
          ]"
        >
          {{ opt.label }}
        </button>
        <div class="ml-auto w-full md:w-64 relative">
          <input
            type="text"
            v-model="filters.search"
            @input="handleSearch"
            placeholder="Cari NIP atau Nama..."
            class="w-full pl-9 pr-3 py-1.5 bg-(--bg-card) border border-(--border-soft) rounded-md text-(--text-main) text-sm focus:outline-none focus:ring-2 focus:ring-(--primary) focus:border-transparent transition-all h-8"
          />
          <i class="bx bx-search absolute left-2.5 top-1/2 -translate-y-1/2 text-(--text-muted)"></i>
        </div>
      </div>

      <div class="flex items-center gap-2">
        <BaseButton
          v-if="canCreate"
          variant="secondary"
          size="sm"
          @click="showImportModal = true"
          title="Import cuti, izin & sakit dari Excel"
        >
          <template #icon-left><i class="bx bx-import text-base"></i></template>
          Import
        </BaseButton>
        <BaseButton variant="secondary" size="sm" @click="openExportModal('excel')" title="Export Excel">
          <template #icon-left><i class="bx bx-spreadsheet text-base"></i></template>
        </BaseButton>
        <BaseButton variant="secondary" size="sm" @click="openExportModal('pdf')" title="Export PDF">
          <template #icon-left><i class="bx bxs-file-pdf text-base"></i></template>
        </BaseButton>

        <BaseButton
          v-if="canUpdate"
          variant="success"
          size="sm"
          @click="toggleApproveMode"
          :class="{ 'ring-2 ring-(--success)': approveMode }"
        >
          <template #icon-left><i class="bx bx-check-circle text-base"></i></template>
          Approve
        </BaseButton>

        <BaseButton
          v-if="canUpdate"
          variant="danger"
          size="sm"
          @click="toggleRejectMode"
          :class="{ 'ring-2 ring-(--danger)': rejectMode }"
        >
          <template #icon-left><i class="bx bx-x-circle text-base"></i></template>
          Tolak
        </BaseButton>

        <BaseButton
          v-if="canCreate"
          variant="primary"
          size="sm"
          @click="openCreateModal()"
        >
          <template #icon-left><i class="bx bx-plus text-base"></i></template>
          {{ categoryTab === 'leave' ? 'Ajukan Cuti' : 'Ajukan Izin' }}
        </BaseButton>
      </div>
    </div>

    <!-- Bulk action bar -->
    <div v-if="selectedIds.length > 0 && (approveMode || rejectMode)" class="flex items-center gap-3 mb-4 p-3 rounded-md bg-(--primary)/5 border border-(--primary)/20">
      <span class="text-sm font-medium text-(--text-main)">{{ selectedIds.length }} item terpilih</span>
      <BaseButton v-if="approveMode" variant="success" size="sm" @click="executeBulkApprove" :loading="bulkProcessing">
        Setujui {{ selectedIds.length }} Pengajuan
      </BaseButton>
      <BaseButton v-if="rejectMode" variant="danger" size="sm" @click="executeBulkReject" :loading="bulkProcessing">
        Tolak {{ selectedIds.length }} Pengajuan
      </BaseButton>
      <BaseButton variant="ghost" size="sm" @click="cancelBulkMode">Batal</BaseButton>
    </div>

    <!-- Data Table -->
    <BaseCard>
      <DataTable
        :headers="headers"
        :items="requests"
        :selectable="approveMode || rejectMode"
        :selected="selectedIds"
        :loading="loadingRequests"
        @update:selected="selectedIds = $event"
        emptyText="Tidak ada data pengajuan cuti untuk periode ini."
      >
        <template #item.employee_name="{ item }">
          <span class="font-medium text-(--text-main)">{{ item.employee?.name || '-' }}</span>
        </template>
        <template #item.nip="{ item }">
          <span class="font-mono text-xs text-(--text-muted)">{{ item.employee?.nip || '-' }}</span>
        </template>
        <template #item.department="{ item }">
          <span class="text-xs">{{ item.employee?.department?.name || '-' }}</span>
        </template>
        <template #item.leave_type="{ item }">
          <Badge variant="neutral">{{ item.leave_type?.name || '-' }}</Badge>
        </template>
        <template #item.date_range="{ item }">
          <span>{{ formatDate(item.start_date) }} - {{ formatDate(item.end_date) }}</span>
        </template>
        <template #item.tanggal_masuk="{ item }">
          <input
            type="date"
            :value="item.note?.tanggal_masuk ? item.note.tanggal_masuk.substring(0, 10) : (item.employee?.join_date ? item.employee.join_date.substring(0, 10) : '')"
            @change="updateTanggalMasuk(item, $event.target.value)"
            class="px-2 py-1 text-xs rounded border border-(--border-soft) bg-(--bg-card) text-(--text-main) focus:outline-none focus:ring-2 focus:ring-(--primary) focus:border-transparent w-32"
          />
        </template>
        <template #item.days_requested="{ value }">
          <span class="font-semibold">{{ value }} hari</span>
        </template>
        <template #item.status="{ value }">
          <Badge :variant="statusBadgeVariant(value)">{{ statusLabel(value) }}</Badge>
        </template>
        <template #item.actions="{ item }">
          <div class="flex items-center gap-1">
            <BaseButton variant="ghost" size="sm" @click="viewDetail(item)">
              <template #icon-left><i class="bx bx-show text-lg"></i></template>
            </BaseButton>
            <BaseButton
              v-if="item.status === 'pending' && canUpdate"
              variant="ghost" size="sm" @click="singleApprove(item)" title="Setujui"
            >
              <template #icon-left><i class="bx bx-check text-lg text-(--success)"></i></template>
            </BaseButton>
            <BaseButton
              v-if="item.status === 'pending' && canUpdate"
              variant="ghost" size="sm" @click="singleReject(item)" title="Tolak"
            >
              <template #icon-left><i class="bx bx-x text-lg text-(--danger)"></i></template>
            </BaseButton>
            <BaseButton
              variant="ghost" size="sm" @click="printRequest(item)" title="Cetak"
            >
              <template #icon-left><i class="bx bx-printer text-lg text-(--primary)"></i></template>
            </BaseButton>
          </div>
        </template>
      </DataTable>

      <div class="mt-4">
        <Pagination
          :current-page="pagination.currentPage"
          :total-pages="pagination.totalPages"
          :total="pagination.total"
          :per-page="pagination.perPage"
          @page-change="handlePageChange"
        />
      </div>
    </BaseCard>

    <!-- ============ CREATE MODAL — REDESIGNED ============ -->
    <BaseModal :show="showCreateModal" size="lg" @close="showCreateModal = false">
      <template #title>
        <div class="text-center w-full">
          <p class="text-xs font-bold tracking-wider text-(--text-main) uppercase">PT KEMILAU UNGARAN SUKSES</p>
          <p class="text-sm font-bold text-(--text-main) mt-0.5">
            {{ categoryTab === 'leave' ? 'FORMULIR PERMOHONAN CUTI' : 'FORMULIR PERMOHONAN IZIN' }}
          </p>
        </div>
      </template>

      <div class="space-y-4">
        <!-- Row: Periode + NO DOKUMEN -->
        <div class="flex items-center gap-3 text-xs bg-(--bg-elevated) rounded-md px-3 py-2">
          <div class="flex items-center gap-2">
            <span class="text-(--text-muted) shrink-0">Periode:</span>
            <select
              v-model="formPeriodId"
              class="px-2 py-1 rounded border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-xs h-7 focus:outline-none focus:ring-2 focus:ring-(--primary)"
              @change="onPeriodChange"
            >
              <option v-if="periods.length === 0" value="" disabled>Tidak ada periode</option>
              <option v-for="p in periods" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </div>
          <span class="ml-auto text-(--text-muted)">NO DOKUMEN: <em>(otomatis)</em></span>
        </div>

        <!-- Pengajuan cuti selalu dibuat oleh pemegang `manage leave`; tidak ada
             pengajuan mandiri dari karyawan, jadi karyawan selalu dipilih di sini. -->
        <SearchableSelect
          v-model="createForm.employee_id"
          label="Karyawan"
          :options="employeeOptions"
          placeholder="Cari nama atau NIP..."
          :required="true"
          :error="errors.employee_id"
          @update:model-value="onEmployeeSelected"
        />

        <!-- Auto-filled employee info -->
        <div v-if="selectedEmployee" class="grid grid-cols-2 gap-3 p-3 bg-(--bg-elevated)/50 rounded-md border border-(--border-soft) text-sm">
          <div>
            <span class="text-xs text-(--text-muted) block">Nama Lengkap</span>
            <span class="font-medium text-(--text-main)">{{ selectedEmployee.name || '-' }}</span>
          </div>
          <div>
            <span class="text-xs text-(--text-muted) block">Bagian / Jabatan</span>
            <span class="font-medium text-(--text-main)">{{ selectedEmployee.department_name || '-' }} / {{ selectedEmployee.position_name || '-' }}</span>
          </div>
        </div>

        <!-- Jenis Cuti — grid cards grouped by category -->
        <div>
          <label class="block text-sm font-medium text-(--text-main) mb-2">
            {{ categoryTab === 'leave' ? 'Mengajukan Permohonan Cuti' : 'Mengajukan Permohonan Izin' }}
            <span class="text-(--danger)">*</span>
          </label>
          <div v-if="errors.leave_type_id" class="text-xs text-(--danger) mb-2">{{ errors.leave_type_id }}</div>
          <div class="space-y-3">
            <div v-for="group in leaveTypeGroups" :key="group.label">
              <p class="text-[10px] uppercase tracking-wider text-(--text-muted) mb-1.5 font-semibold">{{ group.label }}</p>
              <div class="grid grid-cols-2 gap-1.5">
                <button
                  v-for="lt in group.types"
                  :key="lt.id"
                  type="button"
                  @click="selectLeaveType(lt)"
                  class="flex items-center gap-2 px-2.5 py-1.5 rounded-md border text-xs text-left transition-all"
                  :class="[
                    createForm.leave_type_id === lt.id
                      ? 'border-(--primary) bg-(--primary)/10 text-(--primary) font-semibold'
                      : 'border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft)'
                  ]"
                >
                  <span class="w-3.5 h-3.5 rounded border flex-shrink-0 flex items-center justify-center"
                    :class="createForm.leave_type_id === lt.id ? 'bg-(--primary) border-(--primary)' : 'border-(--border-soft)'"
                  >
                    <i v-if="createForm.leave_type_id === lt.id" class="bx bx-check text-white text-[10px]"></i>
                  </span>
                  <span class="truncate leading-tight">{{ lt.name }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Date range + Duration -->
        <div class="grid grid-cols-3 gap-3">
          <TextInput
            v-model="createForm.start_date"
            label="Terhitung Mulai Tgl"
            type="date"
            :required="true"
            :error="errors.start_date"
            @change="calculateDays"
          />
          <TextInput
            v-model="createForm.end_date"
            label="s/d Tanggal"
            type="date"
            :required="true"
            :error="errors.end_date"
            @change="calculateDays"
          />
          <TextInput
            v-model="createForm.days_requested"
            label="Durasi (Hari Kalender)"
            type="number"
            :disabled="true"
            helper="Perkiraan. Hari yang dipotong dihitung server menurut hari kerja."
            :error="errors.days_requested"
          />
        </div>

        <!-- Sisa Cuti Tahunan -->
        <div v-if="sisaCutiTahunan !== null" class="flex items-center gap-2 text-sm bg-(--bg-elevated) rounded-md px-3 py-2">
          <span class="text-(--text-muted)">Sisa Cuti Tahunan:</span>
          <span class="font-bold text-(--text-main)" :class="{ 'text-(--danger)': sisaCutiTahunan <= 0 }">{{ sisaCutiTahunan }} hari</span>
        </div>

        <!-- Tanggal Masuk untuk Print Form -->
        <TextInput
          v-model="createForm.tanggal_masuk"
          label="Tanggal Masuk (untuk cetak form)"
          type="date"
          helper="Default dari data karyawan, bisa diubah untuk keperluan cetak"
        />

        <!-- Alasan -->
        <TextInput
          v-model="createForm.reason"
          label="Alasan / Keterangan"
          placeholder="Tulis detail alasan pengajuan cuti..."
          :required="true"
          :error="errors.reason"
        />

        <!-- Lampiran pendukung: hanya Cuti Sakit (SKT), jpg/png, boleh menyusul. -->
        <div v-if="selectedType?.code === 'SKT'">
          <label class="block text-sm font-medium text-(--text-main) mb-1.5">
            Dokumen Pendukung <span class="text-(--text-muted)">(opsional)</span>
          </label>

          <p class="text-xs text-(--text-muted) mb-2">
            <i class="bx bx-info-circle"></i>
            Unggah surat izin sakit <strong>surat izin.jpg</strong> atau
            <strong>surat izin.png</strong>. Boleh menyusul.
          </p>

          <input
            type="file"
            accept=".jpg,.jpeg,.png"
            @change="onFilesPicked"
            class="block w-full text-xs text-(--text-muted) file:mr-3 file:py-1.5 file:px-3 file:rounded-md file:border-0 file:text-xs file:font-medium file:bg-(--primary)/10 file:text-(--primary) hover:file:bg-(--primary)/20 cursor-pointer"
          />

          <ul v-if="pendingFiles.length" class="mt-2 space-y-1">
            <li
              v-for="(file, idx) in pendingFiles"
              :key="idx"
              class="flex items-center gap-2 text-xs text-(--text-main) bg-(--bg-elevated) rounded px-2 py-1"
            >
              <i class="bx bx-paperclip"></i>
              <span class="truncate flex-1">{{ file.name }}</span>
              <span class="text-(--text-muted)">{{ Math.ceil(file.size / 1024) }} KB</span>
              <button type="button" class="text-(--danger)" @click="removePendingFile(idx)">
                <i class="bx bx-x"></i>
              </button>
            </li>
          </ul>
        </div>
      </div>

      <template #footer>
        <div class="flex items-center justify-between w-full">
          <BaseButton variant="ghost" @click="showCreateModal = false">Batal</BaseButton>
          <div class="flex items-center gap-2">
            <BaseButton variant="primary" @click="submitRequest" :loading="submitting">
              <template #icon-left><i class="bx bx-send text-base"></i></template>
              Ajukan
            </BaseButton>
            <BaseButton
              v-if="canUpdate"
              variant="success"
              @click="approveAndPrint"
              :loading="approvingPrinting"
            >
              <template #icon-left><i class="bx bx-printer text-base"></i></template>
              Approve & Print
            </BaseButton>
          </div>
        </div>
      </template>
    </BaseModal>

    <!-- Detail Modal -->
    <BaseModal :show="showDetailModal" title="Detail Pengajuan Cuti" size="md" @close="showDetailModal = false">
      <div v-if="detailItem" class="space-y-4 text-sm">
        <div class="grid grid-cols-2 gap-4 border-b border-(--border-soft) pb-4">
          <div>
            <span class="text-xs text-(--text-muted) block">Nama Karyawan:</span>
            <span class="font-medium text-(--text-main)">{{ detailItem.employee?.name || '-' }}</span>
          </div>
          <div>
            <span class="text-xs text-(--text-muted) block">NIP:</span>
            <span class="font-mono text-(--text-main)">{{ detailItem.employee?.nip || '-' }}</span>
          </div>
          <div>
            <span class="text-xs text-(--text-muted) block">Departemen:</span>
            <span class="text-(--text-main)">{{ detailItem.employee?.department?.name || '-' }}</span>
          </div>
          <div>
            <span class="text-xs text-(--text-muted) block">Jenis Cuti:</span>
            <span class="text-(--text-main)">{{ detailItem.leave_type?.name || '-' }}</span>
          </div>
        </div>
        <div class="grid grid-cols-2 gap-4 border-b border-(--border-soft) pb-4">
          <div>
            <span class="text-xs text-(--text-muted) block">Tanggal Mulai:</span>
            <span class="font-medium text-(--text-main)">{{ formatDate(detailItem.start_date) }}</span>
          </div>
          <div>
            <span class="text-xs text-(--text-muted) block">Tanggal Selesai:</span>
            <span class="font-medium text-(--text-main)">{{ formatDate(detailItem.end_date) }}</span>
          </div>
          <div>
            <span class="text-xs text-(--text-muted) block">Total Durasi:</span>
            <span class="font-semibold text-(--text-main)">{{ detailItem.days_requested }} hari</span>
          </div>
          <div>
            <span class="text-xs text-(--text-muted) block">Status:</span>
            <Badge :variant="statusBadgeVariant(detailItem.status)">{{ statusLabel(detailItem.status) }}</Badge>
          </div>
        </div>
        <div class="border-b border-(--border-soft) pb-4" v-if="detailItem.reason">
          <span class="text-xs text-(--text-muted) block mb-1">Alasan Pengajuan:</span>
          <p class="text-(--text-main) bg-(--bg-elevated) p-3 rounded-md italic">"{{ detailItem.reason }}"</p>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="showDetailModal = false">Tutup</BaseButton>
      </template>
    </BaseModal>

    <!-- Tanggal Bentrok: satu karyawan satu hari, lintas jenis cuti -->
    <BaseModal :show="showConflictModal" title="Tanggal Sudah Dipakai Pengajuan Lain" size="md" @close="showConflictModal = false">
      <div class="space-y-4">
        <div class="flex items-start gap-3 p-3 rounded-md bg-(--warning)/10 border border-(--warning)/30">
          <i class="bx bx-error-circle text-xl text-(--warning) shrink-0"></i>
          <p class="text-sm text-(--text-main)">
            Pengajuan ini <strong>tidak tersimpan</strong>. Untuk karyawan ini, tanggal di bawah sudah
            ditempati pengajuan lain — satu hari hanya boleh satu pengajuan cuti, termasuk antar jenis cuti.
          </p>
        </div>

        <div class="rounded-md border border-(--border-soft) overflow-hidden">
          <table class="w-full text-sm">
            <thead class="bg-(--bg-elevated) text-(--text-muted) text-xs">
              <tr>
                <th class="text-left px-3 py-2 font-medium">Jenis</th>
                <th class="text-left px-3 py-2 font-medium">Tanggal</th>
                <th class="text-left px-3 py-2 font-medium">Durasi</th>
                <th class="text-left px-3 py-2 font-medium">Status</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="c in conflicts" :key="c.id" class="border-t border-(--border-soft)">
                <td class="px-3 py-2 text-(--text-main)">{{ c.leave_type }}</td>
                <td class="px-3 py-2 text-(--text-main)">{{ c.range_label }}</td>
                <td class="px-3 py-2 text-(--text-main)">{{ c.days_requested }} hari</td>
                <td class="px-3 py-2">
                  <Badge :variant="c.status === 'approved' ? 'success' : 'warning'">{{ c.status_label }}</Badge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <p class="text-xs text-(--text-muted)">
          Ubah rentang tanggal pengajuan ini, atau batalkan/pindahkan pengajuan yang sudah ada lebih dulu.
        </p>
      </div>
      <template #footer>
        <BaseButton variant="primary" @click="showConflictModal = false">Mengerti</BaseButton>
      </template>
    </BaseModal>

    <!-- Aturan cuti tidak terpenuhi -->
    <BaseModal :show="showRuleModal" title="Pengajuan Belum Bisa Disimpan" size="md" @close="showRuleModal = false">
      <div class="space-y-4">
        <div class="flex items-start gap-3 p-3 rounded-md bg-(--danger)/10 border border-(--danger)/30">
          <i class="bx bx-block text-xl text-(--danger) shrink-0"></i>
          <p class="text-sm text-(--text-main)">
            Pengajuan ini <strong>tidak tersimpan</strong>. Ada
            {{ ruleViolations.length }} aturan yang belum terpenuhi:
          </p>
        </div>

        <ul class="space-y-2">
          <li
            v-for="v in ruleViolations"
            :key="v.rule"
            class="flex items-start gap-2 text-sm text-(--text-main) bg-(--bg-elevated) rounded-md px-3 py-2"
          >
            <i class="bx bx-chevron-right text-(--warning) mt-0.5 shrink-0"></i>
            <span>{{ v.message }}</span>
          </li>
        </ul>
      </div>
      <template #footer>
        <BaseButton variant="primary" @click="showRuleModal = false">Mengerti</BaseButton>
      </template>
    </BaseModal>

    <!-- Reject Reason Modal -->
    <BaseModal :show="showRejectModal" title="Alasan Penolakan" size="sm" @close="showRejectModal = false">      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          {{ rejectTarget.isBulk ? `Menolak ${rejectTarget.count} pengajuan sekaligus?` : 'Tolak pengajuan ini?' }}
        </p>
        <TextInput
          v-model="rejectReason"
          label="Alasan Penolakan"
          placeholder="Tulis alasan penolakan..."
          :required="true"
        />
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="showRejectModal = false">Batal</BaseButton>
        <BaseButton variant="danger" @click="confirmReject" :loading="bulkProcessing">Tolak</BaseButton>
      </template>
    </BaseModal>

    <!-- Export Modal (Excel / PDF) -->
    <BaseModal :show="showExportModal" :title="`Export Pengajuan Cuti (${exportFormat === 'pdf' ? 'PDF' : 'Excel'})`" size="md" @close="showExportModal = false">
      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          Pilih sumber data yang mau diexport:
        </p>

        <!-- Source options -->
        <div class="grid grid-cols-2 gap-3">
          <button
            type="button"
            @click="exportSource = 'leave'"
            class="flex flex-col items-start gap-1.5 px-3.5 py-3 rounded-lg border text-left transition-all"
            :class="exportSource === 'leave'
              ? 'border-(--primary) bg-(--primary)/10 text-(--primary)'
              : 'border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft)'"
          >
            <span class="text-sm font-semibold">Periode Cuti</span>
            <span class="text-xs text-(--text-muted)">Berdasarkan leave_periods</span>
          </button>
          <button
            type="button"
            @click="exportSource = 'pay'"
            class="flex flex-col items-start gap-1.5 px-3.5 py-3 rounded-lg border text-left transition-all"
            :class="exportSource === 'pay'
              ? 'border-(--primary) bg-(--primary)/10 text-(--primary)'
              : 'border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft)'"
          >
            <span class="text-sm font-semibold">Pay Period</span>
            <span class="text-xs text-(--text-muted)">Berdasarkan pay_periods</span>
          </button>
        </div>

        <!-- Period dropdown -->
        <div v-if="exportSource === 'leave'">
          <label class="block text-xs font-medium text-(--text-muted) mb-1.5">Periode Cuti</label>
          <select
            v-model="exportLeavePeriodId"
            class="w-full px-3 py-2 pr-10 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all duration-300 h-10 appearance-none text-sm"
          >
            <option v-for="p in periods" :key="p.id" :value="p.id">
              {{ p.name }} ({{ p.status }})
            </option>
          </select>
        </div>
        <div v-else>
          <label class="block text-xs font-medium text-(--text-muted) mb-1.5">Pay Period</label>
          <select
            v-model="exportPayPeriodId"
            class="w-full px-3 py-2 pr-10 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all duration-300 h-10 appearance-none text-sm"
          >
            <option v-if="loadingPayPeriods" value="" disabled>Memuat pay period...</option>
            <option v-else-if="payPeriods.length === 0" value="" disabled>Tidak ada pay period</option>
            <option v-for="p in payPeriods" :key="p.id" :value="p.id">
              {{ p.name }} ({{ p.date_range }})
            </option>
          </select>
        </div>

        <div v-if="filters.status" class="flex items-center gap-2 text-xs text-(--text-muted) bg-(--bg-elevated) rounded-md px-3 py-2">
          <i class="bx bx-filter-alt text-sm"></i>
          <span>Export mengikuti filter status: <strong class="text-(--text-main)">{{ statusLabel(filters.status) }}</strong></span>
        </div>
      </div>
      <template #footer>
        <div class="flex items-center justify-end w-full gap-2">
          <BaseButton variant="ghost" @click="showExportModal = false">Batal</BaseButton>
          <BaseButton variant="primary" @click="doExport" :loading="exporting">
            <template #icon-left>
              <i :class="exportFormat === 'pdf' ? 'bx bxs-file-pdf text-base' : 'bx bx-spreadsheet text-base'"></i>
            </template>
            Export {{ exportFormat === 'pdf' ? 'PDF' : 'Excel' }}
          </BaseButton>
        </div>
      </template>
    </BaseModal>

    <!-- Import Cuti, Izin & Sakit dari Excel -->
    <ImportModal
      :show="showImportModal"
      @close="showImportModal = false"
      @imported="fetchRequests"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import BaseModal from '../../../Components/BaseModal.vue'
import Badge from '../../../Components/Badge.vue'
import TextInput from '../../../Components/TextInput.vue'
import SelectInput from '../../../Components/SelectInput.vue'
import SearchableSelect from '../../../Components/SearchableSelect.vue'
import DataTable from '../../../Components/Table/DataTable.vue'
import Pagination from '../../../Components/Table/Pagination.vue'
import { useApi } from '../../../composables/useApi'
import { useNotification } from '../../../composables/useNotification'
import { useAuth } from '../../../composables/useAuth'
import { usePermission } from '../../../composables/usePermission'
import PageTabs from '../../../Components/PageTabs.vue'
import ImportModal from './Components/ImportModal.vue'
import { useWorkBaseStore } from '../../../Stores/workBase'

const api = useApi()
const notify = useNotification()
const auth = useAuth()
const permission = usePermission()
const route = useRoute()
const workBase = useWorkBaseStore()

// --- Tab work base: buku kerja yang sedang dipegang (dokumen 00 §13.1 S14) ---
const ready = ref(false)
const tabs = computed(() => {
  // Pita tampil begitu ada work base aktif, termasuk saat hanya satu (keputusan pemilik
  // produk 17 Okt 2026, menggantikan aturan lama "hanya bila >1" di dokumen 16 §5.3 butir 3).
  if (!ready.value || !workBase.hasTabs) return []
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

// --- State ---
const selectedPeriodId = ref('')
const periods = ref([])
const leaveTypes = ref([])
const employeeOptions = ref([])
const requests = ref([])
const loadingPeriods = ref(false)
const loadingRequests = ref(false)
const submitting = ref(false)
const approvingPrinting = ref(false)
const bulkProcessing = ref(false)

const categoryTabs = [
  { key: 'leave', label: 'Cuti & Sakit', icon: 'bx bx-calendar-check' },
  { key: 'permit', label: 'Izin', icon: 'bx bx-time-five' },
]
const categoryTab = ref('leave')
const filters = reactive({ status: '', search: '' })
const stats = reactive({ total: 0, pending: 0, approved: 0, rejected: 0, cancelled: 0 })
const pagination = reactive({ currentPage: 1, totalPages: 1, total: 0, perPage: 15 })

const showCreateModal = ref(false)
const showImportModal = ref(false)
const showDetailModal = ref(false)
const showRejectModal = ref(false)
// Pengajuan yang tanggalnya bentrok — ditampilkan sebagai modal, bukan toast.
const showConflictModal = ref(false)
const conflicts = ref([])
// Aturan cuti yang gagal — server menjawab seluruhnya sekaligus (422).
const showRuleModal = ref(false)
const ruleViolations = ref([])
// Lampiran: dikumpulkan di modal, diunggah setelah pengajuan punya id.
const pendingFiles = ref([])
const detailItem = ref(null)
const rejectReason = ref('')
const formPeriodId = ref('')

// Export modal state
const showExportModal = ref(false)
const exportFormat = ref('excel') // 'excel' | 'pdf'
const exportSource = ref('leave') // 'leave' | 'pay'
const exportLeavePeriodId = ref('')
const exportPayPeriodId = ref('')
const payPeriods = ref([])
const loadingPayPeriods = ref(false)
const exporting = ref(false)

const approveMode = ref(false)
const rejectMode = ref(false)
const selectedIds = ref([])

const createForm = reactive({
  employee_id: '',
  leave_type_id: '',
  start_date: '',
  end_date: '',
  days_requested: '',
  reason: '',
  tanggal_masuk: '',
})

const rejectTarget = reactive({ isBulk: false, id: null, count: 0 })
const errors = ref({})
const sisaCutiTahunan = ref(null)

let searchTimeout = null

// --- Computed ---
const canCreate = computed(() => permission.canCreate('leave'))
const canUpdate = computed(() => permission.canUpdate('leave'))

const todayFormatted = computed(() => {
  return new Date().toLocaleDateString('id-ID', { day: '2-digit', month: '2-digit', year: 'numeric' })
})

const selectedEmployee = computed(() => {
  if (!createForm.employee_id) return null
  const emp = employeeOptions.value.find(e => e.value === createForm.employee_id)
  return emp || null
})

/** Jenis cuti yang sedang dipilih — sumber aturan yang ditampilkan di modal. */
const selectedType = computed(() => {
  if (!createForm.leave_type_id) return null
  return leaveTypes.value.find(t => t.id === createForm.leave_type_id) || null
})

const employeeGender = computed(() => {
  const raw = selectedEmployee.value?.gender
  if (raw === 'P') return 'female'
  if (raw === 'L') return 'male'
  return ''
})

function typeMatchesGender(lt) {
  if (!employeeGender.value) return true
  return !lt.applicable_gender || lt.applicable_gender === 'all' || lt.applicable_gender === employeeGender.value
}

const leaveTypeGroups = computed(() => {
  const groups = [
    { label: 'Cuti & Sakit', cat: 'leave', types: [] },
    { label: 'Izin', cat: 'permit', types: [] },
  ]
  for (const lt of leaveTypes.value) {
    // Legacy rows (sick/special) tetap tampil di tab Cuti sampai migrasi data.
    const cat = (lt.category === 'sick' || lt.category === 'special') ? 'leave' : lt.category
    if (cat !== categoryTab.value) continue
    if (!typeMatchesGender(lt)) continue
    const group = groups.find(g => g.cat === cat)
    if (group) group.types.push(lt)
  }
  return groups.filter(g => g.types.length > 0)
})

const headers = [
  { key: 'employee_name', label: 'Karyawan' },
  { key: 'nip', label: 'NIP' },
  { key: 'department', label: 'Departemen' },
  { key: 'leave_type', label: 'Tipe' },
  { key: 'date_range', label: 'Tanggal Cuti' },
  { key: 'tanggal_masuk', label: 'Tgl Masuk' },
  { key: 'days_requested', label: 'Total Durasi' },
  { key: 'status', label: 'Status' },
  { key: 'actions', label: 'Aksi', sortable: false },
]

const statusFilterOptions = [
  { value: '', label: 'Semua Status' },
  { value: 'pending', label: 'Pending' },
  { value: 'approved', label: 'Disetujui' },
  { value: 'rejected', label: 'Ditolak' },
  { value: 'cancelled', label: 'Dibatalkan' },
]

// --- API ---
async function fetchPeriods() {
  loadingPeriods.value = true
  try {
    const res = await api.get('/api/v1/leave/periods')
    periods.value = res.data || []
    const active = periods.value.find(p => p.status === 'active')
    if (active) selectedPeriodId.value = active.id
    else if (periods.value.length > 0) selectedPeriodId.value = periods.value[0].id
  } catch (err) {
    notify.error('Gagal memuat daftar periode.')
  } finally {
    loadingPeriods.value = false
  }
}

async function fetchLeaveTypes() {
  try {
    const res = await api.get('/api/v1/leave/types')
    leaveTypes.value = res.data || []
  } catch (err) {
    notify.error('Gagal memuat tipe cuti.')
  }
}

/**
 * Pilihan karyawan untuk form pengajuan.
 *
 * Sumbernya `GET /api/v1/employees` — **bukan** `/employees/options`, yang mengembalikan
 * kelompok pilihan dropdown (bagian, jabatan, work base), bukan daftar karyawan. Karena
 * `data`-nya objek, `.map()` melempar dan dropdown ini dulu selalu kosong sehingga tombol
 * "Ajukan Cuti" tidak bisa dipakai.
 *
 * Dibatasi ke tab work base yang sedang dipegang, dan `SearchableSelect` menyaring di sisi
 * klien — jadi seluruh halaman daftar diambil lebih dulu (`per_page` dibatasi 100 di server).
 */
async function fetchEmployees() {
  if (!canCreate.value) return
  try {
    const workBaseParam = activeWorkBaseId.value
      ? `&work_base_id=${activeWorkBaseId.value}`
      : '&all_work_bases=1'
    const collected = []
    let page = 1
    let lastPage = 1

    do {
      // `account_active` (status akun), bukan `is_active`: sejak 18 Nov 2026
      // `is_active` berarti anggota Karyawan Periode, sedangkan dropdown ini harus
      // tetap memuat karyawan yang belum ditandai agar cutinya bisa diajukan.
      const res = await api.get(`/api/v1/employees?account_active=1&per_page=100&page=${page}${workBaseParam}`)
      collected.push(...(res.data || []))
      lastPage = res.meta?.last_page || 1
      page++
    } while (page <= lastPage)

    employeeOptions.value = collected.map(e => ({
      value: e.id,
      label: `${e.name} (${e.nip})`,
      name: e.name,
      nip: e.nip,
      gender: e.gender || '',
      join_date: e.join_date,
      department_name: e.department_name || e.department?.name || '',
      position_name: e.position_name || e.position?.name || '',
    }))
  } catch (err) {
    // Pesannya dulu "Gagal memuat opsi karyawan" — menyesatkan, karena yang dimuat adalah
    // daftar karyawan dan kegagalannya justru membuat pengajuan tak bisa dibuat.
    notify.error('Gagal memuat daftar karyawan.')
  }
}

async function fetchRequests() {
  if (!selectedPeriodId.value) return
  loadingRequests.value = true
  try {
    const searchParam = filters.search ? `&search=${encodeURIComponent(filters.search)}` : ''
    // Tab work base menyaring lewat penempatan karyawan pada rentang periode (server).
    const workBaseParam = activeWorkBaseId.value ? `&work_base_id=${activeWorkBaseId.value}` : ''
    const url = `/api/v1/leave/requests?leave_period_id=${selectedPeriodId.value}&category=${categoryTab.value}&status=${filters.status}${searchParam}${workBaseParam}&page=${pagination.currentPage}`
    const res = await api.get(url)
    const dataEnv = res.paginated || res
    requests.value = dataEnv.data || []
    pagination.currentPage = dataEnv.current_page || 1
    pagination.totalPages = dataEnv.last_page || 1
    pagination.total = dataEnv.total || 0
    pagination.perPage = dataEnv.per_page || 15
    if (res.stats) Object.assign(stats, res.stats)
  } catch (err) {
    notify.error('Gagal memuat riwayat pengajuan cuti.')
  } finally {
    loadingRequests.value = false
  }
}

// --- Filters ---
function setCategoryTab(tab) {
  if (categoryTab.value === tab) return
  categoryTab.value = tab
  filters.status = ''
  pagination.currentPage = 1
  fetchRequests()
}

function setStatusFilter(status) {
  filters.status = status
  pagination.currentPage = 1
  fetchRequests()
}

function onPeriodFilterChange() {
  pagination.currentPage = 1
  fetchRequests()
}

function handleSearch() {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => { pagination.currentPage = 1; fetchRequests() }, 500)
}

function handlePageChange(page) {
  pagination.currentPage = page
  fetchRequests()
}

// --- Employee selected → fetch sisa cuti ---
function onEmployeeSelected(empId) {
  if (!empId) { sisaCutiTahunan.value = null; createForm.tanggal_masuk = ''; return }
  // Auto-fill tanggal_masuk dari data karyawan
  const emp = employeeOptions.value.find(e => e.value === empId)
  if (emp?.join_date) {
    createForm.tanggal_masuk = emp.join_date.substring(0, 10) // YYYY-MM-DD
  }
  // Jenis yang tidak sesuai gender karyawan (mis. CTH/CTM untuk laki-laki) dibuang.
  const selected = leaveTypes.value.find(t => t.id === createForm.leave_type_id)
  if (selected && !typeMatchesGender(selected)) {
    createForm.leave_type_id = ''
    pendingFiles.value = []
  }
  fetchSisaCuti()
}

function selectLeaveType(lt) {
  createForm.leave_type_id = lt.id
  errors.value.leave_type_id = ''
  if (lt.code !== 'SKT') pendingFiles.value = []
}

function onPeriodChange() {
  if (createForm.employee_id) fetchSisaCuti()
}

async function fetchSisaCuti() {
  if (!createForm.employee_id || !formPeriodId.value) return
  try {
    // Cari leave_type_id untuk "Cuti Tahunan" (code: CT)
    const ct = leaveTypes.value.find(t => t.code === 'CT')
    if (!ct) { sisaCutiTahunan.value = null; return }

    const res = await api.get(`/api/v1/leave/employee-balance?employee_id=${createForm.employee_id}&leave_type_id=${ct.id}&leave_period_id=${formPeriodId.value}`)
    sisaCutiTahunan.value = res.data?.balance ?? 0
  } catch {
    sisaCutiTahunan.value = null
  }
}

// --- Create ---
function openCreateModal() {
  errors.value = {}
  createForm.employee_id = ''
  createForm.leave_type_id = ''
  createForm.start_date = ''
  createForm.end_date = ''
  createForm.days_requested = ''
  createForm.reason = ''
  createForm.tanggal_masuk = ''
  sisaCutiTahunan.value = null
  pendingFiles.value = []
  errors.value = {}
  formPeriodId.value = selectedPeriodId.value || (periods.value.length > 0 ? periods.value[0].id : '')
  showCreateModal.value = true
}

function calculateDays() {
  if (createForm.start_date && createForm.end_date) {
    const start = new Date(createForm.start_date)
    const end = new Date(createForm.end_date)
    if (end >= start) {
      createForm.days_requested = Math.ceil(Math.abs(end - start) / (1000 * 60 * 60 * 24)) + 1
    } else {
      createForm.days_requested = ''
    }
  }
}

async function submitRequest() {
  errors.value = {}
  if (!createForm.employee_id) errors.value.employee_id = 'Karyawan wajib dipilih.'
  if (!createForm.leave_type_id) errors.value.leave_type_id = 'Tipe cuti wajib dipilih.'
  if (!createForm.start_date) errors.value.start_date = 'Tanggal mulai wajib dipilih.'
  if (!createForm.end_date) errors.value.end_date = 'Tanggal selesai wajib dipilih.'
  if (!createForm.reason) errors.value.reason = 'Alasan pengajuan wajib diisi.'
  if (Object.keys(errors.value).length > 0) return

  submitting.value = true
  try {
    const res = await api.post('/api/v1/leave/requests', {
      employee_id: createForm.employee_id,
      leave_type_id: createForm.leave_type_id,
      // Periode ikut dikirim: sebelumnya dropdown periode di modal ini hanya hiasan — POST-nya
      // tidak pernah menyebut periode dan server selalu memakai periode aktif terbaru, sehingga
      // memilih periode lama tetap tersimpan ke periode baru.
      leave_period_id: formPeriodId.value,
      start_date: createForm.start_date,
      end_date: createForm.end_date,
      reason: createForm.reason,
      note: createForm.tanggal_masuk ? { tanggal_masuk: createForm.tanggal_masuk } : null,
      has_attachment: pendingFiles.value.length > 0,
      work_base_id: activeWorkBaseId.value || undefined,
    })

    // Berkas dilampirkan setelah pengajuan punya id.
    await uploadPendingFiles(res.data?.id)

    notify.success(
      `Pengajuan cuti tersimpan — memotong ${formatDays(res.data?.days_requested)} hari`
      + (res.data?.days_calendar && res.data.days_calendar !== Number(res.data.days_requested)
        ? ` dari ${formatDays(res.data.days_calendar)} hari kalender.`
        : '.')
    )
    showCreateModal.value = false
    fetchRequests()
  } catch (err) {
    handleSubmitError(err)
  } finally {
    submitting.value = false
  }
}

/**
 * Galat pengajuan: aturan yang gagal, tanggal bentrok, atau galat lain.
 *
 * Server menjawab aturan yang gagal dengan **seluruh** pelanggarannya sekaligus (422), supaya
 * HR tidak memperbaiki satu per satu.
 */
function handleSubmitError(err) {
  const data = err.response?.data

  if (Array.isArray(data?.violations) && data.violations.length > 0) {
    ruleViolations.value = data.violations
    showRuleModal.value = true
    return
  }

  if (Array.isArray(data?.conflicts) && data.conflicts.length > 0) {
    conflicts.value = data.conflicts
    showConflictModal.value = true
    return
  }

  notify.error(err.message || 'Gagal menyimpan pengajuan.')
}

/** Unggah seluruh berkas yang dipilih di modal ke pengajuan yang baru dibuat. */
async function uploadPendingFiles(leaveRequestId) {
  if (!leaveRequestId || pendingFiles.value.length === 0) return

  for (const file of pendingFiles.value) {
    const form = new FormData()
    form.append('file', file)
    form.append('title', file.name)

    try {
      await api.post(`/api/v1/leave/requests/${leaveRequestId}/documents`, form)
    } catch (err) {
      notify.warning(`Lampiran "${file.name}" gagal diunggah: ${err.message}`)
    }
  }

  pendingFiles.value = []
}

function onFilesPicked(event) {
  // Lampiran SKT hanya satu berkas gambar.
  const picked = Array.from(event.target.files || [])
  pendingFiles.value = picked.slice(0, 1)
  event.target.value = ''
}

function removePendingFile(index) {
  pendingFiles.value.splice(index, 1)
}

function formatDays(value) {
  const n = Number(value ?? 0)
  return Number.isInteger(n) ? String(n) : n.toFixed(1).replace('.', ',')
}

// --- Approve & Print ---
async function approveAndPrint() {
  errors.value = {}
  if (!createForm.employee_id) errors.value.employee_id = 'Karyawan wajib dipilih.'
  if (!createForm.leave_type_id) errors.value.leave_type_id = 'Tipe cuti wajib dipilih.'
  if (!createForm.start_date) errors.value.start_date = 'Tanggal mulai wajib dipilih.'
  if (!createForm.end_date) errors.value.end_date = 'Tanggal selesai wajib dipilih.'
  if (!createForm.days_requested || createForm.days_requested < 1) errors.value.days_requested = 'Jumlah hari minimal 1 hari.'
  if (!createForm.reason) errors.value.reason = 'Alasan pengajuan wajib diisi.'
  if (Object.keys(errors.value).length > 0) return

  approvingPrinting.value = true
  try {
    const payload = {
      employee_id: createForm.employee_id,
      leave_type_id: createForm.leave_type_id,
      leave_period_id: formPeriodId.value,
      start_date: createForm.start_date,
      end_date: createForm.end_date,
      reason: createForm.reason,
      note: createForm.tanggal_masuk ? { tanggal_masuk: createForm.tanggal_masuk } : null,
      has_attachment: pendingFiles.value.length > 0,
      work_base_id: activeWorkBaseId.value || undefined,
    }

    let requestId = null
    let successMessage = 'Pengajuan disetujui & siap cetak.'

    if (pendingFiles.value.length > 0) {
      // Endpoint approve-print membuat pengajuan langsung "approved" sehingga
      // lampiran belum mungkin ada saat aturan divalidasi. Bila ada lampiran,
      // buat pengajuan pending dulu, unggah berkas, baru setujui — agar aturan
      // wajib lampiran (SKT) benar-benar terpenuhi oleh dokumen yang tersimpan.
      const created = await api.post('/api/v1/leave/requests', payload)
      requestId = created.data?.id
      await uploadPendingFiles(requestId)
      await api.post(`/api/v1/leave/requests/${requestId}/approve`)
    } else {
      const res = await api.post('/api/v1/leave/requests/approve-print', payload)
      successMessage = res.message || successMessage
      requestId = res.data?.id
      await uploadPendingFiles(requestId)
    }

    notify.success(successMessage)
    showCreateModal.value = false
    fetchRequests()

    // 2. Cetak — buka HTML form di window baru
    if (requestId) {
      const token = localStorage.getItem('token')
      const printUrl = `/api/v1/leave/requests/${requestId}/print`
      const response = await fetch(printUrl, {
        headers: { 'Authorization': `Bearer ${token}` }
      })
      const html = await response.text()
      const win = window.open('', '_blank', 'width=900,height=700')
      win.document.write(html)
      win.document.close()
    }
  } catch (err) {
    handleSubmitError(err)
  } finally {
    approvingPrinting.value = false
  }
}

// --- Bulk mode ---
function toggleApproveMode() {
  approveMode.value = !approveMode.value
  rejectMode.value = false
  selectedIds.value = []
}

function toggleRejectMode() {
  rejectMode.value = !rejectMode.value
  approveMode.value = false
  selectedIds.value = []
}

function cancelBulkMode() {
  approveMode.value = false
  rejectMode.value = false
  selectedIds.value = []
}

async function executeBulkApprove() {
  if (!selectedIds.value.length) return
  if (!confirm(`Setujui ${selectedIds.value.length} pengajuan cuti?`)) return
  bulkProcessing.value = true
  try {
    const res = await api.post('/api/v1/leave/requests/bulk-approve', { ids: selectedIds.value.map((item) => item.id) })
    notify.success(res.message || 'Bulk approve berhasil.')
    cancelBulkMode()
    fetchRequests()
  } catch (err) {
    notify.error(err.message || 'Gagal bulk approve.')
  } finally {
    bulkProcessing.value = false
  }
}

async function executeBulkReject() {
  if (!selectedIds.value.length) return
  rejectTarget.isBulk = true
  rejectTarget.count = selectedIds.value.length
  rejectReason.value = ''
  showRejectModal.value = true
}

async function confirmReject() {
  if (!rejectReason.value.trim()) {
    notify.error('Alasan penolakan wajib diisi.')
    return
  }
  showRejectModal.value = false
  bulkProcessing.value = true
  try {
    const res = await api.post('/api/v1/leave/requests/bulk-reject', {
      ids: rejectTarget.isBulk ? selectedIds.value.map((item) => item.id) : [rejectTarget.id],
      rejection_reason: rejectReason.value,
    })
    notify.success(res.message || 'Pengajuan ditolak.')
    cancelBulkMode()
    fetchRequests()
  } catch (err) {
    notify.error(err.message || 'Gagal menolak pengajuan.')
  } finally {
    bulkProcessing.value = false
  }
}

// --- Single actions ---
async function singleApprove(item) {
  if (!confirm('Setujui pengajuan cuti ini?')) return
  try {
    await api.post(`/api/v1/leave/requests/${item.id}/approve`, {})
    notify.success('Pengajuan disetujui.')
    fetchRequests()
  } catch (err) {
    notify.error(err.message || 'Gagal menyetujui.')
  }
}

async function singleReject(item) {
  rejectTarget.isBulk = false
  rejectTarget.id = item.id
  rejectTarget.count = 1
  rejectReason.value = ''
  showRejectModal.value = true
}

// --- Detail ---
function viewDetail(item) {
  detailItem.value = item
  showDetailModal.value = true
}

// --- Inline edit tanggal masuk ---
async function updateTanggalMasuk(item, value) {
  try {
    await api.patch(`/api/v1/leave/requests/${item.id}/tanggal-masuk`, {
      tanggal_masuk: value || null,
    })
    // Update local cache biar gak perlu refetch
    if (!item.note) item.note = {}
    item.note.tanggal_masuk = value || null
    notify.success('Tanggal masuk diupdate.')
  } catch (err) {
    notify.error('Gagal update tanggal masuk.')
  }
}

// --- Print ---
async function printRequest(item) {
  try {
    const token = localStorage.getItem('token')
    const printUrl = `/api/v1/leave/requests/${item.id}/print`
    const response = await fetch(printUrl, {
      headers: { 'Authorization': `Bearer ${token}` }
    })
    const html = await response.text()
    const win = window.open('', '_blank', 'width=900,height=700')
    win.document.write(html)
    win.document.close()
  } catch (err) {
    notify.error('Gagal mencetak form.')
  }
}

// --- Export ---
async function fetchPayPeriods() {
  loadingPayPeriods.value = true
  try {
    const res = await api.get('/api/v1/payroll/periods')
    payPeriods.value = res.data || []
  } catch (err) {
    console.error('Error fetching pay periods', err)
  } finally {
    loadingPayPeriods.value = false
  }
}

function openExportModal(format) {
  exportFormat.value = format
  exportSource.value = 'leave'
  exportLeavePeriodId.value = selectedPeriodId.value || periods.value[0]?.id || ''
  exportPayPeriodId.value = payPeriods.value[0]?.id || ''
  showExportModal.value = true
}

async function doExport() {
  if (exporting.value) return
  const params = new URLSearchParams()
  if (exportSource.value === 'pay') {
    if (!exportPayPeriodId.value) {
      notify.warning('Pilih pay period dulu.')
      return
    }
    params.append('pay_period_id', exportPayPeriodId.value)
  } else {
    if (!exportLeavePeriodId.value) {
      notify.warning('Pilih periode cuti dulu.')
      return
    }
    params.append('leave_period_id', exportLeavePeriodId.value)
  }
  if (filters.status) params.append('status', filters.status)
  // Ekspor mengikuti buku yang sedang dipegang.
  if (activeWorkBaseId.value) params.append('work_base_id', activeWorkBaseId.value)

  const isPdf = exportFormat.value === 'pdf'
  const url = isPdf
    ? `/api/v1/leave/export/requests-pdf?${params.toString()}`
    : `/api/v1/leave/export/requests?${params.toString()}`

  exporting.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch(url, { headers: { 'Authorization': `Bearer ${token}` } })
    if (!res.ok) throw new Error('Gagal export')
    const blob = await res.blob()
    const downloadUrl = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = downloadUrl
    link.setAttribute('download', `Pengajuan_Cuti.${isPdf ? 'pdf' : 'xlsx'}`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(downloadUrl)
    notify.success(isPdf ? 'PDF berhasil diunduh.' : 'Excel berhasil diunduh.')
    showExportModal.value = false
  } catch (err) {
    console.error('Error exporting', err)
    notify.error('Gagal export.')
  } finally {
    exporting.value = false
  }
}

// --- Helpers ---
function statusBadgeVariant(status) {
  const map = { pending: 'warning', approved: 'success', rejected: 'danger', cancelled: 'neutral' }
  return map[status] || 'neutral'
}

function statusLabel(status) {
  const map = { pending: 'Pending', approved: 'Disetujui', rejected: 'Ditolak', cancelled: 'Dibatalkan' }
  return map[status] || status
}

function formatDate(dateStr) {
  if (!dateStr) return '-'
  const d = new Date(dateStr)
  if (isNaN(d.getTime())) return dateStr
  return d.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}

// --- Init ---
onMounted(async () => {
  // Daftar work base dimuat lebih dulu supaya pita tab tidak menormalkan URL ke
  // daftar yang belum lengkap (pola halaman Roster).
  await workBase.fetch()
  ready.value = true

  await fetchPeriods()
  await fetchLeaveTypes()
  await fetchEmployees()
  fetchRequests()
  fetchPayPeriods()
})

// Pindah buku = pindah daftar: kembali ke halaman pertama lalu muat ulang. `old === null`
// dilewati karena itu normalisasi URL saat pemuatan pertama, bukan pergantian tab.
watch(activeWorkBaseId, (val, old) => {
  if (!ready.value || old === null) return
  pagination.currentPage = 1
  fetchRequests()
  // Pilihan karyawan ikut buku: memegang BASE-01 berarti mengajukan untuk karyawan BASE-01.
  fetchEmployees()
})
</script>
