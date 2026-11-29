<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useDisplay } from 'vuetify'
import { VBottomSheet, VDialog } from 'vuetify/components'
import type { Task, TaskCategory, TaskPriority, TaskRecurrenceUnit } from '../api/types'
import { t } from '../messages'
import type { Member } from '../stores/members'
import type { TaskInput } from '../stores/tasks'
import { TASK_CATEGORIES, TASK_PRIORITIES, TASK_RECURRENCE_UNITS } from '../tasks'

const props = defineProps<{
  modelValue: boolean
  task: Task | null
  members: Member[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'save', input: TaskInput): void
  (e: 'remove'): void
}>()

const { mdAndUp } = useDisplay()

const title = ref('')
const description = ref('')
const assigneeId = ref<string | null>(null)
const dueDate = ref<string | null>(null)
const priority = ref<TaskPriority>('normal')
const category = ref<TaskCategory>('chores')
const recurring = ref(false)
const recurrenceInterval = ref<number>(1)
const recurrenceUnit = ref<TaskRecurrenceUnit>('week')
const confirmingDelete = ref(false)

watch(
  () => [props.modelValue, props.task] as const,
  () => {
    if (!props.modelValue) return
    const item = props.task
    title.value = item?.title ?? ''
    description.value = item?.description ?? ''
    assigneeId.value = item?.assigneeId ?? null
    dueDate.value = item?.dueDate ?? null
    priority.value = item?.priority ?? 'normal'
    category.value = item?.category ?? 'chores'
    recurring.value = Boolean(item?.recurrenceInterval && item?.recurrenceUnit)
    recurrenceInterval.value = item?.recurrenceInterval ?? 1
    recurrenceUnit.value = item?.recurrenceUnit ?? 'week'
    confirmingDelete.value = false
  },
  { immediate: true },
)

const categoryItems = computed(() => TASK_CATEGORIES.map((c) => ({ title: t.taskCategories[c], value: c })))
const priorityItems = computed(() => TASK_PRIORITIES.map((p) => ({ title: t.taskPriorities[p], value: p })))
const unitItems = computed(() => TASK_RECURRENCE_UNITS.map((u) => ({ title: t.taskRecurrenceUnits[u], value: u })))

const valid = computed(() => {
  if (!title.value.trim()) return false
  if (recurring.value && (!Number.isInteger(recurrenceInterval.value) || recurrenceInterval.value < 1)) return false
  return true
})

function save() {
  if (!valid.value) return
  emit('save', {
    title: title.value.trim(),
    description: description.value.trim(),
    assigneeId: assigneeId.value || null,
    dueDate: dueDate.value || null,
    priority: priority.value,
    category: category.value,
    recurrenceInterval: recurring.value ? recurrenceInterval.value : null,
    recurrenceUnit: recurring.value ? recurrenceUnit.value : null,
  })
}
</script>

<template>
  <component
    :is="mdAndUp ? VDialog : VBottomSheet"
    :model-value="modelValue"
    max-width="520"
    :aria-label="task ? t.editTask : t.newTask"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <v-card>
      <v-card-title>{{ task ? t.editTask : t.newTask }}</v-card-title>
      <v-card-text>
        <v-text-field v-model="title" :label="t.taskTitle" maxlength="200" autofocus />
        <v-textarea v-model="description" :label="t.taskDescription" rows="2" auto-grow maxlength="1000" />
        <v-row dense>
          <v-col cols="12" sm="6">
            <v-select v-model="category" :items="categoryItems" :label="t.taskCategory" />
          </v-col>
          <v-col cols="12" sm="6">
            <v-select v-model="priority" :items="priorityItems" :label="t.taskPriority" />
          </v-col>
        </v-row>
        <v-row dense>
          <v-col cols="12" sm="6">
            <v-select
              v-model="assigneeId"
              :items="members"
              item-title="displayName"
              item-value="id"
              :label="t.taskAssignee"
              clearable
              :placeholder="t.taskUnassigned"
            />
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field v-model="dueDate" :label="t.taskDueDate" type="date" clearable />
          </v-col>
        </v-row>
        <v-switch v-model="recurring" :label="t.taskRecurrence" color="primary" density="compact" hide-details class="mb-2" />
        <v-row v-if="recurring" dense class="mt-1">
          <v-col cols="5">
            <v-text-field
              v-model.number="recurrenceInterval"
              :label="t.taskRecurrenceEvery"
              type="number"
              min="1"
              max="365"
            />
          </v-col>
          <v-col cols="7">
            <v-select v-model="recurrenceUnit" :items="unitItems" />
          </v-col>
        </v-row>
      </v-card-text>
      <v-card-actions>
        <template v-if="task">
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
