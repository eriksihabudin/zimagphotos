export interface AccountSummary {
  email: string
  needsTokenBinding: boolean
}

export interface AccountsState {
  accounts: AccountSummary[]
  selected: string
}

export interface Preferences {
  proxy: string
  useQuota: boolean
  saver: boolean
  recursive: boolean
  forceUpload: boolean
  pairLivePhotos: boolean
  skipIncompleteLivePhotos: boolean
  updateExistingPhotosToLive: boolean
  uploadThreads: number
  deleteFromHost: boolean
  disableUnsupportedFilesFilter: boolean
  setDateFromFilename: boolean
  excludePattern: string
  albumName: string
  albumAutoMode: boolean
}

export interface RootInfo {
  name: string
  path: string
}

export interface AppInfo {
  version: string
  configPath: string
  dataDir: string
  browseRoots: RootInfo[]
  isUploading: boolean
}

export interface FSEntry {
  name: string
  path: string
  isDir: boolean
  size: number
  modTime: string
  isMedia: boolean
}

export interface FSListResponse {
  path: string
  parent?: string
  entries: FSEntry[]
}

export interface ScheduleOptions {
  proxy: string
  useQuota: boolean
  saver: boolean
  recursive: boolean
  forceUpload: boolean
  pairLivePhotos: boolean
  skipIncompleteLivePhotos: boolean
  updateExistingPhotosToLive: boolean
  uploadThreads: number
  deleteFromHost: boolean
  disableUnsupportedFilesFilter: boolean
  setDateFromFilename: boolean
  excludePattern: string
  albumName: string
  albumAutoMode: boolean
}

export interface Schedule {
  id: string
  name: string
  enabled: boolean
  cron: string
  paths: string[]
  account: string
  useGlobalSettings: boolean
  options: ScheduleOptions
  lastRunAt?: string
  lastStatus: string
  lastSummary?: string
  nextRunAt?: string
  createdAt?: string
  updatedAt?: string
}

export interface RunHistoryEntry {
  id: string
  source: string
  scheduleId?: string
  scheduleName?: string
  account?: string
  paths: string[]
  startedAt: string
  finishedAt: string
  durationMs: number
  status: string
  totalFiles: number
  uploadedCount: number
  skippedCount: number
  failedCount: number
  totalBytes: number
  message?: string
}

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    ...init,
    headers: {
      ...(init?.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
      ...(init?.headers || {}),
    },
  })
  const text = await res.text()
  let data: any = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = { error: text }
    }
  }
  if (!res.ok) {
    throw new Error(data?.error || `Request failed (${res.status})`)
  }
  return data as T
}

export const api = {
  getInfo: () => request<AppInfo>('/api/info'),

  // Accounts
  getAccounts: () => request<AccountsState>('/api/accounts'),
  addGoogleAccount: (oauthToken: string) =>
    request<{ email: string; accounts: AccountsState }>('/api/accounts/google', {
      method: 'POST',
      body: JSON.stringify({ oauthToken }),
    }),
  addCredentials: (credential: string) =>
    request<AccountsState>('/api/accounts/credentials', {
      method: 'POST',
      body: JSON.stringify({ credential }),
    }),
  selectAccount: (email: string) =>
    request<AccountsState>('/api/accounts/select', {
      method: 'POST',
      body: JSON.stringify({ email }),
    }),
  removeAccount: (email: string) =>
    request<AccountsState>(`/api/accounts/${encodeURIComponent(email)}`, {
      method: 'DELETE',
    }),
  addTokenBindingFromADB: (email: string) =>
    request<AccountsState>('/api/accounts/token-binding', {
      method: 'POST',
      body: JSON.stringify({ email }),
    }),

  // Settings
  getSettings: () => request<Preferences>('/api/settings'),
  updateSettings: (prefs: Preferences) =>
    request<Preferences>('/api/settings', {
      method: 'PUT',
      body: JSON.stringify(prefs),
    }),

  // Uploads
  startUpload: (payload: {
    paths: string[]
    account?: string
    albumName?: string
    albumAutoMode?: boolean
  }) =>
    request<{ started: boolean }>('/api/upload/start', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  uploadBrowserFiles: (files: File[], albumName?: string, albumAutoMode?: boolean) => {
    const form = new FormData()
    for (const file of files) {
      form.append('files', file)
    }
    if (albumAutoMode !== undefined) {
      form.append('albumAutoMode', String(albumAutoMode))
    }
    if (albumName) {
      form.append('albumName', albumName)
    }
    return request<{ started: boolean; fileCount: number }>('/api/upload/browser', {
      method: 'POST',
      body: form,
    })
  },
  cancelUpload: () =>
    request<{ canceled: boolean }>('/api/upload/cancel', {
      method: 'POST',
    }),

  // Filesystem
  getFSRoots: () => request<{ roots: RootInfo[] }>('/api/fs/roots'),
  listFS: (path: string, showHidden = false) =>
    request<FSListResponse>(
      `/api/fs/list?path=${encodeURIComponent(path)}&showHidden=${showHidden ? 'true' : 'false'}`
    ),

  // Schedules & History
  listSchedules: () => request<{ schedules: Schedule[] }>('/api/schedules'),
  createSchedule: (schedule: Partial<Schedule>) =>
    request<Schedule>('/api/schedules', {
      method: 'POST',
      body: JSON.stringify(schedule),
    }),
  updateSchedule: (id: string, schedule: Partial<Schedule>) =>
    request<Schedule>(`/api/schedules/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(schedule),
    }),
  deleteSchedule: (id: string) =>
    request<{ deleted: boolean }>(`/api/schedules/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  toggleSchedule: (id: string, enabled: boolean) =>
    request<Schedule>(`/api/schedules/${encodeURIComponent(id)}/toggle`, {
      method: 'POST',
      body: JSON.stringify({ enabled }),
    }),
  runScheduleNow: (id: string) =>
    request<{ triggered: boolean }>(`/api/schedules/${encodeURIComponent(id)}/run`, {
      method: 'POST',
    }),
  validateCron: (cron: string) =>
    request<{ valid: boolean; nextRuns: string[] }>('/api/schedules/validate-cron', {
      method: 'POST',
      body: JSON.stringify({ cron }),
    }),
  listHistory: () => request<{ history: RunHistoryEntry[] }>('/api/schedules/history'),
  clearHistory: () =>
    request<{ cleared: boolean }>('/api/schedules/history', {
      method: 'DELETE',
    }),
}
