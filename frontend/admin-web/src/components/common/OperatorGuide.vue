<template>
  <a :href="'#'+topic" class="doc-link" @click.prevent="show=true">{{T(title)}} ↗</a>
  <el-dialog v-model="show" :title="T(title)" width="min(720px,94vw)" append-to-body destroy-on-close>
    <article class="handbook">
      <template v-if="topic==='write'">
        <p>{{T('CenterPurpose')}}</p>
        <ol>
          <li>{{T('ControlModeStepOne')}} {{T('SeparateInstall')}}</li>
          <li>{{T('ControlModeStepTwo')}}<pre>config:
  write_enabled: true</pre><code>agent.yaml</code></li>
          <li>{{T('ControlModeStepThree')}}<pre>server-control:
  read-only: false</pre><code>config.yaml</code> · Kessoku</li>
          <li>{{T('ControlModeStepFour')}} {{T('VerifyWrites')}}</li>
        </ol>
        <p>{{T('ControlModeRiskDescription')}}</p>
      </template>
      <template v-else-if="topic==='certificates'">
        <p>{{T('CertScope')}}</p>
        <p>{{T('RenewPlan')}}</p>
        <pre>./maintain-control.sh status
./maintain-control.sh renew</pre>
        <p>{{T('RenewImpact')}}</p>
        <p>{{T('RenewBack')}}</p>
        <pre>./maintain-control.sh rollback</pre>
        <p>Linux · systemd · {{T('FleetBinary')}}</p>
        <pre>export STARRYDESK_MODE=binary
export STARRYDESK_HOME=/srv/starrydesk
export STARRYDESK_INIT=/usr/local/bin/combined-init
export STARRYDESK_AGENT_UNIT=starry-control-agent.service
export STARRYDESK_API_UNIT=kessoku-api.service
./maintain-control.sh status</pre>
      </template>
      <template v-else>
        <p>{{T('DataHome')}}</p>
        <pre>STARRYDESK_HOME
└── live/
    ├── data/      SQLite · {{T('User')}} · TOTP
    ├── api/       Kessoku · CA · mTLS
    ├── agent/     Agent · mTLS
    ├── config/    Starry YAML
    ├── state/     {{T('RevisionHistory')}}
    └── hbbs/ · relay/ · shared/</pre>
        <ol>
          <li>{{T('BackupStop')}} <code>docker compose stop</code></li>
          <li>{{T('BackupCopy')}}</li>
          <li>{{T('BackupStart')}} <code>docker compose up -d</code></li>
          <li>{{T('BackupRestore')}}</li>
          <li>{{T('BackupRollback')}}</li>
        </ol>
        <p>{{T('SeparateInstall')}}</p>
      </template>
      <el-button @click="download">{{T('FleetDownload')}} · {{T(title)}}</el-button>
    </article>
  </el-dialog>
</template>
<script setup>
import {computed,ref} from 'vue'
import {T} from '@/utils/i18n'
import {downBlob} from '@/utils/file'
const props=defineProps({topic:{type:String,required:true}})
const show=ref(false)
const title=computed(()=>({write:'ControlModeGuide',certificates:'Renewal',data:'DataGuide'})[props.topic])
function download(event){
  const text=event.currentTarget.closest('article').innerText
  downBlob(new Blob([T(title.value)+'\n\n'+text],{type:'text/plain;charset=utf-8'}),'kessoku-'+props.topic+'.txt')
}
</script>
<style scoped>
.doc-link{color:var(--primary);display:inline-block;font-size:14px;font-weight:600;padding:6px 0;text-decoration:none}
.doc-link:hover{text-decoration:underline}
.handbook{line-height:1.75;overflow-wrap:anywhere;max-height:67dvh;overflow:auto;padding-inline:4px 12px}
.handbook li{margin-bottom:14px}
.handbook ol{padding-left:22px}
.handbook pre{font-size:13px;background:var(--surface-2);padding:12px 14px;border-radius:10px;white-space:pre-wrap}
.handbook p{margin:4px 0 14px}
</style>
