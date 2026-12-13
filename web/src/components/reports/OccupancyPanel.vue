<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from '@/components/common/AppIcon.vue'
import type { HomeSummary } from '@/types/home'

const props = defineProps<{
  counts: HomeSummary['building_room_summary']
  visible: number
}>()
const percent = computed(() =>
  props.counts.room_count
    ? (props.counts.rented_room_count / props.counts.room_count) * 100
    : 0,
)
</script>

<template>
  <section class="panel occupancy">
    <div class="between">
      <h2>出租情况</h2>
      <RouterLink class="text-link" to="/properties">
        {{ counts.building_count }} 处房源 <AppIcon name="chevron-right" :size="15" />
      </RouterLink>
    </div>
    <div v-if="visible" class="occupancy-data">
      <div class="ring">
        <svg viewBox="0 0 120 120" aria-hidden="true">
          <circle cx="60" cy="60" r="52" stroke="var(--surface-muted)" />
          <circle
            v-if="percent"
            cx="60"
            cy="60"
            r="52"
            pathLength="100"
            :stroke-dasharray="`${percent} 100`"
            stroke-linecap="round"
            stroke="url(#occupancy-progress)"
            transform="rotate(-90 60 60)"
          />
          <defs>
            <linearGradient id="occupancy-progress" x1="0" y1="0" x2="1" y2=".8">
              <stop stop-color="#38d1c2" />
              <stop offset="1" stop-color="#12ab86" />
            </linearGradient>
          </defs>
        </svg>
        <strong class="amount">{{
          counts.room_count ? Math.round(percent) + '%' : '—'
        }}</strong>
        <span class="muted">出租率</span>
      </div>
      <dl>
        <div>
          <dt>房间总数</dt>
          <dd>{{ counts.room_count }} <small>间</small></dd>
        </div>
        <div>
          <dt>已出租</dt>
          <dd>{{ counts.rented_room_count }} <small>间</small></dd>
        </div>
        <div>
          <dt>空置</dt>
          <dd>{{ counts.vacant_room_count }} <small>间</small></dd>
        </div>
      </dl>
    </div>
    <p v-else class="muted">当前账号没有房间查看权限。</p>
    <div class="occupancy-foot">
      <span>{{
        visible < counts.building_count ? '仅统计有查看权限的房源' : '按当前房间状态统计'
      }}</span>
      <RouterLink v-if="visible" class="text-link" to="/rooms?vacant=1"
        >查看空房 <AppIcon name="arrow-right" :size="16"
      /></RouterLink>
    </div>
  </section>
</template>

<style scoped>
.occupancy {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 1.35rem;
}
.occupancy-data {
  display: flex;
  align-items: center;
  justify-content: space-around;
  gap: 1rem;
}
.ring {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  width: min(48%, 10rem);
  aspect-ratio: 1;
}
.ring svg {
  width: 100%;
  height: 100%;
  position: absolute;
  inset: 0;
  fill: none;
  stroke-width: 11;
}
.ring strong {
  font-size: clamp(1.45rem, 2.35vw, 2rem);
  line-height: 1.25;
}
.ring span,
dd small,
.occupancy-foot {
  font-size: 0.8rem;
  color: var(--text-secondary);
}
dl {
  display: grid;
  gap: 0.8rem;
  min-width: 45%;
}
dl div,
.occupancy-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.55rem;
}
dt {
  font-size: 0.87rem;
  color: var(--text-secondary);
}
dt::before {
  content: '';
  display: inline-block;
  height: 0.48rem;
  width: 0.48rem;
  background: var(--accent);
  border-radius: 50%;
  margin-right: 0.45rem;
}
dl div:nth-child(2) dt::before {
  background: #13ba94;
}
dl div:nth-child(3) dt::before {
  background: var(--text-tertiary);
}
dd {
  font-size: 1.18rem;
  font-weight: 600;
}
dd small {
  font-weight: 400;
}
.occupancy-foot {
  flex-wrap: wrap;
  border-top: 1px solid var(--hairline);
  padding-top: 1rem;
}
@media (max-width: 420px) {
  .ring {
    width: 42%;
  }
  dl {
    flex: 1;
  }
}
</style>
