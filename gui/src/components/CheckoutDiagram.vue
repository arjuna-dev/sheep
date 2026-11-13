<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { ArrowLeft, ChevronRight, Search, X } from 'lucide-vue-next';
import CatalogRow from './CatalogRow.vue';
import RowPopover from './RowPopover.vue';
import { chatTitle, popoverAnchor, fuzzyScore, projectHarness, projectTitle } from '../services/catalog';
import type { AnchorRect, CheckoutAction, CheckoutKind, CheckoutTarget } from '../shared/types';
const props = defineProps<{ kind: CheckoutKind; anchor: AnchorRect; chats: SheepConversation[]; projects: SheepProject[]; harnesses: SheepHarnessInfo[]; fallback: SheepHarness; actions: string[]; initialKey?: string }>();
const emit = defineEmits<{ close: []; action: [value: CheckoutAction]; pin: [target: CheckoutTarget]; archive: [target: CheckoutTarget] }>();
const phase = ref<'pick' | 'actions' | 'harness'>(props.initialKey ? 'actions' : 'pick');
const selectedKey = ref(props.initialKey || '');
const projectMenuKey = ref('');
const menuAnchor = ref({ x: 0, y: 0 });
const menuTarget = computed(() => targets.value.find((target) => key(target) === projectMenuKey.value));
const menuItems = computed(() => [{ id: 'pin', label: menuTarget.value && isPinned(menuTarget.value) ? 'Unpin' : 'Pin' }, { id: 'alias', label: 'Edit' }, { id: 'path', label: 'Reveal in Finder' }, { id: 'ignore', label: 'Remove project' }]);
function showProjectMenu(target: CheckoutTarget, event: MouseEvent): void { menuAnchor.value = popoverAnchor(event); projectMenuKey.value = key(target); }
function projectMenuAction(action: string): void { const target = menuTarget.value; projectMenuKey.value = ''; if (!target) return; if (action === 'pin') emit('pin', target); else emit('action', { target, action }); }
const query = ref('');
const highlighted = ref(0);
const input = ref<HTMLInputElement | null>(null);
const firstPanel = ref<HTMLElement | null>(null);
const secondPanel = ref<HTMLElement | null>(null);
const paths = ref<string[]>([]);
const viewport = ref({ width: innerWidth, height: innerHeight });
let observer: ResizeObserver | undefined;
let frame = 0;
const targets = computed<CheckoutTarget[]>(() => props.kind === 'chat' ? props.chats.map((item) => ({ kind: 'chat', item })) : props.projects.map((item) => ({ kind: 'project', item })));
const key = (target: CheckoutTarget) => target.kind === 'chat' ? `${target.item.harness}:${target.item.id}` : target.item.name;
const name = (target: CheckoutTarget) => target.kind === 'chat' ? chatTitle(target.item) : projectTitle(target.item);
const isPinned = (target: CheckoutTarget) => target.kind === 'chat' ? Boolean(target.item.Settings?.pinned) : Boolean(target.item.pinned);
const selected = computed(() => targets.value.find((item) => key(item) === selectedKey.value));
const previousHarness = computed<SheepHarness>(() => selected.value?.kind === 'chat' ? selected.value.item.harness : selected.value?.kind === 'project' ? projectHarness(selected.value.item, props.fallback) : props.fallback);
const entries = computed(() => targets.value.map((target) => ({ target, score: fuzzyScore(`${name(target)} ${target.item.path || ''} ${target.kind === 'chat' ? target.item.harness : projectHarness(target.item, props.fallback)}`, query.value) }))
  .filter((row) => row.score > 0).sort((a, b) => Number(isPinned(b.target)) - Number(isPinned(a.target)) || b.score - a.score).map((row) => row.target));
