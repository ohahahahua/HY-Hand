import { http } from './request'
import type { LoginForm, RegisterForm, ChangePasswordForm, LoginResponse, User } from '@/types'

export const authApi = {
  login(data: LoginForm) {
    return http.post<{ data: LoginResponse }>('/auth/login', data)
  },

  register(data: RegisterForm) {
    return http.post<{ data: User }>('/auth/register', data)
  },

  refresh(refreshToken: string) {
    return http.post<{ data: { access_token: string; refresh_token: string; expires_in: number } }>('/auth/refresh', { refresh_token: refreshToken })
  },

  getProfile() {
    return http.get<{ data: User }>('/auth/me')
  },

  updateProfile(data: { email?: string; avatar?: string }) {
    return http.put<{ data: User }>('/auth/profile', data)
  },

  changePassword(data: ChangePasswordForm) {
    return http.put('/auth/password', data)
  },
}
