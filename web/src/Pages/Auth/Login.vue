<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../../composables/useAuth'
import { useCompanyStore } from '../../Stores/company'
import BrandLogo from '../../Components/BrandLogo.vue'

const router = useRouter()
const route = useRoute()
const auth = useAuth()
const company = useCompanyStore()

const form = ref({
  email: '',
  password: '',
  remember: false
})

const showPassword = ref(false)
const processing = ref(false)
const errors = ref({})

// Pesan dari guard (dokumen 02 §4.3 & §4.4).
const notice = ref(
  route.query.expired
    ? 'Sesi Anda berakhir, silakan masuk lagi.'
    : route.query.nodashboard
      ? 'Akun Anda belum diberi akses dashboard. Hubungi administrator.'
      : ''
)

async function submit() {
  processing.value = true
  errors.value = {}

  try {
    await auth.login({
      email: form.value.email,
      password: form.value.password,
      remember: form.value.remember,
    })

    // Langsung ke dashboard home — tidak lewat landing yang ber-guard guest
    // (dokumen 02 A10).
    router.push(auth.homePath)
  } catch (e) {
    errors.value = { error: e.message || 'Login gagal. Periksa email dan password Anda.' }
  } finally {
    processing.value = false
  }
}

const highlights = [
  { icon: 'bx-user-check', label: 'Manajemen Karyawan' },
  { icon: 'bx-calendar-check', label: 'Absensi & Jadwal' },
  { icon: 'bx-money', label: 'Payroll Terpadu' },
  { icon: 'bx-line-chart', label: 'Laporan Real-time' },
]
</script>

