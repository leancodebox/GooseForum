### Crea un plugin per uno slot

Inserisci `plugin.json` nella radice dello ZIP e gli script in `assets/`. L’esempio è specifico per un tema. Per i plugin globali usa `format: 2`, `target: "global"` senza `theme`, `slot` e `contract`. Per la barra laterale standard, supportata dal tema integrato, usa `format: 2`, `target: "slot"`, `slot: "sidebar"`, `contract: 1` senza `theme`.

#### plugin.json

Fai corrispondere `theme`, `slot` e `contract` allo slot. Le impostazioni definite da `fields` sono pubbliche: non inserire segreti.

```json
{{manifest}}
```

#### assets/main.js

Questo modulo ES è per `official-site` / `sidebar` v1. A parità di versione altri temi possono avere API diverse. Consulta la documentazione del tema.

```js
{{entry}}
```

### Montaggio e pulizia

`settings` contiene i valori del plugin, `slotSettings` quelli dello slot. Usa `signal` per annullare le attività asincrone. Restituisci una funzione che rimuova i listener e i nodi.

### Installazione e debug

```sh
zip -r plugin.zip plugin.json assets
```

Scegli il tema, verifica e installa lo ZIP, compila `message` e attiva il plugin. Ricarica il sito. È consentito un solo plugin attivo per slot. Incrementa `version` dopo le modifiche. In `resource/`, `pnpm build:theme` genera `dist/notice.zip`.
