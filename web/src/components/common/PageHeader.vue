<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUnits } from '@/stores/units'
import AppIcon from './AppIcon.vue'

defineProps<{ title: string; description?: string }>()
const route = useRoute()
const router = useRouter()
const { units, selectedUnitId, loading } = useUnits()
const scopedPage = computed(() =>
  ['rooms', 'tenants', 'bills', 'readings'].includes(String(route.name)),
)

const pickerValue = computed(() => {
  if (!route.query.unit_id) return selectedUnitId.value
  return units.value.find((unit) => unit.id === Number(route.query.unit_id))?.id
})
function changeUnit(id: number) {
  if (!route.query.unit_id) {
    selectedUnitId.value = id
    return
  }
  void router.replace({
    query: {
      ...route.query,
      unit_id: String(id),
      room_id: undefined,
      tenant_id: undefined,
      bill_id: undefined,
      account: undefined,
      date: undefined,
      new: undefined,
      generate: undefined,
    },
  })
}
</script>

<template>
  <header class="page-heading">
    <div class="heading-copy">
      <h1>{{ title }}</h1>
      <p v-if="description">{{ description }}</p>
    </div>
    <el-select
      v-if="scopedPage && units.length"
      class="unit-picker"
      :model-value="pickerValue"
      :loading="loading"
      aria-label="当前房源"
      placeholder="选择房源"
      filterable
      @update:model-value="changeUnit"
    >
      <template #prefix><AppIcon name="building" :size="17" /></template>
      <el-option v-for="unit in units" :key="unit.id" :value="unit.id" :label="unit.name">
        {{ unit.name }}{{ unit.is_owner ? '' : ' · 受托' }}
      </el-option>
    </el-select>
    <div v-if="$slots.actions" class="page-actions">
      <slot name="actions" />
    </div>
  </header>
</template>

<style scoped>
.page-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 1.12rem;
  margin-bottom: 1.65rem;
}
.heading-copy {
  min-width: 0;
}
.heading-copy p {
  margin-top: 0.42rem;
  font-size: 0.9rem;
  color: var(--text-secondary);
}
.page-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 0.75rem;
  flex-wrap: wrap;
}
.unit-picker {
  width: clamp(11rem, 21vw, 18rem);
}
.unit-picker :deep(.el-select__wrapper) {
  background: var(--glass);
  border-radius: 1.5rem;
}
.unit-picker :deep(.el-select__prefix) {
  color: var(--accent);
}
@media (max-width: 790px) {
  .page-heading {
    gap: 0.9rem;
    margin-bottom: 1.25rem;
  }
  .page-actions {
    gap: 0.5rem;
  }
  .unit-picker {
    width: 100%;
    order: 3;
  }
  .unit-picker :deep(.el-select__wrapper) {
    border-radius: 0.9rem;
  }
}
@media (max-width: 360px) {
  .heading-copy p {
    font-size: 0.75rem;
  }
  .page-heading {
    column-gap: 0.6rem;
  }
}
@media (max-width: 440px) {
  .page-actions :deep(.el-button),
  .page-actions :deep(.btn) {
    padding-inline: 0.82rem;
    font-size: 0.88rem;
  }
}
</style>
