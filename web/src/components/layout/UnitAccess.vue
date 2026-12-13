<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useUnits } from '@/stores/units'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'

const route = useRoute()
const {
  units,
  selectedUnit,
  can,
  loadUnits,
  loadAccess,
  accessVersion,
  accessLoading,
  loading,
  error,
  accessError,
} = useUnits()
const permissions: Record<string, string> = {
  rooms: 'room.view',
  tenants: 'tenant.view',
  bills: 'rent_bill.view',
  readings: 'meter_reading.view',
}
const required = computed(() => permissions[String(route.name)])
const summaryKey = computed(() =>
  route.name === 'reports' || route.name === 'overview' ? accessVersion.value : 0,
)
const missing = computed(
  () => !!route.query.unit_id && !units.value.some((u) => u.id === Number(route.query.unit_id)),
)
const allowed = computed(() => !required.value || (!missing.value && can(required.value)))
function reload() {
  void loadAccess()
  void loadUnits()
}
</script>

<template>
  <slot v-if="allowed" :key="summaryKey" />
  <template v-else>
    <PageHeader :title="String(route.meta.title)" />
    <section v-if="missing && !loading && !error" class="panel stack">
      <h2>此房源已不可用</h2>
      <p class="muted">房源可能已删除或授权已撤销，请选择其他房源。</p>
      <RouterLink class="text-link" to="/properties">返回房源管理</RouterLink>
    </section>
    <AsyncState
      v-else
      :loading="loading || accessLoading"
      :error="error || accessError || (selectedUnit && !accessLoading ? '无权访问' : '')"
      :empty="!units.length"
      empty-title="还没有房源"
      empty-description="添加自己的房源，或将账号 ID 发给房东获取授权。"
      @retry="reload"
    >
      <template #empty>
        <div class="actions">
          <RouterLink class="btn" to="/settings">查看账号 ID</RouterLink>
          <RouterLink class="btn btn-primary" to="/properties?new=1">添加房源</RouterLink>
        </div>
      </template>
    </AsyncState>
  </template>
</template>
