import { useRef, useState } from 'react';
import { ChevronDown, ChevronUp, Copy, ExternalLink, Search } from 'lucide-react';
import { Button } from '@/components/ui/button';
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { sameNameSources } from '@/lib/same-name';
import type { SameNameSource } from '@/lib/same-name';
import { useSameNameDialog } from '@/store/same-name-dialog';

const primarySource: SameNameSource = 'nationwide';
const provinceSources: SameNameSource[] = ['hubei', 'jiangsu', 'shandong'];

function SourceCard({ sourceKey, active, onSelect }: {
  sourceKey: SameNameSource;
  active: boolean;
  onSelect: () => void;
}) {
  const item = sameNameSources[sourceKey];
  return (
    <div
      className={`flex flex-wrap items-center justify-between gap-2 rounded-md border px-3 py-2 transition-colors ${
        active ? 'border-primary/60 bg-primary/5' : 'border-border/60'
      }`}
    >
      <button type="button" onClick={onSelect} aria-pressed={active} className="min-w-0 flex-1 text-left">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs">
          <span className="font-medium text-foreground">{item.scope}</span>
          <span className="text-muted-foreground">{item.agency}</span>
        </div>
        <p className="mt-0.5 text-xs text-muted-foreground">{item.instructions}</p>
        <p className="mt-0.5 text-[11px] text-muted-foreground/80">{item.steps}</p>
      </button>
      <Button asChild variant={active ? 'default' : 'outline'} size="sm">
        <a href={item.url} target="_blank" rel="noopener noreferrer">
          {item.cta}
          <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
        </a>
      </Button>
    </div>
  );
}

function SameNameLookupForm({ fullName }: { fullName?: string }) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(fullName ?? '');
  const [source, setSource] = useState<SameNameSource>(primarySource);
  const [provincesOpen, setProvincesOpen] = useState(false);
  const [copyStatus, setCopyStatus] = useState('');
  const value = name.trim();

  const copyName = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopyStatus('已复制全名');
    } catch {
      inputRef.current?.focus();
      inputRef.current?.select();
      setCopyStatus('已选中姓名，可手动复制。');
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-2">
        <label className="flex min-w-[10rem] flex-1 flex-col gap-1.5 text-sm">
          全名
          <Input
            ref={inputRef}
            value={name}
            onChange={(event) => {
              setName(event.target.value);
              setCopyStatus('');
            }}
            placeholder="输入姓氏和名字"
            maxLength={60}
            autoComplete="off"
          />
        </label>
        <Button type="button" variant="outline" disabled={!value} onClick={() => void copyName()}>
          <Copy className="h-4 w-4" aria-hidden="true" />
          复制全名
        </Button>
      </div>
      {copyStatus && <p role="status" className="text-xs text-muted-foreground">{copyStatus}</p>}

      <div className="space-y-2">
        <p className="text-xs font-medium text-foreground">官方入口（默认全国，打开后按页面提示查询）</p>
        <SourceCard sourceKey={primarySource} active={source === primarySource} onSelect={() => setSource(primarySource)} />
        <button
          type="button"
          onClick={() => setProvincesOpen((open) => !open)}
          aria-expanded={provincesOpen}
          className="flex w-full items-center justify-between rounded-md px-1 py-1 text-xs text-muted-foreground hover:text-foreground"
        >
          <span>{provincesOpen ? '收起其他省份入口' : '展开其他省份入口（湖北 / 江苏 / 山东）'}</span>
          {provincesOpen ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
        </button>
        {provincesOpen && (
          <div className="space-y-1.5">
            {provinceSources.map((key) => (
              <SourceCard
                key={key}
                sourceKey={key}
                active={source === key}
                onSelect={() => setSource(key)}
              />
            ))}
          </div>
        )}
      </div>

      <a
        href="https://www.ris.gov.tw/documents/html/5/2/popudata-quart-pub.html"
        target="_blank"
        rel="noopener noreferrer"
        className="inline-flex items-center gap-1.5 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
      >
        中国台湾地区姓名统计（官方目录）
        <ExternalLink className="h-3 w-3" aria-hidden="true" />
      </a>
    </div>
  );
}

export function SameNameGlobalDialog() {
  const fullName = useSameNameDialog((s) => s.fullName);
  const close = useSameNameDialog((s) => s.close);
  return (
    <Dialog open={fullName !== null} onOpenChange={(open) => { if (!open) close(); }}>
      <DialogContent className="max-h-[90vh] w-[calc(100%-2rem)] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>查询同名人数</DialogTitle>
          <DialogDescription>复制全名，按官方入口的实际页面提示查询。</DialogDescription>
        </DialogHeader>
        {fullName !== null && <SameNameLookupForm key={fullName} fullName={fullName} />}
      </DialogContent>
    </Dialog>
  );
}

export function SameNameLookupButton({ fullName, compact }: {
  fullName?: string;
  compact?: boolean;
}) {
  const open = useSameNameDialog((s) => s.open);

  return (
    <span className="inline-flex" onClick={(event) => event.stopPropagation()}>
      <Button
        type="button"
        variant={compact ? 'ghost' : 'outline'}
        size="sm"
        aria-label={fullName ? ['查同名', fullName].filter(Boolean).join(' ') : undefined}
        onClick={() => open(fullName)}
        className={compact ? 'h-7 gap-1 px-1.5 text-xs text-muted-foreground' : undefined}
      >
        <Search className={compact ? 'h-3.5 w-3.5' : 'h-4 w-4'} aria-hidden="true" />
        查同名
      </Button>
    </span>
  );
}
