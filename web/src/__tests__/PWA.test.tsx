import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  STATIC_PRECACHE_URLS,
  SW_CACHE_PREFIX,
  buildServiceWorkerScript,
  computeBuildHash,
} from '../pwa/swTemplate';
import { collectPrecacheUrlsFromBundle, coursefinPwaPlugin } from '../pwa/vitePwaPlugin';
import {
  SW_SCOPE,
  SW_URL,
  registerServiceWorker,
} from '../pwa/registerSW';

type ListenerFn = (event: unknown) => void;

interface MockCacheEntry {
  url: string;
  response: Response;
}

function createSwHarness(script: string, initialCaches: Record<string, Record<string, Response>> = {}) {
  const listeners = new Map<string, ListenerFn[]>();
  const cacheStore = new Map<string, Map<string, Response>>();

  for (const [cacheName, entries] of Object.entries(initialCaches)) {
    const map = new Map<string, Response>();
    for (const [url, res] of Object.entries(entries)) {
      map.set(url, res);
    }
    cacheStore.set(cacheName, map);
  }

  const normalizeKey = (req: RequestInfo | URL): string => {
    if (typeof req === 'string') {
      return new URL(req, 'https://coursefin.local/web/').href;
    }
    if (req instanceof URL) {
      return req.href;
    }
    return new URL(req.url, 'https://coursefin.local/web/').href;
  };

  const mockCaches = {
    open: vi.fn(async (name: string) => {
      let map = cacheStore.get(name);
      if (!map) {
        map = new Map<string, Response>();
        cacheStore.set(name, map);
      }
      return {
        addAll: vi.fn(async (urls: string[]) => {
          for (const u of urls) {
            const fullUrl = new URL(u, 'https://coursefin.local/web/').href;
            map!.set(fullUrl, new Response(`precached:${u}`, { status: 200 }));
          }
        }),
        match: vi.fn(async (req: RequestInfo | URL) => {
          return map!.get(normalizeKey(req));
        }),
        put: vi.fn(async (req: RequestInfo | URL, res: Response) => {
          map!.set(normalizeKey(req), res);
        }),
      };
    }),
    keys: vi.fn(async () => Array.from(cacheStore.keys())),
    delete: vi.fn(async (name: string) => cacheStore.delete(name)),
    match: vi.fn(async (req: RequestInfo | URL) => {
      const key = normalizeKey(req);
      for (const map of cacheStore.values()) {
        const hit = map.get(key);
        if (hit) {
          return hit;
        }
      }
      return undefined;
    }),
  };

  const skipWaiting = vi.fn(async () => undefined);
  const claim = vi.fn(async () => undefined);
  const mockFetch = vi.fn<typeof fetch>();

  const mockSelf = {
    location: new URL('https://coursefin.local/web/sw.js'),
    skipWaiting,
    clients: { claim },
    addEventListener: vi.fn((type: string, fn: ListenerFn) => {
      const list = listeners.get(type) ?? [];
      list.push(fn);
      listeners.set(type, list);
    }),
  };

  const runner = new Function(
    'self',
    'caches',
    'fetch',
    'Response',
    'URL',
    'Headers',
    script,
  );
  runner(mockSelf, mockCaches, mockFetch, Response, URL, Headers);

  async function dispatchExtendable(type: 'install' | 'activate') {
    const waitUntilPromises: Promise<unknown>[] = [];
    const event = {
      waitUntil: (p: Promise<unknown>) => {
        waitUntilPromises.push(Promise.resolve(p));
      },
    };
    for (const fn of listeners.get(type) ?? []) {
      fn(event);
    }
    await Promise.all(waitUntilPromises);
  }

  async function dispatchFetch(init: {
    url: string;
    method?: string;
    mode?: string;
    headers?: Record<string, string>;
  }): Promise<{ handled: boolean; response?: Response }> {
    const waitUntilPromises: Promise<unknown>[] = [];
    let responsePromise: Promise<Response> | null = null;
    const headerMap = new Map<string, string>();
    for (const [k, v] of Object.entries(init.headers ?? {})) {
      headerMap.set(k.toLowerCase(), v);
    }
    const headers = {
      has: (name: string) => headerMap.has(name.toLowerCase()),
      get: (name: string) => headerMap.get(name.toLowerCase()) ?? null,
    };
    const request = {
      url: new URL(init.url, 'https://coursefin.local').href,
      method: init.method ?? 'GET',
      mode: init.mode ?? 'cors',
      headers,
    };
    const event = {
      request,
      respondWith: (p: Promise<Response> | Response) => {
        responsePromise = Promise.resolve(p);
      },
      waitUntil: (p: Promise<unknown>) => {
        waitUntilPromises.push(Promise.resolve(p));
      },
    };

    for (const fn of listeners.get('fetch') ?? []) {
      fn(event);
    }

    if (!responsePromise) {
      return { handled: false };
    }
    const response = await responsePromise;
    await Promise.all(waitUntilPromises);
    return { handled: true, response };
  }

  return {
    cacheStore,
    mockCaches,
    mockFetch,
    skipWaiting,
    claim,
    dispatchExtendable,
    dispatchFetch,
    getCacheEntries(cacheName: string): MockCacheEntry[] {
      const map = cacheStore.get(cacheName);
      if (!map) return [];
      return Array.from(map.entries()).map(([url, response]) => ({ url, response }));
    },
  };
}

