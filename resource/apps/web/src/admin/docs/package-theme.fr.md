### Créer un thème minimal

Créez ces deux fichiers dans un dossier vide. Le cœur gère GoHTML et l’administration. Cet exemple ne montre que le titre du site public : utilisez un site de test.

#### theme.json

Fixez `format` et `pageMajor` à 1. `id` commence par une lettre minuscule et accepte les minuscules ASCII, chiffres et tirets. `default` est réservé. `fields` définit le formulaire. Les valeurs sont publiques.

```json
{{manifest}}
```

#### assets/main.js

Lisez la page et les réglages. Un thème complet affiche chaque `page.component`. Utilisez des chemins relatifs.

```js
{{entry}}
```

### Déclarer un emplacement

Ajoutez cette propriété. Le thème doit lire `bundle.slots`, charger les extensions et les démonter. Incrémentez `contract` si l’interface change.

```json
"slots": [{ "id": "sidebar", "name": "Sidebar", "contract": 1 }]
```

### Créer et tester le ZIP

```sh
zip -r theme.zip theme.json assets
```

Vérifiez le ZIP, installez le thème, configurez-le et activez-le. Rechargez le site. Relancez la synchronisation si nécessaire. Incrémentez `version` après modification. Dans `resource/`, `pnpm build:theme` produit `dist/official-site.zip`.

### Chemins des pages

- **Navigation**: `/` `/search` `/members` `/links` `/sponsors`
- **Discussions**: `/p/post/:id` `/p/post/:id/:postNo`
- **Catégories**: `/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **Utilisateurs**: `/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **Compte**: `/login` `/reset-password` `/oauth2/consent`
- **Espace personnel**: `/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **Publication et gestion**: `/publish` `/moderation` `/theme-preview`
- **Hors thème**: `/admin` `/admin/*path` `/terms` `/privacy` `/activate`
