"use client"

import {
  lazy,
  Suspense,
  useRef,
  useCallback,
  useEffect,
  useId,
  useState,
  type ComponentProps,
  type FormEvent,
} from 'react'
import {
  CircleAlertIcon,
  CircleCheckIcon,
  LogInIcon,
} from 'lucide-react'
import {
  loginWithPassword,
  GooseClientError,
  type LayoutPayload,
  type LoginPageProps,
} from '@gooseforum/client'
import { useTranslation } from 'react-i18next'
import { Alert, AlertDescription } from '@gooseforum/ui/components/alert'
import { Button } from '@gooseforum/ui/components/button'
import { Card, CardContent, CardHeader, CardTitle } from '@gooseforum/ui/components/card'
import { Checkbox } from '@gooseforum/ui/components/checkbox'
import { Field, FieldGroup, FieldLabel } from '@gooseforum/ui/components/field'
import { Input } from '@gooseforum/ui/components/input'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Tabs, TabsList, TabsTrigger } from '@gooseforum/ui/components/tabs'
import type { AuthProof } from './auth-challenge'
import { useGooseRuntime, useLatestRequest } from '@gooseforum/runtime'
import { useServerErrorMessage } from '@gooseforum/runtime/i18n/server-error'
import { AuthBrand } from './auth-brand'
import { DropdownMenu, DropdownMenuContent } from '@gooseforum/ui/components/dropdown-menu'
import { ThemeMenuOptions, ThemeMenuTrigger } from '../layout/theme-menu'
import { AuthLocaleSwitcher } from './auth-locale-switcher'

const AltchaChallenge = lazy(() => import('./altcha-challenge'))
const AuthChallenge = lazy(() => import('./auth-challenge'))

type Mode = LoginPageProps['initialMode']

interface LoginPageViewProps {
  layout: LayoutPayload
  page: LoginPageProps
}

