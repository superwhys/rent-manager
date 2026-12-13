<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { createMeterItem } from '@/api/meterItems'
import { createRoomType } from '@/api/roomTypes'
import type { FormInstance, FormRules } from 'element-plus'
import { errorMessage } from '@/utils/format'
import type { MeterItemInput } from '@/types/meterItems'
import type { Room, RoomUpdateInput } from '@/types/rooms'
import type { RoomType } from '@/types/roomTypes'
import type { Unit, UnitMeterItem } from '@/types/units'
import MeterItemDialog from '@/components/common/MeterItemDialog.vue'
import MeterItemPicker from '@/components/common/MeterItemPicker.vue'

const props = defineProps<{
  initial?: Room
  unit: Unit
  units: Unit[]
  roomTypes: RoomType[]
  meterItems: UnitMeterItem[]
  saving: boolean
  error: string
}>()
const emit = defineEmits<{
  submit: [value: RoomUpdateInput]
  cancel: []
  newType: [type: RoomType]
  newMeterItem: [item: UnitMeterItem]
}>()
const newType = ref('')
const addingType = ref(false)
const showTypeField = ref(false)

async function addType() {
  const name = newType.value.trim()
  if (addingType.value || !name) return
  if ([...name].length > 12) {
    validationError.value = '房型名称最多 12 个字符'
    return
  }
  addingType.value = true
  validationError.value = ''
  try {
    const type = await createRoomType(name)
    emit('newType', type)
    draft.room_type_id = type.id
    newType.value = ''
    showTypeField.value = false
  } catch (cause) {
    validationError.value = errorMessage(cause)
  } finally {
    addingType.value = false
  }
}
const form = ref<FormInstance>()
const validationError = ref('')
const draft = reactive({
  room_no: props.initial?.room_no ?? '',
  floor: props.initial?.floor ?? 1,
  rentYuan: props.initial ? props.initial.price / 100 : undefined,
  size: props.initial?.size ?? undefined,
  unit_id: props.initial?.unit_id ?? props.unit.id,
  room_type_id: props.initial?.room_type_id ?? undefined,
  meter_item_ids:
    props.initial?.meter_items.map((item) => item.id) ??
    props.unit.default_meter_items?.map((item) => item.id) ??
    [],
})
const availableUnits = computed(() =>
  props.units.filter(
    (unit) =>
      unit.id === props.unit.id ||
      (props.unit.account_id && unit.account_id === props.unit.account_id),
  ),
)
const meterOptions = computed(() => {
  const items = new Map(props.meterItems.map((item) => [item.id, item]))
  for (const item of props.unit.default_meter_items ?? []) items.set(item.id, item)
  for (const item of props.initial?.meter_items ?? []) items.set(item.id, item)
  return [...items.values()]
})
const canAddMeter = computed(() => !props.initial && props.unit.is_owner)
const meterDialogOpen = shallowRef(false)
const addingMeter = shallowRef(false)
const meterError = shallowRef('')

function openMeterDialog() {
  meterError.value = ''
  meterDialogOpen.value = true
}

async function addMeterItem(input: MeterItemInput) {
  if (!canAddMeter.value || props.saving || addingMeter.value) return
  addingMeter.value = true
  meterError.value = ''
  try {
    const item = await createMeterItem(input)
    emit('newMeterItem', item)
    draft.meter_item_ids.push(item.id)
    meterDialogOpen.value = false
  } catch (cause) {
    meterError.value = errorMessage(cause)
  } finally {
    addingMeter.value = false
  }
}

const roomTypeOptions = computed(() => {
  if (!props.initial || props.roomTypes.some((type) => type.id === props.initial?.room_type_id))
    return props.roomTypes
  return [
    ...props.roomTypes,
    {
      id: props.initial.room_type_id,
      name: `房型 #${props.initial.room_type_id}`,
    },
  ]
})
const rules: FormRules = {
  room_no: [
    {
      required: true,
      whitespace: true,
      message: '请输入房间号',
      trigger: 'blur',
    },
  ],
  floor: [
    {
      required: true,
      type: 'integer',
      min: 0,
      message: '楼层须为不小于 0 的整数',
      trigger: 'change',
    },
  ],
  rentYuan: [
    {
      required: true,
      type: 'number',
      min: props.initial ? 0 : 0.01,
      message: '请输入有效月租金额',
      trigger: 'change',
    },
  ],
  size: [
    {
      required: true,
      type: 'integer',
      min: 1,
      message: '面积须为大于 0 的整数',
      trigger: 'change',
    },
  ],
  room_type_id: [
    {
      required: true,
      type: 'integer',
      min: 1,
      message: '请选择或填写有效房型',
      trigger: 'change',
    },
  ],
}

