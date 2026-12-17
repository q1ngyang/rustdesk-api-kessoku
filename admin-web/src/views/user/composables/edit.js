import { passwordRule } from '@/utils/passwordRule'
import { ref, onMounted, reactive, watch } from 'vue'
import { create, detail, update, remove } from '@/api/user'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useRouter } from 'vue-router'
import { list as groups } from '@/api/group'
import { T } from '@/utils/i18n'

export function useGetDetail (id) {
  let item = ref({})  //保留原始值
  let form = ref({ role: 'user', status: 1, is_admin: false })
  const groupsList = ref([])
  const ensureCurrentGroup = () => {
    const groupId = form.value.group_id
    if (groupId && !groupsList.value.some(group => group.id === groupId)) {
      groupsList.value.unshift({ id: groupId, name: `${T('CurrentGroupRetained')} · #${groupId}`, disabled: true })
    }
  }
  const getDetail = async (id) => {
    const res = await detail(id)
    item.value = { ...res.data }
    form.value = { role: 'user', ...res.data }
    ensureCurrentGroup()
  }
  if (id != null) {
    onMounted(async () => { try { await getDetail(id) } catch { ElMessage.error(T('LoadProblem')) } })
  }

  const getGroups = async () => {
    const res = await groups({ page_size: 1000 }).catch(_ => false)
    if (res) {
      groupsList.value = res.data.list
      ensureCurrentGroup()
    }
  }
  onMounted(getGroups)
  return {
    form,
    item,
    getDetail,
    groupsList,
  }
}

export function useSubmit (form, id) {
  const root = ref(null)
  const router = useRouter()
  const rules = reactive({
    initial_password: [passwordRule],
    username: [{ required: true, message: T('ParamRequired', { param: T('Username') }) }],
    email: [{type:'email',message:T('InvalidEmail'),trigger:'blur'}],
    group_id: [{ required: true, message: T('ParamRequired', { param: T('Group') }) }],

    status: [{ required: true, message: T('ParamRequired', { param: T('Status') }) }],
    role: [{ required: true, message: T('ParamRequired', { param: T('Role') }) }],
  })

  const validate = async () => {
    const res = await root.value.validate().catch(err => false)
    return res
  }

  const submitCreate = async () => {
    const payload = { ...form.value }
    delete payload.is_admin
    const res = await create(payload).catch(_ => false)
    return res.code === 0
  }

  const submitUpdate = async () => {
    const payload = { ...form.value }
    delete payload.is_admin
    const res = await update(payload).catch(_ => false)
    return res.code === 0
  }
  const submitFunc = id > 0 ? submitUpdate : submitCreate

  const submit = async () => {
    if (id != null && String(form.value.id) !== String(id)) return
    const v = await validate()
    if (!v) {
      return
    }

    const res = await submitFunc()
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      router.replace({ name: 'UserList' })
    }
  }

  const cancel = () => {
    router.replace({ name: 'UserList' })
  }

  return {
    root,
    rules,
    validate,
    submit,
    cancel,
  }
}
