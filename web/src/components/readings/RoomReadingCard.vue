<script setup lang="ts">
import type { RoomMonthReadings } from '@/types/readings'
import { formatMoney } from '@/utils/format'

defineProps<{ room: RoomMonthReadings; disabled: boolean; canEdit: boolean }>()
defineEmits<{ edit: [room: RoomMonthReadings] }>()
</script>

<template>
  <article class="panel reading-card">
    <div class="card-heading">
      <div>
        <h2>{{ room.room_no }}</h2>
        <span class="muted"
          >{{ room.scheduled_date }} ·
          {{
            room.kind === 'OPEN'
              ? '入住表底'
              : room.kind === 'CLOSE'
                ? '退租交接'
                : room.kind === 'RATE'
                  ? '换价分界'
                  : room.rent_due
                    ? '房租与水电'
                    : '水电月结'
          }}
          · #{{ room.tenant_id }}</span
        >
      </div>
      <span
        class="reading-status"
        :class="{ pending: !room.is_active && room.missing_count > 0, vacant: room.is_active }"
      >
        {{
          room.pending_review
            ? '待核对'
            : room.missing_count > 0
              ? `待录入 ${room.missing_count} 项`
              : room.readings.length
                ? '已完成'
                : '无需抄表'
        }}
      </span>
    </div>
    <div class="reading-lines">
      <div v-for="line in room.readings" :key="line.meter_item.id" class="reading-line">
        <div class="reading-name">
          <strong>{{ line.meter_item.code }}</strong>
          <span class="muted">
            {{
              line.is_recorded
                ? `${line.usage_amount == null ? '—' : Number(line.usage_amount.toFixed(4))} ${line.meter_item.unit}`
                : line.covered
                  ? '已合并'
                  : '尚未录入'
            }}
          </span>
        </div>
        <div class="reading-value">
          <strong>{{ line.is_recorded ? formatMoney(line.fee) : '—' }}</strong>
          <span v-if="line.is_recorded" class="muted">读数 {{ line.current_reading }}</span>
          <span v-else-if="line.previous_reading != null" class="muted"
            >{{ line.previous_date }} · 上次 {{ line.previous_reading }}</span
          >
        </div>
      </div>
      <p v-if="!room.readings.length" class="muted unconfigured">
        没有按读数计费的项目，固定收费会在生成账单时计入。
      </p>
    </div>
    <div class="card-footer">
      <div>
        <span class="muted">本次费用</span>
        <strong>{{ formatMoney(room.total_fee) }}</strong>
      </div>
      <el-button
        v-if="room.readings.length"
        :type="canEdit && room.missing_count ? 'primary' : 'default'"
        :disabled="disabled"
        @click="$emit('edit', room)"
      >
        {{ !canEdit ? '查看读数' : room.missing_count ? '录入读数' : '查看与编辑' }}
      </el-button>
    </div>
  </article>
</template>

<style scoped>
.reading-card {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}
.card-heading,
.card-footer,
.reading-line {
  display: flex;
  gap: 0.75rem;
  justify-content: space-between;
  align-items: center;
}
.card-heading .muted,
.card-footer .muted {
  font-size: 0.8rem;
}
.reading-status {
  font-size: 0.77rem;
  font-weight: 550;
  padding: 0.25rem 0.65rem;
  border-radius: 2rem;
  background: var(--green-soft);
  color: var(--green);
  flex-shrink: 0;
}
.reading-status.pending {
  color: var(--orange);
  background: var(--orange-soft);
}
.reading-status.vacant {
  background: var(--surface-secondary);
  color: var(--text-secondary);
}
.reading-line {
  border-top: 1px solid var(--hairline);
  padding: 0.7rem 0;
  font-size: 0.9rem;
}
.reading-name,
.reading-value {
  display: grid;
  gap: 0.15rem;
  min-width: 0;
  overflow-wrap: anywhere;
}
.reading-value {
  text-align: right;
}
.reading-line .muted,
.unconfigured {
  font-size: 0.81rem;
}
.card-footer {
  margin-top: auto;
  flex-wrap: wrap;
}
.card-footer strong {
  display: block;
  font-size: 1.15rem;
  overflow-wrap: anywhere;
}
@media (max-width: 460px) {
  .reading-card {
    gap: 0.55rem;
  }
  .reading-line {
    padding: 0.55rem 0;
  }
}
</style>
