<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import SessionDetails from '@/components/settings/SessionDetails.vue'
import MeterItemsSettings from '@/components/settings/MeterItemsSettings.vue'
import RoomTypeSettings from '@/components/settings/RoomTypeSettings.vue'
import {
  createMeterItem,
  listMeterItems,
  updateMeterItem,
} from '@/api/meterItems'
import { errorMessage } from '@/utils/format'
import type { MeterItem, MeterItemInput } from '@/types/meterItems'

const items = ref<MeterItem[]>([])
const itemsLoading = ref(false)
const itemsError = ref('')
const itemsBusy = ref(false)
const itemsActionError = ref('')
const itemsVersion = ref(0)
const itemsOffset = ref(0)
const itemsHasNext = ref(false)
let itemsRequest = 0
let disposed = false

async function loadItems() {
  const sequence = ++itemsRequest
  itemsLoading.value = true
  itemsError.value = ''
  try {
    const result = await listMeterItems({
      limit: 21,
      offset: itemsOffset.value,
    })
    if (sequence === itemsRequest && !disposed) {
      items.value = result.slice(0, 20)
      itemsHasNext.value = result.length > 20
    }
  } catch (error) {
    if (sequence === itemsRequest && !disposed)
      itemsError.value = errorMessage(error)
  } finally {
    if (sequence === itemsRequest && !disposed) itemsLoading.value = false
  }
}
async function saveItem(id: number | null, value: MeterItemInput) {
  if (
    itemsBusy.value ||
    !value.code.trim() ||
    !value.unit.trim() ||
    !Number.isFinite(value.unit_price) ||
    value.unit_price < 0
  )
    return
  itemsBusy.value = true
  itemsActionError.value = ''
  try {
    if (id) await updateMeterItem(id, value)
    else await createMeterItem(value)
    itemsVersion.value++
    ElMessage.success('计费项已保存')
    await loadItems()
  } catch (error) {
    itemsActionError.value = errorMessage(error)
  } finally {
    itemsBusy.value = false
  }
}
function changeItemsPage(offset: number) {
  itemsOffset.value = offset
  void loadItems()
}
onMounted(() => {
  void loadItems()
})
onUnmounted(() => {
  disposed = true
})
</script>

<template>
  <div class="settings-view">
    <PageHeader title="设置" description="整理常用配置，让日常管理更顺手。" />
    <SessionDetails />
    <MeterItemsSettings
      :items="items"
      :loading="itemsLoading"
      :error="itemsError"
      :busy="itemsBusy"
      :action-error="itemsActionError"
      :saved-version="itemsVersion"
      :offset="itemsOffset"
      :has-next="itemsHasNext"
      @retry="loadItems"
      @save="saveItem"
      @page="changeItemsPage"
      @clear-error="itemsActionError = ''"
    />
    <RoomTypeSettings />
    <section class="settings-unavailable">
      <div>
        <h2>数据备份与恢复</h2>
        <p class="muted">备份、恢复和自动清理暂未开放。</p>
      </div>
      <span class="badge">暂未开放</span>
    </section>
  </div>
</template>

<style scoped>
.settings-view {
  display: grid;
  gap: 1.5rem;
}
.settings-unavailable {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 1rem;
  border: 1px dashed var(--border, #d9dce2);
  border-radius: 1.25rem;
  padding: 1.5rem;
}
.settings-unavailable h2 {
  margin: 0 0 0.4rem;
  font-size: 1rem;
}
.settings-unavailable p {
  margin: 0;
  font-size: 0.86rem;
}
</style>