export function LoginPageView({ layout, page }: LoginPageViewProps) {
  const runtime = useGooseRuntime()
  const { t } = useTranslation('site.auth')
  const resolveError = useServerErrorMessage()
  const [mode, setMode] = useState<Mode>(page.initialMode || 'login')
  const [mfa, setMfa] = useState(() => new URL(runtime.currentUrl || '/login', 'http://localhost').searchParams.get('mfa') === '1')
  const [oauthMfa, setOAuthMfa] = useState(mfa)
  const [mfaCode, setMfaCode] = useState('')
  const [captcha, setCaptcha] = useState({ id: '', image: '' })
  const configuredProvider = page.registrationCaptcha ?? 'image'
  const provider = mode === 'forgot' && configuredProvider === 'none' ? 'image' : configuredProvider
  const needsToken = provider !== 'none' && provider !== 'image'
  const needsImage = !mfa && provider === 'image'
  const proof = useRef<AuthProof | null>(null)
  const setProof = useCallback((next: AuthProof | null) => { proof.current = next }, [])
  const [challengeAttempt, setChallengeAttempt] = useState(0)
  const [captchaLoading, setCaptchaLoading] = useState(false)
  const [pending, setPending] = useState<Mode | null>(null)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [loginForm, setLoginForm] = useState({ username: '', password: '', captcha: '' })
  const [registerForm, setRegisterForm] = useState({
    username: '', email: '', password: '', confirmPassword: '', captcha: '', invitationCode: page.invitationCode || '', agree: false,
  })
  const [forgotForm, setForgotForm] = useState({ email: '', captcha: '' })

  const beginCaptchaRequest = useLatestRequest()
  const refreshCaptcha = useCallback(async () => {
    const isCurrent = beginCaptchaRequest()
    setCaptchaLoading(true)
    try {
      const nextCaptcha = await runtime.api.auth.captcha()
      if (isCurrent()) setCaptcha({ id: nextCaptcha.captchaId, image: nextCaptcha.captchaImg })
    } catch (nextError) {
      if (isCurrent()) setError(resolveError(nextError, t('validation.captchaLoadFailed')))
    } finally {
      if (isCurrent()) setCaptchaLoading(false)
    }
  }, [beginCaptchaRequest, resolveError, runtime.api.auth, t])

  useEffect(() => {
    if (!needsImage) return
    void refreshCaptcha()
    return () => { beginCaptchaRequest() }
  }, [beginCaptchaRequest, refreshCaptcha, needsImage])

  function switchMode(nextMode: Mode) {
    setMode(nextMode)
    setError('')
    setNotice('')
  }

  async function readCaptcha(answer: string) {
    if (provider === 'image') return { captchaId: captcha.id, captchaCode: answer }
    if (!needsToken) return {}
    const captchaToken = await proof.current?.()
    if (captchaToken) return { captchaToken }
    setError(t('captchaVerificationRequired'))
    return null
  }

  async function handleLogin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const username = loginForm.username.trim()
    const captchaCode = loginForm.captcha.trim()
    if (!username || !loginForm.password || (provider === 'image' && !captchaCode)) {
      setError(t(provider === 'image' ? 'validation.loginRequired' : 'validation.credentialsRequired'))
      return
    }

    setPending('login')
    setError('')
    setNotice('')
    try {
      const captchaFields = await readCaptcha(captchaCode)
      if (!captchaFields) return
      const result = await loginWithPassword(runtime.api.auth, {
        username,
        password: loginForm.password,
        ...captchaFields,
      })
      if (result?.mfaRequired) {
        setOAuthMfa(false)
        setMfa(true)
        setLoginForm({ username: '', password: '', captcha: '' })
        return
      }
      await runtime.navigate(page.redirectUrl || '/', { replace: true })
    } catch (nextError) {
      if (nextError instanceof GooseClientError && nextError.messageCode === 'auth.activation.resendSuccess') {
        setNotice(resolveError(nextError, t('validation.loginFailed')))
      } else {
        setError(resolveError(nextError, t('validation.loginFailed')))
      }
      setLoginForm((current) => ({ ...current, captcha: '' }))
      if (needsToken) setChallengeAttempt((n) => n + 1)
      if (provider === 'image') void refreshCaptcha()
    } finally {
      setPending(null)
    }
  }

  async function handleRegister(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const username = registerForm.username.trim()
    const email = registerForm.email.trim()
    const captchaCode = registerForm.captcha.trim()
    if (!username || !email || !registerForm.password || (provider === 'image' && !captchaCode)) {
      setError(t('validation.registerRequired'))
      return
    }
    if (registerForm.password !== registerForm.confirmPassword) {
      setError(t('validation.passwordMismatch'))
      return
    }
    if (!registerForm.agree) {
      setError(t('validation.termsRequired'))
      return
    }
    const invitationCode = registerForm.invitationCode.trim()
    if (page.inviteOnly && !invitationCode) {
      setError(t('validation.invitationRequired'))
      return
    }

    setPending('register')
    setError('')
    setNotice('')
    try {
      const captchaFields = await readCaptcha(captchaCode)
      if (!captchaFields) return
      const result = await runtime.api.auth.register({
        accepted: registerForm.agree,
        username,
        email,
        password: registerForm.password,
        ...captchaFields,
        locale: runtime.locale,
        invitationCode: invitationCode || undefined,
      })
      if (result.messageCode === 'auth.register.emailVerify') {
        setMode('login')
        setLoginForm({ username, password: '', captcha: '' })
        setRegisterForm({ username: '', email: '', password: '', confirmPassword: '', captcha: '', invitationCode: '', agree: false })
        setNotice(t(result.messageCode, { ns: 'shared.serverMessages', defaultValue: result.message || t('validation.registerSuccess') }))
        if (provider === 'image') void refreshCaptcha()
        return
      }
      runtime.queueFlash(result.message || t('validation.registerSuccess'), 'success')
      await runtime.navigate(page.redirectUrl || '/', { replace: true })
    } catch (nextError) {
      setError(resolveError(nextError, t('validation.registerFailed')))
      setRegisterForm((current) => ({ ...current, captcha: '' }))
      if (needsToken) setChallengeAttempt((n) => n + 1)
      if (provider === 'image') void refreshCaptcha()
    } finally {
      setPending(null)
    }
  }

  async function handleMfa(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setPending('login')
    setError('')
    try {
      const result = await runtime.api.auth.mfaLogin(mfaCode.trim())
      const target = oauthMfa
        ? result.redirect : page.redirectUrl || '/'
      await runtime.navigate(target, { replace: true })
    } catch (reason) {
      setError(resolveError(reason, t('mfa.failed')))
      setMfaCode('')
    } finally { setPending(null) }
  }

  async function handleForgot(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const email = forgotForm.email.trim()
    const captchaCode = forgotForm.captcha.trim()
    if (!email || (provider === 'image' && !captchaCode)) {
      setError(t('validation.forgotRequired'))
      return
    }

    setPending('forgot')
    setNotice('')
    setError('')
    try {
      const fields = await readCaptcha(captchaCode)
      if (!fields) return
      const result = await runtime.api.auth.forgotPassword(email, fields)
      setNotice(result.message || t('server.passwordResetMailQueued'))
    } catch (nextError) {
      setError(resolveError(nextError, t('validation.resetEmailFailed')))
    } finally {
      setPending(null)
    }
    setForgotForm(current => ({ ...current, captcha: '' }))
    if (needsImage) void refreshCaptcha()
    else setChallengeAttempt(n => n + 1)
  }

  const tokenChallenge = needsToken && (
    <Suspense fallback={<Spinner />}>
      {provider === 'altcha'
        ? <AltchaChallenge key={mode + challengeAttempt} action={mode} setProof={setProof} />
        : <AuthChallenge key={mode + challengeAttempt} action={mode} provider={provider} siteKey={page.captchaSiteKey ?? ''}
          setProof={setProof} onError={() => setError(t('validation.captchaLoadFailed'))} />}
      {error && <Button type="button" variant="ghost" size="sm" onClick={() => { setError(''); setChallengeAttempt((n) => n + 1) }}>
        {t('refreshCaptcha')}
      </Button>}
    </Suspense>
  )

  const title = mode === 'register'
    ? t('registerTitle')
    : mode === 'forgot'
      ? t('forgotTitle')
      : t('loginTitle')
  const subtitle = mode === 'register'
    ? t('registerSubtitle')
    : mode === 'forgot'
      ? t('forgotSubtitle')
      : t('loginSubtitle')
  const showOAuth = !mfa && mode !== 'forgot' && page.oauthProviders.length > 0

  return (
    <main className="relative flex min-h-svh items-center justify-center bg-muted px-4 pb-12 pt-16 sm:px-6">
      <div className="absolute right-4 top-4 flex items-center gap-1">
        <DropdownMenu modal={false}>
          <ThemeMenuTrigger />
          <DropdownMenuContent align="end">
            <ThemeMenuOptions />
          </DropdownMenuContent>
        </DropdownMenu>
        <AuthLocaleSwitcher />
      </div>

      <Card className={`w-full overflow-hidden py-0 ${showOAuth ? 'max-w-4xl gap-0 md:grid md:grid-cols-2' : 'max-w-md gap-0'}`}>
        <div className="min-w-0 space-y-4 py-5 sm:py-6 [&>[data-slot=card-header]]:px-6 [&>[data-slot=card-content]]:px-6 sm:[&>[data-slot=card-header]]:px-10 sm:[&>[data-slot=card-content]]:px-10">
        <CardHeader>
          <AuthBrand layout={layout} />
          <CardTitle className="text-2xl">
            <h1>{mfa ? t('mfa.title') : title}</h1>
          </CardTitle>
          {!mfa && <p className="text-sm leading-5 text-muted-foreground">{subtitle}</p>}
        </CardHeader>

        <CardContent className="flex flex-col gap-3">
          {!mfa && mode !== 'forgot'
            ? (
                <Tabs value={mode} onValueChange={(value) => switchMode(value as Mode)}>
                  <TabsList className="grid w-full grid-cols-2">
                    <TabsTrigger value="login">{t('login')}</TabsTrigger>
                    <TabsTrigger value="register">{t('register')}</TabsTrigger>
                  </TabsList>
                </Tabs>
              )
            : null}

          {error
            ? (
                <Alert variant={mfa ? 'default' : 'destructive'}>
                  <CircleAlertIcon className={mfa ? 'text-destructive' : undefined} />
                  <AlertDescription>{error}</AlertDescription>
                </Alert>
              )
            : notice
              ? (
                  <Alert>
                    <CircleCheckIcon />
                    <AlertDescription>{notice}</AlertDescription>
                  </Alert>
                )
              : null}

          {mfa ? (
            <form onSubmit={handleMfa}>
              <FieldGroup className="gap-2.5">
                <TextField id="mfa-code" label={t('mfa.code')} value={mfaCode} autoComplete="one-time-code" autoFocus required maxLength={64} onChange={(event) => setMfaCode(event.target.value)} />
                <Button type="submit" variant="outline" className="w-full" disabled={pending === 'login'}>{pending === 'login' && <Spinner />}{t('mfa.verify')}</Button>
                <Button type="button" variant="link" disabled={pending === 'login'} onClick={() => { setMfa(false); setMfaCode(''); setError('') }}>{t('backToLogin')}</Button>
              </FieldGroup>
            </form>
          ) : mode === 'login'
            ? (
                <form onSubmit={handleLogin} noValidate>
                  <FieldGroup className="gap-2.5">
                    <TextField
                      id="login-username"
                      label={t('usernameOrEmail')}
                      autoComplete="username"
                      value={loginForm.username}
                      onChange={(event) => setLoginForm((current) => ({ ...current, username: event.target.value }))}
                    />
                    <TextField
                      id="login-password"
                      label={t('password')}
                      type="password"
                      autoComplete="current-password"
                      value={loginForm.password}
                      onChange={(event) => setLoginForm((current) => ({ ...current, password: event.target.value }))}
                    />
                    {provider === 'image' && <CaptchaField
                      value={loginForm.captcha}
                      onChange={(value) => setLoginForm((current) => ({ ...current, captcha: value }))}
                      image={captcha.image}
                      loading={captchaLoading}
                      label={t('captcha')}
                      imageAlt={t('captchaAlt')}
                      refreshLabel={t('refreshCaptcha')}
                      onRefresh={() => void refreshCaptcha()}
                    />}
                    {tokenChallenge}
                    <Button type="button" variant="link" className="h-6 self-end px-0 text-xs" onClick={() => switchMode('forgot')}>
                      {t('forgotPassword')}
                    </Button>
                    <SubmitButton pending={pending === 'login'}>{t('login')}</SubmitButton>
                  </FieldGroup>
                </form>
              )
            : mode === 'register'
              ? (
                  <form onSubmit={handleRegister} noValidate>
                    <FieldGroup className="gap-2.5">
                      <TextField
                        id="register-username"
                        label={t('username')}
                        autoComplete="username"
                        value={registerForm.username}
                        onChange={(event) => setRegisterForm((current) => ({ ...current, username: event.target.value }))}
                      />
                      <TextField
                        id="register-email"
                        label={t('email')}
                        type="email"
                        autoComplete="email"
                        value={registerForm.email}
                        onChange={(event) => setRegisterForm((current) => ({ ...current, email: event.target.value }))}
                      />
                      {(page.inviteOnly || page.invitationCode) ? <TextField
                        id="register-invitation-code"
                        label={t('invitationCode')}
                        autoComplete="off"
                        value={registerForm.invitationCode}
                        onChange={(event) => setRegisterForm((current) => ({ ...current, invitationCode: event.target.value }))}
                      /> : null}
                      <TextField
                        id="register-password"
                        hint={t('passwordRequirements')}
                        label={t('password')}
                        type="password"
                        autoComplete="new-password"
                        value={registerForm.password}
                        onChange={(event) => setRegisterForm((current) => ({ ...current, password: event.target.value }))}
                      />
                      <TextField
                        id="register-confirm-password"
                        label={t('confirmPassword')}
                        type="password"
                        autoComplete="new-password"
                        value={registerForm.confirmPassword}
                        onChange={(event) => setRegisterForm((current) => ({ ...current, confirmPassword: event.target.value }))}
                      />
                      {provider === 'image' && <CaptchaField
                        value={registerForm.captcha}
                        onChange={(value) => setRegisterForm((current) => ({ ...current, captcha: value }))}
                        image={captcha.image}
                        loading={captchaLoading}
                        label={t('captcha')}
                        imageAlt={t('captchaAlt')}
                        refreshLabel={t('refreshCaptcha')}
                        onRefresh={() => void refreshCaptcha()}
                      />}
                      {tokenChallenge}
                      <Field orientation="horizontal">
                        <Checkbox
                          id="register-terms"
                          checked={registerForm.agree}
                          onCheckedChange={(checked) => setRegisterForm((current) => ({ ...current, agree: checked === true }))}
                        />
                        <FieldLabel htmlFor="register-terms" className="block min-w-0 leading-relaxed">
                          {t('agreeTerms', { terms: '{terms}', privacy: '{privacy}' }).split(/(\{terms\}|\{privacy\})/).map(part => {
                            if (part !== '{terms}' && part !== '{privacy}') return part
                            const kind = part === '{terms}' ? 'terms' : 'privacy'
                            return <a key={part} className="text-primary underline underline-offset-2" target="_blank" rel="noopener"
                              href={`/${kind}?lang=${runtime.locale}`}>
                              {page.agreementTitles?.[runtime.locale]?.[kind] || t(kind === 'terms' ? 'termsLink' : 'privacyLink')}
                            </a>
                          })}
                        </FieldLabel>
                      </Field>
                      <SubmitButton pending={pending === 'register'}>{t('createAccount')}</SubmitButton>
                    </FieldGroup>
                  </form>
                )
              : (
                  <form onSubmit={handleForgot} noValidate>
                    <FieldGroup className="gap-2.5">
                      <TextField
                        id="forgot-email"
                        label={t('registeredEmail')}
                        type="email"
                        autoComplete="email"
                        value={forgotForm.email}
                        onChange={(event) => setForgotForm((current) => ({ ...current, email: event.target.value }))}
                      />
                      {needsImage && <CaptchaField
                        value={forgotForm.captcha}
                        onChange={(value) => setForgotForm((current) => ({ ...current, captcha: value }))}
                        image={captcha.image}
                        loading={captchaLoading}
                        label={t('captcha')}
                        imageAlt={t('captchaAlt')}
                        refreshLabel={t('refreshCaptcha')}
                        onRefresh={() => void refreshCaptcha()}
                      />}
                      {tokenChallenge}
                      <SubmitButton pending={pending === 'forgot'}>{t('sendResetEmail')}</SubmitButton>
                      <Button type="button" variant="link" onClick={() => switchMode('login')}>
                        {t('backToLogin')}
                      </Button>
                    </FieldGroup>
                  </form>
                )}
        </CardContent>
        </div>

        {showOAuth
          ? (
              <aside aria-labelledby="auth-other-methods" className="flex min-w-0 flex-col justify-center overflow-hidden bg-background pt-0 pb-5 md:bg-[#f1f5fc] md:py-6 text-foreground md:border-l dark:md:bg-[#141e32] dark:md:text-[#e4eef6]">
                <div className="mx-auto flex w-full flex-col items-center gap-4 text-center">
                <GlassCommonsIllustration compact={page.oauthProviders.length > 2} />
                <h2 id="auth-other-methods" className="flex w-full max-w-sm items-center gap-3 px-6 text-xs font-medium text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border"><span className="shrink-0">{t('continueWith')}</span></h2>
                <div className="grid w-full max-w-sm grid-cols-1 gap-2 px-6">
                  {page.oauthProviders.map((provider) => mode === 'register' ? (
                    <form key={provider.key} method="post" action={provider.loginUrl}>
                      <input type="hidden" name="accepted" value={String(registerForm.agree)} />
                      <Button variant="outline" className="w-full" type="submit" onClick={event => {
                        if (!registerForm.agree) { event.preventDefault(); setError(t('validation.termsRequired')) }
                      }}>{provider.displayName}</Button>
                    </form>
                  ) : (
                    <Button key={provider.key} asChild variant="outline" className="h-auto min-h-9 w-full justify-center gap-2 whitespace-normal border-border bg-background/80 px-3 py-2 backdrop-blur-sm hover:bg-muted dark:border-border dark:bg-background/80 dark:hover:bg-muted">
                      <a href={provider.loginUrl}>
                        {provider.key === 'github'
                          ? <GithubMark />
                          : <LogInIcon data-icon="inline-start" />}
                        <span className="min-w-0 [overflow-wrap:anywhere]">{provider.displayName}</span>
                      </a>
                    </Button>
                  ))}
                </div>
                </div>
              </aside>
            )
          : null}
      </Card>
    </main>
  )
}

