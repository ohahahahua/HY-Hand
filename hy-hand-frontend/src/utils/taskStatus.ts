export const taskStatusLabel = (status?: string) => ({
  completed: '已完成', running: '运行中', pending: '待执行', failed: '失败',
  waiting_callback: '等待回调', retrying: '等待重试', cancelled: '已取消',
  timed_out: '已超时', outcome_unknown: '待核实', idle: '空闲', suspended: '已挂起', registered: '已注册', accepted: '已受理'
} as Record<string, string>)[status || ''] || status || '未知'

export const taskStatusType = (status?: string) =>
  status === 'completed' ? 'success' : status === 'running' ? 'primary' :
  status === 'failed' || status === 'timed_out' ? 'danger' :
  status === 'waiting_callback' || status === 'retrying' || status === 'outcome_unknown' ? 'warning' : 'info'

export const isActiveTask = (status?: string) =>
  ['running', 'pending', 'waiting_callback', 'retrying', 'outcome_unknown'].includes(status || '')
