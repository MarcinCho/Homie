<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ApiError } from '../api/client'
import type { Document } from '../api/types'
import NoteCard from '../components/notebook/NoteCard.vue'
import NoteRow from '../components/notebook/NoteRow.vue'
import { formatSize, saveDownload, validityOf } from '../documents'
import { documentErrorText, t } from '../messages'
import { shortDate } from '../polish'
import { useDocuments } from '../stores/documents'
import { useNotice } from '../stores/notice'
import { useTasks } from '../stores/tasks'

const route = useRoute()
const router = useRouter()
const documents = useDocuments()
const notice = useNotice()
const tasks = useTasks()

const doc = ref<Document | null>(null)
const error = ref('')
const downloading = ref(false)
const confirming = ref(false)
const creatingTask = ref(false)

const id = computed(() => String(route.params.id))

let loadSeq = 0
async function load(targetId: string) {
  const seq = ++loadSeq
  doc.value = null
  error.value = ''
  confirming.value = false
  try {
    const loaded = await documents.get(targetId)
    if (seq === loadSeq) doc.value = loaded
  } catch (e) {
    if (seq === loadSeq) {
      error.value = e instanceof ApiError && e.status === 404 ? t.documentNotFound : documentErrorText(e)
    }
  }
}

watch(id, (nextId) => { void load(nextId) }, { immediate: true })

const validityText = computed(() => {
  if (!doc.value?.validUntil) return ''
  const prefix = validityOf(doc.value) === 'expired' ? t.documentExpired : t.documentValidToShort
  return `${prefix} ${shortDate(doc.value.validUntil)}`
})

async function download() {
  if (!doc.value || downloading.value) return
  error.value = ''
  downloading.value = true
  try {
    saveDownload(await documents.file(doc.value.id))
  } catch (e) {
    error.value = documentErrorText(e)
  } finally {
    downloading.value = false
  }
}

async function remove() {
  if (!doc.value) return
  error.value = ''
  try {
    const title = doc.value.title
    await documents.remove(doc.value.id)
    notice.show(t.documentDeleted(title))
    await router.push({ name: 'documents' })
  } catch (e) {
    error.value = e instanceof ApiError && e.status === 404 ? t.documentNotFound : documentErrorText(e)
    confirming.value = false
  }
}

const fileLine = computed(() => doc.value ? `${doc.value.originalFilename} · ${formatSize(doc.value.size)}` : '')

async function createTaskFromValidity() {
  if (!doc.value?.validUntil || creatingTask.value) return
  error.value = ''
  creatingTask.value = true
  try {
    await tasks.create({
      title: doc.value.title,
      description: t.documentTaskDescription(doc.value.title),
      dueDate: doc.value.validUntil,
    })
    notice.show(t.taskCreatedFromDocument(doc.value.title))
    await router.push({ name: 'tasks' })
  } catch (e) {
    error.value = documentErrorText(e)
  } finally {
    creatingTask.value = false
  }
}
</script>

<template>
  <div class="document-view">
    <v-btn variant="text" :to="{ name: 'documents' }" prepend-icon="mdi-chevron-left" class="mb-2">{{ t.documents }}</v-btn>
    <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
    <v-progress-linear v-else-if="!doc" indeterminate class="mb-4" :aria-label="t.loading" />
    <template v-if="doc">
      <header class="doc-head">
        <h1 class="text-h4 title">{{ doc.title }}</h1>
        <div class="doc-acts">
          <v-btn
            v-if="doc.validUntil"
            variant="outlined"
            prepend-icon="mdi-calendar-plus-outline"
            :loading="creatingTask"
            @click="createTaskFromValidity"
          >{{ t.documentCreateTask }}</v-btn>
          <v-btn
            variant="outlined"
            prepend-icon="mdi-download"
            :loading="downloading"
            :aria-label="`${t.documentDownload}: ${doc.title}`"
            @click="download"
          >{{ t.documentDownload }}</v-btn>
          <v-btn variant="outlined" prepend-icon="mdi-pencil-outline" :to="{ name: 'document-edit', params: { id: doc.id } }">{{ t.editButton }}</v-btn>
          <template v-if="confirming">
            <v-btn color="error" variant="text" @click="confirming = false">{{ t.cancel }}</v-btn>
            <v-btn color="error" @click="remove">{{ t.confirmDelete }}</v-btn>
          </template>
          <v-btn v-else color="error" variant="text" @click="confirming = true">{{ t.delete }}</v-btn>
        </div>
      </header>

      <NoteCard class="mt-4">
        <NoteRow tag="div" :label="t.documentCategory">
          <v-chip size="small" variant="tonal">{{ t.documentCategories[doc.category] }}</v-chip>
          <v-chip v-if="doc.sensitive" size="small" color="warning" variant="tonal" prepend-icon="mdi-shield-lock-outline" class="ml-1">
            {{ t.documentSensitiveBadge }}
          </v-chip>
        </NoteRow>
        <NoteRow v-if="doc.issuer" tag="div" :label="t.documentIssuer">{{ doc.issuer }}</NoteRow>
        <NoteRow v-if="doc.number" tag="div" :label="t.documentNumber" class="mp-num">{{ doc.number }}</NoteRow>
        <NoteRow v-if="doc.issuedOn" tag="div" :label="t.documentIssuedOn">{{ shortDate(doc.issuedOn) }}</NoteRow>
        <NoteRow
          v-if="doc.validFrom || doc.validUntil"
          tag="div"
          :label="t.documentValidTo"
          :class="{ 'text-error font-weight-bold': validityOf(doc) === 'expired' }"
        >
          <template v-if="doc.validFrom">{{ t.documentValidFromShort }} {{ shortDate(doc.validFrom) }}&nbsp;&nbsp;</template>
          <template v-if="doc.validUntil">{{ validityText }}</template>
        </NoteRow>
        <NoteRow v-if="doc.notes" tag="div" :label="t.documentNotes">{{ doc.notes }}</NoteRow>
        <NoteRow tag="div" :label="t.documentFile" class="mp-num">{{ fileLine }}</NoteRow>
        <NoteRow v-if="doc.tags.length" tag="div" :label="t.tags">
          <v-chip v-for="tag in doc.tags" :key="tag" size="small">{{ tag }}</v-chip>
        </NoteRow>
      </NoteCard>
    </template>
  </div>
</template>

<style scoped>
.document-view { max-width: var(--mp-content-max); margin: 0 auto; }
.title { overflow-wrap: anywhere; }
.doc-head { display: grid; gap: 8px; }
.doc-acts { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
@media (min-width: 960px) {
  .doc-head { grid-template-columns: minmax(0, 1fr) auto; align-items: end; }
  .doc-head .doc-acts { grid-column: 2; grid-row: 1; }
}
</style>
