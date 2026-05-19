# Correction IA

Outil de correction orthographique, traduction et reformulation par IA, tournant en arrière-plan sous Windows via des raccourcis clavier globaux.

**Modèle :** `gpt-4.1-mini` (OpenAI) — rapide, précis, économique.

---

## Fonctionnalités

| Raccourci | Action |
|---|---|
| `Ctrl+Alt+Q` | ✍️ Corriger l'orthographe et la grammaire |
| `Ctrl+Alt+D` | 🌍 Traduire FR↔EN automatiquement |
| `Ctrl+Alt+A` | ✨ Reformuler pour rendre le texte plus clair |

**Workflow universel** — fonctionne dans Word, Outlook, navigateur, Slack, Teams, Discord, n'importe où :

```
Sélectionner du texte → Ctrl+C → raccourci → Ctrl+V
```

**Caractéristiques :**
- Exécutable unique (`CorrectionIA.exe`) — aucune installation pour l'utilisateur final
- Tourne silencieusement en arrière-plan (icône dans la barre des tâches)
- Zéro log, zéro donnée écrite sur le disque
- Raccourcis et prompts entièrement configurables via `config.ini`

---

## Structure du projet

```
.
├── main.go          # Code source Go
├── go.mod           # Module et dépendances
├── config.ini       # Configuration (clé API, raccourcis, prompts)
├── COMPILER.bat     # Script de compilation Windows
└── .gitignore
```

---

## Installation & Compilation

### Prérequis

- [Go 1.21+](https://go.dev/dl/) — choisir `go1.x.x.windows-amd64.msi`
- Connexion internet (pour télécharger les dépendances à la première compilation)

### Compiler

```bat
COMPILER.bat
```

Le script installe les dépendances et génère `CorrectionIA.exe` dans le même dossier.

Commande manuelle équivalente :

```bat
go get github.com/atotto/clipboard@latest
go get github.com/getlantern/systray@latest
go mod tidy
go build -ldflags "-H windowsgui" -o CorrectionIA.exe .
```

---

## Configuration

Ouvrez `config.ini` avec le Bloc-notes. Trois sections :

### `[openai]`

```ini
api_key = sk-proj-...   ; votre clé API OpenAI
model   = gpt-4.1-mini  ; modèle à utiliser
```

Obtenez votre clé sur [platform.openai.com/api-keys](https://platform.openai.com/api-keys).

### `[raccourcis]`

```ini
corriger   = ctrl+alt+q
traduire   = ctrl+alt+d
reformuler = ctrl+alt+a
```

**Touches disponibles :** `ctrl` `alt` `shift` `win` + lettre `a-z`, chiffre `0-9`, ou `f1`–`f12`.

Exemples valides : `ctrl+shift+c`, `alt+f9`, `ctrl+alt+1`

### `[prompts]`

```ini
corriger_system   = Tu es un correcteur...
traduire_system   = Tu es un traducteur...
reformuler_system = Tu es un assistant...
```

Modifiez les instructions pour adapter le comportement de l'IA à vos besoins.

> ⚠️ Relancez `CorrectionIA.exe` après chaque modification de `config.ini`.

---

## Utilisation

1. Double-cliquez sur `CorrectionIA.exe`
2. Une icône verte apparaît dans la barre des tâches (zone de notification)
3. Dans n'importe quelle application :
   - Sélectionnez du texte
   - `Ctrl+C` pour copier
   - Appuyez sur le raccourci voulu
   - Attendez 1-2 secondes
   - `Ctrl+V` pour coller le résultat
4. Clic droit sur l'icône → **Quitter** pour arrêter

### Démarrage automatique avec Windows

1. `Win+R` → `shell:startup` → Entrée
2. Créez un raccourci de `CorrectionIA.exe` dans ce dossier

---

## Distribution

Pour distribuer à d'autres personnes, **uniquement ces 2 fichiers** suffisent — aucune installation requise de leur côté :

```
CorrectionIA.exe
config.ini       ← chaque utilisateur entre sa propre clé API
```

---

## Architecture technique

```
main.go
├── Config loader       — parseur INI maison (zéro dépendance externe)
├── OpenAI API          — appels HTTP avec net/http (stdlib)
├── Hotkey loop         — Windows RegisterHotKey via syscall (stdlib)
│   └── thread dédié avec runtime.LockOSThread()
├── System tray         — github.com/getlantern/systray
│   └── icône générée en pur Go (format ICO avec PNG embarqué)
└── Clipboard           — github.com/atotto/clipboard
```

**Dépendances externes :**

| Package | Usage |
|---|---|
| `github.com/atotto/clipboard` | Lecture/écriture presse-papier |
| `github.com/getlantern/systray` | Icône dans la barre des tâches |

Tout le reste utilise la bibliothèque standard Go (`net/http`, `syscall`, `encoding/json`, `image/png`...).

---

## Coût d'utilisation

Le modèle `gpt-4.1-mini` coûte ~$0.40 / million de tokens en entrée.  
Une correction typique (50 mots) ≈ $0.00004 — moins d'un centime pour 25 corrections.  
Avec $5 de crédit OpenAI : largement suffisant pour un usage quotidien intense.

---

## Confidentialité

- Aucun log écrit sur le disque
- Aucune donnée stockée localement (hors `config.ini`)
- Les textes sont envoyés à l'API OpenAI pour traitement — consultez la [politique de confidentialité OpenAI](https://openai.com/policies/privacy-policy) pour les détails

---

## Licence

MIT
