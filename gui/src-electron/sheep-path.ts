import path from 'node:path';
import { existsSync } from 'node:fs';

export function resolveSheepExecutable(
  packaged: boolean,
  appPath: string,
  cwd: string,
  resourcesPath: string,
): string {
  const candidates = [
    process.env.SHEEP_CLI_PATH,
    packaged ? path.join(resourcesPath, 'bin', 'sheep') : '',
    path.join(cwd, 'bin', 'sheep'),
    path.join(appPath, 'bin', 'sheep'),
    path.resolve(appPath, '..', 'bin', 'sheep'),
    path.join(resourcesPath, 'bin', 'sheep'),
  ].filter((value): value is string => Boolean(value));
  return candidates.find((candidate) => existsSync(candidate)) || 'sheep';
}

export function terminalEnvironment(sheepExecutable?: string): NodeJS.ProcessEnv {
  const additions = [
    path.join(process.env.HOME || '', '.local', 'bin'),
    '/opt/homebrew/bin',
    '/usr/local/bin',
    '/opt/local/bin',
    '/usr/bin',
    '/bin',
  ];
  const existing = (process.env.PATH || '').split(path.delimiter).filter(Boolean);
  const bundled = sheepExecutable && path.isAbsolute(sheepExecutable) ? [path.dirname(sheepExecutable)] : [];
  return { ...process.env, PATH: [...new Set([...bundled, ...existing, ...additions])].join(path.delimiter) };
}
