export const SW_URL = '/web/sw.js';
export const SW_SCOPE = '/web/';
export const SW_UPDATE_THROTTLE_MS = 5 * 60 * 1000;

export interface RegisterSWOptions {
  isProd?: boolean;
  throttleMs?: number;
  now?: () => number;
}

/**
 * Registers the CourseFin Service Worker in production secure contexts and checks
 * for updates on visibility regain with throttling. Silently no-ops on plain LAN HTTP.
 */
export function registerServiceWorker(options?: RegisterSWOptions): () => void {
  const isProd = options?.isProd ?? Boolean(import.meta.env?.PROD);
  if (
    !isProd ||
    typeof window === 'undefined' ||
    typeof navigator === 'undefined' ||
    typeof document === 'undefined'
  ) {
    return () => {};
  }

  if (window.isSecureContext === false) {
    return () => {};
  }

  const sw = navigator.serviceWorker;
  if (!sw || typeof sw.register !== 'function') {
    return () => {};
  }

  const throttleMs = options?.throttleMs ?? SW_UPDATE_THROTTLE_MS;
  const now = options?.now ?? Date.now;
  let disposed = false;
  let registration: ServiceWorkerRegistration | null = null;
  let lastUpdateCheckAt = -Infinity;

  const performRegistration = () => {
    if (disposed) {
      return;
    }
    try {
      Promise.resolve(sw.register(SW_URL, { scope: SW_SCOPE }))
        .then((reg) => {
          if (!disposed) {
            registration = reg;
          }
        })
        .catch(() => {
          // Silently degrade when registration fails (e.g. self-signed cert or restricted browser).
        });
    } catch {
      // Silently ignore synchronous registration errors.
    }
  };

  const handleVisibilityChange = () => {
    if (disposed || document.visibilityState !== 'visible') {
      return;
    }
    if (!registration || typeof registration.update !== 'function') {
      return;
    }
    const current = now();
    if (current - lastUpdateCheckAt < throttleMs) {
      return;
    }
    lastUpdateCheckAt = current;
    try {
      Promise.resolve(registration.update()).catch(() => {});
    } catch {
      // Ignore transient update check failures.
    }
  };

  if (document.readyState === 'complete') {
    performRegistration();
  } else {
    window.addEventListener('load', performRegistration, { once: true });
  }
  document.addEventListener('visibilitychange', handleVisibilityChange);

  return () => {
    disposed = true;
    window.removeEventListener('load', performRegistration);
    document.removeEventListener('visibilitychange', handleVisibilityChange);
  };
}
