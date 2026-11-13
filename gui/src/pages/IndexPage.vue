<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import {
  ArrowDownUp, BarChart3, CalendarClock, Check, ChevronDown, CircleHelp,
  Clock3, ExternalLink, Folder, Gauge, MessageSquare, SquareTerminal,
  Plus, RefreshCw, Search, Send, Settings2, Sparkles, X,
} from 'lucide-vue-next';
import TerminalPane from '../components/TerminalPane.vue';
import UsageList from '../components/UsageList.vue';
import ElectricLogo from '../components/ElectricLogo.vue';
import CheckoutDiagram from '../components/CheckoutDiagram.vue';
import CatalogSidebar from '../components/CatalogSidebar.vue';
import HoverAction from '../components/HoverAction.vue';
import { desktop } from '../services/desktop';
import { chatTitle as displayChatTitle, projectTitle as displayProject, projectHarness, fuzzyScore, editDistance } from '../services/catalog';
import { useTerminalTabs } from '../composables/useTerminalTabs';
import type { CheckoutAction, CheckoutKind, CheckoutTarget, AnchorRect } from '../shared/types';

type View = 'terminal' | 'usage' | 'limits' | 'schedules' | 'settings';
type SearchHit = { conversation: SheepConversation; project?: string; snippet: string; score: number };

const view = ref<View>('terminal');
const catalog = ref<SheepCatalog>({ projects: [], conversations: [] });
const harnesses = ref<SheepHarnessInfo[]>([]);
const preferences = ref<SheepPreferences>({ boringUI: false, openAskTerminal: false, monthlyTokenTargets: {} });
const { tabs, activeTabKey, activeTab, launch: launchTab, closeTab } = useTerminalTabs(() => { view.value = 'terminal'; }, showToast);
const launchEmoji = ref<'🐑' | '🚢'>('🐑');
const checkoutKind = ref<CheckoutKind | null>(null);
const checkoutInitialKey = ref('');
const checkoutChatButton = ref<HTMLButtonElement | null>(null);
const checkoutProjectButton = ref<HTMLButtonElement | null>(null);
const checkoutAnchor = ref<AnchorRect>({ left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 });
const globalSearchInput = ref<HTMLInputElement | null>(null);
const selectedConversation = ref<SheepConversation | null>(null);
const hintIndex = ref(0);
const askPlaceholder = computed(() => catalog.value.placeholders?.[hintIndex.value % Math.max(1, catalog.value.placeholders?.length || 0)] || 'Ask sheep...');
const sidebarSearch = ref('');
const searchOpen = ref(false);
const searchInput = ref<HTMLInputElement | null>(null);
const searchHits = ref<SearchHit[]>([]);
const searchLoading = ref(false);
const modal = ref<'new-chat' | 'new-project' | 'project-harness' | 'edit-project' | 'edit-chat' | ''>('');
const selectedHarness = ref<SheepHarness>('codex');
const selectedProject = ref<SheepProject | null>(null);
const projectNameInput = ref('');
const projectAliasInput = ref('');
const selectedProjectHarness = ref<SheepHarness>('codex');
const busy = ref(false);
const errorText = ref('');
const toastText = ref('');
const askPrompt = ref('');
const askHarness = ref<SheepHarness>('codex');
const askProject = ref('');
const askToast = ref('');
const installHarness = ref<SheepHarnessInfo | null>(null);
const installSessionId = ref('');
const installReturnView = ref<View>('settings');
const usageReport = ref<SheepUsageReport | null>(null);
const usageWindow = ref<'sevenDays' | 'thirtyDays'>('sevenDays');
const selectedUsageModel = ref('');
const schedules = ref<Array<Record<string, unknown>>>([]);
const scheduleForm = ref({ name: '', harness: 'codex' as SheepHarness, project: '', time: '09:00', frequency: 'daily', weekday: 'mon', prompt: '' });
const askToastTimer = ref<ReturnType<typeof setTimeout> | null>(null);
const toastTimer = ref<ReturnType<typeof setTimeout> | null>(null);

const installedHarnesses = computed(() => harnesses.value.filter((item) => item.installed));
const orderedChats = computed(() => [...catalog.value.conversations].sort((a, b) => {
  const pinned = Number(Boolean(b.Settings?.pinned)) - Number(Boolean(a.Settings?.pinned));
  if (pinned) return pinned;
  return new Date(b.updatedAt || 0).getTime() - new Date(a.updatedAt || 0).getTime();
}));
const orderedProjects = computed(() => [...catalog.value.projects].filter((item) => !item.ignored).sort((a, b) => {
  const pinned = Number(Boolean(b.pinned)) - Number(Boolean(a.pinned));
  if (pinned) return pinned;
  return (a.alias || a.name).localeCompare(b.alias || b.name);
}));
const currentHarness = computed<SheepHarness>(() => activeTab.value?.harness || installedHarnesses.value.find((item) => item.name === catalog.value.defaultHarness)?.name || installedHarnesses.value[0]?.name || catalog.value.defaultHarness || 'codex');
const activeUsage = computed(() => usageReport.value?.[usageWindow.value]);
const chartModel = computed(() => activeUsage.value?.byModel.some((item) => item.key === selectedUsageModel.value) ? selectedUsageModel.value : '');
const usageChartDaily = computed(() => {
  if (!activeUsage.value || !chartModel.value) return activeUsage.value?.daily || [];
  return activeUsage.value.daily.map((day) => {
    const modelDay = activeUsage.value?.byModelDaily.find((item) => item.date === day.date && item.model === chartModel.value);
    return { ...day, input: modelDay?.input || 0, output: modelDay?.output || 0 };
  });
});
const usageMax = computed(() => Math.max(1, ...usageChartDaily.value.map((day) => day.input + day.output)));
const usageTotal = computed(() => activeUsage.value ? activeUsage.value.totals.input + activeUsage.value.totals.output : 0);
const chatNameHits = computed(() => localMatches(orderedChats.value, (chat) => displayChatTitle(chat)));
const projectNameHits = computed(() => localMatches(orderedProjects.value, (project) => project.alias || project.name));

