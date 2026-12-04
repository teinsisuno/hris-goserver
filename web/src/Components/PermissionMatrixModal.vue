<template>
  <BaseModal :show="show" :title="title" size="xl" @close="$emit('close')">
    <div v-if="loading" class="p-8 flex justify-center">
      <span class="loading loading-spinner text-(--primary)"></span>
    </div>

    <div v-else class="space-y-4">
      <p class="text-xs text-(--text-muted)">
        Centang <strong>V</strong> dulu. C/U/D otomatis tidak bisa dicentang bila V mati.
        Superadmin selalu penuh; management hanya V.
      </p>

      <div class="overflow-x-auto rounded-md border border-(--border-soft)">
        <table class="w-full text-sm">
          <thead class="bg-(--bg-elevated) text-(--text-muted)">
            <tr>
              <th class="text-left px-3 py-2 font-medium">Resource</th>
              <th class="px-2 py-2 font-medium" title="View">V</th>
              <th class="px-2 py-2 font-medium" title="Create">C</th>
              <th class="px-2 py-2 font-medium" title="Update">U</th>
              <th class="px-2 py-2 font-medium" title="Delete">D</th>
              <th v-if="mode === 'user'" class="px-2 py-2 font-medium">Override</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="resource in resources" :key="resource.key" class="border-t border-(--border-soft)">
              <td class="px-3 py-2">
                <div class="font-medium text-(--text-main)">{{ resource.label }}</div>
                <div class="text-xs text-(--text-soft)">{{ resource.key }}</div>
                <div v-if="mode === 'user'" class="text-xs text-(--text-soft)">
                  Default role: {{ defaultLabel(resource.key) || '-' }}
                </div>
              </td>
              <td v-for="bit in bits" :key="bit" class="px-2 py-2 text-center">
                <input
                  type="checkbox"
                  class="rounded text-(--primary) focus:ring-(--primary) border-(--border-soft)"
                  :checked="checked(resource.key, bit)"
                  :disabled="disabled(resource, bit)"
                  @change="toggle(resource.key, bit, $event.target.checked)"
                />
              </td>
              <td v-if="mode === 'user'" class="px-2 py-2 text-center">
                <button
                  v-if="hasOverride(resource.key)"
                  type="button"
                  class="text-xs font-medium text-(--primary) hover:underline"
                  @click="reset(resource.key)"
                >
                  Ikuti role
                </button>
                <span v-else class="text-xs text-(--text-soft)">role</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="errors.length" class="text-sm text-(--danger)">
        <div v-for="error in errors" :key="error">{{ error }}</div>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="ghost" @click="$emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :disabled="loading || saving || !canEdit || !loaded || errors.length > 0" @click="save">
        <span v-if="saving" class="loading loading-spinner loading-sm mr-2"></span>
        Simpan
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'
import BaseButton from './BaseButton.vue'
import { useApi } from '../composables/useApi'
import { useNotificationStore } from '../Stores/notification'
import { SCOPE_VIEW, SCOPE_CREATE, SCOPE_UPDATE, SCOPE_DELETE, hasScopeBits } from '../utils/permissionScopes'

const props = defineProps({
  show: { type: Boolean, default: false },
  mode: { type: String, default: 'role' }, // 'role' | 'user'
  target: { type: Object, default: null },
})

const emit = defineEmits(['close', 'saved'])

const { get, put } = useApi()
const notification = useNotificationStore()

const bits = [SCOPE_VIEW, SCOPE_CREATE, SCOPE_UPDATE, SCOPE_DELETE]
const loading = ref(false)
const loaded = ref(false)
const saving = ref(false)
const resources = ref([])
const roleScopes = ref({})
const effective = ref({})
const overrides = ref({})
const defaults = ref({})
const errors = ref([])

const title = computed(() => {
  const name = props.target?.name || props.target?.email || ''
  return props.mode === 'user' ? `Hak Akses User: ${name}` : `Hak Akses Role: ${name}`
})

const targetRoles = computed(() => {
  if (props.mode === 'role') return [props.target?.name].filter(Boolean)
  return Array.isArray(props.target?.roles) ? props.target.roles : []
})

const isSuperadmin = computed(() => targetRoles.value.includes('superadmin'))
const isManagement = computed(() => targetRoles.value.includes('management'))
const canEdit = computed(() => props.show && !isSuperadmin.value)