describe('PWA build hash and Vite plugin', () => {
  it('computes deterministic 16-hex hashes sensitive to input changes', () => {
    const h1 = computeBuildHash(['1', 'assets/index-aaa.js', 'assets/index-bbb.css']);
    const h2 = computeBuildHash(['1', 'assets/index-aaa.js', 'assets/index-bbb.css']);
    const h3 = computeBuildHash(['1', 'assets/index-ccc.js', 'assets/index-bbb.css']);

    expect(h1).toMatch(/^[0-9a-f]{16}$/);
    expect(h1).toBe(h2);
    expect(h1).not.toBe(h3);
  });

  it('collects precache URLs and emits /web/sw.js via Vite plugin without index.html or sourcemaps', () => {
    const urls = collectPrecacheUrlsFromBundle([
      'index.html',
      'assets/index-aaa.js',
      'assets/index-aaa.js.map',
      'assets/index-bbb.css',
      'favicon.svg',
    ]);

    expect(urls).toContain('/web/offline.html');
    expect(urls).toContain('/web/icons/icon-192.png');
    expect(urls).toContain('/web/assets/index-aaa.js');
    expect(urls).toContain('/web/assets/index-bbb.css');
    expect(urls).not.toContain('/web/index.html');
    expect(urls).not.toContain('/web/assets/index-aaa.js.map');

    const plugin = coursefinPwaPlugin();
    expect(plugin.name).toBe('coursefin-pwa');
    expect(plugin.apply).toBe('build');

    const emitted: Array<{ type: string; fileName: string; source: string }> = [];
    const generateBundle = plugin.generateBundle as (
      this: { emitFile: (file: { type: string; fileName: string; source: string }) => void },
      options: unknown,
      bundle: Record<string, { fileName: string; type: string; code?: string; source?: string }>,
    ) => void;

    generateBundle.call(
      {
        emitFile: (file) => emitted.push(file),
      },
      {},
      {
        'index.html': { fileName: 'index.html', type: 'asset', source: '<html></html>' },
        'assets/index-aaa.js': { fileName: 'assets/index-aaa.js', type: 'chunk', code: 'console.log(1);' },
        'assets/index-aaa.js.map': { fileName: 'assets/index-aaa.js.map', type: 'asset', source: '{}' },
        'assets/index-bbb.css': { fileName: 'assets/index-bbb.css', type: 'asset', source: 'body{}' },
      },
    );

    expect(emitted).toHaveLength(1);
    expect(emitted[0].fileName).toBe('sw.js');
    expect(emitted[0].source).toContain(SW_CACHE_PREFIX);
    expect(emitted[0].source).toContain('/web/offline.html');
    expect(emitted[0].source).toContain('/web/assets/index-aaa.js');
    expect(emitted[0].source).toContain('/web/assets/index-bbb.css');
    expect(emitted[0].source).not.toContain('/web/index.html');
    expect(emitted[0].source).not.toContain('.js.map');
  });
});

