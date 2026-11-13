import path from 'node:path';
import { defineConfig } from '#q-app/wrappers';

const appRoot = process.cwd();

export default defineConfig(() => ({
  css: ['app.scss', 'electric.scss'],
  build: {
    target: { browser: 'baseline-widely-available', node: 'node22' },
    typescript: { strict: true, vueShim: true },
    vueRouterMode: 'hash',
  },
  framework: { config: {}, plugins: [] },
  electron: {
    preloadScripts: ['electron-preload'],
    inspectPort: 5858,
    bundler: 'builder',
    builder: {
      appId: 'dev.sheep.desktop',
      productName: 'Sheep',
      artifactName: 'Sheep-${version}-${os}-${arch}.${ext}',
      asar: true,
      asarUnpack: ['**/*.node'],
      mac: { target: ['dmg', 'zip'] },
      extraResources: [{ from: path.join(appRoot, 'bin', 'sheep'), to: 'bin/sheep' }],
    },
  },
}));
