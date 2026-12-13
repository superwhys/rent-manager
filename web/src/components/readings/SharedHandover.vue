<script setup lang="ts">
import type { ReadingPreview } from '@/types/readings'
import ReadingChanges from './ReadingChanges.vue'

defineProps<{ data: NonNullable<ReadingPreview['handover']> }>()
const confirmed = defineModel<boolean>({ required: true })
</script>

<template>
  <section class="stack">
    <strong>下一户 · 租约 #{{ data.tenant_id }}</strong>
    <p class="hint">同一天交接，两户使用同一表底。请分别向两户补收或退款，系统不会跨租约转抵。</p>
    <p v-for="row in data.openings" :key="row.meter_item_id" class="hint">
      {{ row.scheduled_date }} · 表项 #{{ row.meter_item_id }} · 新表底 {{ row.current_reading }}
    </p>
    <ReadingChanges v-if="data.changes.length" :changes="data.changes" />
    <p v-else class="hint">下一户已出费用无差额，未出费用将采用新表底。</p>
    <label class="check"
      ><input v-model="confirmed" type="checkbox" required />我已核对两份租约，同意同时更正</label
    >
  </section>
</template>