describe('Service Worker runtime behavior', () => {
  const cacheName = `${SW_CACHE_PREFIX}deadbeefcafebabe`;
  const script = buildServiceWorkerScript({
    cacheName,
    precacheUrls: [...STATIC_PRECACHE_URLS, '/web/assets/index-aaa.js'],
  });

  it('precaches assets on install and cleans stale CourseFin caches on activate', async () => {
    const harness = createSwHarness(script, {
      [`${SW_CACHE_PREFIX}old0000000000000`]: {
        'https://coursefin.local/web/assets/old.js': new Response('old'),
      },
      'unrelated-app-cache': {
        'https://coursefin.local/other': new Response('keep'),
      },
    });

    await harness.dispatchExtendable('install');
    expect(harness.skipWaiting).toHaveBeenCalledTimes(1);
    const precachedUrls = harness.getCacheEntries(cacheName).map((e) => e.url);
    expect(precachedUrls).toContain('https://coursefin.local/web/offline.html');
    expect(precachedUrls).toContain('https://coursefin.local/web/assets/index-aaa.js');

    await harness.dispatchExtendable('activate');
    expect(harness.claim).toHaveBeenCalledTimes(1);
    expect(harness.cacheStore.has(`${SW_CACHE_PREFIX}old0000000000000`)).toBe(false);
    expect(harness.cacheStore.has(cacheName)).toBe(true);
    expect(harness.cacheStore.has('unrelated-app-cache')).toBe(true);
  });

  it('strictly bypasses API, health, media, Jellyfin, non-GET, Range, cross-origin, sw.js, and manifest requests', async () => {
    const harness = createSwHarness(script);
    harness.mockFetch.mockImplementation(async (input) => {
      throw new Error(`Unexpected fetch called for: ${String((input as Request).url ?? input)}`);
    });
    const bypassCases: Array<{
      url: string;
      method?: string;
      mode?: string;
      headers?: Record<string, string>;
    }> = [
      { url: '/web/foo', method: 'POST' },
      { url: '/web/assets/index-aaa.js', headers: { Range: 'bytes=0-10' } },
      { url: '/web/assets/index-aaa.js', headers: { range: 'bytes=10-20' } },
      { url: 'https://cdn.example.com/web/assets/index-aaa.js' },
      { url: '/api/v1/courses' },
      { url: '/health' },
      { url: '/Videos/lesson-1/stream' },
      { url: '/Items/course-1/Images/Primary' },
      { url: '/System/Info/Public' },
      { url: '/emby/System/Info/Public' },
      { url: '/web/sw.js' },
      { url: '/web/manifest.webmanifest' },
    ];

    for (const c of bypassCases) {
      const result = await harness.dispatchFetch(c);
      expect(result.handled, `expected bypass for ${JSON.stringify(c)}`).toBe(false);
    }
    expect(harness.mockFetch).not.toHaveBeenCalled();
  });

  it('handles navigations as NetworkFirst without caching index.html and falls back to offline.html or 503 HTML', async () => {
    const harness = createSwHarness(script);
    await harness.dispatchExtendable('install');

    // Online navigation returns fresh HTML and does not write /web/courses/c1 to cache
    harness.mockFetch.mockResolvedValueOnce(
      new Response('<html>live-v2</html>', { status: 200, headers: { 'Content-Type': 'text/html' } }),
    );
    const onlineNav = await harness.dispatchFetch({
      url: '/web/courses/c1',
      mode: 'navigate',
    });
    expect(onlineNav.handled).toBe(true);
    expect(await onlineNav.response?.text()).toBe('<html>live-v2</html>');
    expect(
      harness.getCacheEntries(cacheName).some((e) => e.url.endsWith('/web/courses/c1')),
    ).toBe(false);

    // Offline navigation falls back to precached /web/offline.html
    harness.mockFetch.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    const offlineNav = await harness.dispatchFetch({
      url: '/web/',
      mode: 'navigate',
    });
    expect(offlineNav.handled).toBe(true);
    expect(await offlineNav.response?.text()).toBe('precached:/web/offline.html');

    // Cache-evicted offline navigation still returns clean 503 HTML Response without rejecting
    harness.cacheStore.clear();
    harness.mockFetch.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    const evictedNav = await harness.dispatchFetch({
      url: '/web/',
      mode: 'navigate',
    });
    expect(evictedNav.handled).toBe(true);
    expect(evictedNav.response?.status).toBe(503);
    expect(evictedNav.response?.headers.get('Content-Type')).toContain('text/html');
    expect(await evictedNav.response?.text()).toContain('无法连接到 CourseFin 服务器');
  });

  it('serves static /web/ assets CacheFirst and avoids caching failed network responses', async () => {
    const harness = createSwHarness(script);
    await harness.dispatchExtendable('install');

    // Cache hit avoids network
    const hit = await harness.dispatchFetch({ url: '/web/icons/icon-192.png' });
    expect(hit.handled).toBe(true);
    expect(await hit.response?.text()).toBe('precached:/web/icons/icon-192.png');
    expect(harness.mockFetch).not.toHaveBeenCalled();

    // Cache miss with 200 basic response gets cached
    const okRes = new Response('body{color:red}', {
      status: 200,
      headers: { 'Content-Type': 'text/css' },
    });
    Object.defineProperty(okRes, 'type', { value: 'basic' });
    harness.mockFetch.mockResolvedValueOnce(okRes);

    const missOk = await harness.dispatchFetch({ url: '/web/assets/chunk-123.css' });
    expect(missOk.handled).toBe(true);
    expect(await missOk.response?.text()).toBe('body{color:red}');
    expect(
      harness.getCacheEntries(cacheName).some((e) => e.url.endsWith('/web/assets/chunk-123.css')),
    ).toBe(true);

    // Subsequent request hits cache
    const secondHit = await harness.dispatchFetch({ url: '/web/assets/chunk-123.css' });
    expect(await secondHit.response?.text()).toBe('body{color:red}');
    expect(harness.mockFetch).toHaveBeenCalledTimes(1);

    // Cache miss with 404 is returned as-is and NOT cached
    const errRes = new Response('missing', { status: 404 });
    Object.defineProperty(errRes, 'type', { value: 'basic' });
    harness.mockFetch.mockResolvedValueOnce(errRes);

    const missErr = await harness.dispatchFetch({ url: '/web/assets/missing.js' });
    expect(missErr.response?.status).toBe(404);
    expect(
      harness.getCacheEntries(cacheName).some((e) => e.url.endsWith('/web/assets/missing.js')),
    ).toBe(false);
  });
});

