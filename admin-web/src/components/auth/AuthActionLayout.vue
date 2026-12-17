<template>
  <div v-if="inWorkspace" class="consent-card"><slot/></div>
  <main v-else class="action-shell">
    <div class="action-shell__glow" aria-hidden="true"></div>
    <section class="action-panel">
      <DeploymentAsset variant="logo" :width="144" :light-url="branding.brand_logo_light_url" :dark-url="branding.brand_logo_dark_url" :alt="branding.login_kicker || 'StarryDesk'"/>
      <div class="action-panel__card"><i class="band"/><slot/></div>
    </section>
  </main>
</template>

<script setup>
import {useRoute} from 'vue-router'
const inWorkspace=useRoute().matched.length>1
import DeploymentAsset from '@/components/brand/DeploymentAsset.vue'
import { useAppStore } from '@/store/app'
import { computed } from 'vue'
const store=useAppStore()
const branding=computed(()=>store.setting.branding)
</script>

<style scoped lang="scss">
.action-shell { position: relative; display: grid; min-height: 100dvh; overflow: hidden; place-items: center; padding: max(24px, env(safe-area-inset-top)) 16px max(24px, env(safe-area-inset-bottom)); background: var(--app-bg); }
.action-shell::before { position: absolute; inset: 0; background-image: linear-gradient(rgba(98, 113, 143, .04) 1px, transparent 1px),linear-gradient(90deg, rgba(98, 113, 143, .04) 1px, transparent 1px); background-size: 32px 32px; content: ''; }
.action-shell__glow { position: absolute; top: 50%; left: 50%; width: min(80vw, 720px); aspect-ratio: 1; border-radius: 50%; background: radial-gradient(circle, rgba(103, 119, 239, .14), transparent 67%); transform: translate(-50%, -50%); }
.action-panel { position: relative; z-index: 1; width: min(500px, 100%); }
.action-panel__card { margin-top: 22px; padding: clamp(24px, 6vw, 38px); border: 1px solid var(--border-subtle); border-radius: 24px; background: color-mix(in srgb, var(--surface-1) 95%, transparent); box-shadow: var(--shadow-lg); backdrop-filter: blur(18px); }
@media (max-width: 520px) { .action-panel__card { margin-top: 16px; padding: 22px 18px; border-radius: 20px; } }
.consent-card{border:1px solid var(--border-subtle);border-radius:16px;background:var(--surface-1);padding:clamp(18px,2vw,32px)}
.consent-card :deep(.oauth-action){text-align:start}
.consent-card :deep(.oauth-action__details){display:grid;gap:14px}
.consent-card :deep(.oauth-action__details>div){display:flex;flex-wrap:wrap;gap:10px}
.consent-card :deep(.oauth-action__buttons){display:flex;justify-content:space-between;gap:14px;flex-wrap:wrap;flex-direction:row-reverse}
</style>
