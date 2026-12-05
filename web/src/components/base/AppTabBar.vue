<script setup lang="ts">
interface Tab {
  key: string;
  label: string;
}

defineProps<{ tabs: Tab[]; modelValue: string }>();
const emit = defineEmits<{ "update:modelValue": [string] }>();
</script>

<template>
  <div class="tabbar">
    <div class="tabbar__tabs" role="tablist">
      <button
        v-for="t in tabs"
        :key="t.key"
        type="button"
        role="tab"
        class="tabbar__tab"
        :aria-selected="t.key === modelValue"
        :class="{ 'tabbar__tab--active': t.key === modelValue }"
        @click="emit('update:modelValue', t.key)"
      >
        {{ t.label }}
      </button>
    </div>
    <div class="tabbar__actions">
      <slot name="actions" />
    </div>
  </div>
</template>

<style scoped>
.tabbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 18px;
}

.tabbar__tabs {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 4px;
  border-radius: var(--radius-md);
  background: var(--surface-sunken);
  border: 1px solid var(--border);
  max-width: 100%;
  overflow-x: auto;
  scrollbar-width: none;
}

.tabbar__tabs::-webkit-scrollbar {
  display: none;
}

.tabbar__tab {
  border: none;
  background: transparent;
  color: var(--text-muted);
  font-size: 13.5px;
  font-weight: 500;
  padding: 7px 14px;
  border-radius: 9px;
  cursor: pointer;
  white-space: nowrap;
  flex: none;
  transition: color 0.16s ease, background 0.16s ease, box-shadow 0.16s ease, transform 0.12s ease;
}

.tabbar__tab:hover {
  color: var(--text);
}

.tabbar__tab:active {
  transform: scale(0.98);
}

.tabbar__tab--active,
.tabbar__tab--active:hover {
  background: var(--tab-active-bg);
  color: var(--text);
  font-weight: 600;
  box-shadow: 0 1px 3px rgba(24, 24, 27, 0.08), 0 0 0 1px var(--tab-active-border);
}

.tabbar__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

@media (max-width: 650px) {
  .tabbar {
    gap: 10px;
    margin-bottom: 14px;
  }

  .tabbar__tabs {
    width: 100%;
  }

  .tabbar__tab {
    flex: 1 0 auto;
    text-align: center;
    padding: 8px 12px;
  }

  .tabbar__actions:empty {
    display: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .tabbar__tab {
    transition: none;
  }
  .tabbar__tab:active {
    transform: none;
  }
}
</style>
