import type {
  GenerateRequest,
  GenerateResponse,
  TaskStatusResponse,
  TaskResultResponse,
  ExploreResponse,
  NameDetailResponse,
  NamesResponse,
} from '@/types/api';

const BASE = '/api/v1';

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `Request failed: ${res.status}`);
  }
  return res.json();
}

export const api = {
  generate(data: GenerateRequest): Promise<GenerateResponse> {
    return request('/generate', {
      method: 'POST',
      body: JSON.stringify({
        ...data,
        avoid_chars: data.avoid_chars?.join(','),
        require_chars: data.require_chars?.join(','),
      }),
    });
  },

  getTaskStatus(taskId: string): Promise<TaskStatusResponse> {
    return request(`/status?task_id=${taskId}`);
  },

  getTaskResult(taskId: string): Promise<TaskResultResponse> {
    return request(`/result?task_id=${taskId}`);
  },

  getNames(taskId: string, page: number = 1, size: number = 20, start: number = 0, hasPoetry: boolean = false): Promise<NamesResponse> {
    const params = new URLSearchParams();
    params.set('task_id', taskId);
    params.set('page', String(page));
    params.set('size', String(size));
    if (start > 0) params.set('start', String(start));
    if (hasPoetry) params.set('has_poetry', 'true');
    return request(`/names?${params.toString()}`);
  },

  explore(taskId: string, count?: number, offset?: number, hasPoetry?: boolean, wuxing?: string): Promise<ExploreResponse> {
    const params = new URLSearchParams();
    params.set('task_id', taskId);
    if (count) params.set('count', String(count));
    if (offset) params.set('offset', String(offset));
    if (hasPoetry) params.set('has_poetry', 'true');
    if (wuxing) params.set('wuxing', wuxing);
    return request(`/explore?${params.toString()}`);
  },

  getNameDetail(taskId: string, char1: string, char2: string): Promise<NameDetailResponse> {
    return request(`/name_detail?${new URLSearchParams({ task_id: taskId, char1, char2 })}`);
  },

};
