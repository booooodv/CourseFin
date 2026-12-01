import type { Plugin } from 'vite';
import {
  STATIC_PRECACHE_URLS,
  SW_CACHE_PREFIX,
  SW_REVISION,
  buildServiceWorkerScript,
  computeBuildHash,
} from './swTemplate';

/**
 * Combines static PWA assets with hashed JS/CSS bundle outputs under /web/.
 * Intentionally excludes index.html (so self-update reloads stay fresh) and sourcemaps.
 */
export function collectPrecacheUrlsFromBundle(bundleFileNames: readonly string[]): string[] {
  const urls = new Set<string>(STATIC_PRECACHE_URLS);
  for (const rawName of bundleFileNames) {
    const fileName = rawName.replace(/^\/+/, '');
    if (
      fileName.startsWith('assets/') &&
      (fileName.endsWith('.js') || fileName.endsWith('.css'))
    ) {
      urls.add(`/web/${fileName}`);
    }
  }
  return Array.from(urls).sort();
}

function fingerprintOutput(fileName: string, entry: unknown): string {
  if (!entry || typeof entry !== 'object') {
    return fileName;
  }
  const item = entry as { type?: string; code?: string; source?: string | Uint8Array };
  if (item.type === 'chunk' && typeof item.code === 'string') {
    return `${fileName}:${item.code.length}:${computeBuildHash([item.code])}`;
  }
  if (typeof item.source === 'string') {
    return `${fileName}:${item.source.length}:${computeBuildHash([item.source])}`;
  }
  if (item.source instanceof Uint8Array) {
    return `${fileName}:bin:${item.source.byteLength}`;
  }
  return fileName;
}

/**
 * Vite build-only plugin that emits /web/sw.js with a deterministic bundle hash.
 */
export function coursefinPwaPlugin(): Plugin {
  return {
    name: 'coursefin-pwa',
    apply: 'build',
    generateBundle(_options, bundle) {
      const bundleKeys = Object.keys(bundle).sort();
      const precacheUrls = collectPrecacheUrlsFromBundle(bundleKeys);
      const fingerprints = bundleKeys.map((key) => fingerprintOutput(key, bundle[key]));
      const buildHash = computeBuildHash([SW_REVISION, ...fingerprints]);
      const source = buildServiceWorkerScript({
        cacheName: `${SW_CACHE_PREFIX}${buildHash}`,
        precacheUrls,
      });
      this.emitFile({
        type: 'asset',
        fileName: 'sw.js',
        source,
      });
    },
  };
}
