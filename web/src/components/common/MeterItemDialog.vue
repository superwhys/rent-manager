<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import AppDialog from '@/components/common/AppDialog.vue'
import { yuanToUnitPrice } from '@/utils/meterItemValidation'
import type { CalculationType, MeterItem, MeterItemInput } from '@/types/meterItems'

const opened = defineModel<boolean>({ required: true })
const props = defineProps<{ initial?: MeterItem; busy: boolean; error: string }>()
const emit = defineEmits<{ save: [value: MeterItemInput] }>()

const draft = reactive({
  code: '',
  unit: '',
  unit_price: 0,
  calc_type: 'DIFFERENCE' as CalculationType,
  remark: '',
})
const isFixed = computed(() => draft.calc_type === 'FIXED')
const unitPrice = computed(() => yuanToUnitPrice(draft.unit_price, draft.calc_type))
const canSave = computed(
  () =>
    !props.busy &&
    !!draft.code.trim() &&
    (isFixed.value || !!draft.unit.trim()) &&
    unitPrice.value !== undefined &&
    [...draft.code.trim()].length <= 255 &&
    [...draft.unit.trim()].length <= 255,
)

watch(opened, (visible) => {
  if (!visible) return
  const item = props.initial
  Object.assign(draft, {
    code: item?.code ?? '',
    unit: item?.unit ?? '',
    unit_price: item ? item.unit_price / 100 : 0,
    calc_type: item?.calc_type ?? 'DIFFERENCE',
    remark: item?.remark ?? '',
  })
}, { immediate: true })

function save() {
  if (!canSave.value || unitPrice.value === undefined) return
  emit('save', {
    code: draft.code.trim(),
    unit: isFixed.value ? '月' : draft.unit.trim(),
    unit_price: unitPrice.value,
    calc_type: draft.calc_type,
    remark: draft.remark.trim(),
  })
}
</script>

<template>
  <AppDialog
    v-model="opened"
    class="meter-item-dialog"
    :title="initial ? '编辑收费项' : '新增收费项'"
    width="540px"
    :close-on-click-modal="false"
    :show-close="!busy"
    :close-on-press-escape="!busy"
  >
    <form class="meter-form" @submit.prevent="save">
      <label class="field">
        <span>名称 / 编码</span>
        <input
          v-model="draft.code"
          maxlength="255"
          required
          placeholder="例如：水费、物业费"
          :disabled="busy"
        />
      </label>
      <label class="field">
        <span>计费方式</span>
        <el-select v-model="draft.calc_type" :disabled="busy" aria-label="计费方式">
          <el-option value="DIFFERENCE" label="差值计费" />
          <el-option value="DIRECT" label="直接计费" />
          <el-option value="FIXED" label="固定计费" />
        </el-select>
        <small class="muted">{{
          isFixed
            ? '房间选用后，每月生成账单时自动加入此金额，无需抄表。'
            : draft.calc_type === 'DIFFERENCE'
              ? '本次读数减去上次读数，计算实际用量。'
              : '以本次录入的数值作为用量。'
        }}</small>
      </label>
      <div :class="{ 'form-grid': !isFixed }">
        <label v-if="!isFixed" class="field">
          <span>计量单位</span>
          <input
            v-model="draft.unit"
            maxlength="255"
            required
            placeholder="例如：吨、度"
            :disabled="busy"
          />
        </label>
        <label class="field">
          <span>{{ isFixed ? '固定金额（元/月）' : '单价（元）' }}</span>
          <input
            v-model.number="draft.unit_price"
            inputmode="decimal"
            type="number"
            min="0"
            :step="isFixed ? '0.01' : 'any'"
            required
            :disabled="busy"
          />
        </label>
      </div>
      <label class="field">
        <span>备注（选填）</span>
        <textarea v-model="draft.remark" maxlength="255" rows="2" :disabled="busy" />
      </label>
      <p v-if="unitPrice === undefined" class="form-error" role="alert">
        {{
          isFixed ? '请输入有效的非负固定金额，最多保留两位小数。' : '请输入有效的非负单价。'
        }}
      </p>
      <p v-if="error" class="form-error" role="alert">
        {{ error }}
      </p>
      <div class="dialog-actions">
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="busy"
          @click="opened = false"
        >
          取消
        </button>
        <button type="submit" class="btn btn-primary" :disabled="!canSave">
          {{ busy ? '正在保存…' : '保存收费项' }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>

<style scoped>
.meter-form {
  padding-right: 0.5rem;
  display: grid;
  gap: 1.2rem;
}
.dialog-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.75rem;
  flex-wrap: wrap;
}
.form-error {
  color: var(--danger);
  font-size: 0.875rem;
}
</style>
