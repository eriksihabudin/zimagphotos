<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useColorMode } from '@vueuse/core'
import { toast } from 'vue-sonner'
import {
  UserPlus,
  Upload as UploadIcon,
  CalendarClock,
  Settings as SettingsIcon,
  FolderOpen,
  CloudUpload,
  CheckCircle2,
  AlertTriangle,
  Copy,
  RotateCcw,
} from '@lucide/vue'
import { api } from '@/api/client'
import { TooltipProvider } from '@/components/ui/tooltip'
import Button from './components/ui/button/Button.vue'
import { Input } from './components/ui/input'
import { Label } from './components/ui/label'
import { Switch } from './components/ui/switch'
import GoogleAccountSelect from './components/GoogleAccountSelect.vue'
import GoogleAuthSetup from './components/GoogleAuthSetup.vue'
import FolderBrowser from './components/FolderBrowser.vue'
import SchedulesPanel from './components/SchedulesPanel.vue'
import SettingsPanel from './SettingsPanel.vue'
import Upload from './Upload.vue'
import Toaster from './components/ui/sonner/Sonner.vue'
import { uploadManager } from './utils/UploadManager'
import './index.css'

useColorMode().value = 'dark'

type Tab = 'upload' | 'schedules' | 'settings'
const activeTab = ref<Tab>('upload')

const { state: uploadState } = uploadManager
const appVersion = ref('')
const selectedOption = ref('')
const options = ref<string[]>([])
const accountNeedsTokenBinding = ref<Record<string, boolean>>({})
const tokenBindingEmail = ref('')
const isExtractingTokenBinding = ref(false)
const isAccountSetupOpen = ref(false)
const removingAccount = ref('')

// Upload options for current manual run
const albumAutoMode = ref(false)
const albumName = ref('')
const isDragOver = ref(false)
const fileInputRef = ref<HTMLInputElement | null>(null)
const copyButtonText = ref('Copy as JSON')
const isStartingUpload = ref(false)

const hasCompletedResults = computed(() => {
  const r = uploadState.results
  return (
    !uploadState.isUploading &&
    (r.success.length > 0 || r.fail.length > 0 || r.skipped.length > 0 || r.warnings.length > 0)
  )
})

watch(selectedOption, async (newValue) => {
  if (newValue) {
    try {
      await api.selectAccount(newValue)
      tokenBindingEmail.value = accountNeedsTokenBinding.value[newValue] ? newValue : ''
    } catch (error) {
      toast.error('Failed to update selected account', {
        description: error instanceof Error ? error.message : String(error),
      })
    }
  } else {
    tokenBindingEmail.value = ''
  }
})

async function refreshCredentials() {
  try {
    const state = await api.getAccounts()
    const nextNeedsTokenBinding: Record<string, boolean> = {}
    const nextOptions = state.accounts.map((account) => {
      nextNeedsTokenBinding[account.email] = account.needsTokenBinding
      return account.email
    })

    accountNeedsTokenBinding.value = nextNeedsTokenBinding
    options.value = nextOptions
    selectedOption.value = state.selected || ''
    if (state.selected) {
      tokenBindingEmail.value = nextNeedsTokenBinding[state.selected] ? state.selected : ''
    } else {
      tokenBindingEmail.value = ''
    }
  } catch (error) {
    toast.error('Could not refresh Google accounts', {
      description: error instanceof Error ? error.message : String(error),
    })
  }
}

async function addTokenBindingAliasFromADB() {
  if (!tokenBindingEmail.value) return
  isExtractingTokenBinding.value = true
  try {
    await api.addTokenBindingFromADB(tokenBindingEmail.value)
    await refreshCredentials()
    tokenBindingEmail.value = ''
    toast.success('Token binding key added.')
  } catch (error) {
    toast.error('Failed to add token binding key', {
      description: error instanceof Error ? error.message : String(error),
    })
  } finally {
    isExtractingTokenBinding.value = false
  }
}

async function removeCredentials(email: string) {
  removingAccount.value = email
  try {
    await api.removeAccount(email)
    await refreshCredentials()
    toast.success(`Removed ${email}`)
  } catch (error) {
    toast.error('Failed to remove account', {
      description: error instanceof Error ? error.message : String(error),
    })
  } finally {
    removingAccount.value = ''
  }
}

async function handleFolderUpload(paths: string[]) {
  if (paths.length === 0) return
  if (!selectedOption.value) {
    toast.error('Please add and select a Google account first.')
    isAccountSetupOpen.value = true
    return
  }
  isStartingUpload.value = true
  try {
    await api.startUpload({
      paths,
      account: selectedOption.value,
      albumAutoMode: albumAutoMode.value,
      albumName: albumAutoMode.value ? '' : albumName.value.trim(),
    })
  } catch (error) {
    toast.error('Failed to start upload', {
      description: error instanceof Error ? error.message : String(error),
    })
  } finally {
    isStartingUpload.value = false
  }
}

