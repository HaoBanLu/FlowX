import axios from 'axios'
import { ElMessage } from 'element-plus'

declare module 'axios' {
  export interface AxiosRequestConfig {
    silent?: boolean
  }
}

export const api = axios.create({ baseURL: '/api/v1', timeout: 10_000 })

const accessTokenKey = 'flowx_access_token'

export function getAccessToken() {
  return localStorage.getItem(accessTokenKey) || sessionStorage.getItem(accessTokenKey)
}

export function saveAccessToken(token: string, persistent: boolean) {
  localStorage.removeItem(accessTokenKey)
  sessionStorage.removeItem(accessTokenKey)
  if (persistent) {
    localStorage.setItem(accessTokenKey, token)
  } else sessionStorage.setItem(accessTokenKey, token)
}

export function clearAccessToken() {
  localStorage.removeItem(accessTokenKey)
  sessionStorage.removeItem(accessTokenKey)
}

api.interceptors.request.use((config) => {
  const token = getAccessToken()
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

api.interceptors.response.use(undefined, async (error) => {
  const status = error.response?.status
  if (status === 401 && !error.config?.silent && location.pathname !== '/login') {
    clearAccessToken()
    location.assign(`/login?redirect=${encodeURIComponent(location.pathname + location.search)}`)
  } else if (status === 403 && location.pathname !== '/403') {
    location.assign('/403')
  } else if (!error.config?.silent) {
    const message =
      error.response?.data?.message ||
      error.response?.data?.error ||
      (error.code === 'ECONNABORTED'
        ? '请求超时，请稍后重试'
        : error.message === 'Network Error'
          ? '网络连接失败'
          : '请求失败，请稍后重试')
    ElMessage.error(message)
  }
  return Promise.reject(error)
})
