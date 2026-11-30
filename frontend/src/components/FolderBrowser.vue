<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, type FSEntry, type RootInfo } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Folder,
  FileImage,
  Film,
  File as FileIcon,
  ArrowUp,
  RefreshCw,
  Check,
  X,
  HardDrive,
  Eye,
  EyeOff,
  Play,
} from '@lucide/vue'
import {
  getMediaPreviewUrl,
  isPreviewableImage,
  isPreviewableVideo,
} from '@/lib/mediaPreview'
import { toast } from 'vue-sonner'

const props = withDefaults(
  defineProps<{
    foldersOnly?: boolean
    initialSelected?: string[]
    actionLabel?: string
    showCancel?: boolean
  }>(),
  {
    foldersOnly: false,
    initialSelected: () => [],
    actionLabel: 'Use Selected',
    showCancel: false,
  }
)

const emit = defineEmits<{
  (e: 'confirm', paths: string[]): void
  (e: 'cancel'): void
  (e: 'update:selected', paths: string[]): void
}>()

const roots = ref<RootInfo[]>([])
const currentPath = ref('')
const parentPath = ref<string | undefined>(undefined)
const entries = ref<FSEntry[]>([])
const loading = ref(false)
const showHidden = ref(false)
const search = ref('')
const selectedPaths = ref<string[]>([...props.initialSelected])
const failedPreviews = ref<Set<string>>(new Set())
const previewEntry = ref<FSEntry | null>(null)

function markPreviewFailed(path: string) {
  const next = new Set(failedPreviews.value)
  next.add(path)
  failedPreviews.value = next
}

function canPreviewThumb(entry: FSEntry): boolean {
  if (!entry.isMedia || failedPreviews.value.has(entry.path)) return false
  return isPreviewableImage(entry.name) || isPreviewableVideo(entry.name)
}

function openPreview(entry: FSEntry) {
  if (!canPreviewThumb(entry)) return
  previewEntry.value = entry
}

const visibleEntries = computed(() => {
  const q = search.value.trim().toLowerCase()
  return entries.value.filter((entry) => {
    if (props.foldersOnly && !entry.isDir) return false
    if (q && !entry.name.toLowerCase().includes(q)) return false
    return true
  })
})

const breadcrumbs = computed(() => {
  if (!currentPath.value) return []
  const parts = currentPath.value.split('/').filter(Boolean)
  const crumbs: { label: string; path: string }[] = []
  let acc = ''
  for (const part of parts) {
    acc += '/' + part
    crumbs.push({ label: part, path: acc })
  }
  return crumbs
})

function isSelected(path: string): boolean {
  return selectedPaths.value.includes(path)
}

function toggleSelect(path: string) {
  const idx = selectedPaths.value.indexOf(path)
  if (idx >= 0) {
    selectedPaths.value.splice(idx, 1)
  } else {
    selectedPaths.value.push(path)
  }
  emit('update:selected', [...selectedPaths.value])
}

function addCurrentFolder() {
  if (!currentPath.value) return
  if (!selectedPaths.value.includes(currentPath.value)) {
    selectedPaths.value.push(currentPath.value)
    emit('update:selected', [...selectedPaths.value])
  }
}

function removeSelected(path: string) {
  selectedPaths.value = selectedPaths.value.filter((p) => p !== path)
  emit('update:selected', [...selectedPaths.value])
}

