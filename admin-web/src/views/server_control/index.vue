<template>
  <div class="server-control">
    <Teleport defer to="#workspace-primary">
      <div v-if="selectedInstance" class="page-heading__actions">
        <small v-if="panel==='status' && statusAt">{{T('LastUpdatedAt',{time:statusAt})}}</small>
        <el-button v-if="instances.length===1 && !['fleet','logs','relays'].includes(activeTab)" class="reload-instance" :icon="Refresh" :aria-label="T('Refresh')" :title="T('Refresh')" :loading="loading.instances" @click="loadInstances">{{T('Refresh')}}</el-button>
        <StatusValue :value="selectedInstance.available" :text="selectedInstance.available ? T('Available') : selectedInstance.error_code || T('NotAvailable')"/>
        <el-tag v-if="selectedInstance.read_only && panel==='logs'" type="warning" effect="light">{{ T('ReadOnlyMode') }}</el-tag>
      </div>
    </Teleport>
    <el-alert
      v-if="!selectedID"
      class="policy-alert"
      :title="T('TypedStarryControlAPI')"
      :description="T('TypedStarryControlDescription')"
      type="info"
      :closable="false"
      show-icon
    />

    <el-card v-if="instances.length!==1 || !selectedID" class="toolbar" shadow="never">
      <div class="instance-toolbar">
        <div class="instance-toolbar__copy">
          <small>{{ T('ManagedInstance') }}</small>
          <strong>{{ selectedInstance?.name || T('SelectInstance') }}</strong>
        </div>
        <el-select :model-value="selectedID" :disabled="loading.operation || fleetBusy" :placeholder="T('SelectInstance')" style="width: 360px" @change="switchTo">
          <el-option
            v-for="item in instances"
            :key="item.id"
            :label="`${item.name} (${item.id})`"
            :value="item.id"
            :disabled="!item.enabled || !item.available"
          />
        </el-select>
        <el-button v-if="activeTab!=='fleet' || !selectedID" :loading="loading.instances" @click="loadInstances">{{ T('Refresh') }}</el-button>
      </div>
    </el-card>

    <el-alert v-for="(error, panel) in failures" :key="panel" type="warning" :closable="false" :title="T(panelLabels[panel]||'ServerControl') + ' · ' + error.message">
      <details v-if="error.code"><summary>{{T('Details')}}</summary><code>{{error.code}} {{error.id}}</code></details>
      <el-button v-if="retry[panel]" @click="retry[panel]()">{{ T('Refresh') }}</el-button>
    </el-alert>
    <el-empty v-if="!selectedID && !loading.instances"  :description="T('NoStarryInstance')" />

    <el-tabs v-if="selectedID" :model-value="activeTab" class="control-tabs">
      <el-tab-pane :label="T('Status')" name="status">
        <div class="health-grid">
          <router-link v-for="(m,i) in health" :key="m.key" :to="{query:{view:m.route}}">
            <span>{{T(m.key)}}</span><el-icon><component :is="healthIcons[i]"/></el-icon>
            <strong>{{m.value}}</strong><small>{{m.hint}}</small>
          </router-link>
        </div>
        <div class="issue-line" :class="{healthy}">
          <strong v-if="!healthy">{{T(pendingChecks?'FleetChecking':'NeedsAttention')}}</strong>
            <router-link v-for="node in serviceIssues.slice(0,5)" :key="node.id" :to="{query:{view:'fleet',node:node.id}}">
              <b>{{node.name}}</b><span>{{T(node.checks?.some(c=>c.reason==='CODE_EXPIRED')?'FleetCodeExpiredPairAgain':node.state==='active'?'FleetOffline':'ViewChecks')}} ›</span>
            </router-link>
            <router-link v-if="failures.fleetSummary" to="/system/platform?view=deploy">{{T('ReadFailed')}} ›</router-link>
            <router-link v-else-if="overview.enabled && !centerSynced" to="/system/server-control?view=events">{{T('FleetAwaitingCentre')}} ›</router-link>
            <p v-else-if="healthy">{{T('NoIssues')}}</p>
            <router-link to="/system/server-control?view=events">{{T('EventFeed')}} ›</router-link>
        </div>
        <div class="service-panels">
          <section class="services">
            <h3 class="status-brand">{{T('CurrentStatus')}} <StarryLogo width="106"/></h3>
            <div><b>hbbs · {{capabilities.instance?.starry_version||'—'}}</b><StatusValue :value="status.ready" :text="status.ready==null?'—':T(status.ready?'Available':'NotAvailable')"/></div>
            <div><b>Agent · {{selectedInstance?.name}}</b><StatusValue :value="selectedInstance?.available" :text="T(selectedInstance?.available?'Available':'NotAvailable')"/></div>
            <div v-if="overview.enabled"><b>{{T('Nav32')}}</b><el-tag :type="centerSynced?'success':'info'">{{overview.enabled==null?'—':T(centerSynced?'FleetCentreConfirmed':'FleetAwaitingCentre')}}</el-tag></div>
            <div><router-link to="/system/platform?view=deploy#certificates">CA · mTLS · {{T('Renewal')}} →</router-link></div>
          </section>
          <SetupChecks v-if="activeTab==='status'" :key="selectedID" :capabilities="capabilities" :status="status" :report="relays" :stale="stale" :failures="failures" @retry="retry[$event]()" />
        </div>
        <section class="service-panels protocol">
          <section class="services">
            <h3>{{T('Runtime')}}</h3>
            <div><InfoLabel compact :label="T('State')" :help="T('RuntimeStateHelp')"/><StatusValue :value="status.config?.status || '—'"/></div>
            <div><InfoLabel compact :label="T('Generation')" :help="T('GenerationHelp')"/><b>{{status.config?.generation ?? '—'}}</b></div>
            <div><InfoLabel compact :label="T('Protocol')" :help="T('ProtocolHelp')"/><b>{{capabilities.protocol?.version || '—'}}</b></div>
            <el-alert v-if="status.config?.last_error" type="error" :title="status.config.last_error" :closable="false"/>
            <details>
              <summary>{{T('TechDetails')}}</summary>
              <dl><dt>{{T('Schema')}}</dt><dd>{{status.config?.schema_version ?? '—'}}</dd>
                <dt>{{T('SourceDigest')}}</dt><dd><code>{{status.config?.source_digest || '—'}}</code></dd>
                <dt>{{T('SchemaDigest')}}</dt><dd><code>{{capabilities.config?.schema_digest || '—'}}</code></dd>
              </dl>
            </details>
          </section>
          <section class="services">
            <h3>{{T('HbbsAuth')}}</h3>
            <template v-if="status.auth">
              <div><InfoLabel compact :label="T('EffectiveAuth')" :help="T('EffectiveAuthHelp')"/><StatusValue :value="status.auth.effective_mode || '—'"/></div>
              <div v-if="status.auth.configured_mode!==status.auth.effective_mode">
                <InfoLabel compact :label="T('ConfiguredAuth')" :help="T('ConfiguredAuthHelp')"/><StatusValue :value="status.auth.configured_mode || '—'"/>
              </div>
              <p>{{T(authOff?'HbbsAuthOff':'HbbsAuthScope')}}</p>
              <template v-if="!authOff || status.auth.key_count || status.auth.verifier_state!=='disabled'">
                <div><InfoLabel compact :label="T('Verifier')" :help="T('VerifierHelp')"/><StatusValue :value="status.auth.verifier_state || '—'"/></div>
                <div><InfoLabel compact :label="T('Keys')" :help="T('KeysHelp')"/><b>{{status.auth.key_count ?? '—'}}</b></div>
              </template>
              <div v-for="[name,value] in visibleCounters" :key="name">
                <InfoLabel compact :label="formatMetricName(name)" :help="metricHelp(name)"/><b>{{value}}</b>
              </div>
              <router-link :to="{query:{view:'config'}}">{{T('Nav36')}} →</router-link>
            </template>
            <p v-else>{{T(failures.status?'ReadFailed':'FleetChecking')}}</p>
          </section>
        </section>
        <details v-if="status.auth?.metrics && (!authOff || Object.values(status.auth.metrics).some(n=>n>0))" class="protocol-details">
          <summary>{{T('AuthenticationMetrics')}} · hbbs</summary>
          <p>{{T('AuthTotals')}}</p>
          <el-descriptions :column="metricColumns" border>
            <el-descriptions-item v-for="(value, name) in status.auth.metrics" :key="name">
              <template #label><InfoLabel :label="formatMetricName(name)" :help="metricHelp(name)"/></template>
              {{ value }}
            </el-descriptions-item>
          </el-descriptions>
        </details>
      </el-tab-pane>

      <el-tab-pane :label="T('Nav30')" name="fleet">
        <RelayFleet :panel="panel" :inventory="relays.relays" :key="selectedID" :instance="selectedID" :active="activeTab === 'fleet'" :now="now"
                    @busy="fleetBusy = $event" @dirty="fleetDirty = $event" />
        <div v-if="panel==='geo'" class="static-prompt">
          <span>{{T('StaticRelay')}}</span>
          <router-link to="/system/server-control?view=config#static-routes">{{T('RouteBuilder')}} →</router-link>
        </div>
      </el-tab-pane>

      <el-tab-pane :label="T('RelaysAndSimulation')" name="relays">
        <div v-show="panel!=='preview'"><RelayMonitor :key="selectedID" :report="relays" :stale="stale" :now="now" v-model:paused="paused" @refresh="loadRelays" @detail="detail" />
        <el-card class="relay-quality-card" shadow="never" v-loading="(loading.relays && !relays.sampled_at) || loading.capabilities">
          <template #header>
            <div class="card-header">
              <span>{{ T('RelayQualityControl') }}</span>
              <el-tag :type="relayQualitySupported && relays.quality.enabled ? 'success' : 'info'">{{ T(!relayQualitySupported?'Unsupported':relays.quality.enabled?'OnState':'OffState') }}</el-tag>
            </div>
          </template>
          <el-alert
            v-if="!relayQualitySupported"
            :title="T('RelayQualityUnsupported')"
            :description="T('RelayQualityUnsupportedHelp')"
            type="info"
            :closable="false"
            show-icon
          />
          <el-alert
            v-for="alert in relayQualityAlerts"
            :key="alert.key"
            class="relay-quality-alert"
            :title="alert.title"
            :description="alert.description"
            :type="alert.type"
            :closable="false"
            show-icon
          />
          <p v-if="relayQualitySupported">{{T(relays.quality.enabled?'StaticQualityScope':'StaticQualityOff')}}</p>
          <template v-if="relayQualitySupported && relays.quality.enabled">
            <p v-if="!qualityActivity">{{T('NoProbeHistory')}}</p>
            <el-descriptions :column="metricColumns" border>
              <el-descriptions-item><template #label><InfoLabel :label="T('CurrentPolicy')" :help="T('CurrentPolicyHelp')"/></template>{{ qualityStrategy(relays.quality.strategy) }}</el-descriptions-item>
              <el-descriptions-item><template #label><InfoLabel :label="T('QualityProtocolVersion')" :help="T('QualityProtocolVersionHelp')"/></template>v{{ relays.quality.protocol_version }}</el-descriptions-item>
              <template v-if="qualityActivity">
              <el-descriptions-item><template #label><InfoLabel :label="T('PrimaryAcceptedRatio')" :help="T('PrimaryAcceptedRatioHelp')"/></template>{{ primaryAcceptedRatio }}</el-descriptions-item>
              <el-descriptions-item><template #label><InfoLabel :label="T('ExpansionTriggeredRatio')" :help="T('ExpansionTriggeredRatioHelp')"/></template>{{ expansionTriggeredRatio }}</el-descriptions-item>
              <el-descriptions-item><template #label><InfoLabel :label="T('P2PCancelled')" :help="T('P2PCancelledHelp')"/></template>{{ relays.quality.p2p_cancellations }}</el-descriptions-item>
              <el-descriptions-item><template #label><InfoLabel :label="T('EstimatedProbeAttemptsSaved')" :help="T('EstimatedProbeAttemptsSavedHelp')"/></template>{{ relays.quality.estimated_probe_attempts_saved }}</el-descriptions-item>
              <el-descriptions-item><template #label><InfoLabel :label="T('StageTimeouts')" :help="T('StageTimeoutsHelp')"/></template>{{ relays.quality.stage_timeouts }}</el-descriptions-item>
              <el-descriptions-item><template #label><InfoLabel :label="T('InvalidReports')" :help="T('InvalidReportsHelp')"/></template>{{ relays.quality.reports_invalid }}</el-descriptions-item>
              <el-descriptions-item><template #label><InfoLabel :label="T('LateReports')" :help="T('LateReportsHelp')"/></template>{{ relays.quality.reports_late }}</el-descriptions-item>
              </template>
            </el-descriptions>
            <div v-if="fallbackReasonRows.length" class="fallback-reasons section">
              <h4>{{ T('FallbackReasons') }}</h4>
              <el-tag v-for="reason in fallbackReasonRows" :key="reason.name" type="info" effect="plain">{{ reason.label }} · {{ reason.value }}</el-tag>
            </div>
          </template>
        </el-card>

        </div><el-card v-if="panel==='preview'" class="section" shadow="never" v-loading="loading.simulation">
          <template #header>{{ T('AllocationSimulation') }}</template>
          <p>{{ T('TwoEndRule') }} {{T('NonBindingSimulationHelp')}}</p>
          <el-form class="route-test" :model="simulationInput" label-position="top" @submit.prevent="simulate">
            <el-form-item :label="T('ControlSide')"><el-input v-model.trim="simulationInput.clientA" placeholder="203.0.113.10" clearable /></el-form-item>
            <el-button class="swap" :title="T('SwapSides')" :aria-label="T('SwapSides')" @click="swapSides">⇄</el-button>
            <el-form-item :label="T('RemoteSide')"><el-input v-model.trim="simulationInput.clientB" placeholder="2001:db8::20" clearable /></el-form-item>
            <el-form-item :label="T('FleetTransport')">
              <el-select v-model="simulationInput.transport">
                <el-option :label="T('ClientDesktop')" value="native" />
                <el-option :label="T('FleetWSSRelay')" value="wss" />
                <el-option :label="T('MixedConnection')" value="mixed" />
              </el-select>
            </el-form-item>
            <el-button type="primary" native-type="submit" :disabled="!simulationInput.clientA || !simulationInput.clientB" :loading="loading.simulation">{{T('Simulate')}}</el-button>
          </el-form>
          <template v-if="simulationResult">
            <el-descriptions :column="wideColumns" border>
              <el-descriptions-item :label="T('GEORule')">{{ simulationResult.matched_rule?.name || T('OfficialFallback') }}</el-descriptions-item>
              <el-descriptions-item :label="T('Selection')"><span :title="simulationResult.selection?.kind">{{routeResult(simulationResult.selection?.kind)}}</span></el-descriptions-item>
              <el-descriptions-item :label="T('GEOPrimary')">{{ simulationResult.selection?.relay_id || '-' }}</el-descriptions-item>
            </el-descriptions>
            <el-alert class="section" :title="T('PossibleAdaptiveFlow')" :description="adaptiveFlowDescription" type="info" :closable="false" show-icon />
            <el-table :data="simulationResult.candidates || []" border class="relay-table section">
              <el-table-column prop="relay_id" :label="T('Candidate')" min-width="220" />
              <el-table-column :label="T('CandidateOrder')" width="140"><template #default="{ row, $index }">{{ candidateOrder(row, $index) }}</template></el-table-column>
              <el-table-column :label="T('TransportEligibility')" width="180"><template #default="{ row }"><StatusValue :value="row.eligible"/></template></el-table-column>
              <el-table-column :label="T('AdaptiveRole')" min-width="190"><template #default="{ row }">{{ adaptiveCandidateRole(row) }}</template></el-table-column>
              <el-table-column prop="exclusion_reason" :label="T('ExclusionReason')" min-width="200">
                <template #default="{row}"><span :title="row.exclusion_reason">{{routeResult(row.exclusion_reason)}}</span></template>
              </el-table-column>
            </el-table>
          </template>
        </el-card>
      </el-tab-pane>

      <el-tab-pane :label="T('Configuration')" name="config">
        <el-alert v-if="configDocument.drift" :title="T('ConfigDriftDetected')" type="error" :closable="false" />
        <section class="purpose">
          <div>
            <el-tag :type="canWrite?'success':'info'">{{T(canWrite?'WriteControlEnabled':'ReadOnlyMode')}}</el-tag>
            <OperatorGuide topic="write"/>
          </div>
          <p>{{T('CenterPurpose')}}</p>
          <router-link :to="{query:{view:'fleet'}}">{{T('AddRelayHere')}} →</router-link>
          <p>{{T(canWrite?'CentreWriteSteps':'ControlModeReadOnlyDescription')}}</p>
          <details class="how-to" :open="!canWrite">
            <summary>{{T('CentreManual')}}</summary>
            <el-radio-group v-model="deploymentMode" size="small">
              <el-radio-button value="guided">{{T('GuidedMode')}}</el-radio-button>
              <el-radio-button value="docker">Docker Compose</el-radio-button>
              <el-radio-button value="binary">{{T('LinuxMode')}}</el-radio-button>
            </el-radio-group>
            <p v-if="deploymentMode==='guided'">{{T('GuidedHelp')}} <code>deployment/live/config/config.yaml</code></p>
            <p v-else-if="deploymentMode==='binary'">{{T('LinuxHelp')}} <code>systemctl cat hbbs</code></p>
            <div v-else class="combined-note"><p>{{T('CentreLocate')}} <code>$STARRYDESK_HOME/live/config/config.yaml</code> <span>(<code>./deployment/live/config/config.yaml</code>)</span></p><p>{{T('CentreCombined')}}</p></div>
            <ol>
              <li>{{T('CentreOther')}} <code>hbbs --starry-config</code> · <code>agent.yaml → config.path</code></li>
              <li>{{T('CentreEdit')}}</li>
              <li>{{T('CentreReload')}} <code v-if="deploymentMode==='docker'">docker compose restart hbbs</code>
              <code v-else-if="deploymentMode==='binary'">sudo systemctl restart hbbs</code>
              <code v-else>docker compose restart kessoku · sudo systemctl restart kessoku</code></li>
              <li>{{T('CentreVerify')}} <router-link :to="{query:{view:'status'}}">{{T('SetupTitle')}} →</router-link></li>
            </ol>
          </details>
        </section>
        <el-card shadow="never" v-loading="loading.config">
          <template #header>
            <div class="card-header">
              <span>{{ T('Configuration') }} <el-tag v-if="dirty" type="warning">{{ T('DraftDirty') }}</el-tag></span>
              <el-space wrap>
                <el-button v-if="dirty" @click="discard">{{ T('DiscardAndReload') }}</el-button>
                <el-button v-if="validationResult?.valid" @click="downloadDraft">{{T('DownloadDraft')}}</el-button>
                <el-button :loading="loading.validation" @click="validateCandidate">{{ T('Validate') }}</el-button>
                <el-button v-if="canWrite" type="primary" :disabled="!canPlan" :loading="loading.plan" @click="createPlan">{{ T('CreateReviewPlan') }}</el-button>
                <el-button v-if="canWrite" type="warning" :disabled="loading.operation || !configDocument.source_digest" @click="execute('reload')">{{ T('ReloadRuntime') }}</el-button>
              </el-space>
            </div>
          </template>
          <details class="protocol-details"><summary>{{T('Generation')}} · {{configDocument.generation??'—'}} · {{T('Details')}}</summary>
          <el-descriptions :column="wideColumns" border>
            <el-descriptions-item label="ETag" :span="2"><code>{{ configDocument.etag || '-' }}</code></el-descriptions-item>
            <el-descriptions-item :label="T('Generation')">{{ configDocument.generation ?? '-' }}</el-descriptions-item>
            <el-descriptions-item :label="T('SchemaDigest')" :span="3"><code>{{ schemaBundle.digest || '-' }}</code></el-descriptions-item>
          </el-descriptions>

          </details>
          <el-tabs v-model="editorMode" class="editor-tabs" @tab-change="changeEditorMode">
            <el-tab-pane :label="T('SchemaForm')" name="basic">
              <template v-if="activeTab==='config' && editorMode==='basic' && !loading.config && !formParseError && configDocument.document">
                <CentreBasics :key="selectedID" :model="formModel" :busy="loading.operation||loading.config" @update="updateFormModel"/>
                <RouteBuilder :key="selectedID" :model="formModel" :busy="loading.operation||loading.config" @update="updateFormModel"/>
              </template>
            </el-tab-pane>
            <el-tab-pane :label="T('Advanced')" name="form">
              <el-alert v-if="formParseError" :title="formParseError" type="error" :closable="false" />
              <el-form v-if="schemaBundle.schema && !formParseError" label-position="top">
                <SchemaField
                  :schema="schemaBundle.schema"
                  :root-schema="schemaBundle.schema"
                  :model-value="formModel"
                  :ui-schema="schemaBundle.ui_schema"
                  :help-overrides="relayQualityHelp"
                  @update:model-value="updateFormModel"
                />
              </el-form>
            </el-tab-pane>
            <el-tab-pane :label="T('YAMLEditor')" name="yaml">
              <el-input :disabled="loading.config || loading.operation" v-model="candidateDocument" type="textarea" :rows="24" spellcheck="false" />
            </el-tab-pane>
          </el-tabs>
        </el-card>

        <el-card v-if="validationResult" class="section" shadow="never">
          <template #header>
            {{ T('Validation') }}
            <StatusValue :value="validationResult.valid" :text="validationResult.valid ? T('Valid') : T('Invalid')"/>
          </template>
          <el-table :data="validationResult.diagnostics || []" border class="relay-table section">
            <el-table-column prop="severity" :label="T('Severity')" width="100" />
            <el-table-column prop="code" :label="T('Code')" min-width="180" />
            <el-table-column prop="pointer" :label="T('Pointer')" min-width="180" />
            <el-table-column prop="message" :label="T('Message')" min-width="260" />
          </el-table>
        </el-card>

        <el-card v-if="plan" class="section plan" shadow="never">
          <template #header>
            <div class="card-header">
              <span>{{ T('ExplicitApplyPlan') }}</span>
              <el-tag :type="riskTagType">{{ T('Risk') }}: {{ plan.impact?.risk || T('Unknown') }}</el-tag>
            </div>
          </template>
          <el-descriptions :column="detailColumns" border>
            <el-descriptions-item :label="T('PlanID')"><code>{{ plan.plan_id }}</code></el-descriptions-item>
            <el-descriptions-item :label="T('Expires')">{{ formatTime(plan.expires_at) }}</el-descriptions-item>
            <el-descriptions-item :label="T('BaseGeneration')">{{ plan.base_generation }}</el-descriptions-item>
            <el-descriptions-item :label="T('RestartRequired')">{{ plan.impact?.restart_required }}</el-descriptions-item>
            <el-descriptions-item :label="T('CandidateDigest')" :span="2"><code>{{ plan.candidate_digest }}</code></el-descriptions-item>
          </el-descriptions>
          <el-table :data="plan.changes || []" border class="relay-table section">
            <el-table-column prop="pointer" :label="T('Pointer')" min-width="240" />
            <el-table-column prop="kind" :label="T('Change')" width="120" />
            <el-table-column :label="T('Details')" min-width="280"><template #default="{ row }"><code>{{ compactJSON(row) }}</code></template></el-table-column>
          </el-table>
          <el-input v-model="applyComment" maxlength="256" show-word-limit :placeholder="T('OperatorContextPlaceholder')" />
          <el-button class="apply-button" type="danger" :disabled="!canWrite" :loading="loading.operation" @click="execute('apply')">
            {{ T('ApplyExactPlan') }}
          </el-button>
        </el-card>

        <el-card v-if="operation" class="section" shadow="never">
          <template #header>{{ T('Operation') }} {{ operation.id }}</template>
          <el-descriptions :column="detailColumns" border>
            <el-descriptions-item :label="T('Kind')">{{ operation.kind }}</el-descriptions-item>
            <el-descriptions-item :label="T('State')"><StatusValue :value="operation.state"/></el-descriptions-item>
            <el-descriptions-item :label="T('Generation')">{{ operation.activation_ack?.generation ?? '-' }}</el-descriptions-item>
            <el-descriptions-item :label="T('Error')">{{ operation.error?.detail || '-' }}</el-descriptions-item>
          </el-descriptions>
        </el-card>

        <el-card class="section" shadow="never" v-loading="loading.history">
          <template #header>{{ T('RevisionHistory') }}</template>
          <el-table :data="history" border class="relay-table section">
            <el-table-column prop="generation" :label="T('Generation')" width="110" />
            <el-table-column prop="created_at" :label="T('Created')" min-width="180"><template #default="{ row }">{{ formatTime(row.created_at) }}</template></el-table-column>
            <el-table-column prop="actor" :label="T('Actor')" min-width="130" />
            <el-table-column prop="comment" :label="T('Comment')" min-width="220" />
            <el-table-column :label="T('Result')" width="130"><template #default="{ row }"><StatusValue :value="row.result"/></template></el-table-column>
            <el-table-column v-if="canWrite" :label="T('Action')" width="120">
              <template #default="{ row }"><el-button type="warning" plain :disabled="loading.operation" @click="execute('rollback', row)">{{ T('Rollback') }}</el-button></template>
            </el-table-column>
          </el-table>
        </el-card>
        <details class="protocol-details"><summary>{{T('FindOperation')}}</summary>
        <el-input v-model="operationID" :disabled="loading.operation" :placeholder="T('FindOperation')" class="section">
          <template #append><el-button :disabled="!operationID || loading.operation" @click="resume">{{ T('FindOperation') }}</el-button></template>
        </el-input>
        </details>
      </el-tab-pane>

      <el-tab-pane :label="T('Audit')" name="audit">
        <el-card shadow="never" v-loading="loading.audit">
          <template #header><div class="card-header"><span>{{ T('ControlPlaneAudit') }}</span><div class="audit-filter"><el-select v-model="audit.source" :aria-label="T('SampleSource')" style="width:160px" @change="audit.page=1;loadAudit()"><el-option :label="T('EverySource')" value=""/><el-option v-for="item in ['Kessoku','Starry','Relay']" :key="item" :value="item.toLowerCase()" :label="item"/></el-select><DateRangeFilter v-model="audit.date_range"/><el-button @click="audit.page=1;loadAudit()">{{ T('Filter') }}</el-button></div></div></template>
          <p>{{T('AuditScope')}} <router-link :to="{query:{view:'logs'}}">{{T('DiagnosticLogs')}} →</router-link></p>
          <OperationRecords :entries="audit.list || []"/>
          <el-pagination hide-on-single-page :pager-count="5"
            v-model:current-page="audit.page"
            v-model:page-size="audit.page_size"
            :total="audit.total || 0"
            :page-sizes="[25, 50, 100]"
            :layout="detailColumns===1?'prev, pager, next':'prev, pager, next, sizes, total'"
            @current-change="loadAudit"
            @size-change="loadAudit"
          />
        </el-card>
      </el-tab-pane>

      <el-tab-pane :label="T('Logs')" name="logs">
        <el-card shadow="never" v-loading="loading.logs">
          <template #header><div class="card-header"><span>{{ T('DiagnosticLogs') }}</span><div class="log-actions"><el-button @click="loadLogSources">{{ T('Refresh') }}</el-button><el-button :disabled="!logResult.entries.length" @click="exportLogs">{{ T('Export') }}</el-button></div></div></template>
          <el-alert v-if="!logSources.length" class="log-deployment-alert" :title="T('LogSourcesNotConfigured')" :description="T('LogSourcesNotConfiguredDescription')" type="warning" :closable="false" show-icon/>
          <el-alert v-else-if="unavailableLogSources.length" class="log-deployment-alert" :title="T('LogSourcesUnavailable')" :description="T('LogSourcesUnavailableDescription', { sources: unavailableLogSources.map(source => source.label).join(', ') })" type="warning" :closable="false" show-icon/>
          <p v-if="!logSources.some(s=>s.component==='starry') || !logSources.some(s=>s.component==='relay')">{{T('OtherLogs')}}</p>
          <p v-if="activeLogSource?.id.startsWith('relay:')">{{T('LastSnapshot')}} · {{logResult.source?.sampled_at ? new Date(logResult.source.sampled_at).toLocaleString() : '—'}}　<el-button link type="primary" :loading="fetchingSnapshot" @click="requestSnapshot">{{T('FleetRequestFreshLogs')}}</el-button></p>
          <div class="log-toolbar">
            <el-select v-model="selectedLogSource" :placeholder="T('SelectLogSource')" @change="loadLogs">
              <el-option v-for="source in logSources" :key="source.id" :value="source.id" :label="`${source.label} · ${source.component}`"><template #default><span>{{ source.label }}</span><StatusValue :value="source.available" class="log-source-state"/></template></el-option>
            </el-select>
            <el-select v-model="logLimit" style="width: 130px" @change="loadLogs"><el-option :label="'200 ' + T('Lines')" :value="200"/><el-option :label="'400 ' + T('Lines')" :value="400"/><el-option :label="'1000 ' + T('Lines')" :value="1000"/><el-option :label="'2000 ' + T('Lines')" :value="2000"/></el-select>
            <el-input v-model="logFilter" clearable :placeholder="T('FilterLogs')"/>
            <template v-if="activeLogSource?.level_mutable">
              <el-select v-model="logLevel" :disabled="selectedInstance?.read_only" style="width: 130px" @change="changeLogLevel"><el-option v-for="level in logLevels" :key="level" :label="level.toUpperCase()" :value="level"/></el-select>
            </template>
            <el-tooltip v-else :content="T('StarryRuntimeLevelUnavailable')"><el-tag type="info" effect="plain">{{ T('DeploymentManagedLevel') }}</el-tag></el-tooltip>
          </div>
          <el-alert v-if="logResult.truncated" :title="T('LogsTruncated')" type="info" :closable="false" show-icon/>
          <div class="severity">
            <el-button v-for="level in ['',...presentLevels]" :key="level" :aria-pressed="severity===level" :type="severity===level?'primary':''" plain @click="severity=level">
              {{level?level.toUpperCase():T('FleetAllStates')}} · {{level?logResult.entries.filter(r=>r.level===level).length:logResult.entries.length}}
            </el-button>
          </div>
          <div class="log-viewer" role="log" aria-live="polite">
            <div v-for="entry in filteredLogEntries" :key="entry.sequence" class="log-line"><span>{{ String(entry.sequence).padStart(4, '0') }}</span><b :class="`log-level--${entry.level}`">{{ entry.level }}</b><code>{{ entry.text }}</code></div>
            <el-empty v-if="!filteredLogEntries.length" :description="T('NoLogsAvailable')"/>
          </div>
        </el-card>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup>
