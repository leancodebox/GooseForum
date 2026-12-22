import { useAdminPageLoadError } from '../page-ready'
import { errorMessage } from "../error-message";
import { AdminPage } from '../components/admin-page'
import { useCallback, useEffect, useRef, useState } from "react";
import type { GooseAdminApi, MailSettings } from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import {
  Empty,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@gooseforum/ui/components/empty";
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { Switch } from "@gooseforum/ui/components/switch";
import { Mail, Save, Send, Shield } from "lucide-react";
import { toast } from "@gooseforum/ui/components/sonner";
import type { SystemSettingsTextKey } from "../system-settings-i18n";
type Text = (k: SystemSettingsTextKey) => string;
const empty: MailSettings = {
  enableMail: true,
  smtpHost: "",
  smtpPort: 587,
  useSSL: false,
  smtpUsername: "",
  smtpPassword: "",
  fromName: "",
  fromEmail: "",
};
export function MailSettingsPage({
  api,
  text,
}: {
  api: GooseAdminApi;
  text: Text;
}) {
  const [form, setForm] = useState(empty);
  const [loading, setLoading] = useState(true);
  const reportLoadError = useAdminPageLoadError(loading, toast.error)
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testEmail, setTestEmail] = useState("");
  const textRef = useRef(text);
  useEffect(() => {
    textRef.current = text;
  }, [text]);
  const load = useCallback(async () => {
    setLoading(true);
    try {
      setForm({ ...empty, ...(await api.settings.mail()) });
    } catch (r) {
      reportLoadError(errorMessage(r, textRef.current("loadFailed")));
    } finally {
      setLoading(false);
    }
  }, [reportLoadError, api]);
  useEffect(() => {
    void load();
  }, [load]);
  async function save() {
    setSaving(true);
    try {
      await api.settings.saveMail(form);
      toast.success(text("saved"));
    } catch (r) {
      toast.error(errorMessage(r, text("saveFailed")));
    } finally {
      setSaving(false);
    }
  }
  async function test() {
    if (!testEmail.trim()) return;
    setTesting(true);
    try {
      await api.settings.testMail(form, testEmail.trim());
      toast.success(text("testSent"));
    } catch (r) {
      toast.error(errorMessage(r, text("saveFailed")));
    } finally {
      setTesting(false);
    }
  }
  return (
    <AdminPage>
      <header className="flex items-center justify-between">
        <div>
          <h2 className="text-lg font-semibold">{text("mail")}</h2>
          <p className="text-xs text-muted-foreground">{text("mailHint")}</p>
        </div>
        <Button
          size="sm"
          disabled={saving || loading}
          onClick={() => void save()}
        >
          {saving ? (
            <Spinner data-icon="inline-start" />
          ) : (
            <Save data-icon="inline-start" />
          )}
          {text("save")}
        </Button>
      </header>
      {loading ? (
        <SettingEmpty text={text("loading")} />
      ) : (
        <div className="grid gap-8 lg:grid-cols-[minmax(0,2fr)_minmax(260px,1fr)]">
          <div className="flex flex-col gap-6">
            <Field
              orientation="horizontal"
              className="rounded-lg border bg-muted/20 p-4"
            >
              <div className="flex-1">
                <FieldLabel>{text("enabled")}</FieldLabel>
                <FieldDescription>{text("enabledHint")}</FieldDescription>
              </div>
              <Switch
                checked={form.enableMail}
                onCheckedChange={(enableMail) =>
                  setForm({ ...form, enableMail })
                }
              />
            </Field>
            <FieldSet>
              <FieldLegend className="border-b pb-2">
                {text("smtp")}
              </FieldLegend>
              <div className="grid gap-4 md:grid-cols-2">
                <F
                  label={text("host")}
                  value={form.smtpHost}
                  disabled={!form.enableMail}
                  onChange={(smtpHost) => setForm({ ...form, smtpHost })}
                />
                <F
                  label={text("port")}
                  value={String(form.smtpPort)}
                  type="number"
                  disabled={!form.enableMail}
                  onChange={(v) => setForm({ ...form, smtpPort: Number(v) })}
                />
                <F
                  label={text("username")}
                  value={form.smtpUsername}
                  disabled={!form.enableMail}
                  onChange={(smtpUsername) =>
                    setForm({ ...form, smtpUsername })
                  }
                />
                <F
                  label={text("password")}
                  value={form.smtpPassword}
                  type="password"
                  disabled={!form.enableMail}
                  onChange={(smtpPassword) =>
                    setForm({ ...form, smtpPassword })
                  }
                />
              </div>
            </FieldSet>
            <Field
              orientation="horizontal"
              className="rounded-lg border bg-muted/20 p-4"
            >
              <div className="flex-1">
                <FieldLabel className="flex items-center gap-2">
                  <Shield className="size-4" />
                  {text("ssl")}
                </FieldLabel>
                <FieldDescription>{text("sslHint")}</FieldDescription>
              </div>
              <Switch
                checked={form.useSSL}
                disabled={!form.enableMail}
                onCheckedChange={(useSSL) => setForm({ ...form, useSSL })}
              />
            </Field>
          </div>
          <aside className="flex flex-col gap-6">
            <FieldSet>
              <FieldLegend className="border-b pb-2">
                {text("sender")}
              </FieldLegend>
              <FieldGroup>
                <F
                  label={text("fromName")}
                  value={form.fromName}
                  disabled={!form.enableMail}
                  onChange={(fromName) => setForm({ ...form, fromName })}
                />
                <F
                  label={text("fromEmail")}
                  value={form.fromEmail}
                  disabled={!form.enableMail}
                  onChange={(fromEmail) => setForm({ ...form, fromEmail })}
                />
              </FieldGroup>
            </FieldSet>
            <section className="flex flex-col gap-3 rounded-lg border p-4">
              <h3 className="font-semibold">{text("test")}</h3>
              <p className="text-sm text-muted-foreground">
                {text("testHint")}
              </p>
              <Input
                value={testEmail}
                disabled={!form.enableMail}
                onChange={(e) => setTestEmail(e.target.value)}
                placeholder={text("testEmail")}
              />
              <Button
                variant="secondary"
                disabled={testing || !form.enableMail || !testEmail.trim()}
                onClick={() => void test()}
              >
                {testing ? (
                  <Spinner data-icon="inline-start" />
                ) : (
                  <Send data-icon="inline-start" />
                )}
                {text("sendTest")}
              </Button>
            </section>
          </aside>
          {form.interaction && <Frequency form={form} text={text} update={interaction=>setForm({...form,interaction})}/>}
        </div>
      )}
    </AdminPage>
  );
}
function F({
  label,
  value,
  onChange,
  type,
  disabled,
}: {
  label: string;
  value: string;
  onChange(v: string): void;
  type?: string;
  disabled: boolean;
}) {
  return (
    <Field>
      <FieldLabel>{label}</FieldLabel>
      <Input
        type={type}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}
type Policy=NonNullable<MailSettings["interaction"]>
const defaults={dailyUserLimit:3,dailySiteLimit:1000,minIntervalHours:2,delayMinutes:10,inactiveDays:90,maxUnreturned:5,backoffHours:[24,72,168,360]}
function Frequency({form,text,update}:{form:MailSettings;text:Text;update:(v:Policy)=>void}){
  const p=form.interaction!
  const limits={dailyUserLimit:[1,100000000],dailySiteLimit:[1,100000000],minIntervalHours:[2,24],delayMinutes:[5,60],inactiveDays:[7,90],maxUnreturned:[1,5]}
  return <fieldset className="col-span-full grid gap-5 border-t pt-5 text-sm" disabled={!form.enableMail}>
    <label className="flex items-center gap-3 font-semibold"><Switch checked={p.enabled} onCheckedChange={enabled=>update({...p,enabled})}/>{text("interaction.title")}</label>
    <div className="flex flex-wrap gap-5">
      {(["comment","post_reply","mention"] as const).map(k=><label key={k} className="flex items-center gap-2">
        <input type="checkbox" checked={p.allowedTypes.includes(k)} onChange={e=>update({...p,allowedTypes:e.target.checked?[...p.allowedTypes,k]:p.allowedTypes.filter(v=>v!==k)})}/>
        {text(`interaction.${k}`)}
      </label>)}
    </div>
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {(Object.keys(limits) as Array<keyof typeof limits>).map(k=><label key={k} className="grid gap-2">
        {text(`interaction.${k}`)}
        <Input type="number" min={limits[k][0]} max={limits[k][1]} value={p[k]||""} onChange={e=>{
          const value=Number(e.target.value)
          const next={...p,[k]:value}
          if(k==="maxUnreturned")next.backoffHours=Array.from({length:Math.min(4,Math.max(0,value-1))},(_,i)=>p.backoffHours[i]??defaults.backoffHours[i])
          update(next)
        }}/>
      </label>)}
    </div>
    {p.backoffHours.length>0&&<div className="grid gap-2">
      {text("interaction.wait")}
      <div className="flex flex-wrap gap-3">{p.backoffHours.map((v,i)=><label key={i} className="flex items-center gap-2">
        #{i+1}<Input className="w-24" type="number" value={v||""} min={p.backoffHours[i-1]??p.minIntervalHours} max={720} onChange={e=>update({...p,backoffHours:p.backoffHours.map((h,j)=>i===j?Number(e.target.value):h)})}/>
      </label>)}</div>
    </div>}
    <div className="flex flex-wrap items-center gap-3">{text("interaction.used")} (UTC) {form.dailyUsed??0} / {p.dailySiteLimit}
      <progress max={p.dailySiteLimit||1} value={form.dailyUsed??0}/>
      <Button variant="outline" type="button" onClick={()=>update({...p,...defaults})}>{text("interaction.reset")}</Button>
    </div>
  </fieldset>
}
function SettingEmpty({ text }: { text: string }) {
  return (
    <Empty className="min-h-64 border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <Mail />
        </EmptyMedia>
        <EmptyTitle>{text}</EmptyTitle>
      </EmptyHeader>
    </Empty>
  );
}