async function handleBrowserFiles(fileList: FileList | null) {
  if (!fileList || fileList.length === 0) return
  if (!selectedOption.value) {
    toast.error('Please add and select a Google account first.')
    isAccountSetupOpen.value = true
    return
  }
  const files = Array.from(fileList)
  isStartingUpload.value = true
  try {
    await api.uploadBrowserFiles(
      files,
      albumAutoMode.value ? '' : albumName.value.trim(),
      albumAutoMode.value
    )
  } catch (error) {
    toast.error('Failed to upload browser files', {
      description: error instanceof Error ? error.message : String(error),
    })
  } finally {
    isStartingUpload.value = false
    if (fileInputRef.value) {
      fileInputRef.value.value = ''
    }
  }
}

function onDrop(e: DragEvent) {
  e.preventDefault()
  isDragOver.value = false
  handleBrowserFiles(e.dataTransfer?.files || null)
}

async function handleCopyJson() {
  const ok = await uploadManager.copyResultsAsJson()
  if (ok) {
    copyButtonText.value = 'Copied!'
    setTimeout(() => {
      copyButtonText.value = 'Copy as JSON'
    }, 2000)
  } else {
    toast.error('Failed to copy results')
  }
}

onMounted(async () => {
  try {
    const [info, prefs] = await Promise.all([api.getInfo(), api.getSettings()])
    appVersion.value = info.version
    albumAutoMode.value = prefs.albumAutoMode || false
    albumName.value = prefs.albumName || ''
  } catch {
    // Non-fatal
  }
  await refreshCredentials()
})
</script>

