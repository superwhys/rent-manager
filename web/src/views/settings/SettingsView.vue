<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import SessionDetails from '@/components/settings/SessionDetails.vue'
import MeterItemsSettings from '@/components/settings/MeterItemsSettings.vue'
import RoomTypeSettings from '@/components/settings/RoomTypeSettings.vue'
import {
  createMeterItem,
  listMeterItems,
  deleteMeterItem,
  updateMeterItem,
} from '@/api/meterItems'
import { errorMessage } from '@/utils/format'
import type { MeterItem, MeterItemInput } from '@/types/meterItems'

const route = useRoute()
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
    if (sequence === itemsRequest && !disposed) itemsError.value = errorMessage(error)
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
async function removeItem(item: MeterItem) {
  if (itemsBusy.value || item.is_system) return
  try {
    await ElMessageBox.confirm(
      `删除“${item.code}”后，已生成账单仍保留原明细。正在使用的项目需先解绑。`,
      '删除收费项',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
      },
    )
  } catch {
    return
  }
  itemsBusy.value = true
  try {
    await deleteMeterItem(item.id)
    if (items.value.length === 1) itemsOffset.value = Math.max(0, itemsOffset.value - 20)
    ElMessage.success('收费项已删除')
    await loadItems()
  } catch (cause) {
    ElMessage.error(errorMessage(cause))
  } finally {
    itemsBusy.value = false
  }
}
onMounted(() => {
  if (route.name === 'meter-items') void loadItems()
})
onUnmounted(() => {
  disposed = true
})
</script>

<template>
  <div class="settings-view">
    <template v-if="route.name === 'settings'">
      <PageHeader title="账号设置" />
      <SessionDetails />
      <div class="panel between password-settings">
        <div>
          <h2>登录密码</h2>
          <p class="hint">用当前邮箱验证身份，重设后其他设备会退出登录。</p>
        </div>
        <RouterLink class="btn" to="/reset-password?redirect=/settings">重设密码</RouterLink>
      </div>
    </template>
    <RoomTypeSettings v-else-if="route.name === 'room-types'" />
    <MeterItemsSettings
      v-else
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
      @remove="removeItem"
      @page="changeItemsPage"
      @clear-error="itemsActionError = ''"
    />
  </div>
</template>

<style scoped>
.password-settings {
  margin-top: 1.25rem;
}
.password-settings p {
  margin-top: 0.45rem;
}
</style>
