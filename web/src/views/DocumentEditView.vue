<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ApiError } from '../api/client'
import { DOCUMENT_CATEGORIES } from '../documents'
import { documentErrorText, t } from '../messages'
import { useDocuments, emptyDraft, type DocumentDraft } from '../stores/documents'
import { useSession } from '../stores/session'
import { useNotice } from '../stores/notice'

// The upload limit of the vault (docs/api.md); checked here for instant feedback, the server
// re-checks the real content length.
const MAX_FILE_BYTES = 25 * 1024 * 1024

const route = useRoute()
const router = useRouter()
const documents = useDocuments()
const session = useSession()
const notice = useNotice()

const draft = ref<DocumentDraft>(emptyDraft())
const error = ref('')
const busy = ref(false)
const confirming = ref(false)
const isNew = computed(() => !route.params.id)
// Nothing to fetch on the "new document" form; the edit form loads its document first.
const loaded = ref(isNew.value)

const categoryItems = DOCUMENT_CATEGORIES.map((c) => ({ title: t.documentCategories[c], value: c }))

onMounted(async () => {
  if (isNew.value) {
    // The API requires a category; "other" is a sane starting point for a quick upload.
    draft.value.category = 'other'
    return
  }
  try {
    const doc = await documents.get(String(route.params.id))
    draft.value = {
      file: null,
      title: doc.title,
      category: doc.category,
      issuer: doc.issuer,
      number: doc.number,
      issuedOn: doc.issuedOn ?? '',
      validFrom: doc.validFrom ?? '',
      validUntil: doc.validUntil ?? '',
      notes: doc.notes,
      tags: [...doc.tags],
      sensitive: doc.sensitive,
    }
    loaded.value = true
  } catch (e) {
    error.value = documentErrorText(e)
  }
})

// Wrong type is caught by the server after sniffing; the size we can see at once.
function validate(): string {
  if (!draft.value.title.trim()) return t.documentTitleRequired
  if (isNew.value && !draft.value.file) return t.documentFileRequired
  if (draft.value.file && draft.value.file.size > MAX_FILE_BYTES) return t.documentErrors.too_large
  return ''
}

async function submit() {
  if (!loaded.value || (!isNew.value && !route.params.id)) return
  error.value = validate()
  if (error.value) return
  busy.value = true
  try {
    const title = draft.value.title.trim()
    let id: string
    if (isNew.value) {
      const saved = await documents.save(draft.value)
      id = saved.id
    } else {
      const saved = await documents.update(String(route.params.id), draft.value, session.isAdmin ? draft.value.sensitive : undefined)
      id = saved.id
    }
    notice.show(t.documentSaved(title))
    await router.push({ name: 'document', params: { id } })
  } catch (e) {
    // 413 (too_large) and 415 (unsupported_type) carry the dedicated vault wording.
    error.value = documentErrorText(e)
  } finally {
    busy.value = false
  }
}

async function remove() {
  if (isNew.value) return
  error.value = ''
  try {
    const title = draft.value.title
    await documents.remove(String(route.params.id))
    notice.show(t.documentDeleted(title))
    await router.push({ name: 'documents' })
  } catch (e) {
    error.value = e instanceof ApiError && e.status === 404 ? t.documentNotFound : documentErrorText(e)
    confirming.value = false
  }
}
</script>

<template>
  <h1 class="text-h5 mb-4">{{ isNew ? t.newDocument : t.editDocument }}</h1>
  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
  <v-progress-linear v-if="!loaded && !error" indeterminate class="mb-4" :aria-label="t.loading" />
  <v-btn v-if="!loaded && error" variant="text" :to="{ name: 'documents' }">{{ t.backToList }}</v-btn>
  <v-form v-if="loaded" @submit.prevent="submit">
    <v-file-input
      v-if="isNew"
      v-model="draft.file"
      :label="t.documentFile"
      :hint="t.documentFileHint"
      persistent-hint
      prepend-icon="mdi-file-outline"
      accept="application/pdf,image/jpeg,image/png"
      show-size
      density="compact"
      class="mb-4"
    />
    <v-text-field v-model="draft.title" :label="t.documentTitle" maxlength="200" required />
    <div class="d-flex ga-3 flex-wrap">
      <v-select v-model="draft.category" :label="t.documentCategory" :items="categoryItems" style="max-width: 260px" />
      <v-text-field v-model="draft.issuer" :label="t.documentIssuer" maxlength="200" class="flex-grow-1" />
      <v-text-field v-model="draft.number" :label="t.documentNumber" maxlength="100" class="flex-grow-1" />
    </div>
    <div class="d-flex ga-3 flex-wrap">
      <v-text-field v-model="draft.issuedOn" :label="t.documentIssuedOn" type="date" clearable class="doc-date" />
      <v-text-field v-model="draft.validFrom" :label="t.documentValidFrom" type="date" clearable class="doc-date" />
      <v-text-field v-model="draft.validUntil" :label="t.documentValidUntil" type="date" clearable class="doc-date" />
    </div>
    <v-combobox v-model="draft.tags" :label="t.tags" multiple chips closable-chips />
    <v-textarea v-model="draft.notes" :label="t.documentNotes" rows="2" auto-grow />
    <div v-if="session.isAdmin">
      <v-checkbox v-model="draft.sensitive" :label="t.documentSensitive" :hint="t.documentSensitiveHint" persistent-hint density="compact" />
    </div>
    <div v-else class="text-caption text-medium-emphasis mb-2">{{ t.documentSensitiveAdminOnly }}</div>

    <div class="d-flex ga-3">
      <v-btn type="submit" color="primary" :loading="busy">{{ t.save }}</v-btn>
      <v-btn variant="text" :to="isNew ? { name: 'documents' } : { name: 'document', params: { id: route.params.id } }">{{ t.cancel }}</v-btn>
      <v-spacer />
      <template v-if="!isNew">
        <v-btn v-if="!confirming" color="error" variant="text" @click="confirming = true">{{ t.delete }}</v-btn>
        <v-btn v-else color="error" @click="remove">{{ t.confirmDelete }}</v-btn>
      </template>
    </div>
  </v-form>
</template>

<style scoped>
.doc-date { max-width: 200px; }
</style>
