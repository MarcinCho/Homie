<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useDisplay } from 'vuetify'
import { VBottomSheet, VDialog } from 'vuetify/components'
import type { Asset, AssetCategory } from '../api/types'
import { ASSET_CATEGORIES } from '../assets'
import { t } from '../messages'
import { centsToInput, parseCents } from '../payments'
import { useDocuments } from '../stores/documents'
import type { AssetInput } from '../stores/assets'

const props = defineProps<{
  modelValue: boolean
  asset: Asset | null
  // Save errors (e.g. a sensitive receipt as a member) show inside the dialog: the page
  // alert would sit behind the overlay and stay invisible.
  error?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'save', input: AssetInput): void
  (e: 'remove'): void
}>()

const { mdAndUp } = useDisplay()
const documents = useDocuments()

const name = ref('')
const category = ref<AssetCategory>('other')
const purchasedOn = ref<string | null>(null)
const priceText = ref('')
// Warranty mode: none, a duration in months/years, or a concrete end date. The mandatory
// chip group keeps exactly one mode picked; switching clears the other mode's field, so
// months XOR until always holds.
const warrantyMode = ref<'none' | 'months' | 'until'>('none')
const warrantyPeriod = ref<number | null>(null)
const warrantyUnit = ref<'month' | 'year'>('year')
const warrantyUntil = ref<string | null>(null)
const serialNumber = ref('')
const location = ref('')
const notes = ref('')
const receiptDocumentId = ref<string | null>(null)
const confirmingDelete = ref(false)

watch(
  () => [props.modelValue, props.asset] as const,
  () => {
    if (!props.modelValue) return
    const item = props.asset
    name.value = item?.name ?? ''
    category.value = item?.category ?? 'other'
    purchasedOn.value = item?.purchasedOn ?? null
    priceText.value = item?.priceCents ? centsToInput(item.priceCents) : ''
    if (item?.warrantyMonths) {
      warrantyMode.value = 'months'
      // Stored in months; a whole number of years shows as years again.
      warrantyUnit.value = item.warrantyMonths % 12 === 0 ? 'year' : 'month'
      warrantyPeriod.value = warrantyUnit.value === 'year' ? item.warrantyMonths / 12 : item.warrantyMonths
      warrantyUntil.value = null
    } else if (item?.warrantyUntil) {
      warrantyMode.value = 'until'
      warrantyUntil.value = item.warrantyUntil
      warrantyPeriod.value = null
    } else {
      warrantyMode.value = 'none'
      warrantyPeriod.value = null
      warrantyUntil.value = null
    }
    serialNumber.value = item?.serialNumber ?? ''
    location.value = item?.location ?? ''
    notes.value = item?.notes ?? ''
    receiptDocumentId.value = item?.receiptDocumentId ?? null
    confirmingDelete.value = false
    // The receipt picker lists the vault as it is: a member does not see sensitive
    // documents there, and the server checks the link again on save either way.
    if (!documents.loaded) documents.load().catch(() => {})
  },
  { immediate: true },
)

// Switching modes clears the other mode's field, so only one warranty shape can be saved.
// The open-reset above also passes through here; its own assignments stay intact because
// clearing never touches the field of the newly picked mode.
watch(warrantyMode, (mode) => {
  if (mode !== 'months') warrantyPeriod.value = null
  if (mode !== 'until') warrantyUntil.value = null
})

const categoryItems = computed(() => ASSET_CATEGORIES.map((c) => ({ title: t.assetCategories[c], value: c })))
const unitItems = computed(() => [
  { title: t.paymentRecurUnits.year, value: 'year' },
  { title: t.paymentRecurUnits.month, value: 'month' },
])
const receiptItems = computed(() =>
  documents.items.map((d) => ({ title: `${d.title} — ${d.originalFilename}`, value: d.id })),
)

const parsedCents = computed(() => parseCents(priceText.value ?? ''))
const priceError = computed(() => {
  const raw = priceText.value ?? ''
  return raw.trim() !== '' && (!parsedCents.value || parsedCents.value <= 0) ? t.assetPriceInvalid : ''
})

// Months are stored in the API unit; years multiply by 12. The 240-month cap mirrors the API.
const warrantyMonths = computed(() => {
  if (warrantyMode.value !== 'months' || !warrantyPeriod.value) return null
  const n = warrantyUnit.value === 'year' ? warrantyPeriod.value * 12 : warrantyPeriod.value
  return n >= 1 && n <= 240 && Number.isInteger(n) ? n : null
})

