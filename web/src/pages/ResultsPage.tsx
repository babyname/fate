import { useParams, useNavigate } from 'react-router-dom';
import { useState, useEffect, useCallback, useRef } from 'react';
import type { NameResult } from '@/types/api';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { NameCard } from '@/components/naming/NameCard';
import { ExploreSection } from '@/components/naming/ExploreSection';
import { CandidateTable } from '@/components/naming/CandidateTable';
import { SameNameLookupButton } from '@/components/naming/SameNameLookup';
import { useAppStore } from '@/store/app';
import { api } from '@/lib/api';
import { ArrowLeft, Grid3X3, List, Loader2, Search } from 'lucide-react';

const PAGE_SIZE = 200;
// 精选好名 (top 3) + 更多推荐 (4..7) occupy the first 7 ranks; the candidate
// catalogue starts at rank 8 so the same tab never repeats a name.
const CATALOGUE_START = 7;
const FEATURED_COUNT = 7;

function mergePreview(previous: NameResult[], incoming: NameResult[]): NameResult[] {
  const byName = new Map(previous.map((item) => [item.full_name, item]));
  for (const item of incoming) {
    if (!byName.has(item.full_name)) byName.set(item.full_name, item);
  }
  return [...byName.values()].sort((a, b) => b.score - a.score).slice(0, PAGE_SIZE);
}

