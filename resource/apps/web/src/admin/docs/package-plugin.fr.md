### Créer une extension

Placez `plugin.json` à la racine du ZIP et le script dans `assets/`. L’exemple cible un thème. Pour un plugin global, utilisez `format: 2`, `target: "global"` sans `theme`, `slot` ni `contract`. Pour la barre latérale standard du thème intégré, utilisez `format: 2`, `target: "slot"`, `slot: "sidebar"`, `contract: 1` sans `theme`.

#### plugin.json

Respectez les valeurs de `theme`, `slot` et `contract`. Les paramètres définis par `fields` sont publics. N’y placez aucun secret.

```json
{{manifest}}
```

#### assets/main.js

Ce module ES cible `official-site` / `sidebar` v1. Même à version égale, l’API peut varier. Consultez la documentation du thème.

```js
{{entry}}
```

### Montage et nettoyage

`settings` contient les réglages de l’extension et `slotSettings` ceux de l’emplacement. Utilisez `signal` pour annuler les tâches. Renvoyez une fonction qui retire les écouteurs et les éléments.

### Installation et débogage

```sh
zip -r plugin.zip plugin.json assets
```

Choisissez le thème, vérifiez et installez le ZIP. Renseignez `message`, activez l’extension et rechargez le site. Une seule extension active par emplacement. Incrémentez `version` après modification. Dans `resource/`, `pnpm build:theme` produit `dist/notice.zip`.
