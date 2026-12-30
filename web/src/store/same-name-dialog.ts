import { create } from 'zustand';

interface SameNameDialogState {
  fullName: string | null;
  open: (fullName?: string) => void;
  close: () => void;
}

// 同名弹窗挂载在应用顶层，避免结果列表刷新卸载行内组件时意外关闭弹窗。
export const useSameNameDialog = create<SameNameDialogState>((set) => ({
  fullName: null,
  open: (fullName) => set({ fullName: fullName ?? '' }),
  close: () => set({ fullName: null }),
}));