watch(
  () => [props.show, props.mode, props.target?.id],
  async () => {
    if (!props.show || !props.target?.id) {
      loaded.value = false
      return
    }
    await load()
  },
)

async function load() {
  loading.value = true
  loaded.value = false
  errors.value = []
  resources.value = []
  roleScopes.value = {}
  defaults.value = {}
  overrides.value = {}
  effective.value = {}
  try {
    const catalog = await get('/api/rbac/resources')
    resources.value = catalog.data || []
    const endpoint = props.mode === 'user'
      ? `/api/users/${props.target.id}/scopes`
      : `/api/roles/${props.target.id}/scopes`
    const res = await get(endpoint)
    const data = res.data || {}
    if (props.mode === 'user') {
      defaults.value = data.defaults || {}
      overrides.value = { ...(data.overrides || {}) }
      effective.value = { ...(data.effective || {}) }
    } else {
      roleScopes.value = { ...(data.scopes || {}) }
    }
    loaded.value = true
  } catch (error) {
    notification.addNotification('Gagal memuat hak akses.', 'error')
    errors.value = [error.response?.data?.message || 'Gagal memuat hak akses.']
  } finally {
    loading.value = false
  }
}

function scopeLabel(bits) {
  const labels = [
    [SCOPE_VIEW, 'V'],
    [SCOPE_CREATE, 'C'],
    [SCOPE_UPDATE, 'U'],
    [SCOPE_DELETE, 'D'],
  ]
  return labels.filter(([bit]) => hasScopeBits(bits, bit)).map(([, label]) => label).join('+')
}

function defaultLabel(resourceKey) {
  return scopeLabel(Number(defaults.value[resourceKey] || 0))
}

function currentScope(resourceKey) {
  if (props.mode === 'user') {
    return overrides.value[resourceKey] !== undefined
      ? Number(overrides.value[resourceKey])
      : Number(defaults.value[resourceKey] || 0)
  }
  return Number(roleScopes.value[resourceKey] || 0)
}

function checked(resourceKey, bit) {
  return hasScopeBits(currentScope(resourceKey), bit)
}

function hasOverride(resourceKey) {
  return Object.prototype.hasOwnProperty.call(overrides.value, resourceKey)
}

function disabled(resource, bit) {
  if (isSuperadmin.value) return true
  if (isManagement.value && bit !== SCOPE_VIEW) return true
  if (bit === SCOPE_CREATE && !resource.allow_create) return true
  if (bit === SCOPE_UPDATE && !resource.allow_update) return true
  if (bit === SCOPE_DELETE && !resource.allow_delete) return true
  if (bit !== SCOPE_VIEW && !checked(resource.key, SCOPE_VIEW)) return true
  return false
}

function setScope(resourceKey, value) {
  if (props.mode === 'user') {
    overrides.value = { ...overrides.value, [resourceKey]: value }
    effective.value = { ...effective.value, [resourceKey]: value }
  } else {
    roleScopes.value = { ...roleScopes.value, [resourceKey]: value }
  }
}

function toggle(resourceKey, bit, on) {
  let value = currentScope(resourceKey)
  if (bit === SCOPE_VIEW) {
    value = on ? (value | SCOPE_VIEW) : 0
  } else if (on) {
    value |= bit
  } else {
    value &= ~bit
  }
  setScope(resourceKey, value)
}

function reset(resourceKey) {
  const next = { ...overrides.value }
  delete next[resourceKey]
  overrides.value = next
  effective.value = { ...effective.value, [resourceKey]: Number(defaults.value[resourceKey] || 0) }
}

async function save() {
  if (!loaded.value) return
  saving.value = true
  errors.value = []
  try {
    const endpoint = props.mode === 'user'
      ? `/api/users/${props.target.id}/scopes`
      : `/api/roles/${props.target.id}/scopes`
    const payload = props.mode === 'user' ? overrides.value : roleScopes.value
    await put(endpoint, { scopes: payload })
    notification.addNotification('Hak akses berhasil disimpan.', 'success')
    emit('saved')
    emit('close')
  } catch (error) {
    if (error.response?.status === 422) {
      const fields = error.response.data?.errors || {}
      errors.value = Object.values(fields).flat()
    } else {
      errors.value = [error.response?.data?.message || 'Gagal menyimpan hak akses.']
    }
  } finally {
    saving.value = false
  }
}
</script>
