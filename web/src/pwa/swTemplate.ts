export const SW_CACHE_PREFIX = 'coursefin-pwa-';
export const SW_REVISION = '1';

export const STATIC_PRECACHE_URLS: readonly string[] = [
  '/web/offline.html',
  '/web/favicon.svg',
  '/web/icons/icon-192.png',
  '/web/icons/icon-512.png',
  '/web/icons/icon-maskable-512.png',
  '/web/icons/apple-touch-icon.png',
];

/**
 * Computes a deterministic 16-hex-character build hash in pure JS without Node crypto APIs.
 */
export function computeBuildHash(inputs: readonly string[]): string {
  const payload = inputs.join('\n');
  let h1 = 0x811c9dc5;
  let h2 = 0x9e3779b9;
  for (let i = 0; i < payload.length; i += 1) {
    const code = payload.charCodeAt(i);
    h1 ^= code;
    h1 = Math.imul(h1, 0x01000193);
    h2 ^= code ^ (i & 0xff);
    h2 = Math.imul(h2, 0x85ebca6b);
  }
  return (h1 >>> 0).toString(16).padStart(8, '0') + (h2 >>> 0).toString(16).padStart(8, '0');
}

export interface ServiceWorkerScriptOptions {
  cacheName: string;
  precacheUrls: readonly string[];
}

/**
 * Generates the standalone /web/sw.js script with build-versioned precaching,
 * strict bypass rules for API/media/auth/self-update requests, and offline fallback.
 */
export function buildServiceWorkerScript(options: ServiceWorkerScriptOptions): string {
  const cacheNameLit = JSON.stringify(options.cacheName);
  const cachePrefixLit = JSON.stringify(SW_CACHE_PREFIX);
  const precacheUrlsLit = JSON.stringify(Array.from(options.precacheUrls), null, 2);

  return `/* CourseFin PWA Service Worker - generated at build time */
'use strict';

var CACHE_PREFIX = ${cachePrefixLit};
var CACHE_NAME = ${cacheNameLit};
var OFFLINE_URL = '/web/offline.html';
var PRECACHE_URLS = ${precacheUrlsLit};
var OFFLINE_FALLBACK_HTML =
  '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>离线 - CourseFin</title><body><h1>无法连接到 CourseFin 服务器</h1></body></html>';

self.addEventListener('install', function (event) {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then(function (cache) {
        return cache.addAll(PRECACHE_URLS);
      })
      .then(function () {
        return self.skipWaiting();
      })
  );
});

self.addEventListener('activate', function (event) {
  event.waitUntil(
    caches
      .keys()
      .then(function (keys) {
        return Promise.all(
          keys
            .filter(function (key) {
              return key.indexOf(CACHE_PREFIX) === 0 && key !== CACHE_NAME;
            })
            .map(function (key) {
              return caches.delete(key);
            })
        );
      })
      .then(function () {
        return self.clients.claim();
      })
  );
});

self.addEventListener('fetch', function (event) {
  var request = event.request;
  if (!request || request.method !== 'GET') {
    return;
  }
  if (request.headers && typeof request.headers.has === 'function' && request.headers.has('range')) {
    return;
  }

  var url;
  try {
    url = new URL(request.url);
  } catch (_err) {
    return;
  }

  if (url.origin !== self.location.origin) {
    return;
  }
  if (url.pathname.indexOf('/web/') !== 0) {
    return;
  }
  if (url.pathname === '/web/sw.js' || url.pathname === '/web/manifest.webmanifest') {
    return;
  }

  if (request.mode === 'navigate') {
    event.respondWith(
      fetch(request).catch(function () {
        return caches.match(OFFLINE_URL).then(function (cached) {
          if (cached) {
            return cached;
          }
          return new Response(OFFLINE_FALLBACK_HTML, {
            status: 503,
            headers: { 'Content-Type': 'text/html; charset=utf-8' },
          });
        });
      })
    );
    return;
  }

  event.respondWith(
    caches.match(request).then(function (cached) {
      if (cached) {
        return cached;
      }
      return fetch(request).then(function (response) {
        if (response && response.ok && (response.type === 'basic' || response.type === 'default')) {
          var clone = response.clone();
          return caches
            .open(CACHE_NAME)
            .then(function (cache) {
              return cache.put(request, clone);
            })
            .catch(function () {
              // Ignore cache write errors (e.g. quota exceeded) and still serve the response.
            })
            .then(function () {
              return response;
            });
        }
        return response;
      });
    })
  );
});
`;
}
