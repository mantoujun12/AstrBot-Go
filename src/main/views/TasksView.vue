<script setup lang="ts">
import PageTabButton from "../components/ui/PageTabButton.vue";
import PageTabToolbar from "../components/ui/PageTabToolbar.vue";
import PageShell from "../components/ui/PageShell.vue";
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import PageHeader from "../components/common/PageHeader.vue";
import ScheduledTaskPanel from "../components/tasks/ScheduledTaskPanel.vue";
import TaskHistoryPanel from "../components/tasks/TaskHistoryPanel.vue";
import { useTaskStore } from "../stores/tasks";

type TaskTab = "history" | "scheduled";

const { t } = useI18n();
const { loaded, tasks, activeCount, clearFinishedTasks } = useTaskStore();

const tabs = [
  { value: "history", icon: "mdi-history", label: "tasks.tabs.history" },
  { value: "scheduled", icon: "mdi-calendar-clock", label: "tasks.tabs.scheduled" },
] as const satisfies readonly { value: TaskTab; icon: string; label: string }[];

const activeTab = ref<TaskTab>("history");
const scheduledPanel = ref<InstanceType<typeof ScheduledTaskPanel> | null>(null);
</script>

<template>
  <PageShell class="tasks-view">
    <PageHeader :title="t('shell.nav.tasks')">
      <template #actions>
        <v-btn
          v-if="activeTab === 'history'"
          variant="tonal"
          prepend-icon="mdi-broom"
          :disabled="!loaded || activeCount === tasks.length"
          @click="clearFinishedTasks"
        >
          {{ t("tasks.actions.clearFinished") }}
        </v-btn>
        <v-btn
          v-else
          color="primary"
          variant="flat"
          prepend-icon="mdi-plus"
          @click="scheduledPanel?.openCreate()"
        >
          {{ t("tasks.scheduled.actions.create") }}
        </v-btn>
      </template>
    </PageHeader>

    <PageTabToolbar :label="t('shell.nav.tasks')">
      <PageTabButton
        v-for="tab in tabs"
        :key="tab.value"
        :selected="activeTab === tab.value"
        :icon="tab.icon"
        :label="t(tab.label)"
        @click="activeTab = tab.value"
      />
    </PageTabToolbar>

    <TaskHistoryPanel v-if="activeTab === 'history'" />
    <ScheduledTaskPanel v-else ref="scheduledPanel" />
  </PageShell>
</template>