<template>
  <div class="min-h-screen bg-(--bg-main) flex">
    <!-- ── Left: Branding panel (desktop) ── -->
    <div class="hidden lg:flex w-1/2 relative overflow-hidden bg-(--bg-sidebar) border-r border-(--border-soft) items-center justify-center">
      <div class="absolute inset-0 pointer-events-none">
        <div class="absolute -top-24 -left-24 w-96 h-96 bg-(--primary) opacity-10 rounded-full blur-3xl"></div>
        <div class="absolute -bottom-32 -right-16 w-80 h-80 bg-(--accent) opacity-10 rounded-full blur-3xl"></div>
        <div class="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-64 h-64 bg-(--primary) opacity-5 rounded-full blur-2xl"></div>
      </div>

      <div class="relative z-10 max-w-md p-6">
        <div class="flex items-center gap-4 mb-6">
          <BrandLogo size="lg" glow rounded="rounded-md" />
          <div>
            <h1 class="text-2xl font-bold text-(--text-main)">{{ company.name }}</h1>
            <p class="text-sm text-(--text-muted)">Enterprise HRIS System</p>
          </div>
        </div>

        <p class="text-(--text-muted) leading-relaxed">
          Kelola data karyawan, absensi, jadwal, kasbon, hingga payroll dalam satu platform
          terpadu yang aman dan andal.
        </p>

        <ul class="mt-8 space-y-3">
          <li
            v-for="item in highlights"
            :key="item.label"
            class="flex items-center gap-3 text-sm text-(--text-muted)"
          >
            <span class="w-8 h-8 shrink-0 rounded-md bg-(--primary-soft) text-(--primary) flex items-center justify-center">
              <i :class="['bx', item.icon, 'text-lg']"></i>
            </span>
            {{ item.label }}
          </li>
        </ul>
      </div>
    </div>

    <!-- ── Right: Form panel ── -->
    <div class="flex-1 flex items-center justify-center p-4">
      <div class="w-full max-w-sm relative z-10">
        <!-- Mobile header -->
        <div class="flex flex-col items-center lg:hidden mb-6">
          <BrandLogo size="lg" glow rounded="rounded-md" />
          <h1 class="mt-4 text-lg font-semibold text-(--text-main)">{{ company.name }}</h1>
          <p class="text-sm text-(--text-muted)">Enterprise HRIS System</p>
        </div>

        <div class="bg-(--bg-card) rounded-md border border-(--border-soft) shadow-xl p-6">
          <div class="mb-6">
            <h2 class="text-lg font-semibold text-(--text-main)">Welcome back</h2>
            <p class="text-sm text-(--text-muted) mt-1">Masuk untuk melanjutkan ke dashboard Anda.</p>
          </div>

          <form @submit.prevent="submit" class="space-y-4">
            <div>
              <label class="block text-sm font-medium text-(--text-main) mb-1.5">Email</label>
              <div class="relative">
                <span class="absolute inset-y-0 left-0 pl-3 flex items-center text-(--text-soft)">
                  <i class="bx bx-envelope text-lg"></i>
                </span>
                <input
                  v-model="form.email"
                  type="email"
                  required
                  autocomplete="email"
                  :class="[
                    'w-full h-10 pl-10 pr-3 rounded-md border bg-(--bg-elevated) text-(--text-main) placeholder-(--text-soft) focus:ring-2 focus:ring-(--primary-glow) outline-none transition-all',
                    errors.email ? 'border-(--danger)' : 'border-(--border-soft)'
                  ]"
                  placeholder="nama@perusahaan.com"
                />
              </div>
              <p v-if="errors.email" class="mt-1 text-sm text-(--danger)">{{ errors.email }}</p>
            </div>

            <div>
              <label class="block text-sm font-medium text-(--text-main) mb-1.5">Password</label>
              <div class="relative">
                <span class="absolute inset-y-0 left-0 pl-3 flex items-center text-(--text-soft)">
                  <i class="bx bx-lock-alt text-lg"></i>
                </span>
                <input
                  v-model="form.password"
                  :type="showPassword ? 'text' : 'password'"
                  required
                  autocomplete="current-password"
                  :class="[
                    'w-full h-10 pl-10 pr-10 rounded-md border bg-(--bg-elevated) text-(--text-main) placeholder-(--text-soft) focus:ring-2 focus:ring-(--primary-glow) outline-none transition-all',
                    errors.password ? 'border-(--danger)' : 'border-(--border-soft)'
                  ]"
                  placeholder="&#8226;&#8226;&#8226;&#8226;&#8226;&#8226;&#8226;&#8226;"
                />
                <button
                  type="button"
                  @click="showPassword = !showPassword"
                  class="absolute inset-y-0 right-0 pr-3 flex items-center text-(--text-soft) hover:text-(--primary) transition-colors"
                >
                  <i :class="showPassword ? 'bx bx-hide' : 'bx bx-show'"></i>
                </button>
              </div>
              <p v-if="errors.password" class="mt-1 text-sm text-(--danger)">{{ errors.password }}</p>
            </div>

            <div class="flex items-center justify-between">
              <label class="flex items-center gap-2 cursor-pointer select-none">
                <input
                  v-model="form.remember"
                  type="checkbox"
                  class="w-4 h-4 rounded border-(--border-strong) bg-(--bg-elevated) text-(--primary) focus:ring-(--primary-glow) focus:ring-2"
                />
                <span class="text-sm text-(--text-muted)">Ingat saya (7 hari)</span>
              </label>
            </div>

            <div v-if="errors.error" class="p-3 bg-(--danger)/10 border border-(--danger)/20 rounded-md">
              <p class="text-sm text-(--danger) flex items-center">
                <i class="bx bx-error-circle text-lg mr-2"></i>
                {{ errors.error }}
              </p>
            </div>

            <div v-else-if="notice" class="p-3 bg-(--primary)/10 border border-(--primary)/20 rounded-md">
              <p class="text-sm text-(--primary) flex items-center">
                <i class="bx bx-info-circle text-lg mr-2"></i>
                {{ notice }}
              </p>
            </div>

            <button
              type="submit"
              :disabled="processing"
              class="w-full h-10 px-3 bg-(--primary) hover:bg-(--primary-hover) text-white font-medium rounded-md transition-all duration-200 flex items-center justify-center gap-2 disabled:opacity-50 disabled:cursor-not-allowed shadow-lg shadow-(--primary-glow)"
            >
              <i v-if="processing" class="bx bx-loader-alt bx-spin text-xl"></i>
              <span>{{ processing ? 'Authenticating...' : 'Sign In' }}</span>
              <i v-if="!processing" class="bx bx-log-in text-xl"></i>
            </button>
          </form>

          <div class="text-center mt-6 pt-4 border-t border-(--border-soft)">
            <p class="text-xs text-(--text-soft) flex items-center justify-center">
              <i class="bx bx-shield-quarter text-sm mr-1"></i>
              Secured by {{ company.name }}
            </p>
          </div>
        </div>

        <p class="text-center text-xs text-(--text-soft) mt-6">
          &copy; {{ new Date().getFullYear() }} {{ company.name }}. All rights reserved.
        </p>
      </div>
    </div>
  </div>
</template>
