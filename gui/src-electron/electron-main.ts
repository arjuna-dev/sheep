import { app, BrowserWindow, ipcMain, shell } from 'electron';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import fs from 'node:fs/promises';
import path from 'node:path';
import os from 'node:os';
import { fileURLToPath } from 'node:url';
import { randomInt } from 'node:crypto';
import { TerminalManager } from './terminal-manager';
import { SheepBridge } from './sheep-bridge';
import { resolveSheepExecutable, terminalEnvironment } from './sheep-path';

type Harness = 'pi' | 'hermes' | 'codex' | 'claude' | 'opencode' | 'antigravity';
type Project = { name: string; alias?: string; path: string; pinned?: boolean; ignored?: boolean; harness?: string; last_harness?: string };
type Conversation = { id: string; harness: Harness; path?: string; title?: string; settings?: { alias?: string; pinned?: boolean } };
type Preferences = { boringUI: boolean; openAskTerminal: boolean; monthlyTokenTargets: Record<string, number> };

const currentDir = fileURLToPath(new URL('.', import.meta.url));
// Transcript search and analytics are lazy and cannot block catalog actions.
const bridge = new SheepBridge();
const searchBridge = new SheepBridge();
const usageBridge = new SheepBridge();
const bridges = [bridge, searchBridge, usageBridge];
if (process.env.SHEEP_DESKTOP_DATA_DIR) app.setPath('userData', path.resolve(process.env.SHEEP_DESKTOP_DATA_DIR));
const terminals = new TerminalManager(send);
const launchEmoji = randomInt(5) === 0 ? '🚢' : '🐑';
const execFileAsync = promisify(execFile);
let mainWindow: BrowserWindow | undefined;

for (const connection of bridges) {
  connection.on('diagnostic', (message: string) => send('app:diagnostic', message));
  connection.on('process/error', (error: Error) => send('app:error', error.message));
}

app.whenReady().then(async () => {
  await createWindow();

}).catch((error: unknown) => {
  console.error('Sheep desktop startup failed', error);
  app.quit();
});

app.on('activate', () => {
  if (BrowserWindow.getAllWindows().length === 0) void createWindow();
});

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') app.quit();
});

app.on('before-quit', () => {
  for (const connection of bridges) connection.stop();
  terminals.dispose();
});

async function createWindow(): Promise<void> {
  mainWindow = new BrowserWindow({
    width: 1480,
    height: 940,
    minWidth: 1050,
    minHeight: 700,
    transparent: true,
    backgroundColor: '#00000000',
    title: 'Sheep',
    webPreferences: {
      contextIsolation: true,
      nodeIntegration: false,
      preload: path.resolve(currentDir, path.join(
        process.env.QUASAR_ELECTRON_PRELOAD_FOLDER || '',
        `electron-preload${process.env.QUASAR_ELECTRON_PRELOAD_EXTENSION || '.js'}`,
      )),
    },
  });
  if (process.env.DEV && process.env.APP_URL) await mainWindow.loadURL(process.env.APP_URL);
  else await mainWindow.loadFile(path.join(app.getAppPath(), 'index.html'));
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (url.startsWith('https://')) void shell.openExternal(url);
    return { action: 'deny' };
  });
  mainWindow.on('closed', () => { terminals.dispose(); mainWindow = undefined; });
}

function send(channel: string, payload: unknown): void {
  if (mainWindow && !mainWindow.isDestroyed()) mainWindow.webContents.send(channel, payload);
}

function executable(): string {
  return resolveSheepExecutable(app.isPackaged, app.getAppPath(), process.cwd(), process.resourcesPath);
}

async function runSheep(args: string[], cwd?: string): Promise<string> {
  try {
    const result = await execFileAsync(executable(), args, {
      cwd: cwd || os.homedir(),
      env: terminalEnvironment(executable()),
      encoding: 'utf8',
      maxBuffer: 16 * 1024 * 1024,
    });
    return String(result.stdout || '').trim();
  } catch (error) {
    const failure = error as Error & { stderr?: string; stdout?: string };
    const detail = String(failure.stderr || failure.stdout || failure.message).trim();
    throw new Error(detail || 'Sheep command failed.');
  }
}

async function launchTerminal(args: string[], cwd: string | undefined, askOutput = false, program = executable()): Promise<string> {
  return terminals.launch(program, args, cwd || os.homedir(), terminalEnvironment(executable()), askOutput);
}

function stopTerminal(id: string): void { terminals.stop(id); }

function preferencesPath(): string {
  return path.join(app.getPath('userData'), 'preferences.json');
}

async function readPreferences(): Promise<Preferences> {
  try {
    const raw = JSON.parse(await fs.readFile(preferencesPath(), 'utf8')) as Partial<Preferences>;
    return {
      boringUI: raw.boringUI === true,
      openAskTerminal: raw.openAskTerminal === true,
      monthlyTokenTargets: raw.monthlyTokenTargets || {},
    };
  } catch {
    return { boringUI: false, openAskTerminal: false, monthlyTokenTargets: {} };
  }
}