function TextField({ id, label, hint, ...props }: Omit<ComponentProps<typeof Input>, 'id' | 'className'> & {
  id: string
  label: string
  hint?: string
}) {
  return (
    <Field className="gap-1.5">
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input {...props} id={id} className="h-8" aria-describedby={hint ? `${id}-hint` : undefined} />
      {hint && <p id={`${id}-hint`} className="text-xs leading-4 text-muted-foreground">{hint}</p>}
    </Field>
  )
}

function CaptchaField({
  value,
  onChange,
  image,
  loading,
  label,
  imageAlt,
  refreshLabel,
  onRefresh,
}: {
  value: string
  onChange(value: string): void
  image: string
  loading: boolean
  label: string
  imageAlt: string
  refreshLabel: string
  onRefresh(): void
}) {
  return (
    <Field className="gap-1.5">
      <FieldLabel htmlFor="auth-captcha">{label}</FieldLabel>
      <div className="flex gap-3">
        <Input
          id="auth-captcha"
          className="h-8"
          value={value}
          onChange={(event) => onChange(event.target.value)}
          autoComplete="off"
        />
        <Button
          type="button"
          variant="outline"
          className="h-8 w-24 shrink-0 overflow-hidden p-0"
          onClick={onRefresh}
          aria-label={refreshLabel}
          title={refreshLabel}
        >
          {loading || !image
            ? <Spinner />
            : <img src={image} alt={imageAlt} className="h-full w-full bg-white object-contain" />}
        </Button>
      </div>
    </Field>
  )
}