const actionLabel = (id: string) => ({ continue: `Continue with ${previousHarness.value}`, 'change-harness': 'Change harness', pin: selected.value && isPinned(selected.value) ? 'Unpin' : 'Pin', ignore: 'Ignore', alias: 'Give alias' }[id] || id);
const actionEntries = computed(() => props.actions.filter((id) => fuzzyScore(actionLabel(id), query.value) > 0));
const harnessEntries = computed(() => props.harnesses.filter((item) => item.installed && fuzzyScore(item.name, query.value) > 0));
const optionsCount = computed(() => phase.value === 'pick' ? entries.value.length : phase.value === 'actions' ? actionEntries.value.length : harnessEntries.value.length);
const panelWidth = computed(() => Math.min(360, Math.max(260, (viewport.value.width - props.anchor.right - 116) / 2)));
const left = computed(() => Math.min(props.anchor.right + 52, viewport.value.width - panelWidth.value * 2 - 76));
const top = computed(() => Math.max(80, Math.min(props.anchor.top - 4, viewport.value.height - 420)));
const firstStyle = computed(() => ({ left: `${left.value}px`, top: `${top.value}px`, width: `${panelWidth.value}px`, height: phase.value === 'pick' ? `${Math.min(570, viewport.value.height * .7, 76 + Math.min(450, viewport.value.height * .55, Math.max(64, entries.value.length * 57 + 10)))}px` : '82px' }));
const secondStyle = computed(() => ({ left: `${left.value + panelWidth.value + 52}px`, top: `${top.value}px`, width: `${panelWidth.value}px` }));
function draw(): void {
  cancelAnimationFrame(frame);
  frame = requestAnimationFrame(() => {
    const first = firstPanel.value?.getBoundingClientRect();
    const second = secondPanel.value?.getBoundingClientRect();
    if (!first) return;
    const origin = { x: props.anchor.right, y: props.anchor.top + props.anchor.height / 2 };
    const nodeY = first.top + (phase.value === 'pick' ? 32 : first.height / 2);
    const curve = (x: number, y: number, endX: number, endY: number) => `M ${x} ${y} C ${x + 28} ${y}, ${endX - 28} ${endY}, ${endX} ${endY}`;
    paths.value = [curve(origin.x, origin.y, first.left, nodeY)];
    if (second) paths.value.push(curve(first.right, first.top + first.height / 2, second.left, second.top + 30));
  });
}
async function resetFocus(): Promise<void> { highlighted.value = 0; query.value = ''; await nextTick(); input.value?.focus(); draw(); }
function choose(target: CheckoutTarget): void { projectMenuKey.value = ''; selectedKey.value = key(target); phase.value = 'actions'; void resetFocus(); }
function chooseAction(id: string): void {
  if (!selected.value) return;
  if (id === 'change-harness') { phase.value = 'harness'; void resetFocus(); return; }
  emit('action', { target: selected.value, action: id });
}
function activate(): void {
  if (phase.value === 'pick') { const item = entries.value[highlighted.value]; if (item) choose(item); }
  else if (phase.value === 'actions') { const id = actionEntries.value[highlighted.value]; if (id) chooseAction(id); }
  else { const item = harnessEntries.value[highlighted.value]; if (item && selected.value) emit('action', { target: selected.value, action: 'change-harness', harness: item.name }); }
}
function back(): void { if (phase.value === 'harness') phase.value = 'actions'; else if (phase.value === 'actions') { phase.value = 'pick'; selectedKey.value = ''; } else emit('close'); void resetFocus(); }
function keyboard(event: KeyboardEvent): void {
  if (projectMenuKey.value) return;
  if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); back(); }
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault(); highlighted.value = (highlighted.value + (event.key === 'ArrowDown' ? 1 : -1) + Math.max(1, optionsCount.value)) % Math.max(1, optionsCount.value);
    void nextTick(() => document.querySelector('.checkout-diagram .option-selected')?.scrollIntoView({ block: 'nearest' }));
  }
  if (event.key === 'Enter' && event.target === input.value) { event.preventDefault(); activate(); }
  if (event.key === 'Tab') {
    const nodes = [...document.querySelectorAll<HTMLElement>('.checkout-diagram input, .checkout-diagram button')];
    const first = nodes[0], last = nodes[nodes.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
  }
}
function resize(): void { viewport.value = { width: innerWidth, height: innerHeight }; draw(); }
watch(query, () => { highlighted.value = 0; });
watch(optionsCount, (count) => { highlighted.value = Math.min(highlighted.value, Math.max(0, count - 1)); });
watch(phase, async () => { await nextTick(); if (secondPanel.value) observer?.observe(secondPanel.value); draw(); });
onMounted(() => { observer = new ResizeObserver(draw); if (firstPanel.value) observer.observe(firstPanel.value); if (secondPanel.value) observer.observe(secondPanel.value); window.addEventListener('resize', resize); document.addEventListener('keydown', keyboard, true); input.value?.focus(); draw(); });
onBeforeUnmount(() => { observer?.disconnect(); cancelAnimationFrame(frame); window.removeEventListener('resize', resize); document.removeEventListener('keydown', keyboard, true); });
</script>
<template>
  <Teleport to="body">
    <div class="checkout-diagram" role="dialog" aria-modal="true" :aria-label="`Checkout ${kind}`">
      <div class="diagram-shade" @click="emit('close')"></div>
      <svg class="diagram-wires" :viewBox="`0 0 ${viewport.width} ${viewport.height}`"><path v-for="(path, index) in paths" :key="index" :d="path" :class="`wire-${index}`" /></svg>
      <section ref="firstPanel" class="diagram-panel selection-panel" :class="{ collapsed: phase !== 'pick' }" :style="firstStyle">
        <template v-if="phase === 'pick'">
          <div class="diagram-search"><Search :size="16" /><input ref="input" v-model="query" :placeholder="`Search ${kind === 'chat' ? 'chats' : 'projects'}...`" :aria-label="`Filter ${kind === 'chat' ? 'chats' : 'projects'}`" /><button class="icon-button" aria-label="Close checkout" @click="emit('close')"><X :size="15" /></button></div>
          <div class="diagram-heading">{{ kind === 'chat' ? 'CHATS' : 'PROJECTS' }}<span>{{ entries.length }}</span></div>
          <div class="diagram-options" role="listbox" :aria-label="kind === 'chat' ? 'Chats' : 'Projects'">
            <div v-for="(target, index) in entries" :key="key(target)" class="diagram-option-wrapper" role="option" :aria-selected="index === highlighted" :class="{ 'option-selected': index === highlighted }" @pointerenter="highlighted = index">
              <CatalogRow :target="target" :fallback="fallback" :selected="index === highlighted" diagram @select="choose(target)" @pin="emit('pin', target)" @archive="emit('archive', target)" @new-chat="choose(target)" @menu="showProjectMenu(target, $event)" />

            </div>
            <p v-if="!entries.length" class="diagram-empty">No matching {{ kind === 'chat' ? 'chats' : 'projects' }}.</p>
          </div>
        </template>
        <template v-else-if="selected"><div class="diagram-node-caption"><button aria-label="Choose a different item" @click="back"><ArrowLeft :size="13" /></button> {{ kind === 'chat' ? 'SELECTED CHAT' : 'SELECTED PROJECT' }}</div><button class="selected-node" @click="phase = 'pick'; resetFocus()"><span v-if="isPinned(selected)" class="pin-prefix">*</span><strong>{{ name(selected) }}</strong><span>{{ previousHarness }}</span></button></template>
      </section>
      <section v-if="phase !== 'pick' && selected" ref="secondPanel" class="diagram-panel action-panel" :style="secondStyle">
        <div class="diagram-search"><Search :size="16" /><input ref="input" v-model="query" :placeholder="phase === 'harness' ? 'Search harnesses...' : 'Search actions...'" :aria-label="phase === 'harness' ? 'Filter harnesses' : 'Filter actions'" /><button class="icon-button" aria-label="Close checkout" @click="emit('close')"><X :size="15" /></button></div>
        <div class="diagram-heading">{{ phase === 'harness' ? 'CHANGE HARNESS' : 'WHAT NEXT?' }}<span>{{ previousHarness }}</span></div>
        <div class="diagram-options action-options" role="listbox" :aria-label="phase === 'harness' ? 'Harnesses' : 'Actions'">
          <template v-if="phase === 'actions'"><button v-for="(id, index) in actionEntries" :key="id" role="option" :aria-selected="highlighted === index" :class="{ 'option-selected': highlighted === index }" @pointerenter="highlighted = index" @click="chooseAction(id)"><span>{{ actionLabel(id) }}</span><ChevronRight :size="14" /></button></template>
          <template v-else><button v-for="(item, index) in harnessEntries" :key="item.name" role="option" :aria-selected="highlighted === index" :class="{ 'option-selected': highlighted === index }" @pointerenter="highlighted = index" @click="emit('action', { target: selected, action: 'change-harness', harness: item.name })"><span class="harness-choice-label">{{ item.name }}</span><ChevronRight :size="14" /></button></template>
          <p v-if="!optionsCount" class="diagram-empty">No matching options.</p>
        </div>
      </section>
      <RowPopover v-if="menuTarget" :anchor="menuAnchor" :items="menuItems" @close="projectMenuKey = ''" @select="projectMenuAction" />
      <div class="diagram-keyboard"><kbd>↑</kbd><kbd>↓</kbd> move <kbd>Enter</kbd> select <kbd>Esc</kbd> back</div>
    </div>
  </Teleport>
</template>
