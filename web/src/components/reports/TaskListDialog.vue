<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import AppDialog from '@/components/common/AppDialog.vue'
import AsyncState from '@/components/common/AsyncState.vue'
import { getTasks } from '@/api/home'
import type { TaskPage } from '@/types/home'
import { useUnits } from '@/stores/units'
import { errorMessage, formatMoney } from '@/utils/format'
import { groupedTasks, taskRoute } from '@/utils/tasks'

const props = defineProps<{ initialKind: string }>()
const emit = defineEmits<{ close: [] }>()
const { units, accessVersion } = useUnits()
const kind = shallowRef(props.initialKind)
const unit = shallowRef(0)
const offset = shallowRef(0)
const fee = shallowRef('')
const groups = computed(() => groupedTasks(result.value?.rows ?? []))
const loading = shallowRef(false)
const error = shallowRef('')
const result = shallowRef<TaskPage>()
const from = shallowRef('')
const to = shallowRef('')
const reload = shallowRef(0)
const labels: Record<string, string> = {
  '': '全部待办',
  today: '今日应办',
  unissued: '应出未出',
  read: '待抄表',
  issue: '待开单',
  collect: '待收账款',
  deposit: '待收押金',
  credit: '多收待退',
  checkout: '退租待结算',
  expiry: '续租或交房',
  review: '待核对',
  upcoming: '未来七天',
}
const today = computed(() => kind.value === 'today')
watch([unit, kind, from, to, fee, accessVersion], () => {
  offset.value = 0
})
watch(
  [unit, kind, offset, from, to, reload, fee, accessVersion],
  async (_, __, onCleanup) => {
    const ctrl = new AbortController()
    onCleanup(() => ctrl.abort())
    loading.value = true
    error.value = ''
    result.value = undefined
    try {
      const next = await getTasks(
        {
          unit_id: unit.value || undefined,
          kind: kind.value,
          fee_kind: fee.value || undefined,
          group_by_lease: true,
          from_date: today.value ? undefined : from.value,
          to_date: today.value ? undefined : to.value,
          limit: 25,
          offset: offset.value,
        },
        ctrl.signal,
      )
      if (!ctrl.signal.aborted) result.value = next
    } catch (e) {
      if (!ctrl.signal.aborted) error.value = errorMessage(e)
    } finally {
      if (!ctrl.signal.aborted) loading.value = false
    }
  },
  { immediate: true },
)
</script>
<template>
  <AppDialog
    :model-value="true"
    title="租务待办"
    width="min(700px, calc(100vw - 28px))"
    @update:model-value="emit('close')"
  >
    <div class="stack">
      <div class="form-grid">
        <label class="field">
          <span>任务类型</span>
          <el-select v-model="kind" :empty-values="[null, undefined]" aria-label="任务类型">
            <el-option v-for="(text, id) in labels" :key="id" :value="id" :label="text" />
          </el-select>
        </label>
        <label class="field">
          <span>房源</span>
          <el-select v-model="unit" aria-label="房源">
            <el-option :value="0" label="全部可见房源" />
            <el-option v-for="u in units" :key="u.id" :value="u.id" :label="u.name" />
          </el-select>
        </label>
        <label class="field">
          <span>费用类型</span>
          <el-select v-model="fee" :empty-values="[null, undefined]" aria-label="费用类型">
            <el-option value="" label="全部费用" />
            <el-option value="RENT" label="房租" />
            <el-option value="METER" label="水电" />
            <el-option value="FIXED" label="固定费" />
          </el-select>
        </label>
        <template v-if="!today">
          <label class="field"><span>起日</span><input type="date" v-model="from" /></label>
          <label class="field"><span>截止日</span><input type="date" v-model="to" /></label>
        </template>
      </div>
      <AsyncState
        :loading="loading"
        :empty="!result?.total"
        :error="error"
        empty-title="没有相关待办"
        empty-description="可调整日期或任务类型查看其他项目。"
        @retry="reload++"
      >
        <p class="hint">
          共 {{ result?.lease_count }} 户 · {{ result?.total }} 条待办。退租欠款归原租约。
        </p>
        <article v-for="{ first, rows } in groups" :key="first.tenant_id">
          <div class="between">
            <strong
              >{{ first.unit_name }} ·
              <template v-if="first.floor">{{ first.floor }} 层 · </template
              >{{ first.room_no || '房间 #' + first.room_id }}</strong
            >
            <small>租约 #{{ first.tenant_id }} {{ first.archived ? ' · 已退租' : '' }}</small>
          </div>
          <div v-if="first.phone || first.name" class="contact">
            {{ first.name }}
            <a v-if="first.phone" class="text-link" :href="'tel:' + first.phone">{{
              first.phone
            }}</a>
          </div>
          <RouterLink
            v-for="(task, index) in rows"
            :key="task.bill_id ?? index + '-' + task.kind"
            :to="taskRoute(task)"
            class="between entry"
          >
            <span
              >{{ task.date }} · {{ task.description
              }}<template v-if="task.bill_id"> · #{{ task.bill_id }}</template></span
            >
            <small v-if="task.settled">已结 {{ formatMoney(task.settled) }}</small>
            <small v-if="task.kind === 'checkout' && task.follow_up_date"
              >跟进 {{ task.follow_up_date }}</small
            >
            <b v-if="task.amount != null">{{ formatMoney(task.amount) }}</b>
          </RouterLink>
        </article>
      </AsyncState>
    </div>
    <template #footer>
      <button class="btn" :disabled="offset === 0 || loading" @click="offset -= 25">上一页</button>
      <button
        class="btn"
        :disabled="loading || offset + 25 >= (result?.lease_count ?? 0)"
        @click="offset += 25"
      >
        下一页
      </button>
      <button class="btn btn-primary" @click="emit('close')">关闭</button>
    </template>
  </AppDialog>
</template>
<style scoped>
.entry {
  padding: 0.65rem 0;
  flex-wrap: wrap;
  color: var(--text-primary);
  gap: 0.45rem;
  overflow-wrap: anywhere;
}
.entry span {
  flex: 1 1 12rem;
}
.entry span,
.contact {
  font-size: 0.83rem;
  color: var(--text-secondary);
}
.entry:hover span {
  color: var(--accent);
}
.contact {
  margin-top: 0.45rem;
}
article {
  padding: 1rem 0.15rem;
  border-bottom: 1px solid var(--hairline);
}
</style>
