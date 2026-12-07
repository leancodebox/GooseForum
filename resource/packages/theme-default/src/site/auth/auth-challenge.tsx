import type { LoginPageProps } from '@gooseforum/client'
import { useEffect } from 'react'
import HCaptcha from '@hcaptcha/react-hcaptcha'
import ReCAPTCHA from 'react-google-recaptcha'
import { GoogleReCaptchaProvider, useGoogleReCaptcha } from 'react-google-recaptcha-v3'

export type AuthProof = () => string | Promise<string>
export type SetAuthProof = (getProof: AuthProof | null) => void

export type AuthAction = LoginPageProps['initialMode']

function ScoreChallenge({ setProof, action }: { setProof: SetAuthProof; action: AuthAction }) {
  const { executeRecaptcha } = useGoogleReCaptcha()
  useEffect(() => {
    setProof(executeRecaptcha ? () => executeRecaptcha(action) : null)
    return () => { setProof(null) }
  }, [executeRecaptcha, setProof, action])
  return null
}

interface Props {
  action: AuthAction
  provider: 'hcaptcha' | 'recaptcha_v2' | 'recaptcha_v3'
  siteKey: string
  setProof: SetAuthProof
  onError: () => void
}

export default function AuthChallenge({ provider, siteKey, setProof, action, onError }: Props) {
  useEffect(() => () => { setProof(null) }, [setProof])
  function setToken(token: string | null) {
    setProof(token ? () => token : null)
  }
  function fail() {
    setToken(null)
    onError()
  }
  if (provider === 'hcaptcha') {
    return <HCaptcha sitekey={siteKey} reCaptchaCompat={false} onVerify={setToken}
      onExpire={() => setToken(null)} onError={fail} />
  }
  if (provider === 'recaptcha_v2') {
    return <ReCAPTCHA sitekey={siteKey} onChange={setToken} onExpired={() => setToken(null)} onErrored={fail} />
  }
  return <GoogleReCaptchaProvider reCaptchaKey={siteKey}><ScoreChallenge setProof={setProof} action={action} /></GoogleReCaptchaProvider>
}
