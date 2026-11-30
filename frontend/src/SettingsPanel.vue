<script setup lang="ts">
import { nextTick, ref, onMounted, watch } from 'vue'
import { toast } from 'vue-sonner'
import { api, type Preferences } from '@/api/client'
import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { Info } from '@lucide/vue'
import {
  NumberField,
  NumberFieldContent,
  NumberFieldDecrement,
  NumberFieldIncrement,
  NumberFieldInput,
} from '@/components/ui/number-field'

const settings = ref<Preferences>({
  proxy: '',
  useQuota: false,
  saver: false,
  recursive: false,
  forceUpload: false,
  pairLivePhotos: false,
  skipIncompleteLivePhotos: true,
  updateExistingPhotosToLive: false,
  deleteFromHost: false,
  disableUnsupportedFilesFilter: false,
  setDateFromFilename: false,
  excludePattern: '',
  uploadThreads: 3,
  albumName: '',
  albumAutoMode: false,
})

const isHydrating = ref(true)
let saveTimer: ReturnType<typeof setTimeout> | null = null

type BooleanSetting =
  | 'useQuota'
  | 'saver'
  | 'recursive'
  | 'forceUpload'
  | 'pairLivePhotos'
  | 'skipIncompleteLivePhotos'
  | 'updateExistingPhotosToLive'
  | 'deleteFromHost'
  | 'disableUnsupportedFilesFilter'
  | 'setDateFromFilename'

const toggleSetting = (setting: BooleanSetting, enabled = true) => {
  if (!enabled) return
  settings.value[setting] = !settings.value[setting]
}

onMounted(async () => {
  try {
    const config = await api.getSettings()
    settings.value = {
      proxy: config.proxy || '',
      useQuota: config.useQuota || false,
      saver: config.saver || false,
      recursive: config.recursive || false,
      forceUpload: config.forceUpload || false,
      pairLivePhotos: config.pairLivePhotos || false,
      skipIncompleteLivePhotos: config.skipIncompleteLivePhotos ?? true,
      updateExistingPhotosToLive: config.updateExistingPhotosToLive || false,
      deleteFromHost: config.deleteFromHost || false,
      disableUnsupportedFilesFilter: config.disableUnsupportedFilesFilter || false,
      setDateFromFilename: config.setDateFromFilename || false,
      excludePattern: config.excludePattern || '',
      uploadThreads: config.uploadThreads || 3,
      albumName: config.albumName || '',
      albumAutoMode: config.albumAutoMode || false,
    }
  } catch (error) {
    toast.error('Failed to load settings', {
      description: error instanceof Error ? error.message : String(error),
    })
  } finally {
    await nextTick()
    isHydrating.value = false
  }
})

watch(
  () => settings.value.pairLivePhotos,
  (newValue) => {
    if (isHydrating.value) return
    if (newValue && !settings.value.skipIncompleteLivePhotos) {
      settings.value.skipIncompleteLivePhotos = true
    }
  }
)

watch(
  settings,
  () => {
    if (isHydrating.value) return
    if (saveTimer) clearTimeout(saveTimer)
    saveTimer = setTimeout(async () => {
      try {
        await api.updateSettings(settings.value)
      } catch (error) {
        toast.error('Failed to save settings', {
          description: error instanceof Error ? error.message : String(error),
        })
      }
    }, 200)
  },
  { deep: true }
)
</script>

