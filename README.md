<p align="center">
  <img src="assets/mark.svg" width="82" height="82" alt="">
</p>

# Velox 1.8.0

[English](README.en.md)

Velox est une application de bureau portable pour Windows 10 et 11 x64. Elle mesure la latence au repos et pendant les transferts, puis permet de tester l’effet d’une priorité réseau sur une application ouverte.

**[Télécharger Velox.exe pour Windows 10 et 11 x64](https://github.com/axl01mng/Velox/releases/latest/download/Velox.exe)** · [Empreinte SHA-256](https://github.com/axl01mng/Velox/releases/latest/download/SHA256.txt) · [Notes de version](https://github.com/axl01mng/Velox/releases/latest)

![Tableau de bord de Velox : débits, ping, gigue et latence en direct](docs/accueil-fr.png)

| Focus sur un jeu | Rapport de session | Heures difficiles |
| --- | --- | --- |
| ![Choix du jeu prioritaire et des envois à limiter](docs/focus-fr.png) | ![Courbe, pics et cause probable après une partie](docs/session-fr.png) | ![Une semaine de mesures, heure par heure](docs/heures-fr.png) |

Ces images montrent des données de démonstration.

Velox s’ouvre dans sa propre fenêtre, avec une icône dans la barre des tâches. L’application utilise le composant [Microsoft Edge WebView2](https://developer.microsoft.com/microsoft-edge/webview2/), généralement déjà présent sur Windows. Si nécessaire, Velox propose son installation. Chaque publication depuis la 1.5.0 fournit une attestation de provenance signée par GitHub. Windows peut indiquer « Éditeur inconnu » car l’exécutable n’a pas de certificat Authenticode.

## Utilisation

1. Lancez `Velox.exe` depuis un dossier personnel. Un deuxième lancement ramène la fenêtre existante au premier plan.
2. Choisissez **Lancer un test**. Le bilan compare le ping au repos, en réception et en envoi.
3. Dans **Focus**, sélectionnez une application ouverte. Choisissez une durée et vérifiez les programmes dont vous souhaitez limiter les envois.
4. Cliquez sur **Activer le Focus** puis validez la demande de Windows. Pour arrêter la session, cliquez sur **Arrêter le Focus** ou quittez complètement l’application ciblée.
5. Pour mesurer l’effet d’un boost, ouvrez **Historique → Comparer**. Pour un jeu, contrôlez également son propre indicateur de latence sur le même serveur.

**Réduire la fenêtre** laisse le Focus actif. **Fermer la fenêtre** demande confirmation si une priorité est active, puis arrête la session. Si vous activez **Rester actif après la fermeture** dans les paramètres, la croix cache seulement la fenêtre : l’icône près de l’horloge permet alors de la rouvrir ou de quitter. Les touches Ctrl + 1 à 4 ouvrent les différentes vues. Ctrl + virgule ouvre les paramètres.

La disposition s’adapte à la taille de la fenêtre. Les commandes restent visibles quand vous la réduisez. Dans **Focus**, utilisez les flèches en bas de la liste pour changer de page ou tapez le nom du programme. Dans **Historique**, seul le tableau des résultats défile. À un niveau de zoom très élevé, un défilement de secours préserve l’accès aux commandes.

Pour passer de Velox 1.4.x à la 1.8.0, arrêtez la session en cours, quittez Velox et remplacez `Velox.exe`. Depuis la 1.5.0, utilisez **Version et mises à jour**.

Pour passer de la version 1.3 à la version 1.4, arrêtez le boost, fermez les anciens onglets et attendez environ trois minutes. Le profil de l’application est séparé de celui du navigateur. Vous pouvez exporter vos anciens résultats en CSV depuis la version 1.3 avant de la quitter.

Le profil **Ping minimal** peut diminuer les pics de latence quand des envois concurrents saturent la ligne. Le gain dépend du trafic et de la prise en charge des règles de qualité de service par le réseau. Velox ne garantit aucune baisse de ping.

Le [guide Windows](LISEZ-MOI.txt) détaille les profils, les limites, le mode de réduction des animations et le retrait des règles.

## Comprendre sa connexion

- **Note de A à F.** Le bilan d’un test complet note la hausse du ping pendant les transferts : A sous 15 ms, B sous 30, C sous 60, D sous 120, E sous 250, F au-delà. Un test trop court pour conclure ne reçoit pas de bonne note. **Copier** place le bilan dans le presse-papiers.
- **D’où vient le problème ?** Pendant un test complet et pendant les sessions, Velox interroge aussi votre box. Si elle ralentit en même temps qu’Internet, le problème vient de chez vous, souvent du Wi-Fi. Si elle reste rapide, il vient de la ligne ou du fournisseur. Velox ne conclut pas quand la box ignore les pings ou derrière certains VPN.
- **Heures difficiles.** Dans **Historique → Heures**, activez le suivi pour mesurer la connexion une fois par minute pendant plusieurs jours. Velox montre ensuite les heures où elle se dégrade et si la box était en cause. Le suivi fonctionne tant que Velox est ouvert et ignore les moments où ce PC utilise lui-même la ligne. Le résumé se copie pour votre fournisseur d’accès.
- **Conseils adaptés.** Les conseils tiennent compte du type de connexion indiqué par Windows : Wi-Fi, Ethernet, réseau mobile ou VPN.
- **Rapport de session.** Pendant un boost ou un Focus, Velox mesure la latence une fois par seconde, même fenêtre réduite. À la fin, le rapport donne la médiane, les pics, les pertes et le pire moment. Retrouvez les 20 derniers dans **Historique → Sessions**, où vous pouvez aussi désactiver cette mesure.
- **Cause des pics.** Le rapport compare chaque moment difficile au trafic de ce PC et à la réponse de la box. **Pires moments** indique s’il s’agit plutôt d’un gros envoi, d’une grosse réception, du Wi-Fi ou de la ligne. Cette cause reste une estimation : Velox compte les données du PC entier, sans savoir quel programme les envoie.
- **Wi-Fi.** Dans **Optimisation → Conseil réseau** ou dans le bilan d’un test, **Wi-Fi** affiche le signal en direct, la bande utilisée et un conseil. Déplacez-vous avec le PC pour comparer les endroits.
- **Dossier pour le fournisseur.** **Historique → Exporter** crée une page à imprimer ou à enregistrer en PDF : débits comparés à ceux de votre offre, ping, heures difficiles et coupures. Elle utilise les tests complets lancés sans boost et ne cite aucun programme.
- **Analyser le trafic.** Depuis **Optimisation** ou **Focus**, Velox observe la connexion pendant 10 secondes et montre quels programmes envoient des données. Vous pouvez limiter ceux qui gênent, jusqu’à quatre en plus des services reconnus. Pendant un Focus, l’analyse vérifie aussi que Windows marque les paquets de l’application prioritaire. Si un jeu reconnu est en cours de partie, elle mesure le délai vers son serveur, lorsque celui-ci répond aux pings.
- **Comparatif guidé.** Velox mesure la latence sans boost, deux fois avec, puis sans. Il annonce un gain seulement si l’écart dépasse les variations normales de la connexion. Lancez d’abord l’envoi qui vous gêne d’habitude.

## Pendant que vous jouez

- **Icône près de l’horloge.** Elle affiche la latence en direct. Un clic ouvre Velox, un clic droit permet d’arrêter la session ou de quitter. Windows peut la ranger derrière la petite flèche : faites-la glisser sur la barre des tâches pour la garder visible.
- **Focus proposé.** Quand un jeu reconnu démarre, Velox propose le Focus dans sa fenêtre, ou par une notification si elle est réduite. Rien ne s’active sans votre accord.
- **Vos propres jeux.** Velox reconnaît 49 jeux. Pour ajouter n’importe quel programme, choisissez-le dans **Focus** et activez **Proposer au lancement**. Vous pouvez aussi désactiver la proposition pour un jeu précis. Velox retient la durée et la limitation choisies pour chacun.
- **Lancer avec Windows.** Cette option, désactivée au départ, démarre Velox caché près de l’horloge. Aucun test ne se lance tant que vous n’ouvrez pas la fenêtre.
- **Rapport prêt.** Une notification résume la session quand elle se termine pendant que la fenêtre est réduite.

L’icône et les propositions sont activées au départ. Vous pouvez les désactiver dans **Paramètres → Application**, où se trouve aussi le choix de la langue, français ou anglais.

## Mises à jour et provenance

Le bouton aux deux flèches en haut à droite ouvre **Version et mises à jour**. La recherche automatique est activée par défaut. Velox demande la dernière version stable à GitHub une fois par jour lorsque la fenêtre est ouverte et qu’aucun test ni boost n’est actif. Une proposition en attente est revalidée au prochain lancement. **Vérifier** lance une recherche immédiate. Vous pouvez désactiver la recherche automatique dans cette même fenêtre. GitHub reçoit l’adresse IP de la connexion. Les mesures réseau et la liste des programmes restent hors de cette requête.

1. Cliquez sur **Mettre à jour** et terminez tout test ou session en cours.
2. Choisissez **Installer et quitter**. Velox vérifie la signature de provenance, le numéro de version et l’empreinte SHA-256 avant de remplacer le fichier. En cas d’échec de la vérification, l’installation est bloquée.
3. Rouvrez l’exécutable au même emplacement. L’ancien reste disponible avec le suffixe de sa version et l’extension `.bak`. Une installation dans un dossier personnel accessible en écriture sur un disque NTFS est recommandée.

Pour contrôler un premier téléchargement avec une version récente de [GitHub CLI](https://cli.github.com/), placez-vous dans le dossier du fichier et exécutez la commande suivante.

```powershell
gh attestation verify Velox.exe --repo axl01mng/Velox --signer-workflow axl01mng/Velox/.github/workflows/windows-release.yml
```

[Preuve Sigstore de la dernière publication](https://github.com/axl01mng/Velox/releases/latest/download/Velox.sigstore.json) · [Attestations du projet](https://github.com/axl01mng/Velox/attestations)

### Signature du code

L’exécutable n’a pas de certificat Authenticode, d’où l’avertissement « Éditeur inconnu » de Windows. Chaque publication est compilée par GitHub Actions à partir du code public de ce dépôt. Le responsable du projet, [axl01mng](https://github.com/axl01mng), lance chaque compilation et publie chaque version à la main. Le fichier publié doit être identique, octet par octet, au binaire préparé à l’avance.

## Compiler depuis les sources

Installez [Go](https://go.dev/dl/) 1.27.3 ou ultérieur et [Node.js](https://nodejs.org/) 22 ou ultérieur avec npm. Dans le dossier du dépôt, exécutez les commandes suivantes.

```sh
npm ci
npm test
npm run windows
```

Le fichier `dist/Velox.exe` contient l’interface et ses ressources. Vous pouvez le compiler depuis Windows, Linux ou macOS. Pour exécuter le programme, utilisez Windows x64. La compilation locale produit un exécutable non signé.

- `npm run build` génère le dossier `site/` intégré par Go. Lancez cette commande avant tout appel direct à `go test` ou à `go build`.
- `npm test` reconstruit l’interface et lance les tests JavaScript et Go. Les tests simulent les opérations privilégiées et les réponses ICMP.
- Après la compilation, `python tests/layout.py` contrôle la visibilité des commandes et la pagination avec Playwright pour Python et Chromium. Le test simule la fenêtre Windows. Ajoutez `guided` pour le comparatif guidé, `background` pour le diagnostic de la box, le suivi et les propositions de jeu, `extras` pour vos jeux, les causes des pics, le Wi-Fi et le dossier, ou `english` pour toute l’interface anglaise.
- `python tools/captures.py` refait les images de `docs/` avec des données inventées.
- Les textes s’écrivent en français dans `web/`. Leur traduction se trouve dans `web/en.json`. La compilation s’arrête et indique les textes sans traduction. Côté Go, `say("…", "…")` reçoit les deux langues.
- `npm run release -- 1.7.0` prépare une version : numéro, ressources Windows, documentation et binaire de référence compilé avec la version de Go du workflow. Cette commande ne commite et ne publie rien.
- `npm run winget` prépare les fichiers winget de la version publiée dans `dist/winget`, sans les envoyer. La commande demande un fichier `LICENSE`.
- `npm run windows` reconstruit l’interface et compile l’exécutable x64. Les ressources d’icône et de manifeste sont incluses dans `rsrc_windows_amd64.syso`. Après modification de `winres/`, régénérez ce fichier avec `go-winres make --arch amd64` (version 0.3.3).

## Fonctionnement et confidentialité

La fenêtre Windows charge les ressources intégrées au fichier exécutable. Wails assure la communication entre l’interface et le code Go sans ouvrir de serveur web local. Velox demande une élévation de privilèges pour appliquer les règles temporaires de Windows PowerShell et NetQos. Après un arrêt brutal, redémarrez Windows si une règle reste active.

L’analyse du trafic demande une autorisation distincte. Elle utilise `pktmon`, intégré à Windows 10 version 2004 et à Windows 11. Velox lit les 128 premiers octets de chaque paquet pour compter les données par programme, puis supprime la capture. Seuls les noms des programmes et leurs débits sont transmis à la fenêtre. Rien n’est envoyé sur Internet.

Les mesures utilisent Cloudflare. Windows tente un ping ICMP vers `1.1.1.1` et peut utiliser une requête HTTP vers `speed.cloudflare.com` si nécessaire. Cloudflare reçoit l’adresse IP du client. Le test complet maintient quatre transferts pendant environ trois secondes par sens. Il utilise jusqu’à 270 Mo de données utiles selon le débit. Sur une connexion au volume limité, activez **Limiter les données** dans les paramètres pour rester sous 20 Mo. Si la fenêtre est fermée pendant une session, son rapport attend dans `%LOCALAPPDATA%\Velox\rapport.json` jusqu’au lancement suivant. L’historique, les rapports et les réglages restent dans le profil WebView2 de Velox sous `%LOCALAPPDATA%\Velox\WebView2`. Les noms des applications ouvertes sont traités sur le PC.

Velox envoie aussi quelques pings en dehors des tests. Vous pouvez désactiver chaque fonction :

| Fonction | Destination | Fréquence | Au départ |
| --- | --- | --- | --- |
| Latence en direct, quand la vue d’ensemble est visible | `1.1.1.1` | un toutes les 2 secondes environ | activée |
| Icône près de l’horloge | `1.1.1.1` | un toutes les 5 secondes | activée |
| Mesure pendant une session | `1.1.1.1` et votre box | un par seconde | activée |
| Suivi des heures difficiles | `1.1.1.1` et votre box | cinq par minute | désactivé |
| Analyse du trafic, si un jeu ou l’application du Focus échange avec un serveur | serveur de jeu | cinq au plus par analyse | à votre demande |

Pendant une session, Velox lit aussi les compteurs de données de Windows pour expliquer les pics : ce sont deux totaux, envoi et réception, sans détail par programme. La fenêtre Wi-Fi lit le signal, la bande et le débit de la liaison. Elle ne lit pas le nom du réseau. Tant qu’elle est ouverte, elle envoie un ping par seconde à la box.

L’adresse du serveur de jeu n’est ni affichée ni conservée. Le suivi garde 14 jours de mesures dans `%LOCALAPPDATA%\Velox\suivi.json`, que **Effacer** supprime. Le choix de la langue se trouve dans `langue.txt`, au même endroit.

## Désinstaller

Si vous avez activé **Lancer avec Windows**, désactivez d’abord cette option dans **Paramètres → Application**. Quittez Velox, supprimez `Velox.exe` et ses anciennes versions `.bak`, puis le dossier `%LOCALAPPDATA%\Velox` pour effacer l’historique et les réglages. Velox n’installe aucun service.

## Repères dans le dépôt

| Emplacement | Rôle |
| --- | --- |
| `web/` | Interface, animations, graphique et mesures HTTP |
| `assets/` | Visuels, catalogue, polices et licences des composants |
| `main_windows.go`, `ping_windows.go` | Lancement, détection des applications et ping ICMP |
| `desktop.go`, `desktop_windows.go` | Fenêtre Windows, dialogue de sauvegarde et commandes Wails |
| `policy.go`, `session.go`, `common.go` | Validation, règles réseau et sessions |
| `monitor.go`, `link.go` | Rapport de session et type de connexion |
| `router.go`, `hours.go` | Diagnostic de la box et suivi des heures difficiles |
| `tray.go`, `tray_windows.go`, `background.go` | Icône près de l’horloge et propositions de Focus |
| `cause.go`, `wifi.go`, `wifi_windows.go` | Causes des pics et état du Wi-Fi |
| `startup.go`, `startup_windows.go` | Lancement avec Windows |
| `web/games.js`, `web/dossier.js` | Vos jeux et dossier pour le fournisseur |
| `language.go`, `web/en.json`, `tools/translate.mjs` | Version anglaise |
| `inspect.go`, `inspect_windows.go` | Analyse du trafic et vérification du marquage |
| `update.go`, `update_windows.go`, `replace.go` | Détection des versions, téléchargement et remplacement avec sauvegarde |
| `provenance.go`, `signing/` | Validation de la signature et racines publiques Sigstore |
| `preview.go` | Aperçu hors Windows sans accès aux processus locaux |
| `tests/`, `*_test.go` | Tests automatisés, lancés à chaque envoi sur `main` |
| `tools/release.mjs`, `tools/winget.mjs` | Préparation d’une version et des fichiers winget |
| `tools/captures.py`, `docs/` | Images de cette page |

Sur Linux ou macOS, après `npm run build`, la commande `go run .` démarre l’aperçu web sur le port 3000 de toutes les interfaces réseau. Utilisez un réseau de confiance. Pour proposer les téléchargements personnalisés, le serveur d’aperçu attend une archive de distribution `../release/base.zip` contenant le dossier `Velox/` sans profil utilisateur. Cette archive est facultative pour tester le panneau ou compiler la version Windows.
