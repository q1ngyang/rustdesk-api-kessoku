<template>
  <main class="auth-shell">
    <img v-if="activeBackground" class="wall" :src="activeBackground" alt=""/>
    <div class="login-panel">
      <section class="auth-story">
        <DeploymentAsset v-if="showStarryLogo" variant="logo" width="min(256px,86%)" :light-url="branding.brand_logo_light_url" :dark-url="branding.brand_logo_dark_url" alt="StarryDesk"/>
        <KessokuBrand v-else/>
        <div class="intro">
          <strong v-if="customTitle">{{customTitle}}</strong>
          <h1>{{branding.login_heading || T('WelcomeToKessoku')}}</h1>
          <p>{{branding.login_copy || T('AuthIntroduction')}}</p>
        </div>
        <BrandCustomContent v-if="branding.login_custom_html" :html="branding.login_custom_html" :css="branding.login_custom_css"/>
        <img v-else class="device-art" src="@/assets/workspace-devices.webp" alt=""/>
      </section>
      <section class="auth-entry">
        <div class="preference-line">
          <DeploymentAsset class="mobile-brand" variant="logo" width="min(155px,56%)" :light-url="branding.brand_logo_light_url" :dark-url="branding.brand_logo_dark_url" alt="StarryDesk"/>
          <AuthPreferenceControls v-if="!preview"/>
        </div>
        <div v-if="customTitle || branding.login_heading || branding.login_copy || branding.login_custom_html" class="compact-info">
          <span v-if="customTitle">{{customTitle}}</span>
          <strong v-if="branding.login_heading">{{branding.login_heading}}</strong>
          <p v-if="branding.login_copy">{{branding.login_copy}}</p>
          <BrandCustomContent v-if="branding.login_custom_html" :html="branding.login_custom_html" :css="branding.login_custom_css"/>
        </div>
        <slot/>
      </section>
    </div>
    <BrandFooter class="login-footer" :html="branding.footer_html"/>
  </main>
</template>
<script setup>
import { computed } from 'vue'
import { useDark } from '@vueuse/core'
import AuthPreferenceControls from '@/components/auth/AuthPreferenceControls.vue'
import BrandFooter from '@/components/brand/BrandFooter.vue'
import BrandCustomContent from '@/components/brand/BrandCustomContent.vue'
import DeploymentAsset from '@/components/brand/DeploymentAsset.vue'
import KessokuBrand from '@/components/brand/KessokuBrand.vue'
import { T } from '@/utils/i18n'
import { useAppStore } from '@/store/app'
const props=defineProps({ showStarryLogo: Boolean, preview: Object })
const appStore = useAppStore()
const isDark = useDark({ storageKey: 'kessoku-theme' })
const branding = computed(() => props.preview || appStore.setting.branding)
const activeBackground = computed(() => isDark.value
  ? branding.value.login_background_dark_url
  : branding.value.login_background_light_url)
const customTitle=computed(()=>{
  const title=branding.value.login_kicker?.trim()
  return !title || /^RustDesk API\s+Kessoku$/i.test(title) ? '' : title
})
</script>
<style scoped lang="scss">
.auth-shell{position:relative;isolation:isolate;min-height:100dvh;padding:clamp(18px,4vw,64px) 4vw;display:flex;align-items:center;justify-content:center;flex-direction:column;background:radial-gradient(ellipse at 50% 36%,var(--primary-soft),transparent 75%),var(--app-bg);overflow-wrap:anywhere}
.wall{position:absolute;width:100%;height:100%;inset:0;object-fit:cover;z-index:-1;opacity:.56}
.login-panel{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));width:min(100%,1040px);border:1px solid var(--border-subtle);box-shadow:var(--shadow-lg);border-radius:24px;overflow:hidden;background:var(--surface-1)}
.auth-story{display:flex;flex-direction:column;gap:32px;justify-content:space-between;min-height:532px;background:linear-gradient(140deg,color-mix(in srgb,var(--primary-soft) 46%,var(--surface-1)),var(--primary-soft));padding:clamp(32px,3.8vw,56px);padding-bottom:32px}
.intro,.compact-info{white-space:pre-line}
.intro strong{color:var(--primary);font-size:15px}
h1{margin:0;font-size:clamp(32px,2.65vw,40px);letter-spacing:-.03em}
p{font-size:16px;line-height:1.65;color:var(--text-secondary);margin:8px 0 0}
.device-art{width:100%;height:auto;max-width:410px;align-self:center}
.auth-entry{padding:24px clamp(30px,4vw,58px) 48px;display:flex;flex-direction:column;min-width:0}
.preference-line{display:flex;align-items:center;justify-content:space-between;gap:6px;margin-bottom:16px}
.preference-line :deep(.auth-preferences){position:static;margin-left:auto;border:0;box-shadow:none;background:none;padding:0}
.preference-line :deep(.auth-preferences__button){font-size:20px}
.mobile-brand.mobile-brand,.compact-info{display:none}
.auth-entry :deep(.auth-card),.auth-entry :deep(.register-card){box-shadow:none;border:0;padding:0;width:100%;margin-block:auto;background:transparent}
.login-footer{margin-top:28px;justify-content:center}
@media(max-width:860px){
 .login-panel{width:min(100%,490px);grid-template-columns:minmax(0,1fr)}
 .auth-entry{padding:22px clamp(18px,5vw,36px) 32px}
 .auth-story{display:none}
 .mobile-brand.mobile-brand{display:flex}
 .compact-info{display:block;margin-bottom:16px}
 .compact-info p{font-size:14px}.compact-info strong{display:block}
 .preference-line{margin-bottom:28px}
}
</style>