function currentBridge(): SheepDesktopAPI { return desktop; }
function formatNumber(value: number): string { return new Intl.NumberFormat().format(Math.max(0, Math.round(value || 0))); }
function samePath(parent: string, child: string): boolean {
  const root = parent.replace(/\/$/, '');
  return child === root || child.startsWith(`${root}/`);
}
function chatKey(chat: SheepConversation): string { return `${chat.harness}:${chat.id}`; }
function showToast(message: string): void {
  toastText.value = message;
  if (toastTimer.value) clearTimeout(toastTimer.value);
  toastTimer.value = setTimeout(() => { toastText.value = ''; }, 4500);
}
function showAskToast(message: string): void {
  askToast.value = message;
  if (askToastTimer.value) clearTimeout(askToastTimer.value);
  askToastTimer.value = setTimeout(() => { askToast.value = ''; }, 12000);
}
function onTerminalExit(event: { id: string; exitCode: number; signal?: number }): void {
  if (event.id === installSessionId.value) {
    const failed = event.exitCode !== 0;
    installHarness.value = null;
    installSessionId.value = '';
    view.value = installReturnView.value;
    void refreshData();
    showToast(failed ? 'The installer exited before reporting success. Check the terminal output.' : 'Installer finished. Harness status refreshed.');
  }
}
function onAskComplete(event: { text: string; error?: string }): void {
  if (event.text) showAskToast(event.text);
  if (event.error) showToast(event.error);
}

const unsubscribeExit = currentBridge().onTerminalExit(onTerminalExit);
const unsubscribeAsk = currentBridge().onAskComplete(onAskComplete);
const unsubscribeError = currentBridge().onError((message) => showToast(message));

function openCheckout(kind: CheckoutKind, initialKey = ''): void {
  if (checkoutKind.value === kind && !initialKey) { closeCheckout(); return; }
  clearSearch();
  const button = kind === 'chat' ? checkoutChatButton.value : checkoutProjectButton.value;
  const box = button?.getBoundingClientRect();
  if (!box) return;
  checkoutAnchor.value = { left: box.left, top: box.top, right: box.right, bottom: box.bottom, width: box.width, height: box.height };
  checkoutInitialKey.value = initialKey;
  checkoutKind.value = kind;
}
function closeCheckout(): void {
  const kind = checkoutKind.value;
  checkoutKind.value = null;
  void nextTick(() => (kind === 'chat' ? checkoutChatButton.value : checkoutProjectButton.value)?.focus());
}
function editProject(project: SheepProject): void { selectedProject.value = project; selectedConversation.value = null; projectAliasInput.value = displayProject(project); errorText.value = ''; modal.value = 'edit-project'; }
async function saveAlias(): Promise<void> {
  if (!selectedConversation.value) { await saveProjectAlias(); return; }
  busy.value = true;
  try { await desktop.chatAction({ conversation: selectedConversation.value, action: 'alias', value: projectAliasInput.value.trim() }); modal.value = ''; await refreshCatalog(); }
  catch (error) { errorText.value = error instanceof Error ? error.message : 'Could not rename chat.'; }
  finally { busy.value = false; }
}
function pinTarget(target: CheckoutTarget): void { if (target.kind === 'chat') void toggleChatSetting(target.item, 'pin'); else void toggleProjectPin(target.item); }
function archiveTarget(target: CheckoutTarget): void { if (target.kind === 'chat') void toggleChatSetting(target.item, 'ignore'); else void ignoreProject(target.item); }
async function handleCheckoutAction({ target, action, harness }: CheckoutAction): Promise<void> {
  closeCheckout();
  if (action === 'continue' || action === 'change-harness') {
    if (target.kind === 'chat') await openChat(target.item, harness);
    else await openProject(target.item, harness || projectHarness(target.item, currentHarness.value), action === 'change-harness');
  } else if (action === 'pin') pinTarget(target);
  else if (action === 'ignore') archiveTarget(target);
  else if (action === 'path' && target.kind === 'project') await desktop.openProjectFolder({ project: target.item });
  else if (action === 'alias') {
    if (target.kind === 'project') editProject(target.item);
    else { selectedConversation.value = target.item; projectAliasInput.value = displayChatTitle(target.item); errorText.value = ''; modal.value = 'edit-chat'; }
  }
}
async function setBoringUI(event: Event): Promise<void> {
  const boringUI = (event.target as HTMLInputElement).checked;
  try { preferences.value = await desktop.savePreferences({ boringUI }); }
  catch (error) { showToast(error instanceof Error ? error.message : 'Could not save the sidebar preference.'); }
}
let catalogRefresh: Promise<void> | null = null;
function refreshCatalog(): Promise<void> {
  if (!catalogRefresh) catalogRefresh = desktop.catalog().then((value) => { catalog.value = value; }).finally(() => { catalogRefresh = null; });
  return catalogRefresh;
}
async function refreshData(): Promise<void> {
  try {
    const [nextCatalog, nextHarnesses, nextPreferences] = await Promise.all([
      currentBridge().catalog(), currentBridge().harnesses(), currentBridge().preferences(),
    ]);
    catalog.value = nextCatalog;
    harnesses.value = nextHarnesses.harnesses;
    preferences.value = nextPreferences;
    const firstInstalled = nextHarnesses.harnesses.find((item) => item.installed)?.name;
    if (!nextHarnesses.harnesses.some((item) => item.installed && item.name === askHarness.value)) askHarness.value = firstInstalled || 'codex';
    if (!scheduleForm.value.project) scheduleForm.value.project = nextCatalog.projects.find((project) => !project.ignored)?.name || '';
    if (!nextHarnesses.harnesses.some((item) => item.name === scheduleForm.value.harness && item.installed && item.supportsSchedule)) {
      scheduleForm.value.harness = nextHarnesses.harnesses.find((item) => item.installed && item.supportsSchedule)?.name || 'codex';
    }
  } catch (error) {
    showToast(error instanceof Error ? error.message : 'Could not load Sheep data.');
  }
}

