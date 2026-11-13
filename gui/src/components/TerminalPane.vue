<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch, nextTick } from 'vue';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { desktop } from '../services/desktop';
import '@xterm/xterm/css/xterm.css';

const props = defineProps<{ sessionId: string; visible: boolean }>();
const host = ref<HTMLElement | null>(null);
let terminal: Terminal | null = null;
let fit: FitAddon | null = null;
let observer: ResizeObserver | null = null;
let unsubscribe: (() => void) | undefined;
let sequence = 0;
let hydrating = true;
let disposed = false;
const pending: Array<{sequence: number; data: string}> = [];
let resizeFrame = 0;
function fitTerminal(): void {
  cancelAnimationFrame(resizeFrame);
  resizeFrame = requestAnimationFrame(() => {
    if (!terminal || !fit || !props.visible || !host.value?.clientWidth) return;
    fit.fit();
    void desktop.terminalResize({ id: props.sessionId, cols: terminal.cols, rows: terminal.rows });
  });
}
function append(chunk: {sequence: number; data: string}): void {
  if (chunk.sequence <= sequence || disposed) return;
  terminal?.write(chunk.data);
  sequence = chunk.sequence;
}
onMounted(async () => {
  if (!host.value) return;
  terminal = new Terminal({ allowTransparency: true, cursorBlink: true, fontFamily: 'JetBrains Mono, SFMono-Regular, Menlo, monospace', fontSize: 13, lineHeight: 1.32, scrollback: 6000, theme: { background: '#00000000', foreground: '#ffffff', cursor: '#abcafa', selectionBackground: '#abcafa55', black: '#181c24', brightBlack: '#8a8a8a', brightBlue: '#abcafa', brightWhite: '#ffffff' } });
  fit = new FitAddon();
  terminal.loadAddon(fit);
  terminal.open(host.value);
  terminal.onData((data) => { void desktop.terminalWrite({ id: props.sessionId, data }); });
  unsubscribe = desktop.onTerminalData((event) => {
    if (event.id !== props.sessionId) return;
    if (hydrating) pending.push(event);
    else append(event);
  });
  observer = new ResizeObserver(fitTerminal);
  observer.observe(host.value);
  try {
    const snapshot = await desktop.terminalSnapshot(props.sessionId);
    if (disposed) return;
    for (const chunk of snapshot.chunks) append(chunk);
    sequence = snapshot.sequence;
  } catch (error) { terminal?.write(`\r\n${error instanceof Error ? error.message : 'Could not attach terminal.'}\r\n`); }
  finally {
    hydrating = false;
    for (const chunk of pending) append(chunk);
    pending.length = 0;
  }
  await nextTick();
  fitTerminal();
  if (props.visible) terminal?.focus();
});
watch(() => props.visible, async (visible) => { if (visible) { await nextTick(); fitTerminal(); terminal?.focus(); } });
onBeforeUnmount(() => { disposed = true; unsubscribe?.(); observer?.disconnect(); cancelAnimationFrame(resizeFrame); terminal?.dispose(); terminal = null; });
</script>
<template><div ref="host" class="terminal-screen" /></template>
<style scoped>.terminal-screen { width: 100%; height: 100%; min-width: 0; min-height: 0; }</style>