async function submit() {
  if (props.saving || meterDialogOpen.value || !(await form.value?.validate().catch(() => false)))
    return
  validationError.value = ''
  const meterIDs = draft.meter_item_ids
  if (meterIDs.some((id) => !Number.isSafeInteger(id) || id < 1)) {
    validationError.value = '收费项目 ID 须为正整数，多个 ID 用逗号分隔'
    return
  }
  if (
    draft.size === undefined ||
    draft.rentYuan === undefined ||
    draft.room_type_id === undefined
  )
    return
  if (
    !Number.isSafeInteger(draft.floor) ||
    !Number.isSafeInteger(draft.size) ||
    !Number.isSafeInteger(draft.room_type_id)
  ) {
    validationError.value = '楼层、面积和房型 ID 须为有效整数'
    return
  }
  const price = Math.round(draft.rentYuan * 100)
  if (!Number.isSafeInteger(price)) {
    validationError.value = '月租金额超出可用范围'
    return
  }
  emit('submit', {
    room_no: draft.room_no.trim(),
    floor: draft.floor,
    size: draft.size,
    price,
    unit_id: draft.unit_id,
    room_type_id: draft.room_type_id,
    meter_item_ids: [...new Set(meterIDs)],
  })
}
</script>

<template>
  <el-form
    ref="form"
    :model="draft"
    :rules="rules"
    label-position="top"
    @submit.prevent="submit"
  >
    <el-form-item v-if="initial" label="所属楼栋">
      <el-select v-model="draft.unit_id" :disabled="initial.has_tenant">
        <el-option
          v-for="item in availableUnits"
          :key="item.id"
          :disabled="
            !initial &&
            unit.default_meter_items?.some((defaultItem) => defaultItem.id === item.id)
          "
          :value="item.id"
          :label="item.name"
        />
      </el-select>
    </el-form-item>
    <div class="form-grid">
      <el-form-item label="房间号" prop="room_no">
        <el-input v-model="draft.room_no" placeholder="例如：301" />
      </el-form-item>
      <el-form-item label="楼层" prop="floor">
        <el-input-number
          v-model="draft.floor"
          :min="0"
          :precision="0"
          controls-position="right"
        />
      </el-form-item>
      <el-form-item label="月租金（元）" prop="rentYuan">
        <el-input-number
          v-model="draft.rentYuan"
          :disabled="initial?.has_tenant"
          :min="initial ? 0 : 0.01"
          :precision="2"
          :step="0.01"
          controls-position="right"
        />
      </el-form-item>
      <el-form-item label="面积（㎡）" prop="size">
        <el-input-number
          v-model="draft.size"
          :min="1"
          :precision="0"
          controls-position="right"
        />
      </el-form-item>
    </div>
    <el-form-item label="房型" prop="room_type_id">
      <el-select v-model="draft.room_type_id" placeholder="选择房型">
        <el-option
          v-for="type in roomTypeOptions"
          :key="type.id"
          :value="type.id"
          :label="type.name"
        />
      </el-select>
      <div v-if="unit.is_owner && (!roomTypes.length || showTypeField)" class="inline-type">
        <el-input
          v-model="newType"
          placeholder="房型名，最多 12 个字符"
          aria-label="新房型名称"
          @keydown.enter.prevent="addType"
        />
        <el-button :loading="addingType" :disabled="!newType.trim()" @click="addType"
          >添加房型</el-button
        >
      </div>
      <button
        v-else-if="unit.is_owner"
        type="button"
        class="text-link form-hint"
        @click="showTypeField = true"
      >
        添加新房型
      </button>
      <p v-if="!unit.is_owner" class="muted form-hint">房型和收费项由房东维护。</p>
    </el-form-item>
    <p v-if="initial?.has_tenant" class="hint lease-note">
      在租期间，请从租约调整租金或办理退租。修改房间收费项目不影响已签租约。
    </p>
    <el-form-item label="收费项目">
      <MeterItemPicker
        v-if="meterOptions.length || !canAddMeter"
        v-model="draft.meter_item_ids"
        :items="meterOptions"
        :locked="initial ? undefined : unit.default_meter_items"
        :owner="unit.is_owner"
      />
      <div v-if="canAddMeter" class="meter-add">
        <span v-if="!meterOptions.length" class="muted">还没有收费项</span>
        <button type="button" class="text-link" :disabled="saving" @click="openMeterDialog">
          添加新收费项
        </button>
      </div>
      <p v-if="!initial" class="muted form-hint">
        新房间初始为空置。房源默认项会自动加入，保存后可以单独调整。
      </p>
      <p class="muted form-hint">固定计费项无需抄表，每月生成账单时自动计入。</p>
    </el-form-item>
    <el-alert
      v-if="error || validationError"
      :title="error || validationError"
      type="error"
      :closable="false"
      show-icon
    />
    <div class="form-actions">
      <el-button :disabled="saving" @click="emit('cancel')">取消</el-button>
      <el-button type="primary" native-type="submit" :loading="saving">保存房间</el-button>
    </div>
  </el-form>
  <MeterItemDialog
    v-if="canAddMeter"
    v-model="meterDialogOpen"
    :busy="addingMeter"
    :error="meterError"
    @save="addMeterItem"
  />
</template>

<style scoped>
.inline-type {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 0.75rem;
  margin-top: 0.6rem;
}
.meter-add {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.5rem;
  width: 100%;
  min-height: 2rem;
}
.meter-add .text-link {
  font-size: 0.78rem;
}
.lease-note {
  margin-bottom: 1rem;
}
.form-grid {
  row-gap: 0.25rem;
}
.el-input-number {
  width: 100%;
}
.form-hint {
  margin: 0.5rem 0 0;
  font-size: 0.78rem;
  line-height: 1.6;
}
.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 0.6rem;
  margin-top: 1.5rem;
}
</style>
