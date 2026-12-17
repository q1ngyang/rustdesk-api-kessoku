import axios from 'axios'
import {T} from './i18n'
import { ElMessage } from 'element-plus'
import { getToken, removeToken } from '@/utils/auth'
import { useUserStore } from '@/store/user'
import { pinia } from '@/store'
import { useAppStore } from '@/store/app'

// create an axios instance
const service = axios.create({
  baseURL: import.meta.env.VITE_SERVER_API,
  withCredentials: true, // send cookies when cross-domain requests
  timeout: 50000, // request timeout
})

// request interceptor
service.interceptors.request.use(
  config => {
    if (!config.headers) {
      config.headers = {}
    }
    const userStore = useUserStore(pinia)

    const token = userStore.token || getToken()
    if (token) {
      config.headers['api-token'] = token
    }

    const app = useAppStore()
    const lang = app.setting.lang
    if (lang) {
      config.headers['Accept-Language'] = lang
    }

    return config
  },
  error => {
    // do something with request error
    return Promise.reject(error)
  },
)

// response interceptor
service.interceptors.response.use(
  /**
   * If you want to get http information such as headers or status
   * Please return  response => response
   */

  /**
   * Determine the request status by custom code
   * Here is just an example
   * You can also judge the status by HTTP Status Code
   */
  response => {
    const res = response.data

    // for the endpoint /login-options
    // I'm not sure if this is a good idea
    if (Array.isArray(res)) {
      return res;
    }

    // if the custom code is not 20000, it is judged as an error.
    if (res.code !== 0) {
      if (res.code===422 && response.config.url==='/config/system-settings/services')return Promise.reject(res)
      if (!response.config.suppressErrorMessage) {
        ElMessage({
          message: res.code===409 ? T('NewerValue') : ({
            'link a working external login first': T('KeepSignIn'),
            'existing accounts still use two-factor authentication': T('KeepFactor'),
            'invalid client ID server': T('ClientIDHelp'),
            'invalid client API server': T('ClientAPIHelp'),
          })[res.message] || res.message || T('OperationFailed'),
          type: 'error',
          duration: 5 * 1000,
        })
      }

      if (res.code === 403) {
        removeToken()
        window.location.reload()
      }
      return Promise.reject(res)
    } else {
      return res
    }
  },
  error => {
    if (error.config?.suppressErrorMessage) return Promise.reject(error)
    ElMessage({
      message: T(error.response?.status === 429 ? 'ControlPace' : error.response ? 'OperationFailed' : 'NetworkFailure'),
      grouping:true,
      type: 'error',
      duration: 5 * 1000,
    })
    return Promise.reject(error)
  },
)

export default service