describe('registerServiceWorker', () => {
  const originalIsSecureContext = window.isSecureContext;
  const originalServiceWorker = navigator.serviceWorker;
  const originalReadyStateDescriptor = Object.getOwnPropertyDescriptor(document, 'readyState');
  const originalVisibilityDescriptor = Object.getOwnPropertyDescriptor(document, 'visibilityState');

  beforeEach(() => {
    Object.defineProperty(window, 'isSecureContext', {
      configurable: true,
      writable: true,
      value: true,
    });
  });

  afterEach(() => {
    Object.defineProperty(window, 'isSecureContext', {
      configurable: true,
      writable: true,
      value: originalIsSecureContext,
    });
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      writable: true,
      value: originalServiceWorker,
    });
    if (originalReadyStateDescriptor) {
      Object.defineProperty(document, 'readyState', originalReadyStateDescriptor);
    }
    if (originalVisibilityDescriptor) {
      Object.defineProperty(document, 'visibilityState', originalVisibilityDescriptor);
    }
    vi.restoreAllMocks();
  });

  it('no-ops when not in production, when insecure HTTP, or when serviceWorker is unsupported', () => {
    const registerSpy = vi.fn().mockResolvedValue({ update: vi.fn() });
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      writable: true,
      value: { register: registerSpy },
    });

    const cleanupDev = registerServiceWorker({ isProd: false });
    cleanupDev();
    expect(registerSpy).not.toHaveBeenCalled();

    Object.defineProperty(window, 'isSecureContext', {
      configurable: true,
      writable: true,
      value: false,
    });
    const cleanupHttp = registerServiceWorker({ isProd: true });
    cleanupHttp();
    expect(registerSpy).not.toHaveBeenCalled();

    Object.defineProperty(window, 'isSecureContext', {
      configurable: true,
      writable: true,
      value: true,
    });
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      writable: true,
      value: undefined,
    });
    expect(() => registerServiceWorker({ isProd: true })()).not.toThrow();
  });

  it('registers /web/sw.js on load or immediately when complete, swallows failures, and throttles update checks', async () => {
    const updateSpy = vi.fn().mockResolvedValue(undefined);
    const registerSpy = vi.fn().mockResolvedValue({ update: updateSpy });
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      writable: true,
      value: { register: registerSpy },
    });
    Object.defineProperty(document, 'readyState', {
      configurable: true,
      get: () => 'loading',
    });

    let currentTime = 1_000_000;
    const cleanup = registerServiceWorker({
      isProd: true,
      throttleMs: 60_000,
      now: () => currentTime,
    });

    expect(registerSpy).not.toHaveBeenCalled();
    window.dispatchEvent(new Event('load'));
    await Promise.resolve();
    await Promise.resolve();

    expect(registerSpy).toHaveBeenCalledWith(SW_URL, { scope: SW_SCOPE });

    // Hidden state does not trigger update
    Object.defineProperty(document, 'visibilityState', {
      configurable: true,
      get: () => 'hidden',
    });
    document.dispatchEvent(new Event('visibilitychange'));
    expect(updateSpy).not.toHaveBeenCalled();

    // Visible triggers update
    Object.defineProperty(document, 'visibilityState', {
      configurable: true,
      get: () => 'visible',
    });
    document.dispatchEvent(new Event('visibilitychange'));
    expect(updateSpy).toHaveBeenCalledTimes(1);

    // Within throttle window does not trigger again
    currentTime += 30_000;
    document.dispatchEvent(new Event('visibilitychange'));
    expect(updateSpy).toHaveBeenCalledTimes(1);

    // Past throttle window triggers again
    currentTime += 31_000;
    document.dispatchEvent(new Event('visibilitychange'));
    expect(updateSpy).toHaveBeenCalledTimes(2);

    // Cleanup removes listeners
    cleanup();
    currentTime += 120_000;
    document.dispatchEvent(new Event('visibilitychange'));
    expect(updateSpy).toHaveBeenCalledTimes(2);

    // Swallows rejected register() promises when document is already complete
    Object.defineProperty(document, 'readyState', {
      configurable: true,
      get: () => 'complete',
    });
    registerSpy.mockRejectedValueOnce(new Error('insecure cert'));
    const cleanupErr = registerServiceWorker({ isProd: true });
    await Promise.resolve();
    await Promise.resolve();
    cleanupErr();
    expect(registerSpy).toHaveBeenCalledTimes(2);
  });
});
