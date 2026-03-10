import { http } from './request'
import type { User, CreateUserForm, UpdateUserForm } from '@/types'

export const userApi = {
  list() {
    return http.get<{ data: User[] }>('/users')
  },

  get(id: string) {
    return http.get<{ data: User }>(`/users/${id}`)
  },

  create(data: CreateUserForm) {
    return http.post<{ data: User }>('/users', data)
  },

  update(id: string, data: UpdateUserForm) {
    return http.put<{ data: User }>(`/users/${id}`, data)
  },

  delete(id: string) {
    return http.delete(`/users/${id}`)
  },

  resetPassword(id: string, newPassword: string) {
    return http.post(`/users/${id}/reset-password`, { new_password: newPassword })
  },
}
