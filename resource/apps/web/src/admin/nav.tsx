import type { ReactNode } from 'react'
import { BadgeCheck, Cpu, FilePenLine, Fingerprint, MapPin, Search, TextQuote } from 'lucide-react'
import { Palette, Puzzle, Server } from 'lucide-react'
import { Bot, Award, FileText, Files, Heart, KeyRound, Link, ListChecks, Mail, Megaphone, Monitor, PanelLeft, PanelsTopLeft, ShieldAlert, ShieldCheck, Tags, Ticket, UserCog, UsersRound, Webhook } from 'lucide-react'
import { AdminPermission } from './access'
import type { AdminTextKey } from './i18n'

export interface AdminNavItem {
  label: AdminTextKey
  beta?: boolean
  url: string
  icon: ReactNode
  permission: AdminPermission | AdminPermission[]
}

export const adminNavGroups: { label?: AdminTextKey; items: AdminNavItem[] }[] = [
  { items: [
    { label: 'dashboard', url: '/admin', icon: <Monitor />, permission: AdminPermission.Admin },
  ] },
  { label: 'navCommunity', items: [
    { label: 'posts', url: '/admin/posts', icon: <FileText />, permission: AdminPermission.TopicsManager },
    { label: 'categories', url: '/admin/categories', icon: <Tags />, permission: [AdminPermission.TopicsManager, AdminPermission.RoleManager] },
    { label: 'announcement', url: '/admin/settings/announcement', icon: <Megaphone />, permission: AdminPermission.PageManager },
    { label: 'sensitive', url: '/admin/settings/sensitive-words', icon: <ShieldAlert />, permission: AdminPermission.SiteManager },
    { label: 'aiSummary', url: '/admin/settings/topic-summary', icon: <TextQuote />, permission: AdminPermission.Admin },
  ] },
  { label: 'navUsers', items: [
    { label: 'users', url: '/admin/users', icon: <UserCog />, permission: AdminPermission.UserManager },
    { label: 'roles', url: '/admin/roles', icon: <ShieldCheck />, permission: AdminPermission.RoleManager },
    { label: 'accessGroups', url: '/admin/access-groups', icon: <UsersRound />, permission: AdminPermission.RoleManager },
    { label: 'badges', url: '/admin/badges', icon: <Award />, permission: AdminPermission.SiteManager },
    { label: 'registrationInvitations', url: '/admin/registration-invitations', icon: <Ticket />, permission: AdminPermission.UserManager },
  ] },
  { label: 'navOperations', items: [
    { label: 'links', url: '/admin/links', icon: <Link />, permission: AdminPermission.PageManager },
    { label: 'sponsors', url: '/admin/sponsors', icon: <Heart />, permission: AdminPermission.PageManager },
    { label: 'resources', url: '/admin/files/resources', icon: <Files />, permission: AdminPermission.SiteManager },
  ] },
  { label: 'navAppearance', items: [
    { label: 'siteChrome', url: '/admin/settings/site-chrome', icon: <PanelLeft />, permission: AdminPermission.SiteManager },
    { label: 'siteThemes', url: '/admin/themes', icon: <Palette />, permission: AdminPermission.Admin },
    { label: 'plugins', url: '/admin/plugins', icon: <Puzzle />, permission: AdminPermission.Admin, beta: true },
    { label: 'templateManagement', url: '/admin/settings/templates', icon: <FileText />, permission: AdminPermission.SiteManager },
  ] },
  { label: 'navSite', items: [
    { label: 'siteInfo', url: '/admin/settings/site-info', icon: <PanelsTopLeft />, permission: AdminPermission.SiteManager },
    { label: 'seo', url: '/admin/settings/seo', icon: <Search />, permission: AdminPermission.SiteManager },
    { label: 'registrationAgreements', url: '/admin/settings/registration-agreements', icon: <FileText />, permission: AdminPermission.SiteManager },
    { label: 'mail', url: '/admin/settings/mail', icon: <Mail />, permission: AdminPermission.SiteManager },
  ] },
  { label: 'communityRules', items: [
    { label: 'security', url: '/admin/settings/security', icon: <ShieldCheck />, permission: AdminPermission.SiteManager },
    { label: 'posting', url: '/admin/settings/posting', icon: <FilePenLine />, permission: AdminPermission.SiteManager },
    { label: 'trust', url: '/admin/settings/trust', icon: <BadgeCheck />, permission: AdminPermission.Admin },
    { label: 'ipLocation', url: '/admin/settings/ip-location', icon: <MapPin />, permission: AdminPermission.SiteManager },
  ] },
  { label: 'navIntegrations', items: [
    { label: 'aiServices', url: '/admin/ai/providers', icon: <Cpu />, permission: AdminPermission.Admin },
    { label: 'oauthLogin', url: '/admin/settings/oauth', icon: <KeyRound />, permission: AdminPermission.SiteManager },
    { label: 'oidcProvider', url: '/admin/settings/oidc-provider', icon: <Fingerprint />, permission: AdminPermission.SiteManager },
    { label: 'agent', url: '/admin/settings/agent', icon: <Bot />, permission: AdminPermission.SiteManager },
    { label: 'httpNotify', url: '/admin/settings/http-notify', icon: <Webhook />, permission: AdminPermission.SiteManager },
  ] },
  { label: 'navSystem', items: [
    { label: 'clusterNodes', url: '/admin/cluster', icon: <Server />, permission: AdminPermission.Admin },
    { label: 'fileStorage', url: '/admin/settings/storage', icon: <Files />, permission: AdminPermission.SiteManager },
    { label: 'authLogs', url: '/admin/auth-logs', icon: <ListChecks />, permission: AdminPermission.UserManager },
    { label: 'records', url: '/admin/opt-records', icon: <ListChecks />, permission: AdminPermission.Admin },
  ] },
]
