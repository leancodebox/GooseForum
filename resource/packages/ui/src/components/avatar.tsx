"use client"

import * as React from "react"
import { cn } from "cn"
import { Avatar as AvatarPrimitive } from "radix-ui"

const AvatarLoadingContext = React.createContext<{
  loading: boolean
  setLoading(loading: boolean): void
} | null>(null)

function Avatar({
  className,
  size = "default",
  ...props
}: React.ComponentProps<typeof AvatarPrimitive.Root> & {
  size?: "default" | "sm" | "lg"
}) {
  const [loading, setLoading] = React.useState(false)
  const state = React.useMemo(() => ({ loading, setLoading }), [loading])

  return (
    <AvatarLoadingContext.Provider value={state}>
      <AvatarPrimitive.Root
        data-slot="avatar"
        data-size={size}
        className={cn(
          "group/avatar relative flex size-8 shrink-0 rounded-full select-none after:pointer-events-none after:absolute after:inset-0 after:rounded-full after:border after:border-border/80 data-[size=lg]:size-10 data-[size=sm]:size-6",
          className
        )}
        {...props}
      />
    </AvatarLoadingContext.Provider>
  )
}

function AvatarImage({
  className,
  src,
  onLoadingStatusChange,
  ...props
}: React.ComponentProps<typeof AvatarPrimitive.Image>) {
  const setLoading = React.useContext(AvatarLoadingContext)?.setLoading
  const hasSource = Boolean(src)
  React.useLayoutEffect(() => {
    if (!hasSource) return
    setLoading?.(true)
    return () => setLoading?.(false)
  }, [hasSource, setLoading])

  if (!src) return null
  return (
    <AvatarPrimitive.Image
      src={src}
      onLoadingStatusChange={(status) => {
        if (status !== "idle") setLoading?.(status === "loading")
        onLoadingStatusChange?.(status)
      }}
      data-slot="avatar-image"
      className={cn(
        "aspect-square size-full rounded-full object-cover",
        className
      )}
      {...props}
    />
  )
}

export const AvatarDecoration = React.createContext<React.ComponentType<{ userId: number; animate?: boolean }> | null>(null)

function AvatarFallback({
  className,
  userId,
  animateFrame,
  ...props
}: React.ComponentProps<typeof AvatarPrimitive.Fallback> & { userId?: number; animateFrame?: boolean }) {
  const loading = React.useContext(AvatarLoadingContext)?.loading
  const Decoration = React.useContext(AvatarDecoration)

  return (
    <>
    {Decoration && !!userId && <Decoration userId={userId} animate={animateFrame} />}
    {!loading && <AvatarPrimitive.Fallback
      data-slot="avatar-fallback"
      data-avatar-tone={userId && userId > 0 ? userId % 8 : undefined}
      className={cn(
        "flex size-full items-center justify-center rounded-full bg-muted text-sm text-muted-foreground group-data-[size=sm]/avatar:text-xs",
        className
      )}
      {...props}
    />}
    </>
  )
}

function AvatarBadge({ className, ...props }: React.ComponentProps<"span">) {
  return (
    <span
      data-slot="avatar-badge"
      className={cn(
        "absolute right-0 bottom-0 z-10 inline-flex items-center justify-center rounded-full bg-primary text-primary-foreground bg-blend-color ring-2 ring-background select-none",
        "group-data-[size=sm]/avatar:size-2 group-data-[size=sm]/avatar:[&>svg]:hidden",
        "group-data-[size=default]/avatar:size-2.5 group-data-[size=default]/avatar:[&>svg]:size-2",
        "group-data-[size=lg]/avatar:size-3 group-data-[size=lg]/avatar:[&>svg]:size-2",
        className
      )}
      {...props}
    />
  )
}

function AvatarGroup({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="avatar-group"
      className={cn(
        "group/avatar-group flex -space-x-2 *:data-[slot=avatar]:ring-2 *:data-[slot=avatar]:ring-background",
        className
      )}
      {...props}
    />
  )
}

function AvatarGroupCount({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="avatar-group-count"
      className={cn(
        "relative flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-sm text-muted-foreground ring-2 ring-background group-has-data-[size=lg]/avatar-group:size-10 group-has-data-[size=sm]/avatar-group:size-6 [&>svg]:size-4 group-has-data-[size=lg]/avatar-group:[&>svg]:size-5 group-has-data-[size=sm]/avatar-group:[&>svg]:size-3",
        className
      )}
      {...props}
    />
  )
}

export {
  Avatar,
  AvatarImage,
  AvatarFallback,
  AvatarGroup,
  AvatarGroupCount,
  AvatarBadge,
}
