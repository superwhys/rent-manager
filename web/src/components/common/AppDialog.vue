<script setup lang="ts">
const visible = defineModel<boolean>({ required: true })
defineProps<{ title: string }>()
</script>

<template>
  <el-dialog
    class="app-sheet"
    :model-value="visible"
    :title="title"
    align-center
    append-to-body
    destroy-on-close
    :close-on-click-modal="false"
    @close="visible = false"
  >
    <el-scrollbar
      :max-height="
        $slots.footer ? 'max(5rem, calc(90dvh - 12rem))' : 'max(5rem, calc(90dvh - 7rem))'
      "
      :tabindex="0"
      :aria-label="title"
    >
      <div class="sheet-body"><slot /></div>
    </el-scrollbar>
    <template v-if="$slots.footer" #footer>
      <div class="dialog-actions"><slot name="footer" /></div>
    </template>
  </el-dialog>
</template>

<style scoped>
.sheet-body {
  padding: 0.3rem 0.7rem 0.35rem 0.25rem;
}
.sheet-body :deep(form > :is(.dialog-actions, .form-actions, .editor-actions)) {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.75rem;
  position: sticky;
  bottom: 0;
  z-index: 2;
  margin: 0 -0.18rem;
  padding: 0.85rem 0.18rem 0.15rem;
  border-top: 1px solid var(--hairline);
  background: var(--surface);
}
.sheet-body :deep(:is(input, textarea, button)) {
  scroll-margin-bottom: 5rem;
}
@media (max-height: 480px) {
  .sheet-body :deep(form > :is(.dialog-actions, .form-actions, .editor-actions)) {
    position: static;
  }
}
</style>