async function loadRoots() {
  try {
    const res = await api.getFSRoots()
    roots.value = res.roots || []
    if (roots.value.length > 0 && !currentPath.value) {
      await navigate(roots.value[0].path)
    }
  } catch (err) {
    toast.error('Failed to load storage roots', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

async function navigate(path: string) {
  loading.value = true
  try {
    const res = await api.listFS(path, showHidden.value)
    currentPath.value = res.path
    parentPath.value = res.parent
    entries.value = res.entries || []
  } catch (err) {
    toast.error('Cannot open folder', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    loading.value = false
  }
}

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let i = -1
  let v = bytes
  do {
    v /= 1024
    i++
  } while (v >= 1024 && i < units.length - 1)
  return `${v.toFixed(1)} ${units[i]}`
}

onMounted(() => {
  loadRoots()
})
</script>

<template>
  <div class="flex flex-col gap-3 rounded-xl border bg-card/50 p-3.5">
    <!-- Roots bar -->
    <div class="flex flex-wrap items-center gap-1.5">
      <span class="mr-1 flex items-center gap-1 text-xs font-medium text-muted-foreground">
        <HardDrive class="size-3.5" />
        Storage:
      </span>
      <Button
        v-for="r in roots"
        :key="r.path"
        type="button"
        size="sm"
        :variant="currentPath.startsWith(r.path) ? 'secondary' : 'ghost'"
        class="h-7 px-2.5 text-xs"
        @click="navigate(r.path)"
      >
        {{ r.name }}
      </Button>
    </div>

    <!-- Toolbar -->
    <div class="flex flex-wrap items-center gap-2">
      <Button
        type="button"
        variant="outline"
        size="icon"
        class="size-8 shrink-0"
        :disabled="!parentPath || loading"
        title="Parent folder"
        @click="parentPath && navigate(parentPath)"
      >
        <ArrowUp class="size-4" />
      </Button>

      <div class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto rounded-md border bg-background/60 px-2.5 py-1 text-xs">
        <button
          v-for="(crumb, idx) in breadcrumbs"
          :key="crumb.path"
          type="button"
          class="shrink-0 rounded px-1 py-0.5 hover:bg-muted"
          :class="idx === breadcrumbs.length - 1 ? 'font-semibold text-foreground' : 'text-muted-foreground'"
          @click="navigate(crumb.path)"
        >
          /{{ crumb.label }}
        </button>
      </div>

      <Button
        type="button"
        variant="outline"
        size="icon"
        class="size-8 shrink-0"
        :title="showHidden ? 'Hide dotfiles' : 'Show hidden files'"
        @click="showHidden = !showHidden; currentPath && navigate(currentPath)"
      >
        <Eye v-if="showHidden" class="size-4" />
        <EyeOff v-else class="size-4" />
      </Button>

      <Button
        type="button"
        variant="outline"
        size="icon"
        class="size-8 shrink-0"
        :disabled="loading"
        title="Refresh"
        @click="currentPath && navigate(currentPath)"
      >
        <RefreshCw class="size-4" :class="loading && 'animate-spin'" />
      </Button>
    </div>

    <!-- Search + quick select current -->
    <div class="flex items-center gap-2">
      <Input
        v-model="search"
        type="text"
        placeholder="Filter folders or files..."
        class="h-8 text-xs"
      />
      <Button
        type="button"
        variant="secondary"
        size="sm"
        class="h-8 shrink-0 text-xs"
        :disabled="!currentPath"
        @click="addCurrentFolder"
      >
        + Select Current Folder
      </Button>
    </div>

    <!-- Directory listing -->
    <div class="max-h-64 min-h-44 overflow-y-auto rounded-lg border bg-background/40 divide-y divide-border/50">
      <div
        v-if="loading && entries.length === 0"
        class="flex h-40 items-center justify-center text-xs text-muted-foreground"
      >
        Loading directory...
      </div>
      <div
        v-else-if="visibleEntries.length === 0"
        class="flex h-40 items-center justify-center text-xs text-muted-foreground"
      >
        No matching items in this folder.
      </div>
      <div
        v-for="entry in visibleEntries"
        :key="entry.path"
        class="flex items-center gap-2.5 px-3 py-2 text-sm transition-colors hover:bg-muted/40"
      >
        <button
          type="button"
          class="flex size-4 shrink-0 items-center justify-center rounded border transition-colors"
          :class="
            isSelected(entry.path)
              ? 'border-primary bg-primary text-primary-foreground'
              : 'border-muted-foreground/40 hover:border-primary'
          "
          @click="toggleSelect(entry.path)"
        >
          <Check v-if="isSelected(entry.path)" class="size-3" />
        </button>

        <button
          v-if="entry.isDir"
          type="button"
          class="flex min-w-0 flex-1 items-center gap-2 text-left"
          @click="navigate(entry.path)"
        >
          <Folder class="size-4 shrink-0 text-amber-400" />
          <span class="truncate font-medium hover:underline">{{ entry.name }}</span>
        </button>

        <div
          v-else
          class="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5"
          @click="toggleSelect(entry.path)"
        >
          <button
            v-if="canPreviewThumb(entry)"
            type="button"
            class="relative flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-md border bg-muted/40 hover:ring-2 hover:ring-primary/50"
            title="Click to preview"
            @click.stop="openPreview(entry)"
          >
            <img
              v-if="isPreviewableImage(entry.name)"
              :src="getMediaPreviewUrl(entry.path, true)"
              :alt="entry.name"
              loading="lazy"
              class="size-full object-cover"
              @error="markPreviewFailed(entry.path)"
            />
            <template v-else-if="isPreviewableVideo(entry.name)">
              <video
                :src="getMediaPreviewUrl(entry.path, true)"
                muted
                playsinline
                preload="metadata"
                class="size-full object-cover"
                @error="markPreviewFailed(entry.path)"
              />
              <span class="absolute inset-0 flex items-center justify-center bg-black/30">
                <Play class="size-3.5 fill-white text-white" />
              </span>
            </template>
          </button>
          <Film
            v-else-if="isPreviewableVideo(entry.name)"
            class="size-4 shrink-0 text-sky-400"
          />
          <FileImage
            v-else-if="entry.isMedia"
            class="size-4 shrink-0 text-sky-400"
          />
          <FileIcon
            v-else
            class="size-4 shrink-0 text-muted-foreground"
          />
          <span class="truncate">{{ entry.name }}</span>
          <span class="ml-auto shrink-0 text-xs text-muted-foreground tabular-nums">
            {{ formatSize(entry.size) }}
          </span>
        </div>
      </div>
    </div>

    <!-- Selected paths chips -->
    <div
      v-if="selectedPaths.length > 0"
      class="flex flex-wrap items-center gap-1.5 rounded-lg border bg-muted/20 p-2"
    >
      <span class="text-xs font-medium text-muted-foreground">
        Selected ({{ selectedPaths.length }}):
      </span>
      <span
        v-for="p in selectedPaths"
        :key="p"
        class="inline-flex items-center gap-1 rounded-md bg-secondary px-2 py-0.5 text-xs"
      >
        <span class="max-w-60 truncate" :title="p">{{ p }}</span>
        <button
          type="button"
          class="rounded-full p-0.5 hover:bg-background/60"
          @click="removeSelected(p)"
        >
          <X class="size-3" />
        </button>
      </span>
    </div>

    <!-- Action footer -->
    <div class="flex items-center justify-end gap-2">
      <Button
        v-if="showCancel"
        type="button"
        variant="ghost"
        size="sm"
        @click="emit('cancel')"
      >
        Cancel
      </Button>
      <Button
        type="button"
        size="sm"
        :disabled="selectedPaths.length === 0"
        @click="emit('confirm', [...selectedPaths])"
      >
        {{ actionLabel }} ({{ selectedPaths.length }})
      </Button>
    </div>

    <!-- Lightbox preview modal -->
    <div
      v-if="previewEntry"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4 backdrop-blur-sm"
      @click="previewEntry = null"
    >
      <div
        class="relative flex max-h-[85vh] max-w-2xl flex-col overflow-hidden rounded-xl border bg-card shadow-2xl"
        @click.stop
      >
        <div class="flex items-center justify-between gap-3 border-b px-3.5 py-2.5">
          <div class="min-w-0">
            <p class="truncate text-sm font-medium">{{ previewEntry.name }}</p>
            <p class="text-xs text-muted-foreground">{{ formatSize(previewEntry.size) }}</p>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            class="size-7 shrink-0"
            @click="previewEntry = null"
          >
            <X class="size-4" />
          </Button>
        </div>
        <div class="flex items-center justify-center bg-black/40 p-2">
          <img
            v-if="isPreviewableImage(previewEntry.name)"
            :src="getMediaPreviewUrl(previewEntry.path, false)"
            :alt="previewEntry.name"
            class="max-h-[70vh] max-w-full rounded object-contain"
          />
          <video
            v-else-if="isPreviewableVideo(previewEntry.name)"
            :src="getMediaPreviewUrl(previewEntry.path, false)"
            controls
            autoplay
            playsinline
            class="max-h-[70vh] max-w-full rounded"
          />
        </div>
      </div>
    </div>
  </div>
</template>
