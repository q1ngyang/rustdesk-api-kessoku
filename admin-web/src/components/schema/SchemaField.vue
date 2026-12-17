<template>
  <section class="schema-field" :class="['kind-'+kind,{root:!path}]" :title="path || undefined">
    <template v-if="kind === 'object'">
      <h4 v-if="label">{{ label }} <span v-if="required" class="required">*</span></h4>
      <p v-if="fieldHelp" class="description">{{ fieldHelp }}</p>
      <div v-if="!path && propertyEntries.length" class="schema-groups" role="group" :aria-label="T('SchemaPickSection')">
        <button v-for="entry in propertyEntries" :key="entry.path" type="button" :aria-pressed="group===entry.name" :title="entry.name" @click="selected=entry.name">{{fieldName(entry)}}</button>
      </div>
      <div v-if="propertyEntries.length" class="object-fields">
        <SchemaField
          v-for="entry in visibleEntries"
          :key="entry.name"
          :schema="entry.schema"
          :root-schema="rootSchema"
          :model-value="objectValue[entry.name]"
          :label="fieldName(entry)"
          :required="requiredProperties.includes(entry.name)"
          :ui-schema="entry.uiSchema"
          :path="entry.path"
          :help-overrides="helpOverrides"
          @update:model-value="updateProperty(entry.name, $event)"
        />
      </div>
      <el-input
        v-else
        type="textarea"
        :rows="4"
        :model-value="jsonValue"
        @change="updateJSON"
      />
    </template>

    <template v-else-if="kind === 'array'">
      <h4>{{ label }} <span v-if="required" class="required">*</span></h4>
      <p v-if="fieldHelp" class="description">{{ fieldHelp }}</p>
      <el-card v-for="(item, index) in arrayValue" :key="index" class="array-item" shadow="never">
        <SchemaField
          :schema="effectiveSchema.items || {}"
          :root-schema="rootSchema"
          :model-value="item"
          :label="`${label || T('Item')} ${index + 1}`"
          :ui-schema="effectiveUISchema.items || {}"
          :path="`${path}/${index}`"
          :help-overrides="helpOverrides"
          @update:model-value="updateArrayItem(index, $event)"
        />
        <el-button type="danger" plain size="small" @click="removeArrayItem(index)">{{ T('Remove') }}</el-button>
      </el-card>
      <el-button plain size="small" @click="addArrayItem">{{ T('AddItem', { item: label || T('Item') }) }}</el-button>
    </template>

    <el-form-item v-else :label="label" :required="required">
      <el-radio-group
        v-if="effectiveSchema.enum && widget === 'radio'"
        :model-value="inputValue"
        :disabled="fieldDisabled"
        @update:model-value="updateScalar"
      >
        <el-radio v-for="option in effectiveSchema.enum" :key="String(option)" :value="option">{{ optionName(option) }}</el-radio>
      </el-radio-group>
      <el-select
        v-else-if="effectiveSchema.enum"
        :model-value="inputValue"
        clearable
        :disabled="fieldDisabled"
        :placeholder="effectiveUISchema['ui:placeholder']"
        @update:model-value="updateScalar"
      >
        <el-option v-for="option in effectiveSchema.enum" :key="String(option)" :label="optionName(option)" :value="option" />
      </el-select>
      <el-radio-group
        v-else-if="kind === 'boolean' && widget === 'radio'"
        :model-value="inputValue"
        :disabled="fieldDisabled"
        @update:model-value="updateScalar"
      >
        <el-radio :value="true">{{ T('Enable') }}</el-radio>
        <el-radio :value="false">{{ T('Disable') }}</el-radio>
      </el-radio-group>
      <el-switch
        v-else-if="kind === 'boolean'"
        :model-value="Boolean(inputValue)"
        :disabled="fieldDisabled"
        @update:model-value="updateScalar"
      />
      <el-input-number
        v-else-if="kind === 'integer' || kind === 'number'"
        :model-value="inputValue"
        :min="effectiveSchema.minimum"
        :max="effectiveSchema.maximum"
        :step="effectiveSchema.multipleOf || 1"
        :disabled="fieldDisabled"
        @update:model-value="updateScalar"
      />
      <el-input
        v-else
        :type="widget === 'password' ? 'password' : widget === 'textarea' ? 'textarea' : 'text'"
        :model-value="inputValue == null ? '' : String(inputValue)"
        :disabled="fieldDisabled"
        :placeholder="effectiveUISchema['ui:placeholder']"
        :show-password="widget === 'password'"
        @update:model-value="updateScalar"
      />
      <div v-if="fieldHelp" class="description">{{ fieldHelp }}</div>
    </el-form-item>
  </section>
