import { reactive } from 'vue'
import { api } from '@/api/client'
import { recordUploadResult, type UploadResults } from './uploadResults'

export interface ThreadStatus {
  WorkerID: number
  Status: string
  FilePath: string
  FileName: string
  Message: string
  BytesUploaded: number
  BytesTotal: number
  Attempt: number
}

export interface FileUploadResult {
  MediaKey: string
  IsError: boolean
  IsLivePhoto: boolean
  Skipped: boolean
  ErrorMessage: string
  SkipCode: string
  SkipReason: string
  Path: string
  Paths: string[]
}

export interface PreflightWarning {
  Paths: string[]
  Code: string
  Message: string
}

export interface RunContext {
  source: string
  scheduleId?: string
  scheduleName?: string
  account?: string
  paths?: string[]
}

export interface UploadBatchStart {
  Total: number
  TotalBytes: number
  RunContext?: RunContext
}

export interface AlbumStatus {
  AlbumName: string
  ItemsAdded: number
  TotalItems: number
  AlbumKeys: string[]
  IsComplete: boolean
}

export interface AlbumError {
  AlbumName: string
  Error: string
}

export interface UploadState {
  isUploading: boolean
  runContext: RunContext | null
  totalFiles: number
  uploadedFiles: number
  threads: Map<number, ThreadStatus>
  results: UploadResults
  warnings: PreflightWarning[]
  totalBytes: number
  uploadedBytes: number
  startTime: number
  uploadSpeed: number
  albumStatus: AlbumStatus | null
  isCreatingAlbum: boolean
  connected: boolean
}

class UploadManager {
  private static instance: UploadManager

  public state = reactive<UploadState>({
    isUploading: false,
    runContext: null,
    totalFiles: 0,
    uploadedFiles: 0,
    threads: new Map<number, ThreadStatus>(),
    results: {
      success: [],
      fail: [],
      skipped: [],
      warnings: [],
    },
    warnings: [],
    totalBytes: 0,
    uploadedBytes: 0,
    startTime: 0,
    uploadSpeed: 0,
    albumStatus: null,
    isCreatingAlbum: false,
    connected: false,
  })

  private eventSource: EventSource | null = null
  private lastSpeedUpdate = 0
  private lastBytesUploaded = 0
  private speedSamples: number[] = []
  private completedBytes = 0
  private fileBytes: Map<string, number> = new Map()
  private totalBytesAdjustment = 0
  private scheduleListeners: Set<() => void> = new Set()

  private constructor() {
    this.resetUploadResults = this.resetUploadResults.bind(this)
    this.cancelUpload = this.cancelUpload.bind(this)
    this.copyResultsAsJson = this.copyResultsAsJson.bind(this)
    this.connectSSE()
  }

  public static getInstance(): UploadManager {
    if (!UploadManager.instance) {
      UploadManager.instance = new UploadManager()
    }
    return UploadManager.instance
  }

  public onScheduleUpdated(cb: () => void): () => void {
    this.scheduleListeners.add(cb)
    return () => this.scheduleListeners.delete(cb)
  }

  private connectSSE() {
    if (this.eventSource) {
      this.eventSource.close()
    }
    const es = new EventSource('/api/events')
    this.eventSource = es

    es.onopen = () => {
      this.state.connected = true
    }

    es.onerror = () => {
      this.state.connected = false
    }

    es.addEventListener('snapshot', (e: MessageEvent) => {
      try {
        const snap = JSON.parse(e.data)
        this.applySnapshot(snap)
      } catch (err) {
        console.error('Failed to parse snapshot', err)
      }
    })

    es.addEventListener('uploadStart', (e: MessageEvent) => {
      const data: UploadBatchStart = JSON.parse(e.data)
      this.state.totalFiles = data.Total
      this.state.totalBytes = data.TotalBytes
      this.state.runContext = data.RunContext || null
      this.state.uploadedFiles = 0
      this.state.uploadedBytes = 0
      this.state.isUploading = true
      this.state.threads.clear()
      this.state.startTime = Date.now()
      this.state.uploadSpeed = 0
      this.lastSpeedUpdate = Date.now()
      this.lastBytesUploaded = 0
      this.speedSamples = []
      this.completedBytes = 0
      this.fileBytes.clear()
      this.totalBytesAdjustment = 0
      this.resetUploadResults()
      this.state.warnings = []
    })

    es.addEventListener('uploadTotalBytes', (e: MessageEvent) => {
      const total: number = JSON.parse(e.data)
      this.state.totalBytes = Math.max(0, total + this.totalBytesAdjustment)
    })

    es.addEventListener('uploadTotalBytesDelta', (e: MessageEvent) => {
      const delta: number = JSON.parse(e.data)
      this.totalBytesAdjustment += delta
      this.state.totalBytes = Math.max(0, this.state.totalBytes + delta)
    })

    es.addEventListener('uploadWarning', (e: MessageEvent) => {
      const warning: PreflightWarning = JSON.parse(e.data)
      this.state.warnings.push(warning)
      this.state.results.warnings.push({
        paths: warning.Paths || [],
        code: warning.Code || 'warning',
        reason: warning.Message || '',
      })
    })

    es.addEventListener('threadStatus', (e: MessageEvent) => {
      const status: ThreadStatus = JSON.parse(e.data)
      this.handleThreadStatus(status)
    })

    es.addEventListener('fileUploadResult', (e: MessageEvent) => {
      const result: FileUploadResult = JSON.parse(e.data)
      this.state.uploadedFiles++
      recordUploadResult(this.state.results, result)
    })

    es.addEventListener('albumProgress', (e: MessageEvent) => {
      const status: AlbumStatus = JSON.parse(e.data)
      this.state.albumStatus = status
      this.state.isCreatingAlbum = true
    })

    es.addEventListener('albumComplete', (e: MessageEvent) => {
      const status: AlbumStatus = JSON.parse(e.data)
      this.state.albumStatus = status
      this.state.isCreatingAlbum = false
    })

    es.addEventListener('albumError', (e: MessageEvent) => {
      const errInfo: AlbumError = JSON.parse(e.data)
      console.error('Album error:', errInfo)
      this.state.isCreatingAlbum = false
    })

    es.addEventListener('uploadStop', () => {
      this.state.isUploading = false
      this.state.threads.clear()
    })

    es.addEventListener('scheduleUpdated', () => {
      for (const cb of this.scheduleListeners) {
        cb()
      }
    })
  }

