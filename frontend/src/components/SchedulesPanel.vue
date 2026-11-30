<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  api,
  type RunHistoryEntry,
  type Schedule,
  type ScheduleOptions,
} from '@/api/client'
import { uploadManager } from '@/utils/UploadManager'
import FolderBrowser from './FolderBrowser.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { toast } from 'vue-sonner'
import {
  CalendarClock,
  FolderOpen,
  History,
  Play,
  Plus,
  Pencil,
  Trash2,
  X,
  CheckCircle2,
  AlertCircle,
  Clock,
} from '@lucide/vue'

const props = defineProps<{
  accounts: string[]
  isUploading: boolean
}>()

const schedules = ref<Schedule[]>([])
const history = ref<RunHistoryEntry[]>([])
const loading = ref(false)

// Editor state
const showEditor = ref(false)
const showFolderPicker = ref(false)
const editingId = ref<string | null>(null)
const saving = ref(false)

const formName = ref('')
const formEnabled = ref(true)
const formPreset = ref('daily')
const formTime = ref('02:00')
const formWeekday = ref('0')
const formCron = ref('0 2 * * *')
const formPaths = ref<string[]>([])
const formAccount = ref('')
const formUseGlobal = ref(true)
const formOptions = ref<ScheduleOptions>(defaultOptions())
const cronNextRuns = ref<string[]>([])
const cronError = ref('')

function defaultOptions(): ScheduleOptions {
  return {
    proxy: '',
    useQuota: false,
    saver: false,
    recursive: true,
    forceUpload: false,
    pairLivePhotos: false,
    skipIncompleteLivePhotos: true,
    updateExistingPhotosToLive: false,
    uploadThreads: 3,
    deleteFromHost: false,
    disableUnsupportedFilesFilter: false,
    setDateFromFilename: false,
    excludePattern: '',
    albumName: '',
    albumAutoMode: false,
  }
}

function updateCronFromPreset() {
  const [hh, mm] = (formTime.value || '02:00').split(':').map((n) => parseInt(n, 10) || 0)
  switch (formPreset.value) {
    case '15m':
      formCron.value = '*/15 * * * *'
      break
    case 'hourly':
      formCron.value = '0 * * * *'
      break
    case '6h':
      formCron.value = '0 */6 * * *'
      break
    case 'daily':
      formCron.value = `${mm} ${hh} * * *`
      break
    case 'weekly':
      formCron.value = `${mm} ${hh} * * ${formWeekday.value}`
      break
  }
}

watch([formPreset, formTime, formWeekday], () => {
  if (formPreset.value !== 'custom') {
    updateCronFromPreset()
  }
})

let cronTimer: ReturnType<typeof setTimeout> | null = null
watch(
  formCron,
  (val) => {
    if (!showEditor.value) return
    if (cronTimer) clearTimeout(cronTimer)
    cronTimer = setTimeout(async () => {
      if (!val.trim()) {
        cronNextRuns.value = []
        cronError.value = 'Cron expression is required'
        return
      }
      try {
        const res = await api.validateCron(val.trim())
        cronNextRuns.value = res.nextRuns || []
        cronError.value = ''
      } catch (err) {
        cronNextRuns.value = []
        cronError.value = err instanceof Error ? err.message : String(err)
      }
    }, 250)
  },
  { immediate: false }
)