<template>
  <TooltipProvider>
    <Toaster position="top-right" />

    <div class="min-h-screen bg-background text-foreground">
      <!-- Top Bar -->
      <header class="sticky top-0 z-30 border-b bg-background/85 backdrop-blur">
        <div class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-4 py-3">
          <div class="flex items-center gap-2.5">
            <img
              src="/icon.png"
              alt="ZimaGPhotos"
              class="size-8 rounded-lg shadow-sm"
            />
            <div>
              <div class="flex items-center gap-2">
                <h1 class="text-base font-bold leading-none">ZimaGPhotos</h1>
                <span
                  v-if="appVersion"
                  class="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground"
                >
                  v{{ appVersion }}
                </span>
                <span
                  class="size-2 rounded-full"
                  :class="uploadState.connected ? 'bg-emerald-500' : 'bg-amber-500'"
                  :title="uploadState.connected ? 'Live updates connected' : 'Reconnecting...'"
                />
              </div>
              <p class="text-[11px] text-muted-foreground">Google Photos NAS Backup</p>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <div class="w-56">
              <GoogleAccountSelect
                v-model="selectedOption"
                :options="options"
                :removing-account="removingAccount"
                @item-removed="removeCredentials"
                @add="isAccountSetupOpen = true"
              />
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              @click="isAccountSetupOpen = true"
            >
              <UserPlus class="size-4" />
              Add Account
            </Button>
          </div>
        </div>

        <!-- Navigation Tabs -->
        <div class="mx-auto flex max-w-5xl gap-1 px-4">
          <button
            type="button"
            class="flex items-center gap-2 border-b-2 px-3 py-2 text-sm font-medium transition-colors"
            :class="
              activeTab === 'upload'
                ? 'border-primary text-foreground'
                : 'border-transparent text-muted-foreground hover:text-foreground'
            "
            @click="activeTab = 'upload'"
          >
            <UploadIcon class="size-4" />
            Upload
            <span
              v-if="uploadState.isUploading"
              class="inline-flex size-2 animate-pulse rounded-full bg-sky-400"
            />
          </button>

          <button
            type="button"
            class="flex items-center gap-2 border-b-2 px-3 py-2 text-sm font-medium transition-colors"
            :class="
              activeTab === 'schedules'
                ? 'border-primary text-foreground'
                : 'border-transparent text-muted-foreground hover:text-foreground'
            "
            @click="activeTab = 'schedules'"
          >
            <CalendarClock class="size-4" />
            Schedules &amp; History
          </button>

          <button
            type="button"
            class="flex items-center gap-2 border-b-2 px-3 py-2 text-sm font-medium transition-colors"
            :class="
              activeTab === 'settings'
                ? 'border-primary text-foreground'
                : 'border-transparent text-muted-foreground hover:text-foreground'
            "
            @click="activeTab = 'settings'"
          >
            <SettingsIcon class="size-4" />
            Settings
          </button>
        </div>
      </header>

      <!-- Main Content -->
      <main class="mx-auto max-w-5xl px-4 py-6">
        <!-- Token binding warning if needed -->
        <div
          v-if="tokenBindingEmail"
          class="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-xs text-amber-200"
        >
          <span>
            Account <strong>{{ tokenBindingEmail }}</strong> requires a token binding key (ADB root).
          </span>
          <Button
            type="button"
            size="sm"
            variant="outline"
            :disabled="isExtractingTokenBinding"
            @click="addTokenBindingAliasFromADB"
          >
            {{ isExtractingTokenBinding ? 'Reading ADB...' : 'Read from ADB' }}
          </Button>
        </div>

        <!-- UPLOAD TAB -->
        <div
          v-show="activeTab === 'upload'"
          class="space-y-6"
        >
          <!-- Active Upload Progress -->
          <div
            v-if="uploadState.isUploading"
            class="rounded-xl border bg-card p-2 shadow-sm"
          >
            <Upload />
          </div>

          <!-- Post-upload Summary -->
          <div
            v-else-if="hasCompletedResults"
            class="space-y-4 rounded-xl border bg-card p-5 shadow-sm"
          >
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="flex items-center gap-2.5">
                <CheckCircle2
                  v-if="uploadState.results.fail.length === 0"
                  class="size-5 text-emerald-400"
                />
                <AlertTriangle
                  v-else
                  class="size-5 text-amber-400"
                />
                <div>
                  <h2 class="font-semibold">Upload Complete</h2>
                  <p class="text-xs text-muted-foreground">
                    {{ uploadState.results.success.length }} uploaded ·
                    {{ uploadState.results.skipped.length }} skipped ·
                    {{ uploadState.results.fail.length }} failed
                  </p>
                </div>
              </div>
              <div class="flex gap-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  @click="handleCopyJson"
                >
                  <Copy class="size-3.5" />
                  {{ copyButtonText }}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  @click="uploadManager.resetUploadResults()"
                >
                  <RotateCcw class="size-3.5" />
                  New Upload
                </Button>
              </div>
            </div>

            <div
              v-if="uploadState.results.fail.length > 0"
              class="max-h-40 overflow-y-auto rounded-lg border border-red-500/30 bg-red-500/10 p-3 text-xs text-red-200 space-y-1"
            >
              <div
                v-for="(f, i) in uploadState.results.fail"
                :key="i"
              >
                {{ f }}
              </div>
            </div>
          </div>

          <!-- Upload Sources (when idle) -->
          <div
            v-if="!uploadState.isUploading"
            class="space-y-5"
          >
            <!-- Album Options Bar -->
            <div class="flex flex-wrap items-center gap-4 rounded-xl border bg-card/50 p-4">
              <div class="flex items-center gap-2">
                <Switch
                  id="upload-album-auto"
                  v-model="albumAutoMode"
                />
                <Label for="upload-album-auto" class="cursor-pointer text-sm">
                  Auto Album per Folder
                </Label>
              </div>
              <div
                v-if="!albumAutoMode"
                class="flex flex-1 items-center gap-2 min-w-56"
              >
                <Label for="upload-album-name" class="shrink-0 text-xs text-muted-foreground">
                  Album (optional):
                </Label>
                <Input
                  id="upload-album-name"
                  v-model="albumName"
                  placeholder="Album name or key"
                  class="h-8 text-sm"
                />
              </div>
            </div>

            <!-- NAS Folder Browser -->
            <div class="space-y-2">
              <h2 class="flex items-center gap-2 text-base font-semibold">
                <FolderOpen class="size-4 text-amber-400" />
                Select Folders or Files from NAS
              </h2>
              <FolderBrowser
                action-label="Upload Selected"
                @confirm="handleFolderUpload"
              />
            </div>

            <!-- Browser Drag & Drop Zone -->
            <div
              class="flex flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed p-6 text-center transition-colors cursor-pointer"
              :class="isDragOver ? 'border-primary bg-primary/10' : 'border-border hover:border-muted-foreground/60'"
              @dragover.prevent="isDragOver = true"
              @dragleave="isDragOver = false"
              @drop="onDrop"
              @click="fileInputRef?.click()"
            >
              <input
                ref="fileInputRef"
                type="file"
                multiple
                accept="image/*,video/*"
                class="hidden"
                @change="(e) => handleBrowserFiles((e.target as HTMLInputElement).files)"
              />
              <CloudUpload class="size-7 text-muted-foreground" />
              <p class="text-sm font-medium">
                Or drag &amp; drop photos/videos from your computer here
              </p>
              <p class="text-xs text-muted-foreground">
                Files will be uploaded through your browser and automatically cleaned up after transfer.
              </p>
            </div>
          </div>
        </div>

        <!-- SCHEDULES TAB -->
        <div v-show="activeTab === 'schedules'">
          <SchedulesPanel
            :accounts="options"
            :is-uploading="uploadState.isUploading"
          />
        </div>

        <!-- SETTINGS TAB -->
        <div
          v-show="activeTab === 'settings'"
          class="mx-auto max-w-xl rounded-xl border bg-card/50 p-5"
        >
          <h2 class="mb-4 text-lg font-semibold">Upload &amp; Connection Settings</h2>
          <SettingsPanel />
        </div>
      </main>
    </div>

    <GoogleAuthSetup
      v-model:open="isAccountSetupOpen"
      @account-added="refreshCredentials"
    />
  </TooltipProvider>
</template>
