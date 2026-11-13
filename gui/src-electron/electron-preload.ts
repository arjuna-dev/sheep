import { contextBridge, ipcRenderer } from 'electron';

function subscribe(channel: string, handler: (value: unknown) => void): () => void {
  const listener = (_event: Electron.IpcRendererEvent, value: unknown) => handler(value);
  ipcRenderer.on(channel, listener);
  return () => ipcRenderer.removeListener(channel, listener);
}

contextBridge.exposeInMainWorld('sheepDesktop', {
  identity: () => ipcRenderer.invoke('app:identity'),
  terminalStatus: (id: string) => ipcRenderer.invoke('terminal:status', id),
  terminalSnapshot: (id: string) => ipcRenderer.invoke('terminal:snapshot', id),
  preferences: () => ipcRenderer.invoke('app:preferences'),
  savePreferences: (input: unknown) => ipcRenderer.invoke('app:save-preferences', input),
  setDefaultHarness: (harness: string) => ipcRenderer.invoke('sheep:set-default-harness', harness),
  catalog: () => ipcRenderer.invoke('sheep:catalog'),
  refresh: () => ipcRenderer.invoke('sheep:refresh'),
  harnesses: () => ipcRenderer.invoke('sheep:harnesses'),
  search: (query: string) => ipcRenderer.invoke('sheep:search', query),
  usage: () => ipcRenderer.invoke('sheep:usage'),
  schedules: () => ipcRenderer.invoke('sheep:schedules'),
  createProject: (input: unknown) => ipcRenderer.invoke('sheep:create-project', input),
  projectAction: (input: unknown) => ipcRenderer.invoke('sheep:project-action', input),
  chatAction: (input: unknown) => ipcRenderer.invoke('sheep:chat-action', input),
  openProject: (input: unknown) => ipcRenderer.invoke('sheep:open-project', input),
  openHarness: (input: unknown) => ipcRenderer.invoke('sheep:open-harness', input),
  openChat: (input: unknown) => ipcRenderer.invoke('sheep:open-chat', input),
  installHarness: (harness: string) => ipcRenderer.invoke('sheep:install-harness', harness),
  createSchedule: (input: unknown) => ipcRenderer.invoke('sheep:create-schedule', input),
  ask: (input: unknown) => ipcRenderer.invoke('sheep:ask', input),
  openProjectFolder: (input: unknown) => ipcRenderer.invoke('app:open-project-folder', input),
  openExternal: (url: string) => ipcRenderer.invoke('app:open-external', url),
  terminalWrite: (input: unknown) => ipcRenderer.invoke('terminal:write', input),
  terminalResize: (input: unknown) => ipcRenderer.invoke('terminal:resize', input),
  terminalStop: (id: string) => ipcRenderer.invoke('terminal:stop', id),
  onTerminalData: (handler: (value: unknown) => void) => subscribe('terminal:data', handler),
  onTerminalExit: (handler: (value: unknown) => void) => subscribe('terminal:exit', handler),
  onAskComplete: (handler: (value: unknown) => void) => subscribe('ask:complete', handler),
  onError: (handler: (value: unknown) => void) => subscribe('app:error', handler),
});