async function refreshAll() {
  loading.value = true
  try {
    const [schedRes, histRes] = await Promise.all([api.listSchedules(), api.listHistory()])
    schedules.value = schedRes.schedules || []
    history.value = histRes.history || []
  } catch (err) {
    toast.error('Failed to load schedules', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingId.value = null
  formName.value = ''
  formEnabled.value = true
  formPreset.value = 'daily'
  formTime.value = '02:00'
  formWeekday.value = '0'
  formCron.value = '0 2 * * *'
  formPaths.value = []
  formAccount.value = ''
  formUseGlobal.value = true
  formOptions.value = defaultOptions()
  cronError.value = ''
  showFolderPicker.value = false
  showEditor.value = true
}

function openEdit(s: Schedule) {
  editingId.value = s.id
  formName.value = s.name
  formEnabled.value = s.enabled
  formPreset.value = 'custom'
  formCron.value = s.cron
  formPaths.value = [...s.paths]
  formAccount.value = s.account || ''
  formUseGlobal.value = s.useGlobalSettings
  formOptions.value = { ...defaultOptions(), ...s.options }
  cronError.value = ''
  showFolderPicker.value = false
  showEditor.value = true
}

async function saveSchedule() {
  if (!formName.value.trim()) {
    toast.error('Please enter a schedule name')
    return
  }
  if (formPaths.value.length === 0) {
    toast.error('Please pick at least one folder to back up')
    return
  }
  if (cronError.value) {
    toast.error(cronError.value)
    return
  }

  saving.value = true
  try {
    const payload = {
      name: formName.value.trim(),
      enabled: formEnabled.value,
      cron: formCron.value.trim(),
      paths: formPaths.value,
      account: formAccount.value,
      useGlobalSettings: formUseGlobal.value,
      options: formOptions.value,
    }
    if (editingId.value) {
      await api.updateSchedule(editingId.value, payload)
      toast.success('Schedule updated')
    } else {
      await api.createSchedule(payload)
      toast.success('Schedule created')
    }
    showEditor.value = false
    await refreshAll()
  } catch (err) {
    toast.error('Failed to save schedule', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    saving.value = false
  }
}

async function toggleEnabled(s: Schedule, enabled: boolean) {
  try {
    await api.toggleSchedule(s.id, enabled)
    await refreshAll()
  } catch (err) {
    toast.error('Failed to update schedule', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

async function runNow(s: Schedule) {
  try {
    await api.runScheduleNow(s.id)
    toast.success(`Triggered "${s.name}"`)
  } catch (err) {
    toast.error('Cannot run schedule', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

async function deleteSchedule(s: Schedule) {
  try {
    await api.deleteSchedule(s.id)
    toast.success(`Deleted "${s.name}"`)
    await refreshAll()
  } catch (err) {
    toast.error('Failed to delete schedule', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

async function clearHistory() {
  try {
    await api.clearHistory()
    history.value = []
    toast.success('Run history cleared')
  } catch (err) {
    toast.error('Failed to clear history', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

function formatDate(iso?: string): string {
  if (!iso) return '--'
  return new Date(iso).toLocaleString()
}

function formatDuration(ms: number): string {
  if (ms < 1000) return `${ms}ms`
  const s = Math.floor(ms / 1000)
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  return `${m}m ${s % 60}s`
}

function statusBadgeClass(status: string): string {
  switch (status) {
    case 'success':
      return 'bg-emerald-500/15 text-emerald-400 border-emerald-500/30'
    case 'running':
      return 'bg-sky-500/15 text-sky-400 border-sky-500/30'
    case 'partial':
    case 'skipped':
    case 'cancelled':
      return 'bg-amber-500/15 text-amber-400 border-amber-500/30'
    case 'failed':
      return 'bg-red-500/15 text-red-400 border-red-500/30'
    default:
      return 'bg-muted text-muted-foreground border-border'
  }
}

const isEditingValid = computed(
  () => formName.value.trim().length > 0 && formPaths.value.length > 0 && !cronError.value
)

let unsubscribe: (() => void) | null = null
onMounted(() => {
  refreshAll()
  unsubscribe = uploadManager.onScheduleUpdated(() => {
    refreshAll()
  })
})
onUnmounted(() => {
  if (unsubscribe) unsubscribe()
})
</script>

<template>
  <div class="space-y-6">
    <!-- Schedules Header -->
    <div class="flex items-center justify-between gap-3">
      <div>
        <h2 class="flex items-center gap-2 text-lg font-semibold">
          <CalendarClock class="size-5 text-primary" />
          Scheduled Backups
        </h2>
        <p class="text-xs text-muted-foreground">
          Automatically back up NAS folders to Google Photos on a cron schedule.
        </p>
      </div>
      <Button
        type="button"
        size="sm"
        @click="openCreate"
      >
        <Plus class="size-4" />
        New Schedule
      </Button>
    </div>

    <!-- Schedule Editor -->
    <div
      v-if="showEditor"
      class="space-y-4 rounded-xl border bg-card p-4 shadow-sm"
    >
      <div class="flex items-center justify-between border-b pb-3">
        <h3 class="font-semibold">
          {{ editingId ? 'Edit Backup Schedule' : 'Create Backup Schedule' }}
        </h3>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          class="size-8"
          @click="showEditor = false"
        >
          <X class="size-4" />
        </Button>
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="grid gap-1.5">
          <Label for="sched-name">Schedule Name</Label>
          <Input
            id="sched-name"
            v-model="formName"
            placeholder="e.g. Nightly Camera Backup"
          />
        </div>

        <div class="grid gap-1.5">
          <Label for="sched-account">Google Account</Label>
          <select
            id="sched-account"
            v-model="formAccount"
            class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs"
          >
            <option value="">Use active account</option>
            <option
              v-for="acc in props.accounts"
              :key="acc"
              :value="acc"
            >
              {{ acc }}
            </option>
          </select>
        </div>
      </div>

      <!-- Folder Picker -->
      <div class="space-y-2">
        <div class="flex items-center justify-between">
          <Label>Folders to Back Up</Label>
          <Button
            type="button"
            variant="outline"
            size="sm"
            @click="showFolderPicker = !showFolderPicker"
          >
            <FolderOpen class="size-4" />
            {{ showFolderPicker ? 'Hide Folder Browser' : 'Pick Folders' }}
          </Button>
        </div>

        <div
          v-if="formPaths.length > 0"
          class="flex flex-wrap gap-1.5 rounded-lg border bg-muted/20 p-2"
        >
          <span
            v-for="p in formPaths"
            :key="p"
            class="inline-flex items-center gap-1 rounded-md bg-secondary px-2 py-0.5 text-xs"
          >
            {{ p }}
            <button
              type="button"
              class="rounded-full p-0.5 hover:bg-background/60"
              @click="formPaths = formPaths.filter((x) => x !== p)"
            >
              <X class="size-3" />
            </button>
          </span>
        </div>
        <p
          v-else
          class="text-xs text-muted-foreground"
        >
          No folders selected yet. Click "Pick Folders" to choose NAS directories.
        </p>

        <FolderBrowser
          v-if="showFolderPicker"
          :folders-only="true"
          :initial-selected="formPaths"
          action-label="Set Folders"
          :show-cancel="true"
          @confirm="
            (paths) => {
              formPaths = paths
              showFolderPicker = false
            }
          "
          @cancel="showFolderPicker = false"
        />
      </div>

      <!-- Frequency & Cron -->
      <div class="grid gap-3 rounded-lg border bg-muted/20 p-3">
        <div class="grid gap-3 sm:grid-cols-3">
          <div class="grid gap-1.5">
            <Label for="sched-preset">Frequency</Label>
            <select
              id="sched-preset"
              v-model="formPreset"
              class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm"
            >
              <option value="15m">Every 15 minutes</option>
              <option value="hourly">Every hour</option>
              <option value="6h">Every 6 hours</option>
              <option value="daily">Daily</option>
              <option value="weekly">Weekly</option>
              <option value="custom">Custom Cron</option>
            </select>
          </div>

          <div
            v-if="formPreset === 'daily' || formPreset === 'weekly'"
            class="grid gap-1.5"
          >
            <Label for="sched-time">Time</Label>
            <Input
              id="sched-time"
              v-model="formTime"
              type="time"
            />
          </div>

          <div
            v-if="formPreset === 'weekly'"
            class="grid gap-1.5"
          >
            <Label for="sched-weekday">Day of Week</Label>
            <select
              id="sched-weekday"
              v-model="formWeekday"
              class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm"
            >
              <option value="0">Sunday</option>
              <option value="1">Monday</option>
              <option value="2">Tuesday</option>
              <option value="3">Wednesday</option>
              <option value="4">Thursday</option>
              <option value="5">Friday</option>
              <option value="6">Saturday</option>
            </select>
          </div>

          <div class="grid gap-1.5">
            <Label for="sched-cron">Cron Expression</Label>
            <Input
              id="sched-cron"
              v-model="formCron"
              placeholder="0 2 * * *"
              @input="formPreset = 'custom'"
            />
          </div>
        </div>

        <p
          v-if="cronError"
          class="flex items-center gap-1.5 text-xs text-destructive"
        >
          <AlertCircle class="size-3.5" />
          {{ cronError }}
        </p>
        <div
          v-else-if="cronNextRuns.length > 0"
          class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground"
        >
          <Clock class="size-3.5" />
          <span>Next run:</span>
          <span class="text-foreground">{{ formatDate(cronNextRuns[0]) }}</span>
        </div>
      </div>

      <!-- Settings Inheritance -->
      <div class="space-y-3 rounded-lg border p-3">
        <div class="flex items-center justify-between">
          <div>
            <Label for="sched-global" class="cursor-pointer">Inherit Global Upload Settings</Label>
            <p class="text-xs text-muted-foreground">
              Turn off to customize threads, quality, recursive scan, or album for this schedule.
            </p>
          </div>
          <Switch
            id="sched-global"
            v-model="formUseGlobal"
          />
        </div>

        <div
          v-if="!formUseGlobal"
          class="grid gap-3 border-t pt-3 sm:grid-cols-2"
        >
          <div class="flex items-center justify-between">
            <Label class="text-xs">Recursive Scan</Label>
            <Switch v-model="formOptions.recursive" />
          </div>
          <div class="flex items-center justify-between">
            <Label class="text-xs">Use Quota (disable unlimited)</Label>
            <Switch v-model="formOptions.useQuota" />
          </div>
          <div class="flex items-center justify-between">
            <Label class="text-xs">Storage Saver Quality</Label>
            <Switch v-model="formOptions.saver" />
          </div>
          <div class="flex items-center justify-between">
            <Label class="text-xs">Force Upload</Label>
            <Switch v-model="formOptions.forceUpload" />
          </div>
          <div class="flex items-center justify-between">
            <Label class="text-xs">Pair Live Photos</Label>
            <Switch v-model="formOptions.pairLivePhotos" />
          </div>
          <div class="flex items-center justify-between">
            <Label class="text-xs">Auto Album per Folder</Label>
            <Switch v-model="formOptions.albumAutoMode" />
          </div>
          <div class="flex items-center justify-between">
            <Label class="text-xs text-destructive">Delete From Host</Label>
            <Switch v-model="formOptions.deleteFromHost" variant="destructive" />
          </div>
          <div class="flex items-center justify-between gap-2">
            <Label class="text-xs">Threads</Label>
            <Input
              v-model.number="formOptions.uploadThreads"
              type="number"
              min="1"
              max="16"
              class="h-8 w-20 text-xs"
            />
          </div>
          <div
            v-if="!formOptions.albumAutoMode"
            class="grid gap-1 sm:col-span-2"
          >
            <Label class="text-xs">Target Album Name / Key (optional)</Label>
            <Input
              v-model="formOptions.albumName"
              placeholder="Leave empty for no album"
              class="h-8 text-xs"
            />
          </div>
          <div class="grid gap-1 sm:col-span-2">
            <Label class="text-xs">Exclude Pattern (Regex)</Label>
            <Input
              v-model="formOptions.excludePattern"
              placeholder="e.g. \.tmp$|@eaDir"
              class="h-8 text-xs"
            />
          </div>
        </div>
      </div>

      <div class="flex items-center justify-between pt-1">
        <div class="flex items-center gap-2">
          <Switch id="sched-enabled" v-model="formEnabled" />
          <Label for="sched-enabled" class="cursor-pointer text-sm">Enabled</Label>
        </div>
        <div class="flex gap-2">
          <Button
            type="button"
            variant="ghost"
            @click="showEditor = false"
          >
            Cancel
          </Button>
          <Button
            type="button"
            :disabled="!isEditingValid || saving"
            @click="saveSchedule"
          >
            {{ saving ? 'Saving...' : editingId ? 'Save Changes' : 'Create Schedule' }}
          </Button>
        </div>
      </div>
    </div>

    <!-- Schedules List -->
    <div
      v-if="schedules.length === 0 && !loading"
      class="rounded-xl border border-dashed p-8 text-center text-sm text-muted-foreground"
    >
      No backup schedules yet. Click <strong>New Schedule</strong> to automate folder backups.
    </div>

    <div
      v-else
      class="grid gap-3"
    >
      <div
        v-for="s in schedules"
        :key="s.id"
        class="flex flex-col gap-3 rounded-xl border bg-card/60 p-4 sm:flex-row sm:items-center sm:justify-between"
      >
        <div class="min-w-0 space-y-1.5">
          <div class="flex flex-wrap items-center gap-2">
            <span class="font-semibold">{{ s.name }}</span>
            <span
              class="inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium capitalize"
              :class="statusBadgeClass(s.lastStatus)"
            >
              {{ s.lastStatus }}
            </span>
            <code class="rounded bg-muted px-1.5 py-0.5 text-[11px] text-muted-foreground">{{ s.cron }}</code>
          </div>
          <div class="flex flex-wrap gap-1.5">
            <span
              v-for="p in s.paths"
              :key="p"
              class="rounded bg-secondary/70 px-1.5 py-0.5 text-xs text-secondary-foreground"
            >
              {{ p }}
            </span>
          </div>
          <div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
            <span>Account: <strong class="text-foreground">{{ s.account || 'Active' }}</strong></span>
            <span v-if="s.enabled && s.nextRunAt">Next: {{ formatDate(s.nextRunAt) }}</span>
            <span v-if="s.lastRunAt">Last: {{ formatDate(s.lastRunAt) }}</span>
            <span v-if="s.lastSummary">{{ s.lastSummary }}</span>
          </div>
        </div>

        <div class="flex shrink-0 items-center gap-2">
          <Switch
            :model-value="s.enabled"
            @update:model-value="(val: boolean) => toggleEnabled(s, val)"
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            :disabled="props.isUploading"
            title="Run now"
            @click="runNow(s)"
          >
            <Play class="size-3.5" />
            Run
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            class="size-8"
            title="Edit"
            @click="openEdit(s)"
          >
            <Pencil class="size-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            class="size-8 text-destructive hover:text-destructive"
            title="Delete"
            @click="deleteSchedule(s)"
          >
            <Trash2 class="size-4" />
          </Button>
        </div>
      </div>
    </div>

    <!-- Run History -->
    <div class="space-y-3 pt-2">
      <div class="flex items-center justify-between">
        <h3 class="flex items-center gap-2 text-base font-semibold">
          <History class="size-4 text-muted-foreground" />
          Recent Backup History
        </h3>
        <Button
          v-if="history.length > 0"
          type="button"
          variant="ghost"
          size="sm"
          class="text-xs text-muted-foreground"
          @click="clearHistory"
        >
          Clear History
        </Button>
      </div>

      <div
        v-if="history.length === 0"
        class="rounded-xl border border-dashed p-6 text-center text-xs text-muted-foreground"
      >
        No backup runs recorded yet.
      </div>

      <div
        v-else
        class="divide-y rounded-xl border bg-card/40"
      >
        <div
          v-for="item in history"
          :key="item.id"
          class="flex flex-col gap-1.5 px-4 py-3 text-xs sm:flex-row sm:items-center sm:justify-between"
        >
          <div class="space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <CheckCircle2
                v-if="item.status === 'success'"
                class="size-3.5 text-emerald-400"
              />
              <AlertCircle
                v-else
                class="size-3.5 text-amber-400"
              />
              <span class="font-medium text-sm">
                {{ item.scheduleName || (item.source === 'browser' ? 'Browser Upload' : 'Manual Folder Upload') }}
              </span>
              <span
                class="rounded-full border px-2 py-0.5 text-[10px] capitalize"
                :class="statusBadgeClass(item.status)"
              >
                {{ item.status }}
              </span>
            </div>
            <p class="text-muted-foreground">
              {{ item.message }} · {{ formatDuration(item.durationMs) }}
              <span v-if="item.account"> · {{ item.account }}</span>
            </p>
          </div>
          <div class="text-muted-foreground sm:text-right">
            {{ formatDate(item.startedAt) }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
