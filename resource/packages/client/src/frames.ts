export interface AvatarFrame {
  code: string
  name: string
  url: string
  enabled: boolean
}

export interface FrameGrant {
  id: number
  userId: number
  code: string
  wearer?: number
  grantedBy: number
  grantedAt: string
  reason: string
  expiresAt?: string
  revokedAt?: string
  revokedBy?: number
}

export interface FrameDisplay {
  userId: number
  url: string
  expiresAt?: string
}

export interface Wardrobe {
  frames: AvatarFrame[]
  grants: FrameGrant[]
}
