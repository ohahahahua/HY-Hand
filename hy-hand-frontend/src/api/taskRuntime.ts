import { http } from './request'
import type { TaskExecution } from '@/types'

export interface TaskAttempt {
  id: string
  status: string
  started_at: string
  ended_at?: string
  error?: string
}

export interface RuntimeSnapshot {
  task: TaskExecution
  attempts: TaskAttempt[]
  callbacks: Array<{ id: string; state: string; description: string; deadline_at: string; created_at: string; consumed_at?: string }>
  events: Array<{ id: string; event_id: string; source: string; state: string; received_at: string }>
  approvals?: ApprovalRequest[]
}

export interface ApprovalRequest {
  id: string; task_id: string; callback_id: string; description: string; action: Record<string, unknown>
  action_digest: string; decision: string; decided_by?: string; note?: string; expires_at: string
}

export const taskRuntimeApi = {
  submit(agent_id: string, message: string, key: string) {
    return http.post<TaskExecution>('/tasks', { agent_id, message }, { headers: { 'Idempotency-Key': key } })
  },
  get(taskId: string) { return http.get<RuntimeSnapshot>(`/tasks/${taskId}`) },
  cancel(taskId: string) { return http.post(`/tasks/${taskId}/cancel`) },
  issueToken(callbackId: string) { return http.post<{ callback_id: string; token: string }>(`/task-callbacks/${callbackId}/token`) },
  callback(callbackId: string, event_id: string, data: unknown) {
    return http.post(`/task-callbacks/${callbackId}/events`, { event_id, data })
  },
  approvals() { return http.get<ApprovalRequest[]>('/approvals') },
  decide(id: string, decision: 'approved' | 'rejected', action_digest: string, note = '') {
    return http.post(`/approvals/${id}/decision`, { decision, action_digest, note })
  }
}
