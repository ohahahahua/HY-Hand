import axios from 'axios'
import { ElMessage } from 'element-plus'
import type { AxiosInstance, AxiosRequestConfig, AxiosResponse } from 'axios'

const TOKEN_KEY = 'hy_access_token'

// 创建 axios 实例
const request: AxiosInstance = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || '/api',
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json'
  }
})

// 请求拦截器：自动注入 JWT token
request.interceptors.request.use(
  (config) => {
    const token = localStorage.getItem(TOKEN_KEY)
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  },
  (error) => {
    console.error('请求错误:', error)
    return Promise.reject(error)
  }
)

// 响应拦截器
request.interceptors.response.use(
  (response: AxiosResponse) => {
    return response.data
  },
  async (error) => {
    // 409 冲突状态码由业务代码自行处理，不显示错误提示
    if (error.response?.status === 409) {
      return Promise.reject(error)
    }

    if (error.response?.status === 401) {
      const originalRequest = error.config
      // 避免刷新 token 请求本身的 401 导致无限循环
      if (!originalRequest._retry && !originalRequest.url?.includes('/auth/')) {
        originalRequest._retry = true
        try {
          const { useAuthStore } = await import('@/stores/auth')
          const authStore = useAuthStore()
          const success = await authStore.doRefreshToken()
          if (success) {
            originalRequest.headers.Authorization = `Bearer ${authStore.accessToken}`
            return request(originalRequest)
          }
        } catch {
          // refresh 失败，走下面清除逻辑
        }
      }
      // token 无法刷新，清除登录态并跳转
      localStorage.removeItem(TOKEN_KEY)
      localStorage.removeItem('hy_refresh_token')
      localStorage.removeItem('hy_user')
      const currentPath = window.location.pathname
      if (currentPath !== '/login') {
        window.location.href = `/login?redirect=${encodeURIComponent(currentPath)}`
      }
      return Promise.reject(error)
    }
    
    let message = '请求失败'
    if (error.response) {
      switch (error.response.status) {
        case 400:
          message = error.response.data?.error || '请求参数错误'
          break
        case 403:
          message = '权限不足'
          break
        case 404:
          message = '请求地址不存在'
          break
        case 500:
          message = '服务器错误'
          break
        default:
          message = error.response.data?.error || error.response.data?.message || '请求失败'
      }
    } else if (error.request) {
      message = '网络错误，请检查网络连接'
    }
    
    ElMessage.error(message)
    return Promise.reject(error)
  }
)

export default request

// 封装常用请求方法
export const http = {
  get<T = any>(url: string, config?: AxiosRequestConfig): Promise<T> {
    return request.get(url, config)
  },
  
  post<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<T> {
    return request.post(url, data, config)
  },
  
  put<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<T> {
    return request.put(url, data, config)
  },
  
  patch<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<T> {
    return request.patch(url, data, config)
  },
  
  delete<T = any>(url: string, config?: AxiosRequestConfig): Promise<T> {
    return request.delete(url, config)
  }
}
