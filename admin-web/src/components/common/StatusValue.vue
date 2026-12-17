<template><span class="status-value" :class="`status-value--${tone}`"><i aria-hidden="true"></i><span>{{ display }}</span></span></template>

<script setup>
import { computed } from 'vue'
import { T } from '@/utils/i18n'
const props = defineProps({ value: { type: [String, Boolean, Number], default: '-' }, text: { type: String, default: '' } })
const normalized = computed(() => String(props.value ?? '-').trim().toLowerCase())
const labels = new Map(Object.entries({
  intent:'AuditRequested', failure:'FleetFailed74', allowed:'AuthMetricAllowed', denied:'AuthMetricDenied',
  unknown:'FleetNotProvided', unconfigured:'FleetNotConfigured', mixed:'MixedConnection', audit:'SchemaOptaudit', enforce:'SchemaOptenforce', off:'SchemaOptoff', auto:'SchemaOptauto',
  active: 'Active', true: 'Available', false: 'NotAvailable', online: 'FleetOnline', offline: 'FleetOffline',
  healthy: 'FleetHealthy', unhealthy: 'FleetDegraded', available: 'Available', unavailable: 'NotAvailable',
  ready: 'Ready', succeeded: 'Success', success: 'Success', enabled: 'OnState', disabled: 'OffState',
  valid: 'Valid', invalid: 'Invalid', pending: 'WaitingState', running: 'FleetRunning', degraded: 'FleetDegraded',
  warning: 'WarnState', 'read-only': 'ReadOnlyMode', readonly: 'ReadOnlyMode', failed: 'FleetFailed74', error: 'Error',
}))
const display = computed(() => {
  const label = labels.get(normalized.value)
  return props.text || (label ? T(label) : String(props.value ?? '-'))
})
const tone = computed(() => {
  if (['active', 'success', 'allowed', 'true', 'online', 'healthy', 'available', 'ready', 'succeeded', 'enabled', 'valid'].includes(normalized.value)) return 'success'
  if (['pending', 'running', 'degraded', 'warning', 'read-only', 'readonly'].includes(normalized.value)) return 'warning'
  if (['false', 'failure', 'denied', 'offline', 'unhealthy', 'failed', 'error', 'unavailable', 'invalid'].includes(normalized.value)) return 'danger'
  return 'neutral'
})
</script>

<style scoped>
.status-value { display: inline-flex; align-items: center; gap: 7px; color: var(--text-secondary); font-weight: 650; }
.status-value i { width: 8px; height: 8px; flex: 0 0 auto; border-radius: 50%; background: var(--text-tertiary); box-shadow: 0 0 0 3px color-mix(in srgb, var(--text-tertiary) 13%, transparent); }
.status-value--success i { background: var(--success); box-shadow: 0 0 0 3px var(--success-soft); }
.status-value--warning i { background: var(--warning); box-shadow: 0 0 0 3px color-mix(in srgb, var(--warning) 14%, transparent); }
.status-value--danger i { background: var(--danger); box-shadow: 0 0 0 3px var(--danger-soft); }
</style>
