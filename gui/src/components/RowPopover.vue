<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
const props = defineProps<{ anchor: { x: number; y: number }; items: Array<{ id: string; label: string }> }>();
const emit = defineEmits<{ select: [id: string]; close: [] }>();
const menu = ref<HTMLElement | null>(null);
const style = computed(() => ({ left: `${Math.max(8, Math.min(props.anchor.x - 192, innerWidth - 200))}px`, top: `${Math.min(props.anchor.y + 5, innerHeight - props.items.length * 36 - 30)}px` }));
const previous = document.activeElement as HTMLElement | null;
function keyboard(event: KeyboardEvent): void {
  if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); emit('close'); }
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault(); event.stopPropagation();
    const buttons = [...menu.value!.querySelectorAll<HTMLButtonElement>('button')];
    const index = buttons.indexOf(document.activeElement as HTMLButtonElement);
    buttons[(index + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length]?.focus();
  }
}
onMounted(async () => { await nextTick(); menu.value?.querySelector('button')?.focus(); });
onBeforeUnmount(() => { previous?.focus(); });
</script>
<template>
  <Teleport to="body"><div class="popover-layer" @click.self="emit('close')" @keydown="keyboard"><div ref="menu" class="row-popover floating-popover" role="menu" :style="style"><button v-for="item in items" :key="item.id" role="menuitem" @click="emit('select', item.id)">{{ item.label }}</button></div></div></Teleport>
</template>
