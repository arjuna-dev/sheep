<script setup lang="ts">
import { computed } from 'vue';
import { Archive, Folder, FolderOpen, MessageSquare, MoreHorizontal, Pin, Plus } from 'lucide-vue-next';
import HoverAction from './HoverAction.vue';
import { activityLabel, chatTitle, projectHarness, projectTitle } from '../services/catalog';
import type { CheckoutTarget } from '../shared/types';
const props = defineProps<{ target: CheckoutTarget; selected?: boolean; expanded?: boolean; fallback: SheepHarness; diagram?: boolean }>();
const emit = defineEmits<{ select: [event: MouseEvent]; pin: []; archive: []; newChat: [event: MouseEvent]; menu: [event: MouseEvent] }>();
const title = computed(() => props.target.kind === 'chat' ? chatTitle(props.target.item) : projectTitle(props.target.item));
const pinned = computed(() => props.target.kind === 'chat' ? props.target.item.Settings?.pinned : props.target.item.pinned);
const subtitle = computed(() => props.target.kind === 'chat' ? activityLabel(props.target.item.harness, props.target.item.updatedAt) : activityLabel(projectHarness(props.target.item, props.fallback), props.target.item.last_activity_at));
</script>
<template>
  <div class="catalog-row" :class="{ selected, 'diagram-row': diagram }">
    <button class="catalog-row-main" :aria-label="title" @click="emit('select', $event)">
      <MessageSquare v-if="target.kind === 'chat'" :size="15" />
      <FolderOpen v-else-if="expanded" :size="16" /><Folder v-else :size="16" />
      <span class="catalog-row-copy"><span class="catalog-row-title"><span v-if="pinned" class="pin-prefix">* </span>{{ title }}</span><span class="catalog-row-meta">{{ subtitle }}</span></span>
    </button>
    <span class="catalog-row-actions">
      <HoverAction v-if="target.kind === 'project'" label="New chat in project" @click="emit('newChat', $event)"><Plus :size="14" /></HoverAction>
      <HoverAction :label="pinned ? 'Unpin' : 'Pin'" :active="Boolean(pinned)" @click="emit('pin')"><Pin :size="13" /></HoverAction>
      <HoverAction v-if="target.kind === 'chat'" label="Archive chat" @click="emit('archive')"><Archive :size="13" /></HoverAction>
      <HoverAction v-else label="Project options" @click="emit('menu', $event)"><MoreHorizontal :size="15" /></HoverAction>
    </span>
  </div>
</template>
