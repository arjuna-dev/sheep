import * as pty from 'node-pty';
import type { IPty } from 'node-pty';
import { randomUUID } from 'node:crypto';

export type TerminalChunk = { sequence: number; data: string };
type Session = { process: IPty; chunks: TerminalChunk[]; bytes: number; sequence: number; exited: boolean; exitCode?: number; askOutput?: string };
const replayLimit = 512 * 1024;

// Own the PTY lifecycle independently of renderer tabs. A sequence-based replay
// closes the race between spawn, the IPC response, and mounting xterm.
export class TerminalManager {
  private sessions = new Map<string, Session>();
  constructor(private send: (channel: string, payload: unknown) => void) {}

  launch(program: string, args: string[], cwd: string, environment: NodeJS.ProcessEnv, captureAnswer = false): string {
    const id = randomUUID();
    const env = Object.fromEntries(Object.entries(environment).filter((entry): entry is [string, string] => typeof entry[1] === 'string'));
    const process = pty.spawn(program, args, { name: 'xterm-256color', cols: 100, rows: 30, cwd, env });
    const session: Session = { process, chunks: [], bytes: 0, sequence: 0, exited: false, ...(captureAnswer ? { askOutput: '' } : {}) };
    this.sessions.set(id, session);
    process.onData((data) => {
      const chunk = { sequence: ++session.sequence, data };
      session.chunks.push(chunk);
      session.bytes += data.length;
      while (session.bytes > replayLimit && session.chunks.length > 1) session.bytes -= session.chunks.shift()!.data.length;
      if (session.askOutput !== undefined) session.askOutput = (session.askOutput + data).slice(-16 * 1024 * 1024);
      this.send('terminal:data', { id, ...chunk });
    });
    process.onExit(({ exitCode, signal }) => {
      session.exited = true;
      session.exitCode = exitCode;
      this.send('terminal:exit', { id, exitCode, signal });
      if (session.askOutput !== undefined) {
        const text = session.askOutput.replace(/\u001b\][^\u0007]*(?:\u0007|\u001b\\)/g, '').replace(/\u001b\[[0-?]*[ -/]*[@-~]/g, '').replace(/\r/g, '').trim();
        this.send('ask:complete', { text, error: exitCode === 0 ? '' : `Sheep ask exited with code ${exitCode}.` });
        delete session.askOutput;
      }
      // Retain exited output for open tabs, bounded when the renderer disappears.
      const completed = [...this.sessions.entries()].filter(([, item]) => item.exited);
      for (const [expired] of completed.slice(0, -32)) this.sessions.delete(expired);
    });
    return id;
  }

  status(id: string) {
    const session = this.sessions.get(id);
    if (!session) throw new Error('This terminal session is no longer available.');
    return { exited: session.exited, ...(session.exitCode !== undefined ? { exitCode: session.exitCode } : {}) };
  }
  snapshot(id: string) {
    const session = this.sessions.get(id);
    if (!session) throw new Error('This terminal session is no longer available.');
    return { chunks: session.chunks, sequence: session.sequence, exited: session.exited, ...(session.exitCode !== undefined ? { exitCode: session.exitCode } : {}) };
  }
  write(id: string, data: string): void { const session = this.sessions.get(id); if (session && !session.exited) session.process.write(data); }
  resize(id: string, cols: number, rows: number): void {
    if (!Number.isFinite(cols) || !Number.isFinite(rows)) return;
    const session = this.sessions.get(id);
    if (session && !session.exited) session.process.resize(Math.max(20, Math.min(400, Math.floor(cols))), Math.max(5, Math.min(200, Math.floor(rows))));
  }
  stop(id: string): void { const session = this.sessions.get(id); if (session && !session.exited) session.process.kill(); this.sessions.delete(id); }
  dispose(): void { for (const id of this.sessions.keys()) this.stop(id); }
}
