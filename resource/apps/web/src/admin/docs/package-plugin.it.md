### Crea un plugin per uno slot

Metti `plugin.json` nella radice dello ZIP e lo script in `assets/`. Il tema integrato non ha slot. Senza una selezione, l’esempio usa la barra laterale del tema esterno di esempio.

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