</template>

<script setup>
import { computed,ref } from 'vue'
import { schemaResolver, valueMatchesType } from './resolver'
import { T } from '@/utils/i18n'

const props = defineProps({
  schema: { type: Object, default: () => ({}) },
  rootSchema: { type: Object, required: true },
  modelValue: { default: undefined },
  label: { type: String, default: '' },
  required: { type: Boolean, default: false },
  uiSchema: { type: Object, default: () => ({}) },
  path: { type: String, default: '' },
  helpOverrides: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['update:modelValue'])

const resolver = computed(() => schemaResolver(props.rootSchema))
const materialize = (schema,value) => resolver.value(schema,value)
const inputValue = computed(() => props.modelValue === undefined ? effectiveSchema.value.default : props.modelValue)

const effectiveSchema = computed(() => materialize(props.schema, props.modelValue))
const effectiveUISchema = computed(() => props.uiSchema && typeof props.uiSchema === 'object' ? props.uiSchema : {})
const widget = computed(() => effectiveUISchema.value['ui:widget'] || '')
const fieldDisabled = computed(() => Boolean(effectiveSchema.value.readOnly || effectiveSchema.value.const !== undefined || effectiveUISchema.value['ui:readonly']))
const fieldHelp = computed(() => props.helpOverrides[props.path] || effectiveUISchema.value['ui:help'] || effectiveSchema.value.description || '')
const kind = computed(() => {
  const type = effectiveSchema.value.type
  if (Array.isArray(type)) return type.find(candidate => candidate !== 'null' && valueMatchesType(props.modelValue, candidate)) || type.find(candidate => candidate !== 'null') || 'string'
  return type || (effectiveSchema.value.properties || objectValue.value && Object.keys(objectValue.value).length ? 'object' : 'string')
})
const objectValue = computed(() => props.modelValue && typeof props.modelValue === 'object' && !Array.isArray(props.modelValue) ? props.modelValue : {})
const arrayValue = computed(() => Array.isArray(props.modelValue) ? props.modelValue : [])
const requiredProperties = computed(() => effectiveSchema.value.required || [])
function inferSchema (value) {
  if (Array.isArray(value)) return { type: 'array', items: value.length ? inferSchema(value[0]) : {} }
  if (value !== null && typeof value === 'object') return { type: 'object', additionalProperties: true }
  if (typeof value === 'boolean') return { type: 'boolean' }
  if (typeof value === 'number') return { type: Number.isInteger(value) ? 'integer' : 'number' }
  return { type: 'string' }
}
const propertyEntries = computed(() => {
  const declared = effectiveSchema.value.properties || {}
  const available = [...new Set([...Object.keys(declared), ...Object.keys(objectValue.value)])]
  const requestedOrder = Array.isArray(effectiveUISchema.value['ui:order']) ? effectiveUISchema.value['ui:order'] : []
  const ordered = requestedOrder.flatMap(name => name === '*' ? available : [name]).filter((name, index, names) => available.includes(name) && names.indexOf(name) === index)
  const names = [...ordered, ...available.filter(name => !ordered.includes(name))]
  return names.filter(name => declared[name] !== false).map(name => {
    const additional = effectiveSchema.value.additionalProperties
    const fallback = additional && typeof additional === 'object' ? additional : inferSchema(objectValue.value[name])
    const escaped = name.replaceAll('~', '~0').replaceAll('/', '~1')
    return { name, schema: declared[name] || fallback, uiSchema: effectiveUISchema.value[name] || {}, path: `${props.path}/${escaped}` }
  })
})
const selected = ref('relay_servers')
const group = computed(() => propertyEntries.value.find(e => e.name === selected.value)?.name || propertyEntries.value[0]?.name)
const visibleEntries = computed(() => props.path ? propertyEntries.value : propertyEntries.value.filter(entry => entry.name === group.value))

// Keep the agent's original names and values for all writes, including newer schemas.
function fieldName (entry) {
  const key = 'SchemaKey_' + entry.name
  const label = T(key)
  return label === key ? entry.schema.title || entry.name : label
}
function optionName (value) {
  const key = 'SchemaOpt' + value
  const label = T(key)
  return label === key ? String(value) : label
}

const jsonValue = computed(() => JSON.stringify(objectValue.value, null, 2))

function defaultValue (schema) {
  const resolved = materialize(schema, undefined)
  if (resolved.default !== undefined) return JSON.parse(JSON.stringify(resolved.default))
  if (resolved.const !== undefined) return JSON.parse(JSON.stringify(resolved.const))
  if (resolved.type === 'object' || resolved.properties) return {}
  if (resolved.type === 'array') return []
  if (resolved.type === 'boolean') return false
  if (resolved.type === 'integer' || resolved.type === 'number') return resolved.minimum || 0
  if (resolved.enum?.length) return resolved.enum[0]
  return ''
}

const updateScalar = value => emit('update:modelValue', value)

function updateProperty (name, value) {
  emit('update:modelValue', { ...objectValue.value, [name]: value })
}

function updateArrayItem (index, value) {
  const next = [...arrayValue.value]
  next[index] = value
  emit('update:modelValue', next)
}

function addArrayItem () {
  emit('update:modelValue', [...arrayValue.value, defaultValue(effectiveSchema.value.items || {})])
}

function removeArrayItem (index) {
  emit('update:modelValue', arrayValue.value.filter((_, itemIndex) => itemIndex !== index))
}

function updateJSON (value) {
  try {
    emit('update:modelValue', JSON.parse(value))
  } catch (_) {
    // Authoritative Agent validation remains the final gate; keep the last valid form value.
  }
}
</script>

<style scoped lang="scss">
.schema-field { min-width:0;overflow-wrap:anywhere; }
.schema-groups{display:flex;flex-wrap:wrap;gap:6px;margin:6px 0 18px}
.schema-groups button{border:1px solid var(--border-subtle);min-height:38px;font:inherit;font-size:13px;border-radius:10px;color:var(--text-secondary);cursor:pointer;background:var(--surface-1);padding:6px 12px}
.schema-groups button:hover,.schema-groups button[aria-pressed=true]{background:var(--primary-soft);color:var(--primary);border-color:var(--primary)}
.object-fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,260px),1fr));gap:12px 18px}
.root>.object-fields,.object-fields>.kind-object,.object-fields>.kind-array{grid-column:1/-1}
.root>.object-fields{grid-template-columns:minmax(0,1fr)}
.kind-object:not(.root),.kind-array{padding:clamp(12px,1.5vw,20px);border:1px solid var(--border-subtle);border-radius:14px;background:var(--surface-1)}
.kind-object:not(.root) .kind-object,.kind-object:not(.root) .kind-array{background:var(--surface-2);padding:12px}
h4{font-size:15px;margin:0 0 12px}
.schema-field :deep(.el-form-item){margin:0 0 6px}
.schema-field :deep(.el-input-number){width:100%;max-width:270px}
.schema-field :deep(.el-radio-group){gap:2px 16px}
.schema-field :deep(.el-radio){margin:0}
@media(max-width:560px){.schema-groups button{flex:auto;padding:6px 8px}.kind-object:not(.root),.kind-array{padding:10px}.array-item :deep(.el-card__body){padding:8px}}
.array-item { margin-bottom: 10px; }
.required { color: var(--el-color-danger); }
.description { line-height:1.55; color: var(--el-text-color-secondary); font-size: 12px; margin: 4px 0 8px; }
</style>
