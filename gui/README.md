# Sheep Desktop

Sheep Desktop is an Electron, Quasar, and Vue interface for the existing Sheep CLI. Harness tabs run the harness's own terminal interface in a PTY. Sheep continues to own project and chat settings, search, schedule setup, and Ask Sheep.

## Run locally

Requires Node.js 22 or newer and Go.

```sh
cd gui
npm install
npm run dev:electron
```

`dev:electron` builds the local Sheep CLI into `gui/bin/sheep` before starting Electron. If you already have a Sheep binary at another location, set `SHEEP_CLI_PATH` to its absolute path.

To build a macOS app package:

```sh
npm run build:electron
```

The packaged app includes the Sheep binary and native PTY module. The build currently creates Apple Silicon DMG and ZIP artifacts.

## Desktop features

- Checkout chats and projects through a searchable diagram with keyboard navigation. Continue uses the previous harness; Change harness uses Sheep's existing native import path for chats.
- Enable **Boring UI** in Settings to show expandable sidebar lists. The default uses checkout buttons.
- Pin, archive, and rename chats; pin, rename, reveal, and ignore projects through Sheep's CLI settings.
- Use the Electric Sheep theme with a 95% background, pastel outlines, and a sheep mascot (or a ship on one in five launches).
- Rotate the exact prompt hints from the CLI in the independent Ask Sheep bar.
- Search chat names and projects locally, and lazily index transcript content after a content search begins.
- Run a separate native CLI process in each tab for new chats, existing chats, or projects.
- Install a supported harness by running its official install command in the embedded terminal.
- Review locally recorded token usage by harness, model, harness-model pair, chat, and project.
- Set local monthly token targets. Sheep does not currently read live subscription quotas from harness providers.
- Create scheduled jobs through the Sheep scheduler for Pi, Hermes, Codex, and Claude Code.
- Send independent Ask Sheep requests, optionally opening the request in a visible CLI tab.

Renderer and Electron code live in `src/` and `src-electron/`. Integration with projects, chats, schedules, and usage goes through the versioned Sheep JSONL bridge or stable Sheep CLI commands.

## Implementation boundaries

`services/desktop.ts` projects Vue state into plain IPC payloads. `useTerminalTabs` owns reactive tab state; `TerminalManager` owns PTYs and bounded, sequenced replay. Terminal panes stream output directly to xterm and stay mounted when switching views. Transcript search and usage use separate lazy bridge processes so they cannot block catalog actions. CLI and GUI share checkout action order and prompt hints through `catalog.snapshot`.

Desktop preferences use atomic writes in Electron's user-data directory. `SHEEP_DESKTOP_DATA_DIR` selects an alternate directory for portable profiles or isolated UI checks. Combine it with `SHEEP_HOME` to isolate Sheep's own project/chat settings. Source harness conversations remain read-only.

Analytics streams native JSONL sessions in a single pass and caches unchanged files during the run. Codex accounting uses per-response usage, excludes cumulative snapshots, and avoids counting both native and legacy telemetry for a response. All models and harness-model pairs remain available; rankings show the top chats and projects.
