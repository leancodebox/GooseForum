import { useCallback, useEffect, useRef, useState } from "react"
import { Button } from "./button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "./dialog"
import { Spinner } from "./spinner"

type Decision = {
  title: string
  description?: string
  cancel: string
  confirm: string
  destructive?: boolean
}

export function ConfirmDialog({ open, title, description, cancel, confirm, destructive, busy, onClose, onConfirm }: Decision & {
  open: boolean
  busy?: boolean
  onClose(): void
  onConfirm(): void
}) {
  return <Dialog open={open} onOpenChange={next => { if (!next && !busy) onClose() }}>
    <DialogContent showCloseButton={false} aria-busy={busy}
      {...(!description && { "aria-describedby": undefined })}>
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        {description && <DialogDescription>{description}</DialogDescription>}
      </DialogHeader>
      <DialogFooter>
        <Button type="button" variant="outline" disabled={busy} onClick={onClose}>{cancel}</Button>
        <Button type="button" variant={destructive ? "destructive" : "default"} disabled={busy} onClick={onConfirm}>
          {busy && <Spinner data-icon="inline-start" />}{confirm}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
}

// A navigation guard may be superseded or unmounted while awaiting a decision.
export function useConfirmation() {
  const [decision, setDecision] = useState<Decision>()
  const resolver = useRef<(allow: boolean) => void>(undefined)
  useEffect(() => () => resolver.current?.(false), [])
  const ask = useCallback((options: Decision) => new Promise<boolean>(resolve => {
    resolver.current?.(false)
    resolver.current = resolve
    setDecision(options)
  }), [])
  function finish(allow: boolean) {
    resolver.current?.(allow)
    resolver.current = undefined
    setDecision(undefined)
  }
  const confirmation = decision && <ConfirmDialog open {...decision} onClose={() => finish(false)} onConfirm={() => finish(true)} />
  return { ask, confirmation }
}
