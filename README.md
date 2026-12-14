# DataDex

Un site web d'agrégation de jeux vidéo développé en Go (sans dépendance externe, bibliothèque standard uniquement).
DataDex unifie les jeux de trois APIs publiques  **FreeToGame**, **CheapShark** et **Steam**  au sein d'un catalogue unique : recherche, filtres combinables, tri, comparaison, découverte aléatoire, export CSV et graphiques SVG calculés côté serveur.

Projet réalisé dans le cadre du module **Développement Web & Consommation d'API (B1 Cyber et B1 Info)**. 

---

## 1. Démarrage rapide

**Prérequis :** [Go](https://go.dev/dl/) **1.22 ou supérieur** : aucune dépendance externe, bibliothèque standard uniquement.

```bash
# Lancer le serveur web
go run .
# Le site est disponible sur http://localhost:8080
```

Variables d'environnement optionnelles :
* `PORT` : Port d'écoute (par défaut `8080`).
* `STEAM_API_KEY` : Optionnel. Le site fonctionne à 100% sans clé grâce aux routes publiques du store Steam.

Les logs (requêtes HTTP, erreurs, panics) sont écrits sur stderr **et** dans `data/datadex.log`.

---

## 2. Routes disponibles

| Méthode & Route | Description |
|---|---|
| `GET /` | Page d'accueil : chiffres clés, gratuit/payant, plateformes, meilleures offres du moment |
| `GET /catalog` | Catalogue complet : recherche insensible à la casse, filtres combinables, tri, pagination (10/20/30) |
| `GET /game/{id}` | Fiche détaillée d'un jeu avec bouton d'ajout/retrait de favoris et formulaire de comparaison |
| `GET /favorites` | Liste des jeux enregistrés en favoris |
| `POST /favorites/add` | Ajout d'un favori |
| `POST /favorites/remove` | Retrait d'un favori |
| `GET /discovery` ou `GET /decouverte` | **Bonus M3** : Sélectionne et affiche un jeu tiré au hasard (`math/rand/v2`) |
| `GET /statistics` ou `GET /statistiques` | **Bonus M6** : Graphique en barres et courbe SVG d'évolution annuelle avec phrases explicatives chiffrées |
| `GET /export.csv` | **Bonus M5** : Export CSV téléchargeable respectant exactement les filtres actifs du catalogue |
| `GET /comparer?a=<id>&b=<id>` | **Bonus M4** : Comparateur côte à côte de deux jeux avec surbrillance de la différence |
| `GET /api/elements` | **Bonus M8** : API publique JSON du catalogue |
| `GET /about` | Présentation du projet, sources, équipe et choix techniques |

Chaque page supporte le paramètre de langue bilingue : `?lang=fr` ou `?lang=en` (**Bonus M9**).

---

## 3. API externes utilisées et endpoints exploités

DataDex agrège trois APIs REST publiques retournant du JSON. Toutes les données sont ensuite fusionnées dans un format commun (`internal/models.Game`) : recherche, filtres, tri et pagination sont implémentés en Go, sans jamais déléguer aux paramètres des APIs.

### FreeToGame : jeux free-to-play (sans clé)

| Endpoint | Description |
|---|---|
| `GET https://www.freetogame.com/api/games` | Collection complète des jeux gratuits : titre, genre, plateforme, éditeur, date de sortie, miniature |

### CheapShark : prix et promotions (sans clé)

| Endpoint | Description |
|---|---|
| `GET https://www.cheapshark.com/api/1.0/deals?pageSize=N&pageNumber=N` | Offres paginées : prix soldé, prix initial, remise, boutique, date de sortie |
| `GET https://www.cheapshark.com/api/1.0/deals?title=...&pageSize=N` | Offres correspondant à un titre recherché |
| `GET https://www.cheapshark.com/api/1.0/stores` | Liste des boutiques (Steam, GOG…) pour nommer les magasins |

### Steam : catalogue détaillé (sans clé ; `STEAM_API_KEY` optionnelle)

| Endpoint | Description |
|---|---|
| `GET https://store.steampowered.com/api/storesearch/?term=...&cc=us&l=en` | Recherche d'apps par nom : identifiant, prix en centimes, plateformes, image |
| `GET https://store.steampowered.com/api/appdetails?appids=ID&cc=us` | Fiche détaillée d'une app : date de sortie, genres, plateformes, illustration |

Les endpoints officiels `api.steampowered.com` (ISteamApps, IStoreService) sont soumis à clé : le site reste fonctionnel à 100% sans clé grâce aux endpoints publics du store, et la clé n'est jamais loggée ni exposée.

---

## 4. Documentation de l'API (`GET /api/elements`)  Bonus M8

Votre site publie une API REST au format JSON consommable par des clients externes.

### Paramètres acceptés (Query String)
* `q` (string, max 100 car.) : Recherche dans le titre et le nom de boutique.
* `platform` (string) : Filtre par plateforme (ex: `Windows`, `PC (Windows)`).
* `price` (string) : `free` ou `paid`.
* `min` / `max` (float) : Intervalle de prix.
* `sort` (string) : `title`, `title_desc`, `price_asc`, `price_desc`, `discount`, `release`.
* `page` (int) : Numéro de page (défaut : 1).
* `perPage` (int) : Éléments par page (`10`, `20`, `30` ; défaut : 20).

### Codes de statut HTTP
* `200 OK` : Requête réussie, renvoie le résultat JSON avec métadonnées de pagination.
* `400 Bad Request` : Paramètre invalide (ex: recherche > 100 caractères, nombre malformé) avec corps `{"erreur":"paramètre invalide"}`.
* `502 Bad Gateway` : Données de l'API en amont indisponibles avec corps `{"erreur":"service indisponible"}`.

### Exemple de réponse JSON (`GET /api/elements?q=portal&perPage=2`)
```json
{
  "total": 2,
  "page": 1,
  "pages": 1,
  "elements": [
    {
      "id": "steam-400",
      "title": "Portal",
      "platform": "Windows",
      "store": "Steam",
      "price": 9.99,
      "original_price": 9.99,
      "is_free": false,
      "discount": 0,
      "release_date": "2007-10-10",
      "source": "steam"
    },
    {
      "id": "steam-620",
      "title": "Portal 2",
      "platform": "Windows",
      "store": "Steam",
      "price": 9.99,
      "original_price": 19.99,
      "is_free": false,
      "discount": 50,
      "release_date": "2011-04-19",
      "source": "steam"
    }
  ]
}
```

---

## 5. Détail des Bonus Réalisés

### Bonus 1 (TP Bonus Généraliste  M1 à M10)
* **M1  Thème clair et sombre sans JavaScript** : Le CSS définit des variables sous `:root` pour le thème clair et utilise `@media (prefers-color-scheme: dark)` pour adapter automatiquement toutes les couleurs au réglage de l'appareil de l'utilisateur.
* **M2  Accessibilité** :
  * Navigation au clavier intégrale (Tab) avec styles `:focus` visibles et skip-link.
  * Attributs `alt` sur toutes les images.
  * Formulaires avec balises `<label for="...">` explicites.
  * **Mesure du contraste texte/fond** : mesuré via l'outil officiel *WebAIM Contrast Checker* :
    * Mode clair : `#2a2620` sur `#faf7f0` donne un ratio de **12.8:1** (conforme WCAG AAA > 7:1).
    * Mode sombre : `#f4f1ea` sur `#171a1e` donne un ratio de **14.5:1** (conforme WCAG AAA).
* **M3  Page Découverte** : accessible via `/discovery` et `/decouverte`, tire un jeu au sort avec `rand.IntN()` (`math/rand/v2`). Protégé contre les paniques si la liste est vide.
* **M4  Le Comparateur** : `GET /comparer?a=...&b=...`. Formulaire "Comparer avec..." sur la fiche détail. 
  * *Gestion de `a == b`* : Si les deux identifiants sont identiques, les deux colonnes affichent le même jeu avec une mention informative que les éléments comparés sont identiques.
* **M5  Export CSV** : `GET /export.csv` avec `Content-Disposition: attachment; filename="selection.csv"`. Conserve exactement les filtres actifs.
* **M6  Page Statistiques** : contient un diagramme en barres et une **courbe SVG d'évolution temporelle** (`<polyline points="...">`) avec gestion de l'inversion de l'axe Y en Go, accompagnée d'une phrase de synthèse chiffrée sous chaque graphique.
* **M7  Durcissement** : Middlewares de sécurité (CSP, nosniff, no-referrer), limitation stricte de la recherche à 100 caractères (renvoie HTTP 400 au-delà) et aucune fuite technique dans les pages d'erreur.
* **M8  Site devenu API** : Route `GET /api/elements` (voir section 3).
* **M9  Bilingue Anglais / Français** : Paramètre `?lang=en` / `?lang=fr` conservé sur toute la navigation et les filtres.
* **M10  Tests automatisés** : Tests unitaires tabulaires pour les filtres, la recherche et la pagination.

---

## 6. Comment tester et vérifier le projet

### Exécuter la suite de tests automatisés
```bash
# Vérifier la propreté du code
go fmt ./...
go vet ./...

# Lancer l'intégralité des tests automatisés
go test -v ./...
```
