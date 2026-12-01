/* CourseFin PWA Service Worker - generated at build time */
'use strict';

var CACHE_PREFIX = "coursefin-pwa-";
var CACHE_NAME = "coursefin-pwa-fe1c9647a922f533";
var OFFLINE_URL = '/web/offline.html';
var PRECACHE_URLS = [
  "/web/assets/index-DydXILNE.css",
  "/web/assets/index-rS7MdsG9.js",
  "/web/favicon.svg",
  "/web/icons/apple-touch-icon.png",
  "/web/icons/icon-192.png",
  "/web/icons/icon-512.png",
  "/web/icons/icon-maskable-512.png",
  "/web/offline.html"
];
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
