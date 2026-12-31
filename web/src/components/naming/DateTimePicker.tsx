import { useEffect, useMemo, useRef, useState } from 'react';
import { Calendar, ChevronLeft, ChevronRight, Clock } from 'lucide-react';
import { Button } from '@/components/ui/button';

interface Draft {
  year: number;
  month: number;
  day: number;
  hour: number;
  minute: number;
}

const pad = (value: number) => String(value).padStart(2, '0');
const weekdays = ['一', '二', '三', '四', '五', '六', '日'];

export function formatBorn(draft: Draft): string {
  return `${draft.year}/${pad(draft.month)}/${pad(draft.day)} ${pad(draft.hour)}:${pad(draft.minute)}`;
}

export function parseBorn(raw: string): Draft | null {
  const match = raw.trim().match(/^(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:[T\s](\d{1,2}):(\d{1,2}))?$/);
  if (!match) return null;
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const hour = match[4] ? Number(match[4]) : 12;
  const minute = match[5] ? Number(match[5]) : 0;
  if (month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59) return null;
  return { year, month, day, hour, minute };
}

function nowDraft(): Draft {
  const now = new Date();
  return {
    year: now.getFullYear(),
    month: now.getMonth() + 1,
    day: now.getDate(),
    hour: now.getHours(),
    minute: now.getMinutes(),
  };
}

function daysInMonth(year: number, month: number): number {
  return new Date(year, month, 0).getDate();
}

function calendarCells(year: number, month: number): Array<number | null> {
  const firstWeekday = (new Date(year, month - 1, 1).getDay() + 6) % 7;
  const cells: Array<number | null> = Array(firstWeekday).fill(null);
  const count = daysInMonth(year, month);
  for (let day = 1; day <= count; day++) cells.push(day);
  while (cells.length % 7 !== 0) cells.push(null);
  return cells;
}

export function DateTimePicker({ value, onChange }: {
  value: string;
  onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState<Draft>(() => parseBorn(value) ?? nowDraft());
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const parsed = parseBorn(value);
  const display = parsed ? formatBorn(parsed) : '';
  const cells = useMemo(() => calendarCells(draft.year, draft.month), [draft.year, draft.month]);
  const years = useMemo(() => {
    const current = new Date().getFullYear();
    return Array.from({ length: 130 }, (_, index) => current + 1 - index);
  }, []);

  const openPicker = () => {
    setDraft(parseBorn(value) ?? nowDraft());
    setOpen(true);
  };

  const commit = (next: Draft) => {
    const normalized: Draft = {
      ...next,
      day: Math.min(next.day, daysInMonth(next.year, next.month)),
    };
    setDraft(normalized);
    onChange(formatBorn(normalized));
    setOpen(false);
  };

  const shiftMonth = (delta: number) => {
    const monthDate = new Date(draft.year, draft.month - 1 + delta, 1);
    const year = monthDate.getFullYear();
    const month = monthDate.getMonth() + 1;
    setDraft({
      ...draft,
      year,
      month,
      day: Math.min(draft.day, daysInMonth(year, month)),
    });
  };

  return (
    <div className="relative" ref={rootRef}>
      <button
        type="button"
        data-testid="born-picker-trigger"
        aria-label="选择出生日期与时刻"
        aria-expanded={open}
        onClick={() => (open ? setOpen(false) : openPicker())}
        className="inline-flex h-10 w-fit items-center gap-3 rounded-md border border-border bg-white/5 px-3 text-left text-sm text-foreground placeholder:text-muted-foreground backdrop-blur-sm transition-all duration-200 hover:border-primary/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span className={display ? 'font-mono' : 'text-muted-foreground'}>
          {display || '请选择出生日期与时刻'}
        </span>
        <Calendar className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
      </button>

      {open && (
        <div
          role="dialog"
          aria-label="出生日期与时间选择"
          data-testid="born-picker-panel"
          className="glass-card absolute left-0 top-[calc(100%+0.5rem)] z-50 w-[320px] max-w-[calc(100vw-2rem)] bg-popover/95 p-3"
        >
          <div className="mb-3 flex items-center justify-between gap-2">
            <select
              aria-label="年份"
              value={draft.year}
              onChange={(event) => {
                const year = Number(event.target.value);
                setDraft({ ...draft, year, day: Math.min(draft.day, daysInMonth(year, draft.month)) });
              }}
              className="h-8 rounded-md border border-border bg-background px-2 text-sm text-foreground"
            >
              {years.map((year) => <option key={year} value={year}>{year}年</option>)}
            </select>
            <span className="text-sm font-medium text-foreground">{draft.month}月</span>
            <div className="flex items-center gap-1">
              <Button type="button" variant="ghost" size="icon" className="h-8 w-8" aria-label="上个月" onClick={() => shiftMonth(-1)}>
                <ChevronLeft className="h-4 w-4" />
              </Button>
              <Button type="button" variant="ghost" size="icon" className="h-8 w-8" aria-label="下个月" onClick={() => shiftMonth(1)}>
                <ChevronRight className="h-4 w-4" />
              </Button>
            </div>
          </div>

          <div className="grid grid-cols-7 gap-1 text-center text-xs text-muted-foreground">
            {weekdays.map((day) => <div key={day} className="py-1">{day}</div>)}
          </div>
          <div className="mt-1 grid grid-cols-7 gap-1">
            {cells.map((day, index) => {
              if (day === null) return <div key={`blank-${index}`} className="h-8" />;
              const selected = parsed && parsed.year === draft.year && parsed.month === draft.month && parsed.day === day;
              return (
                <button
                  key={`${draft.year}-${draft.month}-${day}`}
                  type="button"
                  aria-label={`${draft.year}年${draft.month}月${day}日`}
                  onClick={() => setDraft({ ...draft, day })}
                  className={`h-8 rounded-md text-sm transition-colors ${
                    selected
                      ? 'bg-primary font-semibold text-primary-foreground'
                      : 'text-foreground hover:bg-white/10'
                  }`}
                >
                  {day}
                </button>
              );
            })}
          </div>

          <div className="mt-3 flex items-center gap-2 border-t border-white/10 pt-3">
            <Clock className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
            <select
              aria-label="时"
              value={draft.hour}
              onChange={(event) => setDraft({ ...draft, hour: Number(event.target.value) })}
              className="h-8 flex-1 rounded-md border border-border bg-background px-2 font-mono text-sm text-foreground"
            >
              {Array.from({ length: 24 }, (_, hour) => <option key={hour} value={hour}>{pad(hour)} 时</option>)}
            </select>
            <span className="text-muted-foreground">:</span>
            <select
              aria-label="分"
              value={draft.minute}
              onChange={(event) => setDraft({ ...draft, minute: Number(event.target.value) })}
              className="h-8 flex-1 rounded-md border border-border bg-background px-2 font-mono text-sm text-foreground"
            >
              {Array.from({ length: 60 }, (_, minute) => <option key={minute} value={minute}>{pad(minute)} 分</option>)}
            </select>
          </div>

          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-white/10 pt-3">
            <Button type="button" variant="outline" size="sm" data-testid="born-picker-now" onClick={() => commit(nowDraft())}>
              此刻
            </Button>
            <div className="flex items-center gap-1.5">
              <Button type="button" variant="ghost" size="sm" onClick={() => { onChange(''); setOpen(false); }}>
                清除
              </Button>
              <Button type="button" size="sm" data-testid="born-picker-confirm" onClick={() => commit(draft)}>
                确定
              </Button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
