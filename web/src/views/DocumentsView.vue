<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { Document } from '../api/types'
import EmptyState from '../components/EmptyState.vue'
import NoteRow from '../components/notebook/NoteRow.vue'
import { DOCUMENT_CATEGORIES, formatSize, validityChip } from '../documents'
import { documentErrorText, t } from '../messages'
import { shortDate } from '../polish'
import { useDocuments } from '../stores/documents'

const documents = useDocuments()
const error = ref('')
const query = ref<string | null>('')
// '' means "all categories"; the select keeps DocumentCategory values when a chip is picked.
const category = ref<string | null>('')
const expiring = ref(false)
let loadSeq = 0

// Sejf disk usage against the household quota; hidden entirely when no quota is set.
const usage = ref<{ filesBytes: number; quotaBytes: number | null } | null>(null)
const usagePct = computed(() => {
  if (!usage.value?.quotaBytes) return 0
  return Math.min(100, Math.round((usage.value.filesBytes / usage.value.quotaBytes) * 100))
})
const usageColor = computed(() => (usagePct.value >= 100 ? 'error' : usagePct.value > 80 ? 'warning' : 'primary'))

async function load() {
  const seq = ++loadSeq
  try {
    await documents.load({
      q: query.value ?? '',
      category: (category.value ?? '') as never,
      expiring: expiring.value,
    })
    if (seq === loadSeq) error.value = ''
  } catch (e) {
    if (seq === loadSeq) error.value = documentErrorText(e)
  }
}

// Server-side search (title, metadata and tags), so every filter change re-reads the list.
watch([query, category, expiring], () => void load())
onMounted(load)
onMounted(() => {
  documents
    .usage()
    .then((u) => (usage.value = u))
    .catch(() => (usage.value = null)) // no usage data, no bar — the list matters more
})

const shown = computed(() => documents.items)
// EmptyState invites to add when the vault is truly empty; with an active filter show "no matches".
const filtered = computed(() => Boolean(query.value) || Boolean(category.value) || expiring.value)
</script>

<template>
  <div class="d-flex align-center flex-wrap ga-2 mb-4">
    <h1 class="text-h5 mr-auto">{{ t.documents }}</h1>
    <v-btn color="primary" :to="{ name: 'document-new' }" prepend-icon="mdi-plus">{{ t.newDocument }}</v-btn>
  </div>
  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
  <v-card v-if="usage?.quotaBytes != null" variant="outlined" class="usage-bar pa-3 mb-4" style="max-width: 560px">
    <div class="d-flex justify-space-between text-caption text-medium-emphasis mb-1">
      <span>{{ t.vaultUsage }}</span>
      <span>{{ formatSize(usage.filesBytes) }} / {{ formatSize(usage.quotaBytes) }}</span>
    </div>
    <v-progress-linear :model-value="usagePct" :color="usageColor" height="8" rounded />
  </v-card>
  <v-progress-linear v-if="!documents.loaded && !error" indeterminate class="mb-4" :aria-label="t.loading" />
  <EmptyState v-if="documents.loaded && !documents.items.length && !error && !filtered" :title="t.noDocuments" :hint="t.noDocumentsHint" />
  <template v-else>
    <div class="doc-filters">
      <v-text-field
        v-model="query"
        :label="t.documentSearch"
        prepend-inner-icon="mdi-magnify"
        clearable
        hide-details
        class="doc-search"
      />
      <v-select
        v-model="category"
        :label="t.documentCategory"
        :items="[{ title: t.documentAllCategories, value: '' }, ...DOCUMENT_CATEGORIES.map((c) => ({ title: t.documentCategories[c], value: c }))]"
        hide-details
        clearable
        class="doc-category"
      />
      <div>
        <v-switch
          v-model="expiring"
          :label="t.documentExpiring"
          color="primary"
          density="compact"
          hide-details
        />
        <div class="text-caption text-medium-emphasis switch-hint">{{ t.documentExpiringHint }}</div>
      </div>
    </div>
    <div v-if="documents.loaded && !shown.length" class="text-body-2 text-medium-emphasis pa-4">{{ t.noDocumentsFound }}</div>
    <v-card v-else class="doc-list">
      <router-link
        v-for="d in shown"
        :key="d.id"
        v-slot="{ href, navigate }"
        :to="{ name: 'document', params: { id: d.id } }"
        custom
      >
        <NoteRow tag="div" class="doc-row" :label="t.documentCategories[d.category]">
          <a :href="href" class="doc-link" :aria-label="`${t.documentOpen}: ${d.title}`" @click="navigate">
            <div class="font-weight-bold">{{ d.title }}</div>
            <div class="d-flex flex-wrap align-center ga-1 mt-1">
              <v-chip v-if="d.validUntil" size="x-small" :color="validityChip(d).color" :variant="validityChip(d).color ? 'flat' : 'text'">
                {{ validityChip(d).text }}
              </v-chip>
              <v-chip v-for="tag in d.tags" :key="tag" size="x-small">{{ tag }}</v-chip>
            </div>
          </a>
          <template v-if="d.sensitive" #action>
            <v-chip size="x-small" color="warning" variant="tonal" prepend-icon="mdi-shield-lock-outline">
              {{ t.documentSensitiveBadge }}
            </v-chip>
          </template>
        </NoteRow>
      </router-link>
    </v-card>
  </template>
</template>

<style scoped>
.doc-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: start;
  margin-bottom: 16px;
}
.doc-search { flex: 1 1 260px; }
.doc-category { flex: 0 1 240px; }
.switch-hint { max-width: 220px; }
.doc-list { overflow: hidden; }
.doc-row { cursor: pointer; }
.doc-row:hover { background: rgb(var(--v-theme-surface-variant)); }
.doc-row:last-child { border-bottom: 0; }
.doc-link { color: inherit; text-decoration: none; display: block; width: 100%; }
</style>
