export {};

declare global {
  type SheepHarness = 'pi' | 'hermes' | 'codex' | 'claude' | 'opencode' | 'antigravity';

  interface SheepHarnessInfo {
    name: SheepHarness;
    installed: boolean;
    website: string;
    installCommand: string;
    supportsSchedule: boolean;
  }

  interface SheepProject {
    name: string;
    alias?: string;
    path: string;
    pinned?: boolean;
    ignored?: boolean;
    harness?: string;
    last_harness?: string;
    last_activity_at?: string;
    provider?: string;
  }

  interface SheepConversation {
    id: string;
    harness: SheepHarness;
    path?: string;
    title?: string;
    updatedAt?: string;
    messageCount?: number;
    Settings?: { alias?: string; pinned?: boolean; ignored?: boolean; last_checkout_at?: string; last_harness?: string };
  }

  interface SheepCatalog {
    projects: SheepProject[];
    conversations: SheepConversation[];
    sourceError?: string;
    defaultHarness?: SheepHarness;
    placeholders?: string[];
    checkoutActions?: string[];
  }

  interface SheepUsageGroup {
    key: string;
    label: string;
    input: number;
    output: number;
    cacheRead: number;
    cacheWrite: number;
  }

  interface SheepUsageBreakdown {
    totals: Omit<SheepUsageGroup, 'key' | 'label'>;
    byHarness: SheepUsageGroup[];
    byModel: SheepUsageGroup[];
    byHarnessModel: SheepUsageGroup[];
    topChats: SheepUsageGroup[];
    topProjects: SheepUsageGroup[];
    daily: Array<{ date: string; input: number; output: number; cacheRead: number; cacheWrite: number }>;
    byModelDaily: Array<{ date: string; model: string; input: number; output: number; cacheRead: number; cacheWrite: number }>;
  }

  interface SheepUsageReport {
    generatedAt: string;
    available: boolean;
    sessionsWithData: number;
    sevenDays: SheepUsageBreakdown;
    thirtyDays: SheepUsageBreakdown;
  }

  interface SheepPreferences {
    boringUI: boolean;
    openAskTerminal: boolean;
    monthlyTokenTargets: Record<string, number>;
  }

  interface SheepDesktopAPI {
    identity(): Promise<{ emoji: "🐑" | "🚢" }>;
    terminalStatus(id: string): Promise<{ exited: boolean; exitCode?: number }>;
    terminalSnapshot(id: string): Promise<{ chunks: Array<{sequence: number; data: string}>; sequence: number; exited: boolean; exitCode?: number }>;
    preferences(): Promise<SheepPreferences>;
    savePreferences(input: Partial<SheepPreferences>): Promise<SheepPreferences>;
    setDefaultHarness(harness: SheepHarness): Promise<string>;
    catalog(): Promise<SheepCatalog>;
    refresh(): Promise<SheepCatalog>;
    harnesses(): Promise<{ harnesses: SheepHarnessInfo[] }>;
    search(query: string): Promise<{ results: Array<{ conversation: SheepConversation; project?: string; snippet: string; score: number }> }>;
    usage(): Promise<SheepUsageReport>;
    schedules(): Promise<{ jobs: Array<Record<string, unknown>> }>;
    createProject(input: { name: string; harness: SheepHarness }): Promise<SheepProject>;
    projectAction(input: { project: string; action: string; value?: string }): Promise<string>;
    chatAction(input: { conversation: SheepConversation; action: string; value?: string }): Promise<string>;
    openProject(input: { project: SheepProject; harness: SheepHarness; changeHarness?: boolean }): Promise<string>;
    openHarness(input: { harness: SheepHarness }): Promise<string>;
    openChat(input: { conversation: SheepConversation; harness?: SheepHarness }): Promise<string>;
    installHarness(harness: SheepHarness): Promise<string>;
    createSchedule(input: { name: string; harness: SheepHarness; project: string; time: string; frequency: string; weekday?: string; prompt: string }): Promise<unknown>;
    ask(input: { prompt: string; harness: SheepHarness; project?: string }): Promise<{ text?: string; terminalId?: string }>;
    openProjectFolder(input: { project: SheepProject }): Promise<void>;
    openExternal(url: string): Promise<void>;
    terminalWrite(input: { id: string; data: string }): Promise<void>;
    terminalResize(input: { id: string; cols: number; rows: number }): Promise<void>;
    terminalStop(id: string): Promise<void>;
    onTerminalData(handler: (value: { id: string; sequence: number; data: string }) => void): () => void;
    onTerminalExit(handler: (value: { id: string; exitCode: number; signal?: number }) => void): () => void;
    onAskComplete(handler: (value: { text: string; error?: string }) => void): () => void;
    onError(handler: (value: string) => void): () => void;
  }

  interface Window { sheepDesktop: SheepDesktopAPI }
}
