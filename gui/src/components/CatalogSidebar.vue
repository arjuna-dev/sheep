<script setup lang="ts">
import { computed, ref } from 'vue';
import { MessageSquare } from 'lucide-vue-next';
import CatalogRow from './CatalogRow.vue';
import RowPopover from './RowPopover.vue';
import { chatTitle, projectHarness, popoverAnchor } from '../services/catalog';
const props = defineProps<{ chats: SheepConversation[]; projects: SheepProject[]; fallback: SheepHarness }>();
const emit = defineEmits<{ chat: [chat: SheepConversation]; chatPin: [chat: SheepConversation]; chatArchive: [chat: SheepConversation]; projectPin: [project: SheepProject]; projectEdit: [project: SheepProject]; projectFolder: [project: SheepProject]; projectIgnore: [project: SheepProject]; projectContinue: [project: SheepProject]; projectChange: [project: SheepProject] }>();
const chatCount = ref(7), projectCount = ref(15);
const expanded = ref(new Set<string>());
const menuProject = ref<SheepProject | null>(null);
const menuKind = ref<'actions' | 'new-chat'>('actions');
const menuAnchor = ref({ x: 0, y: 0 });
const menuItems = computed(() => menuKind.value === 'new-chat'
  ? [{ id: 'continue', label: `Continue with ${projectHarness(menuProject.value!, props.fallback)}` }, { id: 'change', label: 'Change harness' }]
  : [{ id: 'pin', label: menuProject.value?.pinned ? 'Unpin' : 'Pin' }, { id: 'alias', label: 'Edit' }, { id: 'path', label: 'Reveal in Finder' }, { id: 'ignore', label: 'Remove project' }]);
function openMenu(project: SheepProject, kind: 'actions' | 'new-chat', event: MouseEvent): void { menuProject.value = project; menuKind.value = kind; menuAnchor.value = popoverAnchor(event); }
function menuAction(action: string): void {
  const project = menuProject.value; menuProject.value = null; if (!project) return;
  switch (action) {
    case 'continue': emit('projectContinue', project); break;
    case 'change': emit('projectChange', project); break;
    case 'pin': emit('projectPin', project); break;
    case 'alias': emit('projectEdit', project); break;
    case 'path': emit('projectFolder', project); break;
    case 'ignore': emit('projectIgnore', project); break;
  }
}
// Group once when the catalog changes, instead of rescanning every chat twice
// for each project on every hover or terminal-output update.
const chatsByProject = computed(() => {
  const map = new Map<string, SheepConversation[]>();
  const roots = [...props.projects].sort((a, b) => b.path.length - a.path.length);
  for (const chat of props.chats) {
    const project = roots.find((item) => chat.path === item.path || chat.path?.startsWith(`${item.path.replace(/\/$/, '')}/`));
    if (project) { const items = map.get(project.name) || []; items.push(chat); map.set(project.name, items); }
  }
  return map;
});
function toggle(project: SheepProject): void { if (expanded.value.has(project.name)) expanded.value.delete(project.name); else expanded.value.add(project.name); }
</script>
<template>
  <section class="side-section">
    <div class="section-heading">Chats</div>
    <CatalogRow v-for="chat in chats.slice(0, chatCount)" :key="`${chat.harness}:${chat.id}`" :target="{ kind: 'chat', item: chat }" :fallback="fallback" @select="emit('chat', chat)" @pin="emit('chatPin', chat)" @archive="emit('chatArchive', chat)" />
    <p v-if="!chats.length" class="empty-side">No chats discovered yet</p>
    <button v-if="chats.length > chatCount" class="show-more" @click="chatCount += 15">Show more chats <span>+15</span></button>
  </section>
  <section class="side-section">
    <div class="section-heading">Projects</div>
    <div v-for="project in projects.slice(0, projectCount)" :key="project.name" class="project-block">
      <CatalogRow :target="{ kind: 'project', item: project }" :fallback="fallback" :expanded="expanded.has(project.name)" @select="toggle(project)" @pin="emit('projectPin', project)" @new-chat="openMenu(project, 'new-chat', $event)" @menu="openMenu(project, 'actions', $event)" />
      <div v-if="expanded.has(project.name)" class="project-chat-list"><button v-for="chat in (chatsByProject.get(project.name) || []).slice(0, 8)" :key="`${chat.harness}:${chat.id}`" class="project-chat-item" @click="emit('chat', chat)"><MessageSquare :size="13" /><span>{{ chatTitle(chat) }}</span></button><span v-if="!chatsByProject.get(project.name)?.length" class="no-project-chats">No recent chats in this project</span></div>
    </div>
    <p v-if="!projects.length" class="empty-side">No projects tracked yet</p>
    <button v-if="projects.length > projectCount" class="show-more" @click="projectCount += 15">Show more projects <span>+15</span></button>
  </section>
<RowPopover v-if="menuProject" :anchor="menuAnchor" :items="menuItems" @close="menuProject = null" @select="menuAction" />
</template>
