<p align="center">
  <img src="assets/mark.svg" width="82" height="82" alt="">
</p>

# Velox 1.3

Velox est un tableau de bord réseau portable pour Windows 10 et 11 x64. Il mesure la latence au repos et pendant les transferts, puis permet de tester l’effet d’une priorité réseau sur une application ouverte.

**[Télécharger Velox.exe pour Windows 10 et 11 x64](https://github.com/axl01mng/Velox/releases/download/v1.3.0/Velox.exe)** · [Empreinte SHA-256](https://github.com/axl01mng/Velox/releases/download/v1.3.0/SHA256.txt) · [Notes de version](https://github.com/axl01mng/Velox/releases/tag/v1.3.0)

L’application est portable. Lancez directement le fichier téléchargé, sans installation. L’exécutable est non signé, Windows peut donc afficher un avertissement d’éditeur inconnu.

## Utilisation

1. Lancez `Velox.exe` depuis un dossier personnel. Le tableau de bord s’ouvre dans le navigateur.
2. Choisissez **Lancer un test**. Le bilan compare le ping au repos, en réception et en envoi.
3. Dans **Focus**, sélectionnez une application ouverte. Choisissez une durée et vérifiez les programmes dont vous souhaitez limiter les envois.
4. Cliquez sur **Activer le Focus** puis validez la demande de Windows. Pour arrêter la session, cliquez sur **Arrêter le Focus** ou quittez complètement l’application ciblée.
5. Pour vérifier le résultat, comparez deux tests complets dans les mêmes conditions, avec et sans priorité. Pour un jeu, contrôlez également son propre indicateur de latence sur le même serveur.

Le profil **Ping minimal** peut diminuer les pics de latence quand des envois concurrents saturent la ligne. Le gain dépend du trafic et de la prise en charge des règles de qualité de service par le réseau. Velox ne garantit aucune baisse de ping.

Le [guide Windows](LISEZ-MOI.txt) détaille les profils, les limites, le mode de réduction des animations et le retrait des règles.

## Compiler depuis les sources

Installez [Go](https://go.dev/dl/) 1.23 ou ultérieur et [Node.js](https://nodejs.org/) 22 ou ultérieur avec npm. Dans le dossier du dépôt, exécutez les commandes suivantes.

```sh
npm ci
npm test
npm run windows
```

Le fichier `dist/Velox.exe` contient l’interface et ses ressources. Vous pouvez le compiler depuis Windows, Linux ou macOS. Pour exécuter le programme, utilisez Windows x64. La compilation locale produit un exécutable non signé.

- `npm run build` génère le dossier `site/` intégré par Go. Lancez cette commande avant tout appel direct à `go test` ou à `go build`.
- `npm test` reconstruit l’interface et lance les tests JavaScript et Go. Les tests simulent les opérations privilégiées et les réponses ICMP.
- `npm run windows` reconstruit l’interface et compile l’exécutable x64. Les ressources d’icône et de manifeste sont incluses dans `rsrc_windows_amd64.syso`. Après modification de `winres/`, régénérez ce fichier avec `go-winres make --arch amd64` (version 0.3.3).

## Fonctionnement et confidentialité

L’application Windows sert le panneau sur l’interface locale du PC. Elle demande une élévation de privilèges pour appliquer les règles temporaires de Windows PowerShell et NetQos. Après un arrêt brutal, redémarrez Windows si une règle reste active.

Les mesures utilisent Cloudflare. Windows tente un ping ICMP vers `1.1.1.1` et peut utiliser une requête HTTP vers `speed.cloudflare.com` si nécessaire. Cloudflare reçoit l’adresse IP du client. Le test complet utilise jusqu’à 20 Mo de données utiles. L’historique reste dans le navigateur. Les noms des applications ouvertes sont traités sur le PC.

## Repères dans le dépôt

| Emplacement | Rôle |
| --- | --- |
| `web/` | Interface, animations, graphique et mesures HTTP |
| `assets/` | Visuels, catalogue, polices et licences des composants |
| `main_windows.go`, `ping_windows.go` | Lancement, détection des applications et ping ICMP |
| `policy.go`, `session.go`, `common.go` | Validation, règles réseau, sessions et service local |
| `preview.go` | Aperçu hors Windows sans accès aux processus locaux |
| `tests/`, `*_test.go` | Tests automatisés |

Sur Linux ou macOS, après `npm run build`, la commande `go run .` démarre l’aperçu web sur le port 3000 de toutes les interfaces réseau. Utilisez un réseau de confiance. Pour proposer les téléchargements personnalisés, le serveur d’aperçu attend une archive de distribution `../release/base.zip` contenant le dossier `Velox/` sans profil utilisateur. Cette archive est facultative pour tester le panneau ou compiler la version Windows.
