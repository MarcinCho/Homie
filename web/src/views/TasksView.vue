<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { Task, TaskCategory, TaskStatus } from '../api/types'
import EmptyState from '../components/EmptyState.vue'
import TaskDialog from '../components/TaskDialog.vue'
import CookBadge from '../components/notebook/CookBadge.vue'
import NoteRow from '../components/notebook/NoteRow.vue'
import { taskErrorText, t } from '../messages'
import { shortDate } from '../polish'
import { useMembers } from '../stores/members'
import { useNotice } from '../stores/notice'
import { useTasks, type TaskInput } from '../stores/tasks'
import { TASK_CATEGORIES, isTaskOverdue, taskRecurrenceLabel } from '../tasks'
import { avatarColor } from '../today'

const tasks = useTasks()
const members = useMembers()
const notice = useNotice()

const error = ref('')
const status = ref<TaskStatus | 'all'>('open')
const assigneeId = ref<string | null>('')
const category = ref<TaskCategory | '' | null>('')
const overdue = ref(false)

const dialogOpen = ref(false)
const editing = ref<Task | null>(null)
const busyId = ref<string | null>(null)

let loadSeq = 0
async function load() {
  const seq = ++loadSeq
  try {
    await tasks.load({
      status: status.value,
      assigneeId: assigneeId.value ?? '',
      category: (category.value ?? '') as TaskCategory | '',
      overdue: overdue.value,
    })
    if (seq === loadSeq) error.value = ''
  } catch (e) {
    if (seq === loadSeq) error.value = taskErrorText(e)
  }
}

watch([status, assigneeId, category, overdue], () => void load())

onMounted(() => {
  void load()
  if (!members.loaded) {
    members.load().catch(() => {})
  }
})

const filtered = computed(
  () => status.value !== 'open' || Boolean(assigneeId.value) || Boolean(category.value) || overdue.value,
)

const statusOptions: (TaskStatus | 'all')[] = ['open', 'done', 'cancelled', 'all']

function openNew() {
  editing.value = null
  dialogOpen.value = true
}

function openEdit(task: Task) {
  editing.value = task
  dialogOpen.value = true
}

async function saveTask(input: TaskInput) {
  error.value = ''
  try {
    if (editing.value) {
      const saved = await tasks.update(editing.value.id, input)
      notice.show(t.taskSaved(saved.title))
    } else {
      const saved = await tasks.create(input)
      notice.show(t.taskSaved(saved.title))
    }
    dialogOpen.value = false
    await load()
  } catch (e) {
    error.value = taskErrorText(e)
  }
}

async function removeTask() {
  if (!editing.value) return
  error.value = ''
  try {
    const title = editing.value.title
    await tasks.remove(editing.value.id)
    dialogOpen.value = false
    notice.show(t.taskDeleted(title))
  } catch (e) {
    error.value = taskErrorText(e)
  }
}

async function toggleDone(task: Task) {
  if (busyId.value) return
  busyId.value = task.id
  error.value = ''
  try {
    if (task.status === 'open') {
      const wasRecurring = Boolean(task.recurrenceInterval && task.recurrenceUnit)
      await tasks.complete(task.id)
      await load()
      if (wasRecurring) {
        const next = tasks.items.find((i) => i.id !== task.id && i.title === task.title && i.status === 'open')
        notice.show(t.taskNextCreated(next?.dueDate ? shortDate(next.dueDate) : ''))
      } else {
        notice.show(t.taskCompleted(task.title))
      }
    } else {
      await tasks.reopen(task.id)
      await load()
    }
  } catch (e) {
    error.value = taskErrorText(e)
  } finally {
    busyId.value = null
  }
}

function memberName(id: string | null): string {
  return members.name(id)
}
</script>

