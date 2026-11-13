<script setup lang="ts">
import { ref, useId } from 'vue';
defineProps<{ label: string; active?: boolean }>();
const emit = defineEmits<{ click: [event: MouseEvent] }>();
const button = ref<HTMLButtonElement | null>(null);
const showing = ref(false);
const position = ref({ left: '0px', top: '0px' });
const id = useId();
function show(): void {
  const box = button.value?.getBoundingClientRect();
  if (!box) return;
  position.value = { left: `${box.left + box.width / 2}px`, top: `${box.bottom + 7}px` };
  showing.value = true;
}
</script>
<template>
  <button ref="button" class="icon-button hover-action" :class="{ 'is-active': active }" :aria-label="label" :aria-describedby="showing ? id : undefined" @click.stop="emit('click', $event)" @pointerenter="show" @pointerleave="showing = false" @focus="show" @blur="showing = false"><slot /></button>
  <Teleport to="body"><span v-if="showing" :id="id" role="tooltip" class="action-tooltip" :style="position">{{ label }}</span></Teleport>
</template>
