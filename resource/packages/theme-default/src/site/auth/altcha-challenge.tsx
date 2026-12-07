import { useEffect, useRef } from 'react'
import 'altcha'
import type {} from 'altcha/types/react'
import 'altcha/i18n/zh-cn'
import 'altcha/i18n/it'
import 'altcha/i18n/ja'
import 'altcha/i18n/ru'
import type { AuthAction, SetAuthProof } from './auth-challenge'

export default function AltchaChallenge({ action, setProof }: { action: AuthAction; setProof: SetAuthProof }) {
  const ref = useRef<HTMLElement>(null)
  useEffect(() => {
    const widget = ref.current!
    function onState(event: Event) {
      const { state, payload } = (event as CustomEvent<{ state: string; payload?: string }>).detail
      setProof(state === 'verified' && payload ? () => Promise.resolve(payload) : null)
    }
    widget.addEventListener('statechange', onState)
    return () => {
      widget.removeEventListener('statechange', onState)
      setProof(null)
    }
  }, [setProof])
  return <altcha-widget ref={ref} style={{ '--altcha-max-width': '100%', '--altcha-border-color': 'var(--input)' }} auto="onfocus" challenge={`/api/altcha-challenge?action=${action}`}
    configuration='{"humanInteractionSignature":false}' />
}
