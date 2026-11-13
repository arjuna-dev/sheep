<script setup lang="ts">
import { computed, ref } from 'vue';

const props = defineProps<{ items: SheepUsageGroup[] }>();
const visibleCount = ref(8);
const rows = computed(() => props.items.slice(0, visibleCount.value));
const maxValue = computed(() => Math.max(1, ...props.items.map((item) => item.input + item.output)));
</script>

<template>
  <div v-if="rows.length" class="usage-list">
    <div v-for="item in rows" :key="item.key" class="usage-list-row">
      <span class="usage-list-name" :title="item.label">{{ item.label }}</span>
      <span class="usage-list-value">{{ new Intl.NumberFormat().format(item.input + item.output) }}</span>
      <div class="usage-list-track"><i :style="{ width: `${Math.max(2, (item.input + item.output) / maxValue * 100)}%` }"></i></div>
    </div>
    <button v-if="items.length > visibleCount" class="show-more" @click="visibleCount += 15">Show more <span>+15</span></button>
  </div>
  <p v-else class="search-empty">No token counts recorded</p>
</template>