let preferenceWrite: Promise<unknown> = Promise.resolve();
function writePreferences(input: Partial<Preferences>): Promise<Preferences> {
  const operation = preferenceWrite.then(() => persistPreferences(input));
  preferenceWrite = operation.catch(() => undefined);
  return operation;
}

async function persistPreferences(input: Partial<Preferences>): Promise<Preferences> {
  const current = await readPreferences();
  const next: Preferences = {
    boringUI: input.boringUI ?? current.boringUI,
    openAskTerminal: input.openAskTerminal ?? current.openAskTerminal,
    monthlyTokenTargets: input.monthlyTokenTargets ?? current.monthlyTokenTargets,
  };
  const filename = preferencesPath();
  await fs.mkdir(path.dirname(filename), { recursive: true });
  const temporary = `${filename}.tmp`;
  await fs.writeFile(temporary, `${JSON.stringify(next, null, 2)}\n`, { mode: 0o600 });
  await fs.rename(temporary, filename);
  return next;
}

function isHarness(value: unknown): value is Harness {
  return ['pi', 'hermes', 'codex', 'claude', 'opencode', 'antigravity'].includes(String(value));
}

function validProjectName(value: unknown): string {
  const name = String(value || '').trim();
  if (!/^[a-zA-Z0-9][a-zA-Z0-9._ -]{0,63}$/.test(name)) throw new Error('Enter a project name with at most 64 letters, numbers, spaces, dots, or hyphens.');
  return name;
}