<template>
  <div class="d-flex align-center flex-wrap ga-2 mb-4">
    <h1 class="text-h5 mr-auto">{{ t.tasks }}</h1>
    <v-btn color="primary" prepend-icon="mdi-plus" @click="openNew">{{ t.newTask }}</v-btn>
  </div>
  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
  <v-progress-linear v-if="!tasks.loaded && !error" indeterminate class="mb-4" :aria-label="t.loading" />

  <div class="task-filters">
    <v-chip-group
      v-model="status"
      mandatory
      selected-class="text-primary"
      color="primary"
      class="task-status"
      :aria-label="t.taskStatus"
    >
      <v-chip v-for="s in statusOptions" :key="s" :value="s" filter variant="outlined">
        {{ t.taskStatuses[s] }}
      </v-chip>
    </v-chip-group>
    <v-select
      v-model="assigneeId"
      :label="t.taskAssignee"
      :items="[{ title: t.taskAllAssignees, value: '' }, ...members.items.map((m) => ({ title: m.displayName, value: m.id }))]"
      hide-details
      clearable
      class="task-assignee"
    />
    <v-select
      v-model="category"
      :label="t.taskCategory"
      :items="[{ title: t.taskAllCategories, value: '' }, ...TASK_CATEGORIES.map((c) => ({ title: t.taskCategories[c], value: c }))]"
      hide-details
      clearable
      class="task-category"
    />
    <v-switch
      v-model="overdue"
      :label="t.taskOverdueOnly"
      color="error"
      density="compact"
      hide-details
      class="task-overdue"
    />
  </div>

  <EmptyState v-if="tasks.loaded && !tasks.items.length && !error && !filtered" :title="t.noTasks" :hint="t.noTasksHint" />
  <div v-else-if="tasks.loaded && !tasks.items.length && !error" class="text-body-2 text-medium-emphasis pa-4">
    {{ t.noTasksFound }}
  </div>
  <v-card v-else-if="tasks.items.length" class="task-list">
    <NoteRow
      v-for="task in tasks.items"
      :key="task.id"
      tag="div"
      class="task-row"
      :label="t.taskCategories[task.category]"
    >
      <div class="task-body" role="button" tabindex="0" @click="openEdit(task)" @keydown.enter="openEdit(task)">
        <div class="font-weight-bold" :class="{ 'text-decoration-line-through text-medium-emphasis': task.status !== 'open' }">
          {{ task.title }}
        </div>
        <div v-if="task.description" class="text-body-2 text-medium-emphasis mt-1">
          {{ task.description }}
        </div>
        <div class="d-flex flex-wrap align-center ga-2 mt-1">
          <CookBadge
            v-if="task.assigneeId && memberName(task.assigneeId)"
            :name="memberName(task.assigneeId)"
            :color="avatarColor(task.assigneeId, members.ids)"
          />
          <v-chip
            v-if="task.dueDate"
            size="x-small"
            :color="isTaskOverdue(task) ? 'error' : undefined"
            :variant="isTaskOverdue(task) ? 'flat' : 'text'"
          >
            {{ shortDate(task.dueDate) }}<template v-if="isTaskOverdue(task)"> · {{ t.taskOverdue }}</template>
          </v-chip>
          <v-chip v-if="task.priority === 'high'" size="x-small" color="warning" variant="tonal" prepend-icon="mdi-flag-outline">
            {{ t.taskPriorities.high }}
          </v-chip>
          <v-chip
            v-if="task.recurrenceInterval && task.recurrenceUnit"
            size="x-small"
            variant="tonal"
            prepend-icon="mdi-repeat"
          >
            {{ taskRecurrenceLabel(task.recurrenceInterval, task.recurrenceUnit) }}
          </v-chip>
          <span v-if="task.status === 'done' && task.doneAt" class="text-caption text-medium-emphasis">
            {{ t.taskDoneOn }} {{ shortDate(task.doneAt.slice(0, 10)) }}
            <template v-if="task.doneBy && memberName(task.doneBy)"> · {{ memberName(task.doneBy) }}</template>
          </span>
        </div>
      </div>
      <template #action>
        <v-btn
          v-if="task.status === 'open'"
          icon="mdi-checkbox-blank-circle-outline"
          variant="text"
          size="small"
          :loading="busyId === task.id"
          :aria-label="`${t.taskMarkDone}: ${task.title}`"
          @click="toggleDone(task)"
        />
        <v-btn
          v-else-if="task.status === 'done'"
          icon="mdi-checkbox-marked-circle"
          color="success"
          variant="text"
          size="small"
          :loading="busyId === task.id"
          :aria-label="`${t.taskReopen}: ${task.title}`"
          @click="toggleDone(task)"
        />
      </template>
    </NoteRow>
  </v-card>

  <TaskDialog v-model="dialogOpen" :task="editing" :members="members.items" @save="saveTask" @remove="removeTask" />
</template>

<style scoped>
.task-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
  margin-bottom: 16px;
}
.task-assignee { flex: 0 1 220px; }
.task-category { flex: 0 1 200px; }
.task-list { overflow: hidden; }
.task-row:hover { background: rgb(var(--v-theme-surface-variant)); }
.task-row:last-child { border-bottom: 0; }
.task-body { cursor: pointer; width: 100%; }
</style>