export function ResultsPage() {
  const { taskId } = useParams<{ taskId: string }>();
  const navigate = useNavigate();
  const [viewMode, setViewMode] = useState<'table' | 'card'>('table');
  const [exploreVisited, setExploreVisited] = useState(false);
  const [taskState, setTaskState] = useState<'computing' | 'done' | 'failed'>('computing');
  const [currentPage, setCurrentPage] = useState(1);
  const [pagedNames, setPagedNames] = useState<NameResult[]>([]);
  const [featuredNames, setFeaturedNames] = useState<NameResult[]>([]);
  const [previewNames, setPreviewNames] = useState<NameResult[]>([]);
  const [totalCount, setTotalCount] = useState(0);
  const [batch, setBatch] = useState(0);
  const [loadingPagination, setLoadingPagination] = useState(false);
  const [pollError, setPollError] = useState('');
  const activeRef = useRef(true);

  const setStoreTopNames = useAppStore((s) => s.setTopNames);
  const setStoreTotal = useAppStore((s) => s.setTotal);
  const setIsGenerating = useAppStore((s) => s.setIsGenerating);

  const loadPage = useCallback(async (page: number) => {
    if (!taskId) return;
    setLoadingPagination(true);
    try {
      const res = await api.getNames(taskId, page, PAGE_SIZE, CATALOGUE_START);
      const names = res.names ?? [];
      setPagedNames(names);
      if (page === 1) {
        const featured = await api.getNames(taskId, 1, FEATURED_COUNT, 0);
        setFeaturedNames(featured.names ?? []);
      }
      setTotalCount(res.total);
      setCurrentPage(res.page);
      setStoreTopNames(names);
      setStoreTotal(res.total);
    } catch (error) {
      setPollError(error instanceof Error ? error.message : '读取候选名失败。');
    } finally {
      setLoadingPagination(false);
    }
  }, [taskId, setStoreTopNames, setStoreTotal]);

  useEffect(() => {
    activeRef.current = true;
    if (!taskId) return;
    setTaskState('computing');
    setIsGenerating(true);

    let timer: ReturnType<typeof setTimeout> | null = null;
    const tick = async () => {
      try {
        const status = await api.getTaskStatus(taskId);
        if (!activeRef.current) return;
        setBatch(status.batch ?? 0);
        setTotalCount(status.total ?? 0);
        if (status.state === 'computing') {
          const res = await api.getTaskResult(taskId);
          if (!activeRef.current) return;
          setPreviewNames((prev) => mergePreview(prev, res.top_names ?? []));
          timer = setTimeout(tick, 400);
          return;
        }
        if (status.state === 'done') {
          await loadPage(1);
          if (!activeRef.current) return;
          setTaskState('done');
          setIsGenerating(false);
          return;
        }
        setPollError(status.error || '生成失败');
        setTaskState('failed');
        setIsGenerating(false);
      } catch (error) {
        if (!activeRef.current) return;
        setPollError(error instanceof Error ? error.message : '读取命名任务失败。');
        setTaskState('failed');
        setIsGenerating(false);
      }
    };
    void tick();
    return () => {
      activeRef.current = false;
      if (timer) clearTimeout(timer);
    };
  }, [taskId, loadPage, setIsGenerating]);

  if (pollError) {
    return (
      <div className="flex flex-col items-center justify-center py-24 space-y-4">
        <p className="text-lg text-destructive">{pollError}</p>
        <Button variant="outline" onClick={() => navigate('/')}>
          <ArrowLeft className="h-4 w-4" />
          返回首页
        </Button>
      </div>
    );
  }

  const computing = taskState === 'computing';
  const displayFeatured = computing ? previewNames.slice(0, FEATURED_COUNT) : featuredNames;
  const displayCatalogue = computing ? previewNames.slice(Math.min(FEATURED_COUNT, previewNames.length)) : pagedNames;
  const top3 = displayFeatured.slice(0, 3);
  const moreNames = displayFeatured.slice(3);
  const totalPages = Math.ceil(totalCount / PAGE_SIZE);

  if (!computing && displayFeatured.length === 0 && displayCatalogue.length === 0 && !loadingPagination) {
    return (
      <div className="flex flex-col items-center justify-center py-24 space-y-4">
        <p className="text-lg text-muted-foreground">暂无结果</p>
        <Button variant="outline" onClick={() => navigate('/')}>
          <ArrowLeft className="h-4 w-4" />
          返回首页
        </Button>
      </div>
    );
  }

  return (
    <div className="space-y-8">
      <div className="flex items-center gap-3">
        <Button variant="ghost" size="icon" onClick={() => navigate('/')}>
          <ArrowLeft className="h-5 w-5" />
        </Button>
        <div>
          <h1 className="font-serif text-xl font-semibold text-foreground">命名结果</h1>
          <p className="text-xs text-muted-foreground font-mono">Task: {taskId}</p>
        </div>
        <Badge variant="celestial">{computing ? `已展示 ${previewNames.length} 个` : `${totalCount + CATALOGUE_START} 个候选`}</Badge>
        <div className="h-px flex-1 bg-gradient-to-r from-outline-variant to-transparent" />
      </div>

      {computing && (
        <div role="status" className="glass-card flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
          <Loader2 className="h-4 w-4 animate-spin text-primary" />
          <span>正在生成名字，已展示 {previewNames.length} 个候选，后续结果将持续插入…</span>
          {totalCount > 0 && <Badge variant="secondary" className="font-mono">已评分 {totalCount}</Badge>}
          {batch > 0 && <Badge variant="outline" className="font-mono">批次 {batch}</Badge>}
        </div>
      )}

      <Tabs defaultValue="main" onValueChange={(value) => {
        if (value === 'explore') setExploreVisited(true);
      }}>
        <TabsList className="w-full sm:w-auto">
          <TabsTrigger value="main">命名结果</TabsTrigger>
          <TabsTrigger value="explore" className="gap-2">
            <Search className="h-4 w-4" />
            探索更多
          </TabsTrigger>
        </TabsList>

        <TabsContent value="main" className="mt-6 space-y-6">
          <div>
            <h2 className="font-serif text-lg font-bold text-foreground mb-4">精选好名</h2>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
              {top3.map((item, index) => (
                <NameCard key={`${item.full_name}-${index}`} name={item} />
              ))}
            </div>
          </div>

          {moreNames.length > 0 && (
            <div>
              <h3 className="mb-3 font-serif text-base font-semibold text-foreground">更多推荐</h3>
              <div className="flex gap-3 overflow-x-auto pb-2">
                {moreNames.map((item, index) => (
                  <div key={`${item.full_name}-more-${index}`} className="min-w-[200px] max-w-[240px] flex-shrink-0">
                    <NameCard name={item} />
                  </div>
                ))}
              </div>
            </div>
          )}

          <div className="h-px bg-gradient-to-r from-outline-variant to-transparent" />

          <div>
            <div className="flex items-center justify-between mb-3">
              <h3 className="font-serif text-base font-semibold text-foreground">
                候选名册
                {!computing && <span className="ml-2 text-xs font-normal text-muted-foreground">第 8 名起 · 共 {totalCount} 个</span>}
              </h3>
              <div className="flex items-center gap-2 border rounded-md p-1 bg-card">
                <Button
                  variant={viewMode === 'table' ? 'default' : 'ghost'}
                  size="sm"
                  className="gap-1.5"
                  onClick={() => setViewMode('table')}
                >
                  <List className="h-4 w-4" />
                  表格
                </Button>
                <Button
                  variant={viewMode === 'card' ? 'default' : 'ghost'}
                  size="sm"
                  className="gap-1.5"
                  onClick={() => setViewMode('card')}
                >
                  <Grid3X3 className="h-4 w-4" />
                  卡片
                </Button>
              </div>
            </div>
            {viewMode === 'table' ? (
              <CandidateTable results={displayCatalogue} />
            ) : (
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
                {displayCatalogue.map((result) => (
                  <div key={result.full_name}>
                    <NameCard name={result} showWuGeLuck />
                    <div className="px-2 pt-2"><SameNameLookupButton fullName={result.full_name} compact /></div>
                  </div>
                ))}
              </div>
            )}

            {!computing && totalPages > 1 && (
              <div className="flex items-center justify-center gap-2 mt-6">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={currentPage <= 1 || loadingPagination}
                  onClick={() => loadPage(currentPage - 1)}
                >
                  上一页
                </Button>
                <span className="text-sm text-muted-foreground">
                  第 {currentPage} 页 / 共 {totalPages} 页
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={currentPage >= totalPages || loadingPagination}
                  onClick={() => loadPage(currentPage + 1)}
                >
                  下一页
                </Button>
              </div>
            )}
          </div>
        </TabsContent>

        <TabsContent value="explore" forceMount={exploreVisited || undefined} className="mt-6 data-[state=inactive]:hidden">
          {taskId && exploreVisited && <ExploreSection key={taskId} taskId={taskId} surname={pagedNames[0]?.surname || featuredNames[0]?.surname || ''} />}
        </TabsContent>
      </Tabs>
    </div>
  );
}
