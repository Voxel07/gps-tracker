import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const changelog = readFileSync(new URL('../CHANGELOG.md', import.meta.url), 'utf8');
const version = changelog.match(/^## \[(\d[^\]]*)\]/m)?.[1];
const hasUnreleasedChanges = changelog.split(/^## /m).some((section) =>
  section.startsWith('[Unreleased]') && /^- /m.test(section),
);
const versionLabel = version ? `v${version}${hasUnreleasedChanges ? ' · Unreleased' : ''}` : 'Development';

export default defineConfig({
  define: { 'import.meta.env.VITE_APP_VERSION': JSON.stringify(versionLabel) },
  plugins: [
    svelte(),
    {
      name: 'tracker-service-worker',
      apply: 'build',
      enforce: 'post',
      generateBundle(_options, bundle) {
        const source = readFileSync(new URL('./src/sw.js', import.meta.url), 'utf8');
        const assets = [
          '/', '/manifest.webmanifest', '/icons/icon-192.png', '/icons/icon-512.png', '/icons/maskable-512.png',
          ...Object.keys(bundle).filter((file) => file.startsWith('assets/')).sort().map((file) => '/' + file),
        ];
        const revision = createHash('sha256').update(source).update(JSON.stringify(assets)).digest('hex').slice(0, 16);
        this.emitFile({
          type: 'asset', fileName: 'sw.js',
          source: source.replace('__TRACKER_CACHE__', JSON.stringify('tracker-shell-' + revision))
            .replace('__TRACKER_ASSETS__', JSON.stringify(assets)),
        });
      },
    },
  ],
  build: {
    outDir: '../public/dist',
    emptyOutDir: true,
    // The server reads the manifest to serve only the share page's files without sign-in.
    manifest: true,
    rollupOptions: {
      input: {
        index: fileURLToPath(new URL('./index.html', import.meta.url)),
        share: fileURLToPath(new URL('./share.html', import.meta.url)),
      },
    },
  },
});
