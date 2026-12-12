import { create } from 'zustand'

type ModerationState = {
  openCount: number | null
  setOpenCount: (count: number | null) => void
}

export const useModerationStore = create<ModerationState>((set) => ({
  openCount: null,
  setOpenCount: (openCount) => set({ openCount }),
}))
