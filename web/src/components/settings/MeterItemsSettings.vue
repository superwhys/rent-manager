<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import AppIcon from '@/components/common/AppIcon.vue'
import MeterItemDialog from '@/components/common/MeterItemDialog.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import type { CalculationType, MeterItem, MeterItemInput } from '@/types/meterItems'

const props = defineProps<{
  items: MeterItem[]
  loading: boolean
  error: string
  busy: boolean
  actionError: string
  savedVersion: number
  offset: number
  hasNext: boolean
}>()
const emit = defineEmits<{
  retry: []
  page: [offset: number]
  save: [id: number | null, value: MeterItemInput]
  remove: [item: MeterItem]
  clearError: []
}>()
const opened = ref(false)
const editing = shallowRef<MeterItem>()
const calcTypeLabels: Record<CalculationType, string> = {
  DIFFERENCE: '差值计费',
  DIRECT: '直接计费',
  FIXED: '固定计费',
}
const priceFormatter = new Intl.NumberFormat('zh-CN', {
  maximumFractionDigits: 6,
})
function edit(item?: MeterItem) {
  emit('clearError')
  editing.value = item
  opened.value = true
}
watch(
  () => props.savedVersion,
  () => {
    opened.value = false
  },
)
</script>

<template>
  <PageHeader title="收费项">
    <template #actions>
      <button class="btn btn-primary" :disabled="busy" @click="edit()">
        <AppIcon name="plus" :size="18" />新增收费项
      </button>
    </template>
  </PageHeader>
  <section class="panel meter-items-panel">
    <div class="section-heading">
      <h2>我的收费项目</h2>
      <p class="hint">在房源或房间中选择使用。调整单价不会改变已保存的账单。</p>
    </div>
    <AsyncState
      :loading="loading"
      :error="error"
      :has-content="items.length > 0"
      :empty="!items.length"
      empty-title="暂无收费项"
      empty-description="添加水费、电费或物业费等收费项，为抄表和账单做好准备。"
      @retry="emit('retry')"
    >
      <div class="meter-list">
        <article v-for="item in items" :key="item.id" class="meter-row">
          <span
            class="symbol"
            :class="
              item.calc_type === 'FIXED'
                ? 'tone-purple'
                : item.calc_type === 'DIFFERENCE'
                  ? 'tone-blue'
                  : 'tone-green'
            "
          >
            <AppIcon
              :name="
                item.calc_type === 'FIXED'
                  ? 'calendar'
                  : item.calc_type === 'DIFFERENCE'
                    ? 'meter'
                    : 'receipt'
              "
            />
          </span>
          <div class="meter-info">
            <h3>
              {{ item.code }}
              <span v-if="item.is_system" class="badge">系统项</span>
            </h3>
            <p class="muted">
              {{ calcTypeLabels[item.calc_type] }}
              <span v-if="item.calc_type === 'FIXED'"> · 每月自动计入账单</span>
              <span v-if="item.remark"> · {{ item.remark }}</span>
            </p>
          </div>
          <p class="meter-price">
            <strong>¥{{ priceFormatter.format(item.unit_price / 100) }}</strong
            ><span class="muted"> / {{ item.calc_type === 'FIXED' ? '月' : item.unit }}</span>
          </p>
          <div class="actions compact">
            <button
              class="icon-button"
              :aria-label="'编辑' + item.code"
              :disabled="busy"
              @click="edit(item)"
            >
              <AppIcon name="edit" :size="18" />
            </button>
            <button
              v-if="!item.is_system"
              class="icon-button btn-danger"
              :aria-label="'删除' + item.code"
              :disabled="busy"
              @click="emit('remove', item)"
            >
              <AppIcon name="trash" :size="18" />
            </button>
          </div>
        </article>
      </div>
    </AsyncState>
    <div v-if="offset || hasNext" class="pagination">
      <button
        class="btn btn-secondary"
        :disabled="loading || busy || !offset"
        @click="emit('page', Math.max(0, offset - 20))"
      >
        上一页
      </button>
      <span class="muted">第 {{ Math.floor(offset / 20) + 1 }} 页</span>
      <button
        class="btn btn-secondary"
        :disabled="loading || busy || !hasNext"
        @click="emit('page', offset + 20)"
      >
        下一页
      </button>
    </div>
  </section>
  <MeterItemDialog
    v-model="opened"
    :initial="editing"
    :busy="busy"
    :error="actionError"
    @save="emit('save', editing?.id ?? null, $event)"
  />
</template>

<style scoped>
.meter-row {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding: 1.1rem 0;
  border-top: 1px solid var(--border, #e8e9ed);
}
.meter-info {
  flex: 1;
  min-width: 0;
}
.meter-info h3 {
  margin: 0;
  font-size: 0.95rem;
  overflow-wrap: anywhere;
}
.meter-info p {
  margin: 0.35rem 0 0;
  font-size: 0.82rem;
  overflow-wrap: anywhere;
}
.meter-price {
  flex: 0 1 auto;
  font-size: 0.9rem;
  overflow-wrap: anywhere;
  text-align: right;
}
.meter-price strong {
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}
.pagination {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.75rem;
  flex-wrap: wrap;
  margin-top: 1.25rem;
}
@media (max-width: 640px) {
  .meter-items-panel {
    padding: 1rem;
  }
  .meter-row {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 0.65rem;
  }
  .meter-info {
    grid-column: 2 / -1;
  }
  .meter-price {
    grid-column: 1 / 3;
    text-align: left;
  }
  .meter-row .actions {
    flex-wrap: nowrap;
  }
}
</style>
