import { useCallback, useRef, useState } from 'react';

// Import and course editing both own one cancellable, read-only preview at a time.
export function useOrganizePreview<T>() {
  const request = useRef<AbortController | null>(null);
  const [loading, setLoading] = useState(false);
  const [proposal, setProposal] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);

  const cancel = useCallback(() => {
    request.current?.abort();
    request.current = null;
    setLoading(false);
    setProposal(null);
    setError(null);
  }, []);

  const generate = useCallback(async (fetchProposal: (signal: AbortSignal) => Promise<T>) => {
    cancel();
    const controller = new AbortController();
    request.current = controller;
    setLoading(true);
    try {
      const data = await fetchProposal(controller.signal);
      if (!controller.signal.aborted) setProposal(data);
    } catch (err) {
      if (!controller.signal.aborted) {
        setError(err instanceof Error ? err.message : '生成 AI 整理建议失败');
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setLoading(false);
      }
    }
  }, [cancel]);

  return { loading, proposal, error, setError, generate, cancel };
}