function registerHandlers(): void {
  ipcMain.handle('app:identity', () => ({ emoji: launchEmoji }));
  ipcMain.handle('terminal:status', (_event, id: string) => terminals.status(id));
  ipcMain.handle('terminal:snapshot', (_event, id: string) => terminals.snapshot(id));
  ipcMain.handle('app:preferences', () => readPreferences());
  ipcMain.handle('app:save-preferences', (_event, input: Partial<Preferences>) => writePreferences(input));
  ipcMain.handle('sheep:catalog', () => bridge.request('catalog.snapshot'));
  ipcMain.handle('sheep:refresh', () => bridge.request('refresh'));
  ipcMain.handle('sheep:harnesses', () => bridge.request('harnesses.list'));
  ipcMain.handle('sheep:search', (_event, query: string) => searchBridge.request('search.query', { query, limit: 30 }));
  ipcMain.handle('sheep:usage', () => usageBridge.request('usage.report'));
  ipcMain.handle('sheep:schedules', () => bridge.request('schedules.list'));
  ipcMain.handle('sheep:set-default-harness', async (_event, value: string) => {
    if (!isHarness(value)) throw new Error('Choose a supported harness.');
    await runSheep(['settings', 'harness', value]);
    return value;
  });

  ipcMain.handle('sheep:create-project', async (_event, input: { name: string; harness: Harness }) => {
    const name = validProjectName(input.name);
    if (!isHarness(input.harness)) throw new Error('Choose a supported harness.');
    await runSheep(['create', name, '--harness', input.harness]);
    const result = await bridge.request<{ projects: Project[] }>('projects.list');
    const project = result.projects.find((item) => item.name === name.toLowerCase().replace(/[^a-z0-9.-]+/g, '-'))
      || result.projects.find((item) => item.alias === name || item.name === name);
    if (!project) throw new Error('Sheep created the project, but it was not returned in the project list.');
    return project;
  });

  ipcMain.handle('sheep:project-action', async (_event, input: { project: string; action: string; value?: string }) => {
    const project = validProjectName(input.project);
    if (input.action === 'pin' || input.action === 'ignore') {
      const value = input.value === 'on' ? 'on' : 'off';
      return runSheep(['project-settings', project, input.action, value]);
    }
    if (input.action === 'alias') {
      const alias = String(input.value || '').trim();
      if (!alias || alias.length > 80) throw new Error('Project name must be between 1 and 80 characters.');
      return runSheep(['project-settings', project, 'give', 'alias', alias]);
    }
    throw new Error('Unsupported project action.');
  });

  ipcMain.handle('sheep:chat-action', async (_event, input: { conversation: Conversation; action: string; value?: string }) => {
    const conversation = input.conversation;
    if (!conversation || !isHarness(conversation.harness) || !conversation.id) throw new Error('Choose a chat from the Sheep catalog.');
    if (input.action !== 'pin' && input.action !== 'ignore' && input.action !== 'alias') throw new Error('Unsupported chat action.');
    const value = input.action === 'alias' ? String(input.value || '').trim() : input.value === 'on' ? 'on' : 'off';
    if (input.action === 'alias' && (!value || value.length > 100)) throw new Error('Chat name must be between 1 and 100 characters.');
    return runSheep(['chat-settings', `${conversation.harness}:${conversation.id}`, input.action, value]);
  });

  ipcMain.handle('sheep:open-project', async (_event, input: { project: Project; harness: Harness; changeHarness?: boolean }) => {
    if (!input.project?.name || !isHarness(input.harness)) throw new Error('Choose a project and installed harness.');
    if (input.changeHarness) await runSheep(['project-settings', input.project.name, 'harness', input.harness]);
    return launchTerminal(['terminal', '--harness', input.harness, '--project', input.project.name], os.homedir());
  });

  ipcMain.handle('sheep:open-harness', async (_event, input: { harness: Harness }) => {
    if (!isHarness(input?.harness)) throw new Error('Choose an installed harness.');
    return launchTerminal(['terminal', '--harness', input.harness], os.homedir());
  });

  ipcMain.handle('sheep:open-chat', async (_event, input: { conversation: Conversation; harness?: Harness }) => {
    const conversation = input.conversation;
    if (!conversation || !isHarness(conversation.harness) || !conversation.id) throw new Error('Choose a chat from the Sheep catalog.');
    const reference = `${conversation.harness}:${conversation.id}`;
    if (input.harness && input.harness !== conversation.harness) {
      if (!isHarness(input.harness)) throw new Error('Choose a supported harness.');
      return launchTerminal(['checkout', 'chat', reference, 'change-harness', input.harness], os.homedir());
    }
    return launchTerminal(['terminal', '--chat', reference], os.homedir());
  });

  ipcMain.handle('sheep:install-harness', async (_event, value: string) => {
    if (!isHarness(value)) throw new Error('Choose a supported harness.');
    const response = await bridge.request<{ harnesses: Array<{ name: string; installCommand: string }> }>('harnesses.list');
    const item = response.harnesses.find((harness) => harness.name === value);
    if (!item?.installCommand) throw new Error('Sheep does not have an install command for this harness.');
    const command = item.installCommand;
    const shellProgram = process.env.SHELL || '/bin/zsh';
    const script = `printf '%s\\n' ${shellQuote(`$ ${command}`)}; ${command}`;
    return launchTerminal(['-l', '-c', script], os.homedir(), false, shellProgram);
  });

  ipcMain.handle('terminal:write', (_event, input: { id: string; data: string }) => {
    if (typeof input.data !== 'string' || input.data.length > 100_000) return;
    terminals.write(input.id, input.data);
  });
  ipcMain.handle('terminal:resize', (_event, input: { id: string; cols: number; rows: number }) => {
    terminals.resize(input.id, input.cols, input.rows);
  });
  ipcMain.handle('terminal:stop', (_event, id: string) => stopTerminal(id));

  ipcMain.handle('sheep:create-schedule', async (_event, input: {
    name: string; harness: Harness; project: string; time: string; frequency: string; weekday?: string; prompt: string;
  }) => {
    const name = validProjectName(input.name);
    const project = validProjectName(input.project);
    if (!isHarness(input.harness) || !['pi', 'hermes', 'codex', 'claude'].includes(input.harness)) throw new Error('Choose Pi, Hermes, Codex, or Claude Code for scheduled runs.');
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(input.time)) throw new Error('Choose a valid 24-hour time.');
    const prompt = String(input.prompt || '').trim();
    if (!prompt || prompt.length > 20_000) throw new Error('Enter a prompt with at most 20,000 characters.');
    let timeFlag: string[];
    if (input.frequency === 'daily') timeFlag = ['--daily', input.time];
    else if (input.frequency === 'weekdays') timeFlag = ['--weekdays', input.time];
    else if (input.frequency === 'weekly' && ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'].includes(String(input.weekday))) {
      timeFlag = ['--weekly', `${input.weekday}@${input.time}`];
    } else throw new Error('Choose every day, weekdays, or a weekday.');
    const output = await runSheep(['schedule', 'create', name, '--provider', input.harness, '--project', project, ...timeFlag, '--prompt', prompt]);
    const schedules = await bridge.request('schedules.list');
    return { output, schedules };
  });

  ipcMain.handle('sheep:ask', async (_event, input: { prompt: string; harness: Harness; project?: string }) => {
    const prompt = String(input.prompt || '').trim();
    if (!prompt || prompt.length > 20_000) throw new Error('Enter a question with at most 20,000 characters.');
    if (!isHarness(input.harness)) throw new Error('Choose a supported harness.');
    const args = ['ask', '--harness', input.harness];
    if (input.project) args.push('--project', validProjectName(input.project));
    args.push(prompt);
    const preferences = await readPreferences();
    if (preferences.openAskTerminal) {
      return { terminalId: await launchTerminal(args, os.homedir(), true) };
    }
    return { text: await runSheep(args) };
  });

  ipcMain.handle('app:open-project-folder', async (_event, input: { project: Project }) => {
    const catalog = await bridge.request<{ projects: Project[] }>('projects.list');
    const project = catalog.projects.find((item) => item.name === input.project?.name);
    if (!project) throw new Error('Choose a project from the Sheep catalog.');
    shell.showItemInFolder(project.path);
  });
  ipcMain.handle('app:open-external', (_event, url: string) => {
    const parsed = new URL(url);
    if (parsed.protocol !== 'https:') throw new Error('Only official HTTPS pages can be opened.');
    return shell.openExternal(parsed.toString());
  });
}

function shellQuote(value: string): string {
  return `'${value.replaceAll("'", "'\\''")}'`;
}

registerHandlers();
