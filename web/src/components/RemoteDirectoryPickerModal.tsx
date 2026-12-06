import { useEffect, useState } from 'react';
import { Check, ChevronRight, Folder, Loader2, X } from 'lucide-react';
import { api } from '../api/client';
import type { FsDirEntry } from '../types/coursefin';

interface Props {
  isOpen: boolean;
  driver: string;
  config: Record<string, unknown>;
  initialPath?: string;
  onClose: () => void;
  onSelect: (path: string) => void;
}

export default function RemoteDirectoryPickerModal({ isOpen, driver, config, initialPath = '/', onClose, onSelect }: Props) {
  const [path, setPath] = useState(initialPath || '/');
  const [parentPath, setParentPath] = useState('/');
  const [entries, setEntries] = useState<FsDirEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    setPath(initialPath || '/');
  }, [isOpen, initialPath]);

  useEffect(() => {
    if (!isOpen) return;
    let active = true;
    setLoading(true);
    setError(null);
    api.browseRemoteDirs(driver, path, config).then((data) => {
      if (!active) return;
      setPath(data.current_path || '/');
      setParentPath(data.parent_path || '/');
      setEntries(data.entries || []);
    }).catch((err) => {
      if (active) setError(err instanceof Error ? err.message : '读取远程目录失败');
    }).finally(() => {
      if (active) setLoading(false);
    });
    return () => { active = false; };
  }, [isOpen, path, driver, config]);

  if (!isOpen) return null;
  return (
    <div className="fixed inset-0 z-[80] flex items-center justify-center bg-black/50 p-4" role="dialog" aria-modal="true" aria-label="选择远程目录">
      <div className="flex max-h-[80vh] w-full max-w-xl flex-col rounded-2xl border border-default bg-card shadow-2xl">
        <div className="flex items-center justify-between border-b border-subtle px-5 py-4">
          <div><h2 className="text-base font-semibold text-ink-primary">选择远程目录</h2><p className="mt-1 text-xs text-ink-muted">{path}</p></div>
          <button type="button" onClick={onClose} className="rounded-lg p-2 text-ink-muted hover:bg-subtle" aria-label="关闭"><X className="h-4 w-4" /></button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto p-3">
          {path !== '/' && <button type="button" onClick={() => setPath(parentPath)} className="mb-2 flex w-full items-center gap-3 rounded-xl px-3 py-2 text-left text-sm text-ink-secondary hover:bg-subtle"><ChevronRight className="h-4 w-4 rotate-180" />上一级</button>}
          {loading ? <div className="flex items-center justify-center py-12 text-sm text-ink-muted"><Loader2 className="mr-2 h-4 w-4 animate-spin" />读取中...</div> : error ? <div className="px-3 py-8 text-center text-sm text-status-danger-ink">{error}</div> : entries.length === 0 ? <div className="px-3 py-8 text-center text-sm text-ink-muted">当前目录没有子目录</div> : entries.map((entry) => <button key={entry.path} type="button" onClick={() => setPath(entry.path)} className="flex w-full items-center gap-3 rounded-xl px-3 py-2 text-left text-sm text-ink-primary hover:bg-subtle"><Folder className="h-4 w-4 text-accent-ink" />{entry.name}<ChevronRight className="ml-auto h-4 w-4 text-ink-muted" /></button>)}
        </div>
        <div className="flex justify-end gap-2 border-t border-subtle px-5 py-4"><button type="button" onClick={onClose} className="rounded-xl border border-default px-4 py-2 text-xs text-ink-secondary">取消</button><button type="button" onClick={() => { onSelect(path); onClose(); }} disabled={loading || !!error} className="inline-flex items-center gap-1.5 rounded-xl bg-accent px-4 py-2 text-xs font-semibold text-ink-inverse disabled:opacity-50"><Check className="h-4 w-4" />选择此目录</button></div>
      </div>
    </div>
  );
}
