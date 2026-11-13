import { computed, onBeforeUnmount, reactive, ref } from 'vue';
import { desktop } from '../services/desktop';
import type { DesktopTab } from '../shared/types';

export function useTerminalTabs(activate: () => void, reportError: (message: string) => void) {
  const tabs = ref<DesktopTab[]>([]);
  const activeTabKey = ref('');
  const activeTab = computed(() => tabs.value.find((tab) => tab.key === activeTabKey.value));
  const unsubscribe = desktop.onTerminalExit(({ id }) => { const tab = tabs.value.find((item) => item.terminalId === id); if (tab) tab.running = false; });
  async function launch(title: string, harness: SheepHarness, request: () => Promise<string>, project?: string): Promise<void> {
    // Keep the object itself reactive: mutating a plain object after pushing it
    // into a ref array does not notify Vue (the original infinite loader bug).
    const tab = reactive<DesktopTab>({ key: crypto.randomUUID(), title, harness, running: true, ...(project ? { project } : {}) });
    tabs.value.push(tab);
    activeTabKey.value = tab.key;
    activate();
    try {
      const id = await request();
      if (!tabs.value.includes(tab)) { await desktop.terminalStop(id); return; }
      tab.terminalId = id;
      const snapshot = await desktop.terminalStatus(id);
      tab.running = !snapshot.exited;
    } catch (error) { tab.running = false; tab.error = error instanceof Error ? error.message : 'Could not start the terminal.'; reportError(tab.error); }
  }
  function closeTab(tab: DesktopTab): void {
    const index = tabs.value.findIndex((item) => item.key === tab.key);
    if (index < 0) return;
    if (tab.terminalId) void desktop.terminalStop(tab.terminalId);
    tabs.value.splice(index, 1);
    if (activeTabKey.value === tab.key) activeTabKey.value = tabs.value[Math.max(0, index - 1)]?.key || '';
  }
  onBeforeUnmount(unsubscribe);
  return { tabs, activeTabKey, activeTab, launch, closeTab };
}
