<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { Asset, AssetCategory } from '../api/types'
import { ASSET_CATEGORIES, WARRANTY_EXPIRING_DAYS, warrantyChip } from '../assets'
import EmptyState from '../components/EmptyState.vue'
import AssetDialog from '../components/AssetDialog.vue'
import NoteRow from '../components/notebook/NoteRow.vue'
import { assetErrorText, t } from '../messages'
import { formatPln } from '../payments'
import { useNotice } from '../stores/notice'
import { useAssets, type AssetInput } from '../stores/assets'

const assets = useAssets()
const notice = useNotice()

const error = ref('')
const query = ref<string | null>('')
// '' means "all categories"; the select keeps AssetCategory values when one is picked.
const category = ref<AssetCategory | '' | null>('')
const expiring = ref(false)

const dialogOpen = ref(false)
const editing = ref<Asset | null>(null)
const dialogError = ref('')

let loadSeq = 0
async function load() {
  const seq = ++loadSeq
  try {
    await assets.load({
      q: query.value ?? '',
      category: (category.value ?? '') as AssetCategory | '',
      warrantyExpiringWithin: expiring.value ? WARRANTY_EXPIRING_DAYS : undefined,
    })
    if (seq === loadSeq) error.value = ''
  } catch (e) {
    if (seq === loadSeq) error.value = assetErrorText(e)
  }
}

// Server-side search (name and metadata), so every filter change re-reads the list.
watch([query, category, expiring], () => void load())
onMounted(load)

const shown = computed(() => assets.items)
// EmptyState invites to add when the inventory is truly empty; with an active filter show "no matches".
const filtered = computed(() => Boolean(query.value) || Boolean(category.value) || expiring.value)

function openNew() {
  editing.value = null
  dialogError.value = ''
  dialogOpen.value = true
}

function openEdit(asset: Asset) {
  editing.value = asset
  dialogError.value = ''
  dialogOpen.value = true
}

async function saveAsset(input: AssetInput) {
  dialogError.value = ''
  try {
    if (editing.value) {
      // Partial patch by contract; a duration warranty travels as months, a concrete one
      // as the date, and the two never arrive together.
      const saved = await assets.update(editing.value.id, input)
      notice.show(t.assetSaved(saved.name))
    } else {
      const saved = await assets.create(input)
      notice.show(t.assetSaved(saved.name))
    }
    dialogOpen.value = false
    await load()
  } catch (e) {
    // 403 on a sensitive receipt (a member) and 422s show inside the dialog, where they
    // are actually visible; nothing is saved until the form is corrected.
    dialogError.value = assetErrorText(e)
  }
}

async function removeAsset() {
  if (!editing.value) return
  error.value = ''
  try {
    const name = editing.value.name
    await assets.remove(editing.value.id)
    dialogOpen.value = false
    notice.show(t.assetDeleted(name))
  } catch (e) {
    error.value = assetErrorText(e)
  }
}
</script>

<template>
  <div class="d-flex align-center flex-wrap ga-2 mb-4">
    <h1 class="text-h5 mr-auto">{{ t.assets }}</h1>
    <v-btn color="primary" prepend-icon="mdi-plus" @click="openNew">{{ t.newAsset }}</v-btn>
  </div>
  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
  <v-progress-linear v-if="!assets.loaded && !error" indeterminate class="mb-4" :aria-label="t.loading" />

  <EmptyState v-if="assets.loaded && !assets.items.length && !error && !filtered" :title="t.noAssets" :hint="t.noAssetsHint" />
  <template v-else>
    <div class="asset-filters">
      <v-text-field
        v-model="query"
        :label="t.assetSearch"
        prepend-inner-icon="mdi-magnify"
        clearable
        hide-details
        class="asset-search"
      />
      <v-select
        v-model="category"
        :label="t.assetCategory"
        :items="[{ title: t.assetAllCategories, value: '' }, ...ASSET_CATEGORIES.map((c) => ({ title: t.assetCategories[c], value: c }))]"
        hide-details
        clearable
        class="asset-category"
      />
      <div>
        <v-switch
          v-model="expiring"
          :label="t.assetExpiring"
          color="primary"
          density="compact"
          hide-details
        />
        <div class="text-caption text-medium-emphasis switch-hint">{{ t.assetExpiringHint }}</div>
      </div>
    </div>
    <div v-if="assets.loaded && !shown.length" class="text-body-2 text-medium-emphasis pa-4">{{ t.noAssetsFound }}</div>
    <v-card v-else class="asset-list">
      <NoteRow v-for="a in shown" :key="a.id" tag="div" class="asset-row" :label="t.assetCategories[a.category]">
        <div class="asset-body" role="button" tabindex="0" @click="openEdit(a)" @keydown.enter="openEdit(a)">
          <span class="font-weight-bold">{{ a.name }}</span>
          <div class="d-flex flex-wrap align-center ga-2 mt-1">
            <v-chip
              v-if="warrantyChip(a).text"
              size="x-small"
              :color="warrantyChip(a).color"
              :variant="warrantyChip(a).color ? 'flat' : 'text'"
            >
              {{ warrantyChip(a).text }}
            </v-chip>
            <span v-if="a.priceCents" class="text-caption text-medium-emphasis mp-num">{{ formatPln(a.priceCents) }}</span>
            <span v-if="a.location" class="text-caption text-medium-emphasis">{{ a.location }}</span>
          </div>
          <div v-if="a.notes" class="text-caption text-medium-emphasis mt-1">{{ a.notes }}</div>
        </div>
        <template v-if="a.receiptDocumentId" #action>
          <router-link
            v-slot="{ href, navigate }"
            custom
            :to="{ name: 'document', params: { id: a.receiptDocumentId } }"
          >
            <a
              :href="href"
              class="asset-receipt"
              :title="t.assetReceipt"
              :aria-label="`${t.assetReceipt}: ${a.name}`"
              @click.stop="navigate"
            ><v-icon icon="mdi-file-outline" size="small" /></a>
          </router-link>
        </template>
      </NoteRow>
    </v-card>
  </template>

  <AssetDialog
    v-model="dialogOpen"
    :asset="editing"
    :error="dialogError"
    @save="saveAsset"
    @remove="removeAsset"
  />
</template>

<style scoped>
.asset-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: start;
  margin-bottom: 16px;
}
.asset-search { flex: 1 1 260px; }
.asset-category { flex: 0 1 220px; }
.switch-hint { max-width: 220px; }
.asset-list { overflow: hidden; }
.asset-row:hover { background: rgb(var(--v-theme-surface-variant)); }
.asset-row:last-child { border-bottom: 0; }
.asset-body { cursor: pointer; width: 100%; }
.asset-receipt {
  display: inline-flex; align-items: center; justify-content: center; width: 40px; height: 40px;
  border-radius: 50%; color: inherit; text-decoration: none; opacity: 0.75;
}
.asset-receipt:hover { background: rgba(var(--v-theme-on-surface), 0.08); opacity: 1; }
</style>
