export interface User {
  id: string
  email: string
  workspaceId: string
  workspaceName: string
  role: string
}
export interface Session {
  user: User
  demo: boolean
}
export interface Domain {
  id: string
  hostname: string
  token: string
  verifiedAt: string | null
  createdAt: string
}
export interface Schedule {
  id: string
  domainId: string
  name: string
  url: string
  method: 'GET' | 'POST'
  intervalSeconds: number
  paused: boolean
  nextRunAt: string
  createdAt: string
}
export interface Execution {
  id: string
  scheduleId: string
  scheduleName: string
  scheduledFor: string
  status: string
  attemptCount: number
  claimedUntil: string | null
  availableAt: string
  finishedAt: string | null
  httpStatus: number
  durationMs: number
  lastError: string
  trigger: string
}
export interface Attempt {
  id: string
  executionId: string
  attemptNo: number
  sentAt: string
  httpStatus: number
  durationMs: number
  errorCode: string
}
export interface Overview {
  schedules: number
  active: number
  executions: number
  succeeded: number
  failed: number
  pending: number
  successRate: number
  averageDurationMs: number
  hourly: { at: string; succeeded: number; failed: number }[]
}
export interface Page<T> {
  items: T[]
  page: number
  pageSize: number
  total: number
}
export interface ScheduleInput {
  domainId: string
  name: string
  url: string
  method: 'GET' | 'POST'
  intervalSeconds: number
  paused: boolean
}
