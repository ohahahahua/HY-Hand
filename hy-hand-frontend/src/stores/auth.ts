import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { authApi } from '@/api/auth'
import type { User, LoginForm } from '@/types'
import router from '@/router'

const TOKEN_KEY = 'hy_access_token'
const REFRESH_TOKEN_KEY = 'hy_refresh_token'
const USER_KEY = 'hy_user'

export const useAuthStore = defineStore('auth', () => {
  const accessToken = ref<string>(localStorage.getItem(TOKEN_KEY) || '')
  const refreshToken = ref<string>(localStorage.getItem(REFRESH_TOKEN_KEY) || '')
  const user = ref<User | null>(restoreUser())

  const isLoggedIn = computed(() => !!accessToken.value)
  const isAdmin = computed(() => user.value?.role === 'admin')
  const currentUser = computed(() => user.value)

  function restoreUser(): User | null {
    try {
      const raw = localStorage.getItem(USER_KEY)
      return raw ? JSON.parse(raw) : null
    } catch {
      return null
    }
  }

  function setTokens(access: string, refresh: string) {
    accessToken.value = access
    refreshToken.value = refresh
    localStorage.setItem(TOKEN_KEY, access)
    localStorage.setItem(REFRESH_TOKEN_KEY, refresh)
  }

  function setUser(u: User) {
    user.value = u
    localStorage.setItem(USER_KEY, JSON.stringify(u))
  }

  function clearAuth() {
    accessToken.value = ''
    refreshToken.value = ''
    user.value = null
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(REFRESH_TOKEN_KEY)
    localStorage.removeItem(USER_KEY)
  }

  async function login(form: LoginForm) {
    const res = await authApi.login(form)
    setTokens(res.data.access_token, res.data.refresh_token)
    setUser(res.data.user)
    return res
  }

  async function logout() {
    clearAuth()
    router.push('/login')
  }

  async function fetchProfile() {
    try {
      const res = await authApi.getProfile()
      setUser(res.data)
    } catch {
      clearAuth()
    }
  }

  async function doRefreshToken(): Promise<boolean> {
    if (!refreshToken.value) return false
    try {
      const res = await authApi.refresh(refreshToken.value)
      setTokens(res.data.access_token, res.data.refresh_token)
      return true
    } catch {
      clearAuth()
      return false
    }
  }

  return {
    accessToken,
    refreshToken,
    user,
    isLoggedIn,
    isAdmin,
    currentUser,
    login,
    logout,
    fetchProfile,
    doRefreshToken,
    clearAuth,
    setTokens,
  }
})
