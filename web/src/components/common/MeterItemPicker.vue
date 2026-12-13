<script setup lang="ts">
import type { UnitMeterItem } from '@/types/units'
import { formatReadingPrice } from '@/utils/readings'

const selected = defineModel<number[]>({ required: true })
defineProps<{ items: UnitMeterItem[]; locked?: UnitMeterItem[]; owner: boolean }>()
</script>

<template>
  <div v-if="items.length" class="choices">
    <label
      v-for="item in items"
      :key="item.id"
      :class="{ selected: selected.includes(item.id) }"
    >
      <input
        v-model="selected"
        type="checkbox"
        :aria-label="item.code"
        :value="item.id"
        :disabled="locked?.some((value) => value.id === item.id)"
      />
      <span
        >{{ item.code }}
        <small>{{ formatReadingPrice(item.unit_price) }} / {{ item.unit }}</small>
      </span>
    </label>
  </div>
  <p v-else class="hint">
    {{ owner ? '还没有收费项，可以先保存，稍后在收费项中创建。' : '暂无可选收费项' }}
  </p>
</template>

<style scoped>
.choices {
  width: 100%;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.65rem;
}
.choices label {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  padding: 0.7rem;
  border: 1px solid var(--border);
  border-radius: 0.9rem;
  font-size: 0.9rem;
  line-height: 1.5;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.choices input {
  flex-shrink: 0;
  margin: 0;
}
.choices small {
  display: block;
  color: var(--text-secondary);
  font-size: 0.78rem;
}
.choices .selected {
  background: var(--accent-soft);
  border-color: var(--el-color-primary-light-7);
}
@media (max-width: 400px) {
  .choices label {
    padding: 0.55rem;
    gap: 0.4rem;
    font-size: 0.85rem;
  }
  .choices small {
    font-size: 0.72rem;
  }
}
</style>