async function openChat(chat: SheepConversation, harness?: SheepHarness): Promise<void> {
  await launchTab(displayChatTitle(chat), harness || chat.harness, () => desktop.openChat({ conversation: chat, ...(harness ? { harness } : {}) }), projectForChat(chat));
}
function projectForChat(chat: SheepConversation): string | undefined {
  return catalog.value.projects.find((project) => chat.path && samePath(project.path, chat.path))?.name;
}
async function openProject(project: SheepProject, harness: SheepHarness, changeHarness = false): Promise<void> {
  await launchTab(displayProject(project), harness, () => desktop.openProject({ project, harness, changeHarness }), project.name);
}
async function startNewChat(): Promise<void> {
  if (!installedHarnesses.value.length) { view.value = 'settings'; showToast('Install a harness in Settings before starting a chat.'); return; }
  selectedProject.value = null;
  selectedConversation.value = null;
  selectedHarness.value = currentHarness.value;
  modal.value = 'new-chat';
}
async function confirmNewChat(): Promise<void> {
  modal.value = '';
  if (selectedProject.value) await openProject(selectedProject.value, selectedHarness.value);
  else await openHarness(selectedHarness.value);
  selectedProject.value = null;
}
async function openHarness(harness: SheepHarness): Promise<void> {
  await launchTab(`New ${harness} chat`, harness, () => desktop.openHarness({ harness }));
}
async function createProject(): Promise<void> {
  if (!projectNameInput.value.trim()) { showToast('Enter a project name.'); return; }
  busy.value = true;
  errorText.value = '';
  try {
    await currentBridge().createProject({ name: projectNameInput.value.trim(), harness: selectedProjectHarness.value });
    modal.value = '';
    projectNameInput.value = '';
    await refreshData();
    showToast('Project created.');
  } catch (error) { errorText.value = error instanceof Error ? error.message : 'Could not create project.'; }
  finally { busy.value = false; }
}
async function saveProjectAlias(): Promise<void> {
  if (!selectedProject.value) return;
  busy.value = true;
  errorText.value = '';
  try {
    await currentBridge().projectAction({ project: selectedProject.value.name, action: 'alias', value: projectAliasInput.value.trim() });
    modal.value = '';
    await refreshCatalog();
  } catch (error) { errorText.value = error instanceof Error ? error.message : 'Could not save project name.'; }
  finally { busy.value = false; }
}
async function toggleProjectPin(project: SheepProject): Promise<void> {
  try { await currentBridge().projectAction({ project: project.name, action: 'pin', value: project.pinned ? 'off' : 'on' }); await refreshCatalog(); }
  catch (error) { showToast(error instanceof Error ? error.message : 'Could not update project.'); }
}
async function ignoreProject(project: SheepProject): Promise<void> {
  try { await currentBridge().projectAction({ project: project.name, action: 'ignore', value: 'on' }); await refreshCatalog(); }
  catch (error) { showToast(error instanceof Error ? error.message : 'Could not remove project.'); }
}
async function toggleChatSetting(chat: SheepConversation, setting: 'pin' | 'ignore'): Promise<void> {
  try {
    await currentBridge().chatAction({ conversation: chat, action: setting, value: setting === 'pin' ? (chat.Settings?.pinned ? 'off' : 'on') : 'on' });
    await refreshCatalog();
  } catch (error) { showToast(error instanceof Error ? error.message : 'Could not update chat.'); }
}
function continueProject(project: SheepProject, harness = projectHarness(project, currentHarness.value)): void {
  void openProject(project, harness);
}
function createProjectFlow(): void {
  if (!installedHarnesses.value.length) { view.value = 'settings'; showToast('Install a harness in Settings before creating a project.'); return; }
  selectedProjectHarness.value = currentHarness.value;
  projectNameInput.value = '';
  modal.value = 'new-project';
}
function createChatUnder(project: SheepProject): void {
  selectedProject.value = project;
  selectedHarness.value = projectHarness(project, currentHarness.value);
  modal.value = 'project-harness';
}
let searchTimer: ReturnType<typeof setTimeout> | null = null;
let searchGeneration = 0;
watch(sidebarSearch, (query) => {
  const generation = ++searchGeneration;
  if (searchTimer) clearTimeout(searchTimer);
  if (query.trim().length < 2) { searchHits.value = []; searchLoading.value = false; return; }
  searchOpen.value = true;
  searchLoading.value = true;
  searchTimer = setTimeout(async () => {
    try { const result = await desktop.search(query.trim()); if (generation === searchGeneration) searchHits.value = result.results; }
    catch (error) { if (generation === searchGeneration) showToast(error instanceof Error ? error.message : 'Search failed.'); }
    finally { if (generation === searchGeneration) searchLoading.value = false; }
  }, 250);
});
function localMatches<T>(items: T[], label: (item: T) => string): T[] {
  const query = sidebarSearch.value.trim().toLowerCase();
  if (query.length < 2) return [];
  return items.map((item) => ({ item, score: fuzzyScore(label(item).toLowerCase(), query) }))
    .filter((row) => row.score > 0).sort((a, b) => b.score - a.score).slice(0, 12).map((row) => row.item);
}
function segments(text: string, query: string): Array<{ text: string; match: boolean }> {
  const terms = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (!terms.length) return [{ text, match: false }];
  const ranges: Array<[number, number]> = [];
  const lower = text.toLowerCase();
  for (const term of terms) {
    let at = lower.indexOf(term);
    if (at >= 0) { ranges.push([at, at + term.length]); continue; }
    const words = /[\p{L}\p{N}_-]+/gu;
    for (const word of lower.matchAll(words)) {
      const value = word[0];
      if (editDistance(term, value) <= Math.max(1, Math.floor(term.length / 3))) {
        const start = word.index || 0;
        ranges.push([start, start + value.length]);
        break;
      }
    }
  }
  if (!ranges.length) return [{ text, match: false }];
  ranges.sort((a, b) => a[0] - b[0]);
  const merged: Array<[number, number]> = [];
  for (const range of ranges) {
    const previous = merged[merged.length - 1];
    if (previous && range[0] <= previous[1]) previous[1] = Math.max(previous[1], range[1]);
    else merged.push([...range]);
  }
  const result: Array<{ text: string; match: boolean }> = [];
  let cursor = 0;
  for (const [start, end] of merged) {
    if (start > cursor) result.push({ text: text.slice(cursor, start), match: false });
    result.push({ text: text.slice(start, end), match: true });
    cursor = end;
  }
  if (cursor < text.length) result.push({ text: text.slice(cursor), match: false });
  return result;
}
function clearSearch(): void { sidebarSearch.value = ''; searchOpen.value = false; searchGeneration++; if (searchTimer) clearTimeout(searchTimer); searchLoading.value = false; }
function focusSearch(): void { searchOpen.value = true; void nextTick(() => globalSearchInput.value?.focus()); }
function handleGlobalKeydown(event: KeyboardEvent): void {
  if (checkoutKind.value) return;
  if (event.key === 'Escape' && searchOpen.value) { clearSearch(); return; }
  const target = event.target as HTMLElement | null;
  const typing = Boolean(target && ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') { event.preventDefault(); focusSearch(); }
  else if (!typing && event.key === '/') { event.preventDefault(); focusSearch(); }
}
function selectSearchChat(chat: SheepConversation): void { clearSearch(); openCheckout('chat', chatKey(chat)); }
function selectSearchProject(project: SheepProject): void { clearSearch(); openCheckout('project', project.name); }

async function install(item: SheepHarnessInfo): Promise<void> {
  installReturnView.value = view.value;
  installHarness.value = item;
  view.value = 'terminal';
  try {
    installSessionId.value = await currentBridge().installHarness(item.name);
    const snapshot = await desktop.terminalStatus(installSessionId.value);
    if (snapshot.exited) onTerminalExit({ id: installSessionId.value, exitCode: snapshot.exitCode || 0 });
  } catch (error) {
    installHarness.value = null;
    view.value = installReturnView.value;
    showToast(error instanceof Error ? error.message : 'Could not start the installer.');
  }
}
async function changeAskTerminalPreference(event: Event): Promise<void> {
  const value = (event.target as HTMLInputElement).checked;
  preferences.value = await currentBridge().savePreferences({ openAskTerminal: value });
}
async function sendAsk(): Promise<void> {
  const prompt = askPrompt.value.trim();
  if (!prompt) return;
  askPrompt.value = '';
  try {
    const result = await currentBridge().ask({ prompt, harness: askHarness.value, ...(askProject.value ? { project: askProject.value } : {}) });
    if (result.text) showAskToast(result.text);
    else if (result.terminalId) {
      await launchTab('Ask Sheep', askHarness.value, () => Promise.resolve(result.terminalId!));
    }
  } catch (error) { showAskToast(error instanceof Error ? error.message : 'Ask Sheep failed.'); }
}

async function loadUsage(): Promise<void> {
  try { usageReport.value = await currentBridge().usage(); }
  catch (error) { showToast(error instanceof Error ? error.message : 'Could not read native usage records.'); }
}
async function loadSchedules(): Promise<void> {
  try { schedules.value = (await currentBridge().schedules()).jobs; }
  catch (error) { showToast(error instanceof Error ? error.message : 'Could not read schedules.'); }
}
watch(view, (next) => {
  if (next === 'usage' || next === 'limits') void loadUsage();
  if (next === 'schedules') void loadSchedules();
});
function setBudget(harness: SheepHarness, event: Event): void {
  const raw = Number((event.target as HTMLInputElement).value);
  const targets = { ...preferences.value.monthlyTokenTargets };
  if (raw > 0 && Number.isFinite(raw)) targets[harness] = raw;
  else delete targets[harness];
  preferences.value.monthlyTokenTargets = targets;
  void currentBridge().savePreferences({ monthlyTokenTargets: targets }).catch((error) => showToast(error instanceof Error ? error.message : 'Could not save the target.'));
}
function tokensForHarness(harness: SheepHarness): number {
  const group = usageReport.value?.thirtyDays.byHarness.find((item) => item.key === harness);
  return group ? group.input + group.output : 0;
}
function remainingForHarness(harness: SheepHarness): number {
  const target = targetForHarness(harness);
  return target ? Math.max(0, target - tokensForHarness(harness)) : 0;
}
function targetForHarness(harness: SheepHarness): number { return preferences.value.monthlyTokenTargets[harness] || 0; }
function scheduleLabel(job: Record<string, unknown>): string {
  return String(job.name || 'Scheduled job');
}
async function createSchedule(): Promise<void> {
  const form = scheduleForm.value;
  if (!form.project || !form.prompt.trim()) { showToast('Choose a project and enter a prompt.'); return; }
  busy.value = true;
  try {
    const name = form.name.trim() || `${form.harness}-${new Date().toISOString().slice(0, 10)}`;
    await currentBridge().createSchedule({ ...form, name, prompt: form.prompt.trim() });
    form.prompt = '';
    await loadSchedules();
    showToast('Scheduled job created.');
  } catch (error) { showToast(error instanceof Error ? error.message : 'Could not create scheduled job.'); }
  finally { busy.value = false; }
}

let hintTimer: ReturnType<typeof setInterval> | undefined;
onMounted(() => {
  void refreshData();
  void desktop.identity().then((identity) => { launchEmoji.value = identity.emoji; });
  hintIndex.value = Math.floor(Math.random() * 10);
  hintTimer = setInterval(() => { if (!askPrompt.value && document.activeElement?.getAttribute('aria-label') !== 'Ask Sheep prompt') hintIndex.value++; }, 7000);
  document.addEventListener('keydown', handleGlobalKeydown);
});
onBeforeUnmount(() => {
  unsubscribeExit(); unsubscribeAsk(); unsubscribeError();
  if (searchTimer) clearTimeout(searchTimer);
  if (hintTimer) clearInterval(hintTimer);
  if (askToastTimer.value) clearTimeout(askToastTimer.value);
  if (toastTimer.value) clearTimeout(toastTimer.value);
  document.removeEventListener('keydown', handleGlobalKeydown);
});
</script>

<template>
  <div class="app-frame electric-sheep" :class="{ 'checkout-open': checkoutKind, 'boring-ui': preferences.boringUI }">
    <aside class="sidebar">
      <div class="brand-row">
        <ElectricLogo :emoji="launchEmoji" />
        <div class="brand-name">sheep<span class="brand-dot">.</span></div>
        <span class="brand-version">DESKTOP</span>
      </div>

      <div class="checkout-launchers">
        <div class="checkout-launcher-row"><button ref="checkoutChatButton" class="checkout-cta" :class="{ 'checkout-active': checkoutKind === 'chat' }" :aria-expanded="checkoutKind === 'chat'" @click="openCheckout('chat')"><MessageSquare :size="17" /><span>Checkout chat</span></button><HoverAction label="Start a new chat" @click="startNewChat"><Plus :size="17" /></HoverAction></div>
        <div class="checkout-launcher-row"><button ref="checkoutProjectButton" class="checkout-cta" :class="{ 'checkout-active': checkoutKind === 'project' }" :aria-expanded="checkoutKind === 'project'" @click="openCheckout('project')"><Folder :size="17" /><span>Checkout project</span></button><HoverAction label="Create a new project" @click="createProjectFlow"><Plus :size="17" /></HoverAction></div>
      </div>
      <div v-if="preferences.boringUI" class="search-wrap"><Search :size="15" /><input ref="searchInput" v-model="sidebarSearch" placeholder="Search everything" aria-label="Search chats, projects and chat contents" @focus="searchOpen = sidebarSearch.trim().length >= 2" /></div>
      <div class="sidebar-scroll">
        <CatalogSidebar v-if="preferences.boringUI" :chats="orderedChats" :projects="orderedProjects" :fallback="currentHarness" @chat="openChat" @chat-pin="toggleChatSetting($event, 'pin')" @chat-archive="toggleChatSetting($event, 'ignore')" @project-pin="toggleProjectPin" @project-edit="editProject" @project-folder="desktop.openProjectFolder({ project: $event }).catch((error) => showToast(error.message))" @project-ignore="ignoreProject" @project-continue="continueProject" @project-change="createChatUnder" />
        <div v-else class="electric-sidebar-note"><span class="electric-note-line"></span><p>Follow a thought.<br />Pick up a thread.</p><button class="quiet-button" @click="focusSearch"><Search :size="13" /> Search everything <kbd>⌘ K</kbd></button></div>
      </div>

      <div class="side-bottom">
        <button :class="{ 'nav-active': view === 'usage' }" @click="view = 'usage'"><BarChart3 :size="16" /> Usage</button>
        <button :class="{ 'nav-active': view === 'limits' }" @click="view = 'limits'"><Gauge :size="16" /> Limits</button>
        <button :class="{ 'nav-active': view === 'schedules' }" @click="view = 'schedules'"><CalendarClock :size="16" /> Scheduled jobs <span class="nav-plus" @click.stop="view = 'schedules'">+</span></button>
        <button :class="{ 'nav-active': view === 'settings' }" @click="view = 'settings'"><Settings2 :size="16" /> Settings</button>
        <div class="sidebar-footer"><span class="status-dot"></span> Sheep CLI connected <button class="icon-button" title="Refresh" @click="refreshData"><RefreshCw :size="13" /></button></div>
      </div>
    </aside>

    <main class="main-area" :inert="checkoutKind !== null">
      <header class="topbar">
        <div class="tab-strip" v-if="tabs.length && view === 'terminal'">
          <button v-for="tab in tabs" :key="tab.key" class="terminal-tab" :class="{ 'tab-active': tab.key === activeTabKey }" @click="activeTabKey = tab.key">
            <span class="tab-dot" :class="{ 'tab-running': tab.running }"></span><span class="tab-label">{{ tab.title }}</span><small>{{ tab.harness }}</small>
            <span class="tab-close" title="Close tab" @click.stop="closeTab(tab)"><X :size="13" /></span>
          </button>
          <button class="icon-button add-tab" title="New chat" @click="startNewChat"><Plus :size="16" /></button>
        </div>
        <div v-else class="topbar-title"><span class="topbar-eyebrow">ELECTRIC SHEEP</span><span>{{ view === 'terminal' ? 'Your workspaces' : view === 'usage' ? 'Usage overview' : view === 'limits' ? 'Usage limits' : view === 'schedules' ? 'Scheduled jobs' : 'Settings' }}</span></div>
        <div class="topbar-right"><HoverAction label="Search everything" @click="focusSearch"><Search :size="15" /></HoverAction><button v-if="view !== 'terminal'" class="secondary-button compact" @click="refreshData"><RefreshCw :size="14" /> Refresh</button><span class="connection-pill"><i></i> Local</span></div>
      </header>

      <section v-show="view === 'terminal'" class="terminal-stage">
        <div v-if="installHarness" class="install-focus">
          <div class="install-focus-header"><div><strong>Installing {{ installHarness.name }}</strong><span>Settings are collapsed while the official installer runs in this terminal.</span></div><span class="running-label"><i></i> Installer running</span></div>
          <TerminalPane v-if="installSessionId" :session-id="installSessionId" :visible="true" />
        </div>
        <template v-else>
          <div v-if="tabs.length" class="terminal-stack">
            <div v-for="tab in tabs" v-show="tab.key === activeTabKey" :key="tab.key" class="terminal-layer">
              <TerminalPane v-if="tab.terminalId" :session-id="tab.terminalId" :visible="view === 'terminal' && tab.key === activeTabKey" />
              <div v-else-if="tab.running" class="terminal-opening"><span class="loading-ring"></span><strong>Starting {{ tab.harness }}</strong><span>Connecting to the native session...</span></div>
              <div v-else class="terminal-opening"><strong>Could not start {{ tab.harness }}</strong><span>{{ tab.error || 'The terminal process did not start.' }}</span><button class="secondary-button" @click="closeTab(tab)">Close tab</button></div>
              <div v-if="!tab.running && tab.terminalId" class="terminal-ended"><span>CLI process ended</span><button class="quiet-button" @click="closeTab(tab)">Close tab</button></div>
            </div>
          </div>
          <div v-else class="welcome-stage">
            <div class="welcome-orbit orbit-one"></div><div class="welcome-orbit orbit-two"></div>
            <div class="welcome-content"><ElectricLogo :emoji="launchEmoji" large /><p class="eyebrow">YOUR LOCAL AGENT WORKSPACE</p><h1>Pick up where you left off.</h1><p class="welcome-copy">Open a recent chat, continue a project, or start a fresh session with any installed harness.</p>
              <button class="primary-button welcome-button" @click="startNewChat"><Plus :size="16" /> Start a new chat</button>
              <div class="welcome-harnesses"><span v-for="item in installedHarnesses.slice(0, 4)" :key="item.name">{{ item.name }}</span><button v-if="!installedHarnesses.length" @click="view = 'settings'">Install a harness</button></div>
            </div>
            <div class="welcome-bottom"><span>Sheep keeps your conversations native to each harness.</span><span><kbd>⌘</kbd> <kbd>K</kbd> Search</span></div>
          </div>
        </template>
      </section>

      <section v-if="view === 'settings'" class="page-scroll settings-page">
        <div class="page-heading"><div><p class="eyebrow">PREFERENCES</p><h1>Settings</h1><p>Harnesses run locally in their own native command line interface.</p></div></div>
        <div class="settings-card"><div class="setting-icon"><Folder :size="18" /></div><div class="setting-copy"><strong>Boring UI</strong><span>Show the chat and project lists in the left sidebar.</span></div><label class="switch"><input type="checkbox" aria-label="Boring UI" :checked="preferences.boringUI" @change="setBoringUI" /><span></span></label></div>
        <div class="settings-card ask-setting-card"><div class="setting-icon"><Sparkles :size="18" /></div><div class="setting-copy"><strong>Ask Sheep terminal</strong><span>Open a visible CLI window when asking Sheep. When off, the answer appears as a toast.</span></div><label class="switch"><input type="checkbox" aria-label="Ask Sheep terminal" :checked="preferences.openAskTerminal" @change="changeAskTerminalPreference" /><span></span></label></div>
        <div class="settings-card default-harness-card"><div class="setting-icon"><SquareTerminal :size="18" /></div><div class="setting-copy"><strong>Default harness</strong><span>Used for new chats and projects when no other harness is selected.</span></div><select class="default-harness-select" :value="catalog.defaultHarness" @change="currentBridge().setDefaultHarness(($event.target as HTMLSelectElement).value as SheepHarness).then(refreshData).catch((error) => showToast(error.message))"><option v-for="item in installedHarnesses" :key="item.name" :value="item.name">{{ item.name }}</option></select></div>
        <div class="harness-heading"><div><h2>Harnesses</h2><p>Installed tools are ready to open. Installers come from each project’s official site.</p></div><span class="installed-count">{{ installedHarnesses.length }} INSTALLED</span></div>
        <div class="harness-grid">
          <article v-for="item in harnesses" :key="item.name" class="harness-card" :class="{ 'is-installed': item.installed }">
            <div class="harness-card-top"><div class="harness-avatar" :class="`harness-${item.name}`">{{ item.name.slice(0, 1).toUpperCase() }}</div><span class="status-tag" :class="item.installed ? 'tag-installed' : 'tag-missing'"><i></i>{{ item.installed ? 'Installed' : 'Not installed' }}</span></div>
            <h3>{{ item.name }}</h3><a :href="item.website" @click.prevent="currentBridge().openExternal(item.website)">Official website <ExternalLink :size="12" /></a>
            <div class="harness-card-bottom"><span v-if="item.supportsSchedule" class="schedule-support"><CalendarClock :size="13" /> Scheduled runs</span><span v-else class="schedule-support muted"><CircleHelp :size="13" /> No scheduler adapter</span>
              <button v-if="!item.installed" class="primary-button small-button" @click="install(item)">Install in CLI <ArrowDownUp :size="14" /></button><button v-else class="secondary-button small-button" @click="startNewChat(); selectedHarness = item.name">Open terminal <Plus :size="14" /></button>
            </div>
          </article>
        </div>
        <div class="settings-note"><Check :size="14" /> Sheep launches the harness binaries already on your PATH and does not replace their data stores.</div>
      </section>

      <section v-else-if="view === 'usage'" class="page-scroll analytics-page">
        <div class="page-heading usage-heading"><div><p class="eyebrow">TOKEN ACTIVITY</p><h1>Usage</h1><p>Usage read from the harnesses’ local session records.</p></div><div class="segmented"><button :class="{ selected: usageWindow === 'sevenDays' }" @click="usageWindow = 'sevenDays'">7 days</button><button :class="{ selected: usageWindow === 'thirtyDays' }" @click="usageWindow = 'thirtyDays'">30 days</button></div></div>
        <div v-if="usageReport?.available && activeUsage" class="usage-content">
          <div class="metric-grid"><article class="metric-card metric-feature"><span>INPUT + OUTPUT</span><strong>{{ formatNumber(usageTotal) }}</strong><small>tokens in selected window</small><div class="metric-spark"></div></article><article class="metric-card"><span>INPUT TOKENS</span><strong>{{ formatNumber(activeUsage.totals.input) }}</strong><small>Prompt and context tokens</small></article><article class="metric-card"><span>OUTPUT TOKENS</span><strong>{{ formatNumber(activeUsage.totals.output) }}</strong><small>Generated tokens</small></article><article class="metric-card"><span>SESSIONS WITH USAGE</span><strong>{{ formatNumber(usageReport.sessionsWithData) }}</strong><small>Native sessions with token records</small></article></div>
          <div class="analytics-grid"><article class="panel-card chart-card"><div class="panel-heading"><div><h2>Tokens over time</h2><span>{{ chartModel || 'All models' }} · daily input and output</span></div><div class="chart-controls"><select v-model="selectedUsageModel" aria-label="Show token usage for a model"><option value="">All models</option><option v-for="model in activeUsage.byModel" :key="model.key" :value="model.key">{{ model.label }}</option></select><span class="chart-legend"><i class="legend-input"></i> Input <i class="legend-output"></i> Output</span></div></div><div class="bar-chart"><div v-for="day in usageChartDaily" :key="day.date" class="bar-column"><div class="bar-pair"><div class="bar-input" :style="{ height: `${Math.max(2, day.input / usageMax * 118)}px` }" :title="`Input ${formatNumber(day.input)}`"></div><div class="bar-output" :style="{ height: `${Math.max(2, day.output / usageMax * 118)}px` }" :title="`Output ${formatNumber(day.output)}`"></div></div><span>{{ new Date(`${day.date}T12:00:00`).toLocaleDateString(undefined, { month: 'numeric', day: 'numeric' }) }}</span></div></div></article>
            <article class="panel-card"><div class="panel-heading"><div><h2>By harness</h2><span>Input and output tokens</span></div></div><UsageList :items="activeUsage.byHarness" /></article>
            <article class="panel-card"><div class="panel-heading"><div><h2>By model</h2><span>Model usage across harnesses</span></div></div><UsageList :items="activeUsage.byModel" /></article>
            <article class="panel-card"><div class="panel-heading"><div><h2>Harness and model</h2><span>Combined breakdown</span></div></div><UsageList :items="activeUsage.byHarnessModel" /></article>
            <article class="panel-card"><div class="panel-heading"><div><h2>Top chats</h2><span>Most tokens consumed</span></div></div><UsageList :items="activeUsage.topChats" /></article>
            <article class="panel-card"><div class="panel-heading"><div><h2>Top projects</h2><span>Most tokens consumed</span></div></div><UsageList :items="activeUsage.topProjects" /></article>
          </div>
        </div>
        <div v-else-if="usageReport && !usageReport.available" class="empty-report"><div class="empty-report-icon"><BarChart3 :size="22" /></div><h2>No native token usage found</h2><p>Usage appears when a harness writes token counts to its local session records. Sheep does not estimate missing token data.</p><button class="secondary-button" @click="view = 'settings'">Review harnesses</button></div>
        <div v-else class="loading-page"><span class="loading-ring"></span>Reading local usage records...</div>
      </section>

      <section v-else-if="view === 'limits'" class="page-scroll analytics-page">
        <div class="page-heading"><div><p class="eyebrow">LOCAL BUDGETS</p><h1>Limits</h1><p>Track a monthly token target per harness against the latest 30 days of native usage.</p></div></div>
        <div class="limits-callout"><Gauge :size="17" /><span>Provider subscription quotas are not exposed consistently by local harness CLIs. These figures compare your own target with recorded tokens.</span></div>
        <div class="limit-list"><article v-for="item in harnesses" :key="item.name" class="limit-card"><div class="limit-title"><div class="harness-avatar" :class="`harness-${item.name}`">{{ item.name.slice(0, 1).toUpperCase() }}</div><div><strong>{{ item.name }}</strong><span>{{ item.installed ? 'Local session records' : 'Not installed' }}</span></div></div><div class="limit-progress-area"><div class="limit-values"><span>{{ item.installed ? formatNumber(tokensForHarness(item.name)) : 'n/a' }} used</span><strong v-if="targetForHarness(item.name)">{{ formatNumber(remainingForHarness(item.name)) }} remaining</strong><strong v-else class="muted">Set a target</strong></div><div class="progress-track"><i :style="{ width: `${Math.min(100, targetForHarness(item.name) ? tokensForHarness(item.name) / targetForHarness(item.name) * 100 : 0)}%` }"></i></div></div><label class="budget-input"><span>Monthly target</span><input type="number" min="0" step="1000" :value="targetForHarness(item.name) || ''" placeholder="No target" @change="setBudget(item.name, $event)" /></label><button class="icon-button" title="Open official harness website" @click="currentBridge().openExternal(item.website)"><ExternalLink :size="15" /></button></article></div>
      </section>

      <section v-else-if="view === 'schedules'" class="page-scroll schedules-page">
        <div class="page-heading"><div><p class="eyebrow">AUTOMATION</p><h1>Scheduled jobs</h1><p>Choose a harness, set when it runs, then add the prompt.</p></div></div>
        <div class="schedule-layout"><form class="schedule-form panel-card" @submit.prevent="createSchedule"><div class="schedule-form-heading"><div class="schedule-icon"><CalendarClock :size="18" /></div><div><h2>Create a scheduled job</h2><span>Runs from your local Sheep scheduler.</span></div></div>
            <label class="field"><span>Harness</span><select v-model="scheduleForm.harness"><option v-for="item in harnesses.filter((candidate) => candidate.supportsSchedule && candidate.installed)" :key="item.name" :value="item.name">{{ item.name }}</option></select></label>
            <label class="field"><span>Project</span><select v-model="scheduleForm.project"><option value="" disabled>Select a tracked project</option><option v-for="project in orderedProjects" :key="project.name" :value="project.name">{{ displayProject(project) }}</option></select></label>
            <div class="field-row"><label class="field"><span>Time</span><input v-model="scheduleForm.time" type="time" required /></label><label class="field"><span>Frequency</span><select v-model="scheduleForm.frequency"><option value="daily">Every day</option><option value="weekdays">Weekdays</option><option value="weekly">Weekly</option></select></label></div>
            <label v-if="scheduleForm.frequency === 'weekly'" class="field"><span>Day</span><select v-model="scheduleForm.weekday"><option v-for="day in [['mon','Monday'],['tue','Tuesday'],['wed','Wednesday'],['thu','Thursday'],['fri','Friday'],['sat','Saturday'],['sun','Sunday']]" :key="day[0]" :value="day[0]">{{ day[1] }}</option></select></label>
            <label class="field"><span>Prompt</span><textarea v-model="scheduleForm.prompt" rows="4" placeholder="What should this harness work on?" required></textarea></label>
            <details class="advanced-schedule"><summary>Job name (optional)</summary><label class="field"><span>Name</span><input v-model="scheduleForm.name" placeholder="Generated from harness and date" /></label></details>
            <div class="schedule-form-footer"><span>Sheep will use the configured local scheduler.</span><button class="primary-button" type="submit" :disabled="busy || !harnesses.some((item) => item.supportsSchedule && item.installed)"><CalendarClock :size="15" /> Create job</button></div>
          </form><aside class="schedule-aside"><div class="schedule-aside-graphic"><Clock3 :size="23" /></div><h3>Runs on your machine</h3><p>Scheduled prompts use the local harness installation and Sheep project configuration. Your computer needs to be available at the scheduled time.</p><div class="supported-harnesses"><span>SUPPORTED</span><div><i v-for="item in harnesses.filter((candidate) => candidate.supportsSchedule)" :key="item.name" :class="{ 'harness-ready': item.installed }">{{ item.name }}</i></div></div></aside></div>
        <div class="scheduled-list-header"><div><h2>Existing jobs</h2><span>{{ schedules.length }} scheduled</span></div><button class="secondary-button compact" @click="loadSchedules"><RefreshCw :size="13" /> Refresh</button></div>
        <div v-if="schedules.length" class="jobs-list"><article v-for="job in schedules" :key="scheduleLabel(job)" class="job-card"><div class="job-icon"><CalendarClock :size="16" /></div><div class="job-copy"><strong>{{ scheduleLabel(job) }}</strong><span>{{ job.type }} · {{ job.primary_label || 'Local schedule' }}</span></div><span class="job-status"><i></i>{{ job.paused ? 'Paused' : 'Active' }}</span><ChevronDown :size="15" class="muted" /></article></div>
        <div v-else class="no-jobs"><span>No scheduled jobs yet.</span><span>Create one above to get started.</span></div>
      </section>

      <div v-if="!installHarness" class="ask-dock">
        <div class="ask-context"><Sparkles :size="15" /><span>Ask Sheep</span><select v-model="askHarness" aria-label="Ask Sheep harness"><option v-for="item in installedHarnesses" :key="item.name" :value="item.name">{{ item.name }}</option></select><select v-model="askProject" aria-label="Ask Sheep project"><option value="">No project context</option><option v-for="project in orderedProjects" :key="project.name" :value="project.name">{{ displayProject(project) }}</option></select></div>
        <form class="ask-input-row" @submit.prevent="sendAsk"><input v-model="askPrompt" :placeholder="askPlaceholder" aria-label="Ask Sheep prompt" /><button type="submit" class="ask-send" :disabled="!askPrompt.trim()" title="Send to Ask Sheep"><Send :size="16" /></button></form>
        <span class="ask-footnote">Runs separately from the open CLI</span>
      </div>
    </main>

    <div v-if="searchOpen" class="search-overlay" @click.self="clearSearch">
      <div class="search-modal"><div class="search-modal-input"><Search :size="18" /><input ref="globalSearchInput" v-model="sidebarSearch" autofocus placeholder="Search across your chats and projects" /><kbd>ESC</kbd><button class="icon-button" @click="clearSearch"><X :size="16" /></button></div>
        <div class="search-columns"><section><div class="search-column-title">CHAT NAMES <span>{{ chatNameHits.length }}</span></div><button v-for="chat in chatNameHits" :key="chatKey(chat)" class="search-result" @click="selectSearchChat(chat)"><MessageSquare :size="14" /><span>{{ displayChatTitle(chat) }}</span><small>{{ chat.harness }}</small></button><p v-if="!chatNameHits.length" class="search-empty">No matching chat names</p></section>
          <section><div class="search-column-title">PROJECT NAMES <span>{{ projectNameHits.length }}</span></div><button v-for="project in projectNameHits" :key="project.name" class="search-result" @click="selectSearchProject(project)"><Folder :size="14" /><span>{{ displayProject(project) }}</span><small>{{ project.name }}</small></button><p v-if="!projectNameHits.length" class="search-empty">No matching projects</p></section>
          <section class="content-results"><div class="search-column-title">CHAT CONTENT <span>{{ searchHits.length }}</span></div><button v-for="hit in searchHits" :key="chatKey(hit.conversation)" class="search-result content-hit" @click="selectSearchChat(hit.conversation)"><span class="hit-title">{{ displayChatTitle(hit.conversation) }}</span><span class="hit-project">{{ hit.project || hit.conversation.harness }}</span><span class="hit-snippet"><template v-for="(part, index) in segments(hit.snippet, sidebarSearch.trim())" :key="index"><mark v-if="part.match">{{ part.text }}</mark><span v-else>{{ part.text }}</span></template></span></button><p v-if="!searchLoading && !searchHits.length" class="search-empty">No matching chat content</p><p v-if="searchLoading" class="search-empty">Searching local transcripts...</p></section>
        </div><div class="search-footer"><span>Search checks local project names, chat titles, and transcript contents</span><span><kbd>ESC</kbd> to close</span></div>
      </div>
    </div>

    <CheckoutDiagram v-if="checkoutKind" :kind="checkoutKind" :anchor="checkoutAnchor" :chats="orderedChats" :projects="orderedProjects" :harnesses="harnesses" :fallback="currentHarness" :actions="catalog.checkoutActions || []" :initial-key="checkoutInitialKey" @close="closeCheckout" @action="handleCheckoutAction" @pin="pinTarget" @archive="archiveTarget" />

    <div v-if="modal" class="modal-backdrop" @click.self="modal = ''">
      <div class="modal-card"><div class="modal-head"><div><p class="eyebrow">{{ modal === 'new-chat' ? 'NEW SESSION' : modal === 'new-project' ? 'NEW PROJECT' : (modal === 'edit-project' || modal === 'edit-chat') ? 'DISPLAY NAME' : 'PROJECT CHAT' }}</p><h2>{{ modal === 'new-chat' ? 'Choose a harness' : modal === 'new-project' ? 'Create a project' : modal === 'edit-project' ? 'Edit project name' : modal === 'edit-chat' ? 'Edit chat name' : 'Choose how to continue' }}</h2></div><button class="icon-button" @click="modal = ''"><X :size="18" /></button></div>
        <div class="modal-body">
          <template v-if="modal === 'new-chat'"><p class="modal-intro">Each tab opens the selected harness’s native chat interface.</p><div class="choice-list"><button v-for="item in installedHarnesses" :key="item.name" class="choice-row" :class="{ 'choice-selected': selectedHarness === item.name }" @click="selectedHarness = item.name"><span class="harness-avatar" :class="`harness-${item.name}`">{{ item.name.slice(0, 1).toUpperCase() }}</span><span><strong>{{ item.name }}</strong><small>Installed and ready</small></span><Check v-if="selectedHarness === item.name" :size="16" class="blue" /></button></div><div class="modal-actions"><button class="secondary-button" @click="modal = ''">Cancel</button><button class="primary-button" @click="confirmNewChat"><Plus :size="15" /> Open chat</button></div></template>
          <template v-else-if="modal === 'new-project'"><label class="field"><span>Project name</span><input v-model="projectNameInput" autofocus placeholder="e.g. website-redesign" @keyup.enter="createProject" /></label><p class="modal-intro">Choose an installed harness for this project.</p><div class="harness-link-list"><button v-for="item in installedHarnesses" :key="item.name" :class="{ chosen: selectedProjectHarness === item.name }" @click="selectedProjectHarness = item.name">{{ item.name }}<Check v-if="selectedProjectHarness === item.name" :size="14" /></button></div><p v-if="errorText" class="form-error">{{ errorText }}</p><div class="modal-actions"><button class="secondary-button" @click="modal = ''">Cancel</button><button class="primary-button" :disabled="busy" @click="createProject">Create project</button></div></template>
          <template v-else-if="modal === 'project-harness'"><p class="modal-intro">Continue with <strong>{{ selectedProject ? projectHarness(selectedProject, currentHarness) : currentHarness }}</strong> or choose another installed harness for this project.</p><div class="choice-list"><button v-for="item in installedHarnesses" :key="item.name" class="choice-row" :class="{ 'choice-selected': selectedHarness === item.name }" @click="selectedHarness = item.name"><span class="harness-avatar" :class="`harness-${item.name}`">{{ item.name.slice(0, 1).toUpperCase() }}</span><span><strong>{{ item.name }}</strong><small>{{ item.name === (selectedProject ? projectHarness(selectedProject, currentHarness) : currentHarness) ? 'Previous harness' : 'Available harness' }}</small></span><Check v-if="selectedHarness === item.name" :size="16" class="blue" /></button></div><div class="modal-actions"><button class="secondary-button" @click="modal = ''">Cancel</button><button class="primary-button" @click="selectedProject && openProject(selectedProject, selectedHarness, true); modal = ''">Continue project</button></div></template>
          <template v-else><label class="field"><span>Display name</span><input v-model="projectAliasInput" autofocus @keyup.enter="saveAlias" /></label><p v-if="errorText" class="form-error">{{ errorText }}</p><div class="modal-actions"><button class="secondary-button" @click="modal = ''">Cancel</button><button class="primary-button" :disabled="busy" @click="saveAlias">Save name</button></div></template>
        </div>
      </div>
    </div>

    <div v-if="toastText" class="app-toast"><span class="toast-mark"><Check :size="14" /></span><span>{{ toastText }}</span><button class="icon-button" @click="toastText = ''"><X :size="14" /></button></div>
    <div v-if="askToast" class="ask-toast toast"><div class="ask-toast-head"><span><Sparkles :size="15" /> Ask Sheep</span><button class="icon-button" aria-label="Dismiss answer" @click="askToast = ''"><X :size="15" /></button></div><p>{{ askToast }}</p></div>
  </div>
</template>