import {useRoute} from 'vue-router'

const route=useRoute()

const panel=computed(()=>route.query.view || 'status')
import { onBeforeRouteLeave,onBeforeRouteUpdate } from 'vue-router'
import {getFleet,actOnNode} from '@/api/fleet'
import {volume,periodTotal} from './fleet'
import OperationRecords from './OperationRecords.vue'
import {Refresh,Connection,DataLine,Monitor,ChromeFilled} from '@element-plus/icons-vue'
const healthIcons=[Monitor,Connection,DataLine,ChromeFilled]
import RelayFleet from './RelayFleet.vue'
import RelayMonitor from './RelayMonitor.vue'
import RouteBuilder from './RouteBuilder.vue'
import SetupChecks from "./SetupChecks.vue"
import { computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import OperatorGuide from '@/components/common/OperatorGuide.vue'
import CentreBasics from './CentreBasics.vue'
import SchemaField from '@/components/schema/SchemaField.vue'
import InfoLabel from '@/components/common/InfoLabel.vue'
import StatusValue from '@/components/common/StatusValue.vue'
import StarryLogo from '@/components/brand/StarryLogo.vue'
import DateRangeFilter from '@/components/common/DateRangeFilter.vue'
import { useAppStore } from '@/store/app'
import { T } from '@/utils/i18n'
import { downBlob } from '@/utils/file'
import { withDateRange } from '@/utils/dateRange'
import { parseSchemaFormDocument, serializeSchemaFormDocument } from '@/utils/schema_form'
import {
  applyConfig,
  getCapabilities,
  getConfig,
  getConfigHistory,
  getConfigSchema,
  getOperation,
  getRelays,
  getLogSources,
  getLogs,
  getStatus,
  listAuditEvents,
  listInstances,
  newIdempotencyKey,
  planConfig,
  reloadRuntime,
  rollbackConfig,
  simulateAllocation,
  setLogLevel,
  validateConfig,
} from '@/api/server_control'

const instances = ref([])
const appStore = useAppStore()
const selectedID = ref('')
const capabilities = ref({})
const status = ref({})
const statusAt=ref('')
const summaryAt=ref(0)
const pendingChecks=computed(()=>!Object.keys(failures).length && (status.value.ready==null || overview.value.enabled==null || !relays.value.sampled_at))
const healthy=computed(()=>!pendingChecks.value && status.value.ready && selectedInstance.value?.available && !Object.keys(failures).length && !serviceIssues.value.length && centerSynced.value && !stale.value &&
 relays.value.relays?.some(r=>r.native?.state==='online') &&
 (!relays.value.relays.some(r=>r.websocket?.configured) || relays.value.relays.some(r=>r.websocket?.configured && r.websocket.state==='healthy'&&!r.websocket.stale)))
const relays = ref({})
const overview=ref({})
const participating=computed(()=>(overview.value.nodes||[]).filter(n=>n.state!=='deleted'))
const serviceIssues=computed(()=>participating.value.filter(n=>n.state!=='active'||!n.online))
const centerSynced=computed(()=>overview.value.enabled===false || (overview.value.enabled&&!overview.value.sync_error&&overview.value.synced_revision===overview.value.revision&&summaryAt.value-Date.parse(overview.value.last_sync)<60000))
const health=computed(()=>{
 const list=participating.value
 const live=failures.fleetSummary?[]:list.filter(n=>n.state==='active'&&n.online&&Number.isFinite(n.sample?.sessions))
 const periods=Object.values(overview.value.usage||{})
 const used=failures.fleetSummary?[]:periods.map(periodTotal).filter(v=>v!=null)
 const paths=relays.value.relays||[]
 const webPaths=paths.filter(r=>r.websocket?.configured)
 const web=webPaths.filter(r=>r.websocket.state==='healthy'&&!r.websocket.stale)
 const approximate=used.length!==periods.length||periods.some(v=>v.estimated||v.gaps)
 return [
  {key:'RelayCount',route:'fleet',value:overview.value.enabled?new Set([...paths.map(r=>r.id.toLowerCase()),...list.map(r=>r.address.toLowerCase())]).size:paths.length||'—',hint:overview.value.enabled ? T('ManagedLive')+' · '+live.length+' / '+list.length : T('StaticRelay')},
  {key:'FleetSessions27',route:'fleet',value:live.length?live.reduce((a,b)=>a+b.sample.sessions,0):'—',hint:T('PairInventory')},
  {key:'RecentVolume',route:'fleet',value:used.length?(approximate?'≈ ':'')+volume(used.reduce((a,b)=>a+b,0)):'—',hint:T('TrafficScope')+(approximate?' · '+T('FleetEstimatesOrGaps'):'')},
  {key:'WebEntry',route:'relays',value:!stale.value&&webPaths.length?web.length+' / '+webPaths.length:'—',hint:T('WebProbeSummary')},
 ]
})
async function loadSummary(){
 await withLoading('fleetSummary',async current=>{
   const r=await getFleet(selectedID.value,'30d')
   if(current()) {
     overview.value=r.data||{}
     summaryAt.value=Date.now()
   }
 })
}
const simulationResult = ref(null)
const configDocument = ref({})
const schemaBundle = ref({})
const candidateDocument = ref('')
const formModel = ref({})
const formParseError = ref('')
const validationResult = ref(null)
const plan = ref(null)
const operation = ref(null)
const history = ref([])
const applyComment = ref('')
const editorMode = ref('basic')
const deploymentMode = ref('guided')
const activeTab = computed(()=>({geo:'fleet',events:'fleet',rollout:'fleet',preview:'relays',fleet:'fleet',relays:'relays',audit:'audit',logs:'logs',config:'config'})[panel.value] || 'status')
const simulationInput = reactive({ clientA: '', clientB: '', transport: 'native' })
watch([simulationInput, () => relays.value.config_generation], () => { simulationResult.value = null })
const audit = reactive({ source:'', list: [], page: 1, page_size: 50, total: 0, date_range: [] })
const logSources = ref([])
const selectedLogSource = ref('')
const logLimit = ref(400)
const logFilter = ref('')
const logLevel = ref('info')
const logLevels = ['error', 'warn', 'info', 'debug', 'trace']
const logResult = reactive({ source: {}, entries: [], truncated: false })
const loading = reactive({
  instances: false,
  capabilities: false,
  status: false,
  relays: false,
  simulation: false,
  config: false,
  validation: false,
  plan: false,
  operation: false,
  history: false,
  audit: false,
  logs: false,
})

const selectedInstance = computed(() => instances.value.find(item => item.id === selectedID.value))
const canWrite = computed(() => Boolean(
  selectedInstance.value?.enabled &&
  selectedInstance.value?.available &&
  !selectedInstance.value?.read_only &&
  capabilities.value.capabilities?.config_transaction,
))
const canPlan = computed(() => Boolean(canWrite.value && configDocument.value.etag && !loading.operation))
const riskTagType = computed(() => ({ critical: 'danger', high: 'danger', medium: 'warning', low: 'success' }[plan.value?.impact?.risk] || 'info'))
const detailColumns = computed(() => appStore.setting.viewportWidth < 720 ? 1 : 2)
const metricColumns = computed(() => appStore.setting.viewportWidth < 720 ? 1 : appStore.setting.viewportWidth < 1100 ? 2 : 4)
const wideColumns = computed(() => appStore.setting.viewportWidth < 720 ? 1 : 3)
const relayQualitySupported = computed(() => Number(capabilities.value.capabilities?.relay_quality || 0) >= 1 && Boolean(relays.value.quality))
const relayByID = computed(() => new Map((relays.value.relays || []).map(relay => [relay.id, relay])))
const relayQualityAlerts = computed(() => {
  if (!relayQualitySupported.value || !relays.value.quality?.enabled) return []
  const inventory = relays.value.relays || []
  const staleCount = inventory.filter(relay => !relays.value.managed?.[relay.id] && relay.websocket?.stale === true).length
  const candidateCount = inventory.filter(relay => relay.quality_candidate === true).length
  const alerts = []
  if (staleCount > 0) {
    alerts.push({
      key: 'stale-telemetry', type: 'warning', title: T('RelayTelemetryStaleAlert', { count: staleCount }),
      description: T('RelayTelemetryStaleAlertHelp'),
    })
  }
  if (candidateCount === 0) {
    alerts.push({
      key: 'no-quality-candidate', type: 'error', title: T('NoQualityCandidateAlert'),
      description: T('NoQualityCandidateAlertHelp'),
    })
  }
  return alerts
})
const qualityActivity = computed(()=>['offers_created','offers_skipped','primary_accepted','expansions_triggered','reports_accepted','p2p_cancellations','estimated_probe_attempts_saved','stage_timeouts','reports_invalid','reports_late'].some(key=>relays.value.quality?.[key]>0))
const adaptiveOutcomeTotal = computed(() => Number(relays.value.quality?.primary_accepted || 0) + Number(relays.value.quality?.expansions_triggered || 0))
const primaryAcceptedRatio = computed(() => formatAdaptiveRatio(relays.value.quality?.primary_accepted))
const expansionTriggeredRatio = computed(() => formatAdaptiveRatio(relays.value.quality?.expansions_triggered))
const fallbackReasonRows = computed(() => {
  const reasons = relays.value.quality?.fallback_reasons || {}
  const labels = {
    legacy_fallback: 'LegacyFallback', probe_failure: 'ProbeFailure', manual_override: 'ManualOverride',
    invalid_report: 'InvalidReport', report_late: 'ReportLate',
  }
  return Object.entries(labels).map(([name, key]) => ({ name, label: T(key), value: reasons[name] })).filter(item=>item.value>0)
})
const relayQualityHelp = computed(() => ({
  '/connection_auth/mode': T('SchemaAuthHint'),
  '/connection_auth/jwks/file': T('SchemaFileHint'),
  '/relay_quality/legacy_fallback_relays': T('SchemaFallbackHint'),
  '/relay_quality/weights': T('SchemaWeightHint'),
  '/fast_mode/relay/fast_compat_enabled': T('SchemaFastHint'),
  '/relay_quality/strategy': T('RelayQualityStrategyHelp'),
  '/relay_quality/primary_probe_samples': T('RelayQualityPrimarySamplesHelp'),
  '/relay_quality/primary_accept_score': T('RelayQualityAcceptScoreHelp'),
  '/relay_quality/primary_max_loss_basis_points': T('RelayQualityLossGateHelp'),
  '/relay_quality/p2p_probe_grace_ms': T('RelayQualityP2PGraceHelp'),
}))
function routeResult(value) {
  const labels = {
    geo_rule:'GEORule', no_eligible_relay:'FleetNoEligibleNodes', single_candidate:'RouteOnly', rotation_prediction:'RouteRotation',
    native_unavailable:'PathDesktopDown', wss_not_configured:'PathWebMissing', wss_unhealthy:'PathWebDown',
    transport_or_health_ineligible:'RouteMismatch', admission_closed:'FleetClosed', draining:'FleetDraining',
    fleet_probe_missing:'FleetNotProvided', fleet_probe_stale:'FleetStale', fleet_lease_expired:'RouteLeaseExpired',
    fleet_checking:'FleetVerifying', fleet_unavailable:'NotAvailable',
  }
  return Object.hasOwn(labels,value) ? T(labels[value]) : value || '—'
}
const adaptiveFlowDescription = computed(() => {
  if (!simulationResult.value) return T('RunSimulationForAdaptiveFlow')
  if (!relayQualitySupported.value) return T('RelayQualityUnsupportedHelp')
  if (!relays.value.quality?.enabled) return T('RelayQualityDisabledFlow')
  const eligible = (simulationResult.value.candidates || []).filter(candidate => candidate.eligible && relayByID.value.get(candidate.relay_id)?.quality_candidate === true)
  const primary = simulationResult.value.selection?.relay_id || T('None')
  const expansion = eligible.filter(candidate => candidate.relay_id !== primary).map(candidate => candidate.relay_id).join(', ') || T('None')
  if (relays.value.quality.strategy === 'eager') {
    return T('EagerSimulationFlow', { candidates: eligible.map(candidate => candidate.relay_id).join(', ') || T('None') })
  }
  return T('AdaptiveSimulationFlow', { primary, expansion })
})
const activeLogSource = computed(() => logSources.value.find(item => item.id === selectedLogSource.value))
const unavailableLogSources = computed(() => logSources.value.filter(item => !item.available&&!item.id.startsWith('relay:')))
const severity=ref('')
const presentLevels=computed(()=>[...new Set(logResult.entries.map(r=>r.level).filter(Boolean))])
watch(presentLevels,items=>{if(!items.includes(severity.value))severity.value=''})
const filteredLogEntries = computed(() => {
  const needle = logFilter.value.trim().toLowerCase()
  return logResult.entries.filter(e=>(!severity.value||severity.value===e.level)&&(!needle||e.text.toLowerCase().includes(needle)||(e.level||'').toLowerCase().includes(needle)))
})

const fleetDirty = ref(false)
const fleetBusy = ref(false)
const dirty = computed(() => candidateDocument.value !== (configDocument.value.document || ''))
const panelLabels = {fleetSummary:'FleetRelays',instances:'Instance',capabilities:'FleetAgentIdentityAndCapabilities',status:'Status',relays:'RelayInventory',config:'Configuration',schema:'Schema',history:'RevisionHistory',audit:'ControlPlaneAudit',logs:'LogSourcesUnavailable'}
const failures = reactive({})
const tickets = new Map()
let epoch = 0
let disposed = false
const isCurrent = (id, token) => !disposed && id === selectedID.value && token === epoch
const paused = ref(false)
const focusRelay = ref('')
const now = ref(Date.now())
// Setup checks show the snapshot taken on entry or on explicit refresh.
// next_read_at is the earliest cache retry time, not a validity deadline.
const inventoryAt = ref(0)
const stale = computed(() => Boolean(failures.relays) || !relays.value.sampled_at ||
  (activeTab.value==='relays' && now.value-inventoryAt.value>45000))
const authOff = computed(()=>status.value.auth?.effective_mode==='off')
const visibleCounters = computed(()=>Object.entries(status.value.auth?.metrics || {}).filter(([key,n])=>
  n>0 && ['introspection_failures','denied','audit_would_deny'].includes(key) ||
  !authOff.value && ['attempts','allowed','denied'].includes(key)))
let timer
let active = true
function schedule () {
  clearTimeout(timer)
  if (!active || disposed || !selectedID.value || document.hidden) return
  if(paused.value||activeTab.value!=='relays')return
  const delay = failures.relays ? 20000 : Math.max(1000, inventoryAt.value+10000-Date.now())
  timer = setTimeout(loadRelays, Math.min(delay, 60000))
}
watch([activeTab, paused, selectedID], schedule)
function unload (event) {
  if (dirty.value || fleetDirty.value || loading.operation || fleetBusy.value) {
    event.preventDefault()
    event.returnValue = true
  }
}
const tick = () => { now.value = Date.now() }
let clock = setInterval(tick, 1000)
onDeactivated(() => {
  active = false
  clearInterval(clock)
  clearTimeout(timer)
})
onActivated(() => {
  if (active) return
  active = true
  tick()
  clock = setInterval(tick, 1000)
  schedule()
})
window.addEventListener('beforeunload', unload)
document.addEventListener('visibilitychange', schedule)
onBeforeUnmount(() => {
  disposed = true
  clearTimeout(timer)
  clearInterval(clock)
  window.removeEventListener('beforeunload', unload)
  document.removeEventListener('visibilitychange', schedule)
})
async function allowDiscard (leaving = false) {
  if (loading.operation || fleetBusy.value) return false
  if (!dirty.value && !(leaving && fleetDirty.value)) return true
  return Boolean(await ElMessageBox.confirm(T('DiscardDraft'), selectedID.value, {
    confirmButtonText: T('DiscardAndReload'), cancelButtonText: T('Cancel'), type: 'warning',
  }).catch(() => false))
}
onBeforeRouteLeave(() => allowDiscard(true))
onBeforeRouteUpdate(()=>!fleetBusy.value && !loading.operation)

async function withLoading (name, action) {
  const ticket = Symbol(name)
  const token = epoch
  tickets.set(name, ticket)
  const current = () => !disposed && token === epoch && tickets.get(name) === ticket
  loading[name] = true
  try {
    const value = await action(current)
    if (current()) delete failures[name]
    return value
  } catch (error) {
    if (current()) failures[name] = {message:error?.message || T('ReadFailed'), code:error?.code, id:error?.request_id}
  } finally {
    if (current()) loading[name] = false
  }
}

async function loadInstances () {
  await withLoading('instances', async current => {
    const response = await listInstances()
    if (!current()) return
    instances.value = response.data || []
    if (!selectedID.value) {
      const first = instances.value.find(item => item.enabled && item.available)
      if (first) await switchTo(first.id)
    } else if (selectedInstance.value?.available) {
      await loadPanel()
    } else {
      status.value = {}
      capabilities.value = {}
      failures.relays = {message:T('ControlUnavailable')}
    }
  })
}

async function switchTo (id) {
  if (id === selectedID.value || !(await allowDiscard(true))) return
  fleetDirty.value = false
  epoch++
  tickets.clear()
  for (const key of Object.keys(loading)) loading[key] = false
  for (const key of Object.keys(failures)) delete failures[key]
  overview.value={}
  statusAt.value=''
  selectedID.value = id
  editorMode.value = 'basic'
  configDocument.value = {}
  candidateDocument.value = ''
  schemaBundle.value = {}
  formModel.value = {}
  formParseError.value = ''
  history.value = []
  applyComment.value = ''
  selectedLogSource.value = ''
  logSources.value = []
  logFilter.value = ''
  Object.assign(logResult, { source: {}, entries: [], truncated: false })
  focusRelay.value = ''
  operationID.value = ''
  plan.value = null
  validationResult.value = null
  operation.value = null
  capabilities.value = {}
  status.value = {}
  relays.value = {}
  simulationResult.value = null
  simulationInput.clientA = ''
  simulationInput.clientB = ''
  await loadPanel()
}

// Switching tabs must not fetch logs, history or configuration in the
// background. Preserve drafts while reviewing a different panel.
watch(panel,(to,from)=>{
  if(!selectedID.value || disposed || !active || route.name!=='ServerControl')return
  if(['geo','events','rollout'].includes(to))return
  if(['preview','relays'].includes(to) && ['preview','relays'].includes(from))return
  void loadPanel()
})
async function loadPanel(){
  if(route.name!=='ServerControl'||disposed||!active)return
  const actions={
    status:[loadCapabilities,loadStatus,loadRelays,loadSummary],
    config:[loadCapabilities,loadStatus,loadSchema,loadHistory,...(dirty.value?[]:[loadConfig])],
    audit:[loadAudit], logs:[loadLogSources],
    relays:[loadCapabilities,loadRelays], fleet:panel.value==='fleet'?[loadRelays]:[],
  }[activeTab.value] || []
  await Promise.allSettled(actions.map(action=>action()))

}

const readPanel = (key, request, target) => withLoading(key, async current => {
  const data = (await request(selectedID.value)).data
  if (current()) {
    target.value = data
    if(key==='relays') inventoryAt.value=Date.now()
    if(key==='status') statusAt.value=new Date().toLocaleTimeString(appStore.setting.lang)
  }
})
const loadCapabilities = () => readPanel('capabilities', getCapabilities, capabilities)
const loadStatus = () => readPanel('status', getStatus, status)
const loadSchema = () => readPanel('schema', getConfigSchema, schemaBundle)
const loadHistory = () => readPanel('history', getConfigHistory, history)
async function loadRelays () {
  clearTimeout(timer)
  await readPanel('relays', id => getRelays(id, focusRelay.value), relays)
  schedule()
}
function detail (id) {
  relays.value.history = []
  focusRelay.value = id
  loadRelays()
}
async function loadConfig () {
  const draft = candidateDocument.value
  await withLoading('config', async current => {
    const data = (await getConfig(selectedID.value)).data
    if (!current() || candidateDocument.value !== draft) return
    configDocument.value = data
    candidateDocument.value = data.document || ''
    plan.value = null
    validationResult.value = null
    editorMode.value=parseCandidateForForm()?'basic':'yaml'
  })
}
async function discard () {
  if (await allowDiscard()) await loadConfig()
}
const retry = { fleetSummary:loadSummary, instances: loadInstances, relays: loadRelays, schema: loadSchema, config: discard, history: loadHistory, capabilities: loadCapabilities, status: loadStatus, logs: loadLogSources, audit: loadAudit }
const operationID = ref('')

async function loadAudit () {
  await withLoading('audit', async current => {
    const data = (await listAuditEvents(audit.page, audit.page_size, {...withDateRange({ date_range: audit.date_range }),source:audit.source,instance:selectedID.value})).data || {}
    if (!current()) return
    audit.list = data.list || []
    audit.total = data.total || 0
    audit.page = data.page || audit.page
    audit.page_size = data.page_size || audit.page_size
  })
}

const fetchingSnapshot=ref(false)
async function requestSnapshot(){
  const id=selectedID.value, key=selectedLogSource.value
  if(fetchingSnapshot.value||!key.startsWith('relay:'))return
  const mine=epoch
  const current=()=>mine===epoch&&key===selectedLogSource.value&&activeTab.value==='logs'
  const before=logResult.source?.sampled_at
  fetchingSnapshot.value=true
  try{
    const fleet=(await getFleet(id)).data
    if(!current())return
    await actOnNode(id,key.slice(6),fleet.revision,'logs')
    for(let i=0;i<8;i++){
      await new Promise(resolve=>setTimeout(resolve,3000))
      if(!current())return
      await loadLogs()
      if(logResult.source?.sampled_at&&logResult.source.sampled_at!==before)return
    }
    if(current())ElMessage.info(T('FleetNoSnapshotRequestFreshLogsAndWait'))
  }finally{fetchingSnapshot.value=false}
}
async function loadLogSources () {
  await withLoading('logs', async current => {
    const sources = (await getLogSources(selectedID.value)).data || []
    if (!current()) return
    logSources.value = sources
    if (!logSources.value.some(item => item.id === selectedLogSource.value)) selectedLogSource.value = logSources.value[0]?.id || ''
    const source = activeLogSource.value
    if (source?.current_level) logLevel.value = source.current_level
  })
  if (selectedLogSource.value && !failures.logs) await loadLogs()
}

async function loadLogs () {
  if (!selectedID.value || !selectedLogSource.value) return
  await withLoading('logs', async current => {
    logResult.entries = []
    const data = (await getLogs(selectedID.value, selectedLogSource.value, logLimit.value)).data || {}
    if (!current()) return
    logResult.source = data.source || {}; logResult.entries = data.entries || []; logResult.truncated = Boolean(data.truncated)
    if (data.source?.current_level) logLevel.value = data.source.current_level
  })
}

async function changeLogLevel () {
  if (!activeLogSource.value?.level_mutable) return
  const token = epoch
  const source = selectedLogSource.value
  const data = (await setLogLevel(selectedID.value, selectedLogSource.value, logLevel.value)).data
  if (token !== epoch || source !== selectedLogSource.value) return
  if (data?.current_level) logLevel.value = data.current_level
  ElMessage.success(T('LogLevelUpdated'))
}

function exportLogs () {
  const text = filteredLogEntries.value.map(entry => entry.text).join('\n') + '\n'
  downBlob(new Blob([text], { type: 'text/plain;charset=utf-8' }), `${selectedLogSource.value}-${new Date().toISOString().replaceAll(':', '-')}.log`)
}

function parseCandidateForForm () {
  try {
    formModel.value = parseSchemaFormDocument(candidateDocument.value)
    formParseError.value = ''
    return true
  } catch (error) {
    const message = error.code === 'CONFIGURATION_ROOT_NOT_MAPPING' ? T('ConfigurationRootMapping') : error.message
    formParseError.value = T('CannotOpenSchemaForm', { message })
    return false
  }
}

function changeEditorMode (name) {
  if (name !== 'yaml' && !parseCandidateForForm()) editorMode.value = 'yaml'
}

function updateFormModel (value) {
  if(editorMode.value==='yaml'||formParseError.value)return
  formModel.value=value
  candidateDocument.value=serializeSchemaFormDocument(value)
  plan.value=null
  validationResult.value=null
}

watch(candidateDocument, () => {
  if (editorMode.value === 'yaml') {
    plan.value = null
    validationResult.value = null
  }
})

function downloadDraft () {
  if (validationResult.value?.valid && candidateDocument.value) {
    downBlob(new Blob([candidateDocument.value],{type:'application/yaml;charset=utf-8'}),'starry-config.draft.yaml')
  }
}
async function validateCandidate () {
  const text = candidateDocument.value
  return withLoading('validation', async current => {
    const data = (await validateConfig(selectedID.value, text)).data
    if (!current() || candidateDocument.value !== text) return false
    validationResult.value = data
    if (data.valid) ElMessage.success(T('ValidationPassed'))
    return data.valid
  })
}

async function createPlan () {
  const id = selectedID.value
  const token = epoch
  const text = candidateDocument.value
  const etag = configDocument.value.etag
  if (!canPlan.value || !etag || !await validateCandidate()) return
  const unchanged = () => isCurrent(id, token) && text === candidateDocument.value && etag === configDocument.value.etag
  if (!unchanged()) return
  await withLoading('plan', async current => {
    const data = (await planConfig(id, text, etag)).data
    if (current() && unchanged()) plan.value = data
  })
}

async function execute (kind, revision) {
  const id = selectedID.value
  const token = epoch
  const reviewed = plan.value
  const etag = configDocument.value.etag
  const digest = configDocument.value.source_digest
  const applying = kind === 'apply'
  const rolling = kind === 'rollback'
  if (!canWrite.value || loading.operation || !etag) return
  if (!applying && !await allowDiscard()) return
  if (applying && !reviewed) return
  const text = candidateDocument.value
  const comment = applyComment.value
  const message = applying
    ? T('ConfirmApplyPlan', { risk: reviewed.impact?.risk, id: reviewed.plan_id, count: (reviewed.changes || []).length }) + ' · ' + formatTime(reviewed.expires_at)
    : rolling ? T('ConfirmRollbackRevision', { id: revision.id, generation: revision.generation }) : T('ConfirmRuntimeReload', { digest })
  const confirmed = await ElMessageBox.confirm(message, id + ' · ' + T(applying ? 'ConfirmExactPlanApply' : rolling ? 'ConfirmGuardedRollback' : 'ConfirmAuditedRuntimeReload'), { type: 'warning', cancelButtonText: T('Cancel') }).catch(() => false)
  if (!confirmed || !isCurrent(id, token) || loading.operation || !canWrite.value || etag !== configDocument.value.etag || text !== candidateDocument.value) return
  if (applying && (reviewed !== plan.value || !(Date.parse(reviewed.expires_at) > Date.now()))) {
    ElMessage.error(T('PlanMissingOrExpired'))
    return
  }
  const key = newIdempotencyKey()
  await withLoading('operation', async current => {
    if (!applying && !rolling) {
      const ack = (await reloadRuntime(id, digest, key)).data
      if (current()) await verifyGeneration(ack, text, current)
      return
    }
    plan.value = null
    const response = applying
      ? await applyConfig(id, reviewed, etag, key, comment)
      : await rollbackConfig(id, revision.id, etag, key, T('RollbackToGeneration', { generation: revision.generation }))
    if (!current()) return
    operation.value = response.data
    operationID.value = response.data.id
    await pollOperation(id, response.data.id, current, text)
  })
}
async function verifyGeneration (ack, text, current) {
  await Promise.allSettled([loadStatus(), loadRelays(), loadHistory(), loadAudit()])
  if (!current()) return
  if (!ack || failures.status || status.value.config?.generation !== ack.generation || status.value.config?.effective_digest !== ack.effective_digest) {
    ElMessage.warning(T('CheckGeneration'))
    return
  }
  if (text === candidateDocument.value) await loadConfig()
  ElMessage.success(T('RuntimeGenerationAcknowledged', { generation: ack.generation }))
}
function resume () {
  const id = selectedID.value
  const op = operationID.value.trim()
  if (!op || loading.operation) return
  operation.value = null
  return withLoading('operation', current => pollOperation(id, op, current, null))
}
async function pollOperation (id, op, current, text) {
  for (let attempt = 0; attempt < 60 && current(); attempt++) {
    if (operation.value?.state === 'succeeded') return verifyGeneration(operation.value.activation_ack, text, current)
    if (operation.value?.state === 'failed') return ElMessage.error(operation.value.error?.detail || T('OperationFailed'))
    if (operation.value) await new Promise(resolve => setTimeout(resolve, 1000))
    if (!current()) return
    const result = await getOperation(id, op)
    if (current()) {
      operation.value = result.data
      if (operation.value.state === 'succeeded') return verifyGeneration(operation.value.activation_ack, text, current)
      if (operation.value.state === 'failed') return ElMessage.error(operation.value.error?.detail || T('OperationFailed'))
    }
  }
  if (current()) ElMessage.warning(T('OperationNonTerminal'))
}

function swapSides () {
  const {clientA,clientB}=simulationInput
  Object.assign(simulationInput,{clientA:clientB,clientB:clientA})
  simulationResult.value=null
}
async function simulate () {
  if (!simulationInput.clientA || !simulationInput.clientB) {
    ElMessage.warning(T('BothClientIPsRequired'))
    return
  }
  const { clientA, clientB, transport } = simulationInput
  const generation = relays.value.config_generation
  simulationResult.value = null
  await withLoading('simulation', async current => {
    const result = (await simulateAllocation(selectedID.value, {
      client_a: { ip: clientA },
      client_b: { ip: clientB },
      transport,
      explain: true,
      expected_config_generation: generation,
    })).data
    if (current() && clientA===simulationInput.clientA && clientB===simulationInput.clientB &&
        transport===simulationInput.transport && generation===relays.value.config_generation) simulationResult.value = result
  })
}

const compactJSON = value => JSON.stringify(value)
const formatTime = value => value ? new Date(value).toLocaleString() : '-'
const metricLabels = {
  attempts: 'AuthMetricAttempts', allowed: 'AuthMetricAllowed', denied: 'AuthMetricDenied',
  audit_would_deny: 'AuthMetricAuditWouldDeny', cache_hits: 'AuthMetricCacheHits',
  introspection_requests: 'AuthMetricIntrospectionRequests', introspection_failures: 'AuthMetricIntrospectionFailures',
}
function metricKey (name) {
  const key = String(name).toLowerCase().replaceAll('-', '_')
  return Object.hasOwn(metricLabels,key) ? metricLabels[key] : null
}
function formatMetricName (name) {
  const label = metricKey(name)
  return label ? T(label) : String(name).replaceAll('_',' ')
}
function qualityStrategy (strategy) {
  if (strategy === 'adaptive') return T('QualityAdaptive')
  if (strategy === 'eager') return T('QualityEager')
  return strategy || '—'
}
const formatAdaptiveRatio = value => {
  const numerator = Number(value || 0)
  const denominator = adaptiveOutcomeTotal.value
  return denominator > 0 ? `${((numerator / denominator) * 100).toFixed(1)}% (${numerator} / ${denominator})` : '-'
}
const candidateOrder = (candidate, index) => {
  if (candidate.priority != null) return candidate.priority
  return Number.isInteger(candidate.configured_order) ? candidate.configured_order + 1 : index + 1
}
const adaptiveCandidateRole = candidate => {
  if (!candidate.eligible) return T('Excluded')
  if (candidate.relay_id === simulationResult.value?.selection?.relay_id) return T('GEOPrimary')
  const relay = relayByID.value.get(candidate.relay_id)
  if (relay?.quality_candidate == null) return T('Unsupported')
  if (!relay.quality_candidate) return T('NotQualityCandidate')
  return relays.value.quality?.strategy === 'eager' ? T('EagerCandidate') : T('PossibleExpansionCandidate')
}
const metricHelp = name => {
  const key = metricKey(name)
  return key ? T(key + 'Help') : T('AuthenticationMetricHelp', { name: formatMetricName(name) })
}

onMounted(loadInstances)
</script>

<style scoped lang="scss">
.policy-alert { margin-bottom: 14px; border: 1px solid var(--primary-border); border-radius: 14px; background: color-mix(in srgb, var(--primary-soft) 72%, var(--surface-1)); }
.toolbar { margin-bottom: 16px; }
.toolbar :deep(.el-card__body) { padding: 14px 17px; }
.instance-toolbar { display: flex; min-width: 0; align-items: center; gap: 12px; }
.instance-toolbar__copy { display: flex; min-width: 150px; flex: 1; flex-direction: column; }
.instance-toolbar__copy small { color: var(--text-tertiary); font-size: 10px; }
.instance-toolbar__copy strong { margin-top: 2px; color: var(--text-primary); font-size: 13px; }
.control-tabs :deep(.el-tabs__header) { margin: 0 0 16px; padding: 5px 8px; border: 1px solid var(--border-subtle); border-radius: 14px; background: var(--surface-1); box-shadow: var(--shadow-sm); }
.control-tabs :deep(.el-tabs__nav-wrap::after) { display: none; }
.control-tabs :deep(.el-tabs__nav-scroll) { padding-left: 12px; }
.control-tabs :deep(.el-tabs__item) { height: 38px; padding: 0 16px; color: var(--text-secondary); font-size: 12px; font-weight: 700; }
.control-tabs :deep(.el-tabs__item.is-active) { color: var(--primary); }
.control-tabs :deep(.el-tabs__active-bar) { height: 3px; border-radius: 999px; background: var(--primary); }
.audit-filter { display: flex; flex-wrap:wrap; max-width:100%; flex-wrap:wrap; min-width: 0; align-items: center; gap: 8px; }
.status-card { height: 100%; }
.section { margin-top: 14px; }
.relay-quality-card { margin-bottom: 14px; }
.fallback-reasons h4 { margin: 0 0 9px; color: var(--text-secondary); font-size: 11px; }
.fallback-reasons .el-tag { margin: 0 7px 7px 0; }
/* Let the policy name set the minimum width of the value column. */
.relay-quality-card :deep(.el-descriptions__content) { word-break: normal; overflow-wrap: normal; }
@media (max-width:719px) {
  .relay-quality-card :deep(.el-descriptions__content) { width: 38%; padding-inline: 8px; }
  .relay-quality-card :deep(.el-descriptions__label) { padding-inline: 8px; }
}
.relay-quality-alert { margin-bottom: 12px; }
.card-header { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.card-header > span { color: var(--text-primary); font-size: 13px; font-weight: 740; }
.editor-tabs { margin-top: 16px; }
.control-mode-guide { margin: 12px 0; padding: 0 15px; border: 1px solid var(--border-subtle); border-radius: 14px; background: var(--surface-1); }
.control-mode-guide__title { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 12px; padding-right: 12px; font-size: 12px; font-weight: 720; }
.control-mode-guide__content { padding: 0 2px 15px; color: var(--text-secondary); font-size: 12px; line-height: 1.7; }.control-mode-guide__content ol { margin: 0 0 14px; padding-left: 22px; }.control-mode-guide__content li + li { margin-top: 6px; }
.apply-button { width: 100%; margin-top: 16px; }
code { overflow-wrap: anywhere; color: var(--text-secondary); font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 10px; white-space: normal; }
:deep(.el-descriptions__label) { color: var(--text-tertiary) !important; font-size: 10px; font-weight: 700; }
:deep(.el-descriptions__content) { color: var(--text-primary) !important; font-size: 11px; }
:deep(.el-textarea__inner) { padding: 14px; border-radius: 12px; background: #171b24; color: #dfe5f1; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 11px; line-height: 1.65; tab-size: 2; }
:deep(.el-pagination) { margin-top: 14px; }
.log-actions,.log-toolbar { display: flex; align-items: center; gap: 9px; }.log-toolbar { margin-bottom: 12px; flex-wrap: wrap; }.log-toolbar > .el-select:first-child { width: min(320px, 100%); }.log-toolbar > .el-input { min-width: 200px; flex: 1; }.log-source-state { float: right; margin-left: 18px; }
.log-deployment-alert { margin-bottom: 12px; }
.log-viewer { min-height: 320px; max-height: 620px; overflow: auto; padding: 12px 0; border: 1px solid #282e3a; border-radius: 14px; background: #11151c; color: #dce2ec; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
.log-line { display: grid; min-width: 0; gap: 10px; overflow-wrap:anywhere; padding: 3px 12px; grid-template-columns: 42px 48px minmax(0,1fr); font-size: 11px; line-height: 1.55; }.log-line:hover { background: rgba(255,255,255,.035); }.log-line > span { color: #667084; text-align: right; }.log-line > b { color: #8da0bd; font-size: 9px; text-transform: uppercase; }.log-line code { color: inherit; font-size: inherit; white-space: pre-wrap; }.log-level--error,.log-level--fatal,.log-level--panic { color: #ff7f8a !important; }.log-level--warn { color: #e9c95c !important; }.log-level--debug,.log-level--trace { color: #9d89e8 !important; }

@media (max-width: 767px) {
  .page-heading__starry { align-items: flex-start; flex-direction: column; gap: 12px; }
  .page-heading__starry-logo { width: min(248px, 72vw) !important; max-width: 72vw; padding: 0; border: 0; }
  .policy-alert :deep(.el-alert__description) { font-size: 10px; line-height: 1.55; }
  .instance-toolbar { align-items: stretch; flex-direction: column; }
  .instance-toolbar .el-select { width: 100% !important; }
  .control-tabs :deep(.el-tabs__header) { overflow: hidden; padding-inline: 5px; }
  .control-tabs :deep(.el-tabs__nav-wrap) { overflow-x: auto; scrollbar-width: none; }
  .control-tabs :deep(.el-tabs__nav-scroll) { overflow: visible; padding-left: 10px; }
  .control-tabs :deep(.el-tabs__nav) { float: none; width: max-content; }
  .control-tabs :deep(.el-tabs__item) { padding: 0 13px; }
  .control-tabs :deep(.el-row) { row-gap: 12px; }
  .control-tabs :deep(.el-card__header) { padding: 15px; }
  .control-tabs :deep(.el-card__body) { overflow-x: auto; padding: 13px; }
  .control-tabs :deep(.el-table) { min-width: 720px; }
  .card-header { align-items: stretch; flex-direction: column; }
  .card-header :deep(.el-space) { display: flex; width: 100%; flex-wrap: wrap; }
  .card-header :deep(.el-space__item) { flex: 1 1 calc(50% - 8px); }
  .card-header :deep(.el-button) { width: 100%; margin: 0; }
  .control-tabs :deep(.el-form--inline) { display: grid; grid-template-columns: 1fr; }
  .control-tabs :deep(.el-form--inline .el-form-item) { width: 100%; margin-right: 0; }
  .control-tabs :deep(.el-form--inline .el-input),.control-tabs :deep(.el-form--inline .el-select) { width: 100% !important; }
  :deep(.el-textarea__inner) { min-height: 430px !important; }
  .log-toolbar > * { width: 100% !important; }.log-actions { width: 100%; }.log-actions .el-button { flex: 1; margin: 0; }
}

.health-grid,.service-panels{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px;margin-bottom:16px}
.health-grid a,.services,.protocol-details{box-sizing:border-box;padding:19px;background:var(--surface-1);border:1px solid var(--border-subtle);border-radius:15px;color:inherit;overflow-wrap:anywhere;text-decoration:none}
.health-grid a{display:grid;grid-template-columns:1fr auto;gap:10px;align-items:center;font-size:14px}
.health-grid a:hover{border-color:var(--primary)}
.health-grid strong,.health-grid small{grid-column:1/-1}
.health-grid strong{font-size:clamp(20px,1.9vw,30px);font-variant-numeric:tabular-nums}
.health-grid small,.service-panels p{color:var(--text-secondary)}
.health-grid .el-icon{font-size:18px;color:var(--primary);width:34px;height:34px;background:var(--primary-soft);border-radius:11px}
.health-grid a:nth-child(1) i{color:#e65096;background:var(--el-color-danger-light-9)}
.health-grid a:nth-child(2) i{color:var(--el-color-danger);background:var(--el-color-danger-light-9)}
.health-grid a:nth-child(3) i{color:var(--el-color-warning);background:var(--el-color-warning-light-9)}
.service-panels{grid-template-columns:repeat(2,minmax(0,1fr));margin-top:16px}
.service-panels h3{margin:0 0 12px;font-size:16px}
.services>div{display:flex;flex-wrap:wrap;gap:10px;align-items:center;justify-content:space-between;padding:13px 0;text-decoration:none;font-size:14px;border-top:1px solid var(--border-subtle)}
.service-panels a{color:var(--primary)}
.protocol summary,.how-to summary{cursor:pointer;font-weight:600;line-height:1.7}
.protocol details{margin-top:12px}
.protocol p,.protocol-details p,.how-to li{line-height:1.65;color:var(--el-text-color-regular);font-size:14px}
.protocol dd{margin:4px 0 10px;word-break:break-all}
.how-to{margin-top:14px;overflow-wrap:anywhere}
.how-to .combined-note{border-inline-start:3px solid var(--el-color-primary);margin-block:12px;background:var(--el-fill-color-lighter);border-radius:6px;padding:8px 14px 12px}
.how-to ol{padding-inline-start:22px;margin-bottom:0}
.how-to li+li{margin-top:8px}
.how-to code{padding:2px 5px;border-radius:4px;background:var(--el-fill-color);font-size:13px}
.protocol-details{padding:14px 18px;margin-bottom:12px}
.protocol-details summary{font-size:14px;cursor:pointer;font-weight:600}
.protocol-details[open] summary{margin-bottom:14px}
@media(max-width:1030px){.health-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.service-panels{grid-template-columns:minmax(0,1fr)}}
@media(max-width:560px){.health-grid{gap:10px}.health-grid a{padding:12px;grid-template-columns:1fr}.health-grid .el-icon{display:none}}
.static-prompt{margin-top:14px;padding:12px 16px;background:var(--surface-1);border:1px solid var(--border-subtle);font-size:14px;line-height:1.65;display:flex;justify-content:space-between;flex-wrap:wrap;gap:10px;margin-bottom:14px;border-radius:12px}
.static-prompt a{color:var(--primary);font-weight:600}
.purpose{margin-bottom:14px;padding:16px 20px;background:var(--surface-1);border-radius:14px;border:1px solid var(--border-subtle)}
.purpose>div{display:flex;gap:12px;align-items:center;flex-wrap:wrap;justify-content:space-between}
.purpose p{line-height:1.6;color:var(--text-secondary);font-size:14px;margin:4px 0 0}
.status-brand{display:flex;align-items:center;flex-wrap:wrap;gap:8px;justify-content:space-between}
.health-grid{border-radius:16px;border:1px solid var(--border-subtle);overflow:hidden;gap:1px;background:var(--border-subtle)}
.health-grid a{border-radius:0;border:0;gap:4px 8px;grid-template-columns:auto minmax(0,1fr);padding:14px 20px}
.health-grid a:hover{background:var(--surface-2)}
.health-grid .el-icon{grid-area:1/1;display:flex;background:none!important;width:21px;height:22px;font-size:19px}
.health-grid strong,.health-grid small{grid-column:2}
.issue-line{border-radius:12px;background:var(--surface-1);border:1px solid var(--border-subtle);padding:12px 18px;display:flex;align-items:center;gap:10px 20px;flex-wrap:wrap;font-size:14px}
.issue-line.healthy{background:var(--el-color-success-light-9);border-color:var(--el-color-success-light-7)}
.issue-line p{color:var(--text-primary);margin:0}
.issue-line p:before{content:'✓';font-weight:bold;color:var(--el-color-success);margin-right:10px}
.issue-line a{display:flex;gap:10px;text-decoration:none;color:var(--primary)}
.issue-line a:last-child{margin-left:auto}
.services>div{min-height:48px}
.protocol :deep(.el-descriptions__body table){table-layout:fixed}
.protocol :deep(.el-descriptions__cell){overflow-wrap:anywhere}
.protocol :deep(.el-col){margin-bottom:16px}
.protocol :deep(.el-card__header){font-size:16px;font-weight:600}
@media(max-width:640px){.health-grid a{padding:14px}.health-grid .el-icon{display:none}.health-grid a>*{grid-column:1/-1}.health-grid strong,.health-grid small{grid-column:1/-1}.issue-line{padding:12px}.protocol :deep(.el-card__body){padding:10px}}
.severity{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin-block:14px}
.severity .el-button{margin:0}
.log-viewer{border:1px solid var(--border-subtle);background:var(--surface-1);color:var(--text-primary);min-height:0;font-family:inherit}
.log-line{border-bottom:1px solid var(--border-subtle);padding:15px;gap:12px;align-items:start;font-size:13px;line-height:1.7;grid-template-columns:42px 64px minmax(0,1fr)}
.log-line:last-child{border-bottom:none}
.log-line:hover{background:var(--app-bg)}
.log-line code{white-space:pre-wrap;overflow-wrap:anywhere;font-size:13px;color:var(--text-primary)}
.log-line b{font-size:12px;text-align:center;background:var(--primary-soft);color:var(--primary);border-radius:7px}
.log-line b.log-level--warn{background:var(--el-color-warning-light-9);color:var(--el-color-warning)}
.log-line b.log-level--error{background:var(--el-color-danger-light-9);color:var(--el-color-danger)}
@media(max-width:640px){.log-line{grid-template-columns:auto 1fr;gap:6px}.log-line b{justify-self:end;padding-inline:8px}.log-line code{grid-column:1/-1}}
.route-test{display:grid;grid-template-columns:minmax(0,1fr) auto minmax(0,1fr) minmax(0,.85fr) auto;gap:12px;align-items:end;margin:18px 0}
.route-test :deep(.el-form-item){margin:0;min-width:0}
.route-test .el-button{margin:0}
.route-test .swap{font-size:20px;width:40px}
@media(max-width:1150px){.route-test{grid-template-columns:minmax(0,1fr) auto minmax(0,1fr)}.route-test .el-button--primary{grid-column:2/-1}}
@media(max-width:620px){.route-test{grid-template-columns:minmax(0,1fr) 42px;gap:10px}.route-test .swap{grid-area:1/2/3/3;align-self:center;transform:rotate(90deg)}.route-test .el-button--primary,.route-test :deep(.el-form-item:last-of-type){grid-column:1/-1}}
@media(max-width:690px) {
  .reload-instance.el-button{flex:none;min-width:40px;min-height:40px;padding:9px}
  .reload-instance :deep(span){display:none}
  .page-heading__actions{flex-wrap:wrap;justify-content:flex-end}
  .control-mode-guide :deep(.el-collapse-item__header){height:auto;min-height:48px;line-height:1.5;text-align:left;padding:8px 0}
}
</style>