<template>
  <div class="grid gap-4">
    <div class="flex items-center justify-between">
      <Label
        for="upload-threads"
        class="cursor-pointer"
      >Upload Threads</Label>
      <NumberField
        id="upload-threads"
        v-model="settings.uploadThreads"
        :default-value="3"
        :min="1"
        :max="16"
        class="w-28"
      >
        <NumberFieldContent>
          <NumberFieldDecrement />
          <NumberFieldInput />
          <NumberFieldIncrement />
        </NumberFieldContent>
      </NumberField>
    </div>

    <div class="flex items-center justify-between">
      <Label
        for="use-quota"
        class="size-full cursor-pointer"
      >Use Quota (disable unlimited Pixel upload)</Label>
      <Switch
        id="use-quota"
        v-model="settings.useQuota"
      />
    </div>

    <div class="flex items-center justify-between">
      <Label
        for="saver"
        class="size-full cursor-pointer"
      >Storage Saver Quality</Label>
      <Switch
        id="saver"
        v-model="settings.saver"
      />
    </div>

    <div class="flex items-center justify-between">
      <Label
        for="recursive"
        class="size-full cursor-pointer"
      >Recursive Folder Scan</Label>
      <Switch
        id="recursive"
        v-model="settings.recursive"
      />
    </div>

    <div class="flex items-center justify-between">
      <Label
        for="force-upload"
        class="size-full cursor-pointer"
      >Force Upload (skip duplicate check)</Label>
      <Switch
        id="force-upload"
        v-model="settings.forceUpload"
      />
    </div>

    <div class="flex items-center justify-between">
      <div
        class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 pr-4"
        @click.self="toggleSetting('pairLivePhotos')"
      >
        <Label
          for="pair-live-photos"
          class="cursor-pointer"
        >Pair Apple Live Photos</Label>
        <Tooltip>
          <TooltipTrigger as-child>
            <button
              type="button"
              class="inline-flex size-5 shrink-0 cursor-help items-center justify-center rounded-full text-muted-foreground hover:text-foreground"
              aria-label="About Pair Apple Live Photos"
            >
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-72">
            Identify Apple Live Photo image and MOV pairs via embedded metadata and upload them as one item.
          </TooltipContent>
        </Tooltip>
      </div>
      <Switch
        id="pair-live-photos"
        v-model="settings.pairLivePhotos"
      />
    </div>

    <div
      class="flex items-center justify-between pl-4 transition-opacity"
      :class="settings.pairLivePhotos ? 'opacity-100' : 'opacity-45'"
    >
      <div
        class="flex min-w-0 flex-1 items-center gap-1.5 pr-4"
        :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        @click.self="toggleSetting('skipIncompleteLivePhotos', settings.pairLivePhotos)"
      >
        <Label
          for="skip-incomplete-live-photos"
          :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        >Skip Incomplete Live Photos</Label>
      </div>
      <Switch
        id="skip-incomplete-live-photos"
        v-model="settings.skipIncompleteLivePhotos"
        :disabled="!settings.pairLivePhotos"
      />
    </div>

    <div
      class="flex items-center justify-between pl-4 transition-opacity"
      :class="settings.pairLivePhotos ? 'opacity-100' : 'opacity-45'"
    >
      <div
        class="flex min-w-0 flex-1 items-center gap-1.5 pr-4"
        :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        @click.self="toggleSetting('updateExistingPhotosToLive', settings.pairLivePhotos)"
      >
        <Label
          for="update-existing-photos-to-live"
          :class="settings.pairLivePhotos ? 'cursor-pointer' : 'cursor-not-allowed'"
        >Update Existing Photos to Live Photos</Label>
      </div>
      <Switch
        id="update-existing-photos-to-live"
        v-model="settings.updateExistingPhotosToLive"
        :disabled="!settings.pairLivePhotos"
      />
    </div>

    <div class="flex items-center justify-between">
      <Label
        for="filter-unsupported"
        class="size-full cursor-pointer"
      >Disable Unsupported Files Filter</Label>
      <Switch
        id="filter-unsupported"
        v-model="settings.disableUnsupportedFilesFilter"
      />
    </div>

    <div class="flex items-center justify-between">
      <Label
        for="set-date-from-filename"
        class="size-full cursor-pointer"
      >Set Upload Date from Filename</Label>
      <Switch
        id="set-date-from-filename"
        v-model="settings.setDateFromFilename"
      />
    </div>

    <div class="flex items-center justify-between">
      <Label
        for="delete-host"
        class="size-full cursor-pointer text-destructive"
      >Delete From Host After Upload</Label>
      <Switch
        id="delete-host"
        v-model="settings.deleteFromHost"
        variant="destructive"
      />
    </div>

    <div class="grid gap-1.5 pt-1">
      <Label for="exclude-pattern">Exclude Pattern (Regex)</Label>
      <Input
        id="exclude-pattern"
        v-model="settings.excludePattern"
        type="text"
        placeholder="e.g. \.tmp$|@eaDir|Thumbs\.db"
      />
    </div>

    <div class="grid gap-1.5">
      <Label for="proxy-url">Proxy URL (optional)</Label>
      <Input
        id="proxy-url"
        v-model="settings.proxy"
        type="text"
        placeholder="http://127.0.0.1:8080 or socks5://..."
      />
    </div>
  </div>
</template>