  private applySnapshot(snap: any) {
    if (!snap) return
    this.state.isUploading = Boolean(snap.isUploading)
    this.state.runContext = snap.runContext || null
    this.state.totalFiles = snap.totalFiles || 0
    this.state.uploadedFiles = snap.uploadedFiles || 0
    this.state.totalBytes = snap.totalBytes || 0
    this.state.startTime = snap.startTime || 0
    this.state.albumStatus = snap.albumStatus || null
    this.state.isCreatingAlbum = Boolean(snap.isCreatingAlbum)

    this.state.threads.clear()
    if (snap.threads) {
      for (const [k, v] of Object.entries(snap.threads)) {
        this.state.threads.set(Number(k), v as ThreadStatus)
      }
    }

    this.resetUploadResults()
    if (Array.isArray(snap.warnings)) {
      this.state.warnings = snap.warnings
      this.state.results.warnings = snap.warnings.map((w: PreflightWarning) => ({
        paths: w.Paths || [],
        code: w.Code || 'warning',
        reason: w.Message || '',
      }))
    }
    if (Array.isArray(snap.results)) {
      for (const r of snap.results) {
        recordUploadResult(this.state.results, r)
      }
    }
    this.updateTotalUploadedBytes()
  }

  private handleThreadStatus(status: ThreadStatus) {
    this.state.threads.set(status.WorkerID, status)

    if (status.BytesTotal > 0 && status.FilePath) {
      this.fileBytes.set(status.FilePath, status.BytesTotal)
    }

    if (status.Status === 'completed' || status.Status === 'skipped' || status.Status === 'error') {
      const fileSize = this.fileBytes.get(status.FilePath) || status.BytesTotal || 0
      if (fileSize > 0) {
        this.completedBytes += fileSize
        this.fileBytes.delete(status.FilePath)
      }
    }

    this.updateTotalUploadedBytes()
  }

  private updateTotalUploadedBytes() {
    let activeBytes = 0
    this.state.threads.forEach((thread) => {
      if (
        thread.Status === 'uploading' ||
        thread.Status === 'checking' ||
        thread.Status === 'hashing' ||
        thread.Status === 'finalizing'
      ) {
        activeBytes += thread.BytesUploaded || 0
      }
    })

    const newTotal = this.completedBytes + activeBytes
    this.state.uploadedBytes =
      this.state.totalBytes > 0 ? Math.min(newTotal, this.state.totalBytes) : newTotal

    const now = Date.now()
    const timeDiff = (now - this.lastSpeedUpdate) / 1000
    if (timeDiff >= 0.5) {
      const bytesDiff = this.state.uploadedBytes - this.lastBytesUploaded
      if (bytesDiff >= 0 && timeDiff > 0) {
        const instantSpeed = bytesDiff / timeDiff
        this.speedSamples.push(instantSpeed)
        if (this.speedSamples.length > 5) {
          this.speedSamples.shift()
        }
        const sum = this.speedSamples.reduce((a, b) => a + b, 0)
        this.state.uploadSpeed = sum / this.speedSamples.length
      }
      this.lastSpeedUpdate = now
      this.lastBytesUploaded = this.state.uploadedBytes
    }
  }

  public resetUploadResults() {
    this.state.results.success = []
    this.state.results.fail = []
    this.state.results.skipped = []
    this.state.results.warnings = []
    this.state.warnings = []
    this.state.albumStatus = null
    this.state.isCreatingAlbum = false
  }

  public async cancelUpload() {
    await api.cancelUpload()
  }

  public async copyResultsAsJson(): Promise<boolean> {
    const jsonString = JSON.stringify(this.state.results, null, 2)
    try {
      await navigator.clipboard.writeText(jsonString)
      return true
    } catch {
      const ta = document.createElement('textarea')
      ta.value = jsonString
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      const ok = document.execCommand('copy')
      document.body.removeChild(ta)
      return ok
    }
  }
}

export const uploadManager = UploadManager.getInstance()