const valid = computed(() => {
  if (!name.value.trim()) return false
  if (priceError.value) return false
  if (warrantyMode.value === 'months') {
    if (!warrantyMonths.value) return false
    if (!purchasedOn.value) return false // the server 422s a duration without a purchase date
  }
  if (warrantyMode.value === 'until' && !warrantyUntil.value) return false
  return true
})

function save() {
  if (!valid.value) return
  emit('save', {
    name: name.value.trim(),
    category: category.value,
    purchasedOn: purchasedOn.value || null,
    priceCents: parsedCents.value && parsedCents.value > 0 ? parsedCents.value : null,
    warrantyMonths: warrantyMode.value === 'months' ? warrantyMonths.value : null,
    warrantyUntil: warrantyMode.value === 'until' ? warrantyUntil.value || null : null,
    serialNumber: serialNumber.value.trim() || null,
    location: location.value.trim() || null,
    notes: notes.value.trim(),
    receiptDocumentId: receiptDocumentId.value || null,
  })
}
</script>

<template>
  <component
    :is="mdAndUp ? VDialog : VBottomSheet"
    :model-value="modelValue"
    max-width="520"
    :aria-label="asset ? t.editAsset : t.newAsset"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <v-card>
      <v-card-title>{{ asset ? t.editAsset : t.newAsset }}</v-card-title>
      <v-card-text>
        <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
        <v-text-field v-model="name" :label="t.assetName" maxlength="200" autofocus />
        <v-row dense>
          <v-col cols="12" sm="6">
            <v-select v-model="category" :items="categoryItems" :label="t.assetCategory" />
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field
              v-model="priceText"
              :label="t.assetPrice"
              :error-messages="priceError"
              inputmode="decimal"
              placeholder="12,50"
              clearable
            />
          </v-col>
        </v-row>
        <v-row dense>
          <v-col cols="12" sm="6">
            <v-text-field v-model="purchasedOn" :label="t.assetPurchasedOn" type="date" clearable />
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field v-model="serialNumber" :label="t.assetSerialNumber" maxlength="100" clearable />
          </v-col>
        </v-row>
        <v-text-field v-model="location" :label="t.assetLocation" maxlength="100" clearable />

        <v-chip-group
          v-model="warrantyMode"
          mandatory
          selected-class="text-primary"
          color="primary"
          class="mb-2"
          :aria-label="t.assetWarranty"
          data-test="warranty-modes"
        >
          <v-chip value="none" filter variant="outlined">{{ t.assetWarrantyNone }}</v-chip>
          <v-chip value="months" filter variant="outlined">{{ t.assetWarrantyModeMonths }}</v-chip>
          <v-chip value="until" filter variant="outlined">{{ t.assetWarrantyModeDate }}</v-chip>
        </v-chip-group>
        <template v-if="warrantyMode === 'months'">
          <v-row dense class="mt-1">
            <v-col cols="5">
              <v-text-field
                :model-value="warrantyPeriod ?? ''"
                :label="t.assetWarrantyPeriod"
                type="number"
                min="1"
                max="20"
                @update:model-value="warrantyPeriod = $event === '' ? null : Number($event)"
              />
            </v-col>
            <v-col cols="7">
              <v-select v-model="warrantyUnit" :items="unitItems" />
            </v-col>
          </v-row>
          <div v-if="!purchasedOn" class="text-caption text-warning mb-2">
            {{ t.assetWarrantyNeedsPurchase }}
          </div>
        </template>
        <v-text-field
          v-if="warrantyMode === 'until'"
          v-model="warrantyUntil"
          :label="t.assetWarrantyUntil"
          type="date"
          clearable
          class="mt-1"
        />

        <v-select
          v-model="receiptDocumentId"
          :items="receiptItems"
          :label="t.assetReceipt"
          :placeholder="t.assetReceiptEmpty"
          clearable
        />
        <v-textarea v-model="notes" :label="t.assetNotes" rows="2" auto-grow maxlength="2000" />
      </v-card-text>
      <v-card-actions>
        <template v-if="asset">
          <v-btn v-if="!confirmingDelete" color="error" variant="text" @click="confirmingDelete = true">{{ t.delete }}</v-btn>
          <template v-else>
            <v-btn color="error" variant="text" @click="confirmingDelete = false">{{ t.cancel }}</v-btn>
            <v-btn color="error" @click="emit('remove')">{{ t.confirmDelete }}</v-btn>
          </template>
        </template>
        <v-spacer />
        <v-btn variant="text" @click="emit('update:modelValue', false)">{{ t.cancel }}</v-btn>
        <v-btn color="primary" :disabled="!valid" @click="save">{{ t.save }}</v-btn>
      </v-card-actions>
    </v-card>
  </component>
</template>