function SubmitButton({ pending, children }: { pending: boolean, children: string }) {
  return (
    <Button type="submit" className="h-9 w-full" disabled={pending}>
      {pending ? <Spinner data-icon="inline-start" /> : null}
      {children}
    </Button>
  )
}

function GlassCommonsIllustration({ compact }: { compact: boolean }) {
  const id = useId()
  const orb = `${id}-orb`
  const pane = `${id}-pane`
  const shadow = `${id}-shadow`

  return (
    <svg viewBox="0 0 420 340" fill="none" className={`hidden h-auto w-full md:block ${compact ? 'md:max-w-xs' : 'md:max-w-none'}`} aria-hidden="true" focusable="false">
      <defs>
        <linearGradient id={orb} x2="1" y2="1">
          <stop stopColor="#b8d0fa" /><stop offset="1" stopColor="#7198e8" />
        </linearGradient>
        <linearGradient id={pane} x2=".8" y2="1">
          <stop stopColor="#fff" stopOpacity=".88" /><stop offset="1" stopColor="#fff" stopOpacity=".28" />
        </linearGradient>
        <filter id={shadow} x="-35%" y="-40%" width="180%" height="200%">
          <feDropShadow dx="0" dy="14" stdDeviation="12" floodColor="#4869a5" floodOpacity=".16" />
        </filter>
      </defs>
      <circle cx="276" cy="169" r="148" fill={`url(#${orb})`} />
      <circle cx="276" cy="169" r="169" stroke="#adc2e5" strokeOpacity=".25" />
      <g transform="translate(20 86) rotate(-7 159 79.5)" filter={`url(#${shadow})`}>
        <rect width="318" height="159" rx="22" fill={`url(#${pane})`} stroke="#fff" strokeOpacity=".95" />
        <circle cx="36" cy="35" r="14" fill="#7392c4" opacity=".4" />
        <path d="M62 29h96M62 41h55M26 77h184M26 93h154M26 109h102" stroke="#7392c4" opacity=".4" strokeWidth="6" strokeLinecap="round" />
        <path d="M235 32h53M235 44h32" stroke="#7392c4" strokeOpacity=".25" strokeWidth="5" strokeLinecap="round" />
      </g>
      <g transform="translate(165 229) rotate(6 119 34.5)" filter={`url(#${shadow})`}>
        <rect width="238" height="69" rx="22" fill={`url(#${pane})`} stroke="#fff" strokeOpacity=".95" />
        <g fill="#6482b6"><circle cx="32" cy="32" r="4" /><circle cx="48" cy="32" r="4" /><circle cx="64" cy="32" r="4" /></g>
        <path d="M88 32h74" stroke="#6482b6" strokeOpacity=".35" strokeWidth="5" strokeLinecap="round" />
      </g>
    </svg>
  )
}

function GithubMark() {
  return (
    <svg data-icon="inline-start" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <path d="M12 0C5.37 0 0 5.37 0 12c0 5.3 3.44 9.8 8.21 11.39.6.11.79-.26.79-.58v-2.03c-3.34.73-4.04-1.42-4.04-1.42-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.21.08 1.85 1.24 1.85 1.24 1.07 1.83 2.81 1.3 3.49 1 .11-.78.42-1.3.76-1.6-2.67-.31-5.47-1.34-5.47-5.93 0-1.31.47-2.38 1.24-3.22-.12-.3-.54-1.52.12-3.18 0 0 1.01-.32 3.3 1.23A11.5 11.5 0 0 1 12 6c1.02 0 2.05.14 3.01.4 2.29-1.55 3.3-1.23 3.3-1.23.65 1.66.24 2.88.12 3.18.77.84 1.24 1.91 1.24 3.22 0 4.61-2.81 5.62-5.48 5.92.43.37.81 1.1.81 2.22v3.29c0 .32.19.69.8.58A12.01 12.01 0 0 0 24 12c0-6.63-5.37-12-12-12Z" />
    </svg>
  )
}
