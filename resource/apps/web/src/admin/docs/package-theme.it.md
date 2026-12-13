### Crea un tema minimo

Crea questi due file in una cartella vuota. Il sistema gestisce GoHTML e il pannello di amministrazione. Questo esempio mostra solo il titolo del sito pubblico: usa un sito di prova.

**Un ingresso per più pagine.** I modelli del sito caricano la stessa `entry` di `theme.json` tramite `layout/app.gohtml`. Non includere GoHTML. Usa `page.component` e prova ad aprire direttamente home, discussione, accesso, ricerca e pagina di errore. Amministrazione, condizioni d’uso ed esito dell’attivazione dell’account non caricano il tema esterno.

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
