import { createContext, useContext, useLayoutEffect, useCallback, useState, useRef } from 'react'

export const AdminPageReady = createContext<((error?: string) => void) | undefined>(undefined)

export function useAdminPageReady(loading: boolean, error?: string | null) {
  const finish = useContext(AdminPageReady)
  useLayoutEffect(() => {
    if (!loading) finish?.(error || undefined)
  }, [loading, error, finish])
}

// Some settings pages report manual refresh failures with a toast. During
// navigation the shell displays the failure alongside the current page.
export function useAdminPageLoadError(loading: boolean, notify: (message: string) => void) {
  const [error, setError] = useState('')
  const preparing = useContext(AdminPageReady)
  const preparingRef = useRef(preparing)
  useLayoutEffect(() => { preparingRef.current = preparing }, [preparing])
  useAdminPageReady(loading, error)
  return useCallback((message: string) => {
    if (preparingRef.current) setError(message)
    else notify(message)
  }, [notify])
}
