### Crea un tema minimo

Crea questi due file in una cartella vuota. Il sistema gestisce GoHTML e il pannello di amministrazione. Questo esempio mostra solo il titolo del sito pubblico: usa un sito di prova.

#### theme.json

Imposta `format` e `pageMajor` a 1. Inizia `id` con una lettera minuscola e usa solo minuscole ASCII, cifre e trattini. `default` è riservato. `fields` definisce il modulo. I valori sono pubblici.

```json
{{manifest}}
```

#### assets/main.js

Leggi la pagina e le impostazioni. Un tema completo gestisce ogni `page.component`. Usa percorsi relativi.

```js
{{entry}}
```

### Dichiara uno slot

Aggiungi questa proprietà. Il tema deve leggere `bundle.slots`, caricare e smontare i plugin. Incrementa `contract` se cambia l’interfaccia.

```json
"slots": [{ "id": "sidebar", "name": "Sidebar", "contract": 1 }]
```

### Crea e prova il pacchetto

```sh
zip -r theme.zip theme.json assets
```

Verifica lo ZIP, installa, configura e attiva il tema. Ricarica il sito. Ripeti la sincronizzazione se necessario. Incrementa `version` dopo le modifiche. In `resource/`, `pnpm build:theme` genera `dist/official-site.zip`.

### Percorsi delle pagine

- **Navigazione**: `/` `/search` `/members` `/links` `/sponsors`
- **Discussioni**: `/p/post/:id` `/p/post/:id/:postNo`
- **Categorie**: `/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **Utenti**: `/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **Account**: `/login` `/reset-password` `/oauth2/consent`
- **Area personale**: `/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **Pubblicazione e gestione**: `/publish` `/moderation` `/theme-preview`
- **Fuori dal tema**: `/admin` `/admin/*path` `/terms` `/privacy` `/activate`
