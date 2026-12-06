# Swapr

**Un clic, un autre compte.** Un switcher de comptes rapide et privé pour le Riot Client sous Windows (VALORANT, League of Legends, TFT, Legends of Runeterra).

🇬🇧 [English version](README.md)

<p align="center">
  <img src="docs/demo-fr.gif" alt="Changement de compte dans Swapr : un clic, le Riot Client se ferme, le compte suivant est prêt" width="420">
</p>

<p align="center">
  <img src="docs/screenshot-fr.png" alt="Swapr : session active avec carte de joueur, rang et niveau, et liste des comptes enregistrés" width="260">
  <img src="docs/empty-fr.png" alt="Swapr au premier lancement : aucun compte, avec les étapes pour en enregistrer un" width="260">
</p>

## Fonctionnalités

- **Changer de compte en un clic** : Swapr ferme le Riot Client, échange la session enregistrée, puis ouvre le Riot Client, VALORANT ou League of Legends.
- **Carte de joueur, rang et niveau** : pendant que tu joues à VALORANT, Swapr récupère la carte de joueur, le rang et le niveau de chaque compte et les affiche sur sa carte.
- **tracker.gg en un clic** : ouvre le profil tracker.gg de n'importe quel compte dans ton navigateur.
- **Pensé pour la sécurité** : sessions chiffrées avec DPAPI (Windows), copie de sécurité avant chaque changement, aucun mot de passe stocké.
- **Sans installation, sans compte, sans télémétrie** : un seul .exe, open source.
- **Français et anglais** : suit la langue de Windows.

## Téléchargement

1. Télécharge `Swapr-vX.Y.Z-windows-x64.zip` depuis la [dernière version](../../releases/latest).
2. Extrais-le (clic droit → *Extraire tout*) et lance `Swapr.exe`.

Il faut Windows 10 ou 11 et Microsoft Edge (installé d'office). L'interface s'ouvre dans sa propre fenêtre d'application Edge, avec un profil à part : ton Edge habituel n'est pas touché.

Les versions Windows de Swapr seront signées (Authenticode) via le programme open source de la [SignPath Foundation](https://signpath.org/) (candidature en cours ; voir [CODE_SIGNING.md](CODE_SIGNING.md)). En attendant, le `.exe` n'est pas signé : SmartScreen peut afficher *« Windows a protégé votre ordinateur »*. Clique sur **Informations complémentaires** → **Exécuter quand même**.

## Utilisation

1. Dans le Riot Client, connecte-toi en cochant **Rester connecté**.
2. Dans Swapr, clique sur **Enregistrer**. Le Riot ID (Pseudo#TAG) est proposé comme nom.
3. Pour un autre compte, clique sur **Ajouter un compte** : le Riot Client se rouvre sur l'écran de connexion. Connecte-toi (toujours avec **Rester connecté**), puis clique sur **Enregistrer**.
4. Pour changer, clique sur **Jouer** sur la carte d'un compte (ou double-clique dessus). La barre du bas choisit ce qui s'ouvre ensuite : Riot Client, VALORANT, LoL ou rien.

> **Ne clique jamais sur « Se déconnecter » dans le Riot Client.** Riot invalide alors la session enregistrée de ce compte. Passe toujours par Swapr pour changer.

## Est-ce que c'est sûr ?

Pas besoin de nous croire sur parole : le code est court et lisible, et chaque version est compilée par GitHub Actions à partir du code publié.

**Ce que Swapr lit et écrit**

- Uniquement ces fichiers dans `%LocalAppData%\Riot Games\Riot Client\` : `Data\RiotGamesPrivateSettings.yaml`, `Data\RiotClientPrivateSettings.yaml`, `Data\Cookies\`, `Data\Sessions\`, `Config\RiotClientSettings.yaml`, et son propre `Swapr-ID.txt`.
- Ses propres données dans `%AppData%\Swapr\` : sessions enregistrées (chiffrées avec DPAPI : seule ta session Windows, sur ce PC, peut les lire), copies de sécurité chiffrées automatiques (les 10 dernières), noms des comptes et images des cartes de joueur en cache.
- Il ne lit jamais les navigateurs, Discord, les mots de passe ni les données d'autres applis. Il ne lit ni ne modifie jamais un jeu en cours (il le ferme seulement si tu confirmes), et ne touche jamais à Vanguard.

**Toutes les connexions réseau**

| Où | Pourquoi |
| --- | --- |
| `127.0.0.1` (Swapr lui-même) | L'interface parle au .exe via un serveur local sur un port au hasard, protégé par un jeton secret différent à chaque lancement. Inaccessible depuis le réseau. |
| `127.0.0.1` (API locale du Riot Client) | Pour savoir quel compte est connecté (Riot ID), lire ta propre présence VALORANT (carte, rang, niveau) et demander au Riot Client de se fermer proprement. |
| `media.valorant-api.com` | Téléchargement des images de cartes de joueur (service d'images de la communauté). Seul l'identifiant de la carte est envoyé. |
| `tracker.gg` | Ouvert dans ton navigateur, seulement quand tu cliques sur **Stats tracker.gg**. |

Pas de télémétrie, pas de statistiques d'usage, pas de vérification de mise à jour.

**Vérifier un téléchargement**

- Compare l'empreinte SHA-256 de ton fichier avec `SHA256SUMS.txt` dans la version : `Get-FileHash Swapr.exe` dans PowerShell.
- Ou vérifie l'attestation de compilation GitHub : `gh attestation verify Swapr.exe --repo goldenarabesque/swapr`.

**Alertes antivirus et SmartScreen**

Swapr n'a pas encore de signature numérique. Windows SmartScreen peut donc afficher « Windows a protégé votre ordinateur » (clique sur **Informations complémentaires**, puis **Exécuter quand même**), et quelques antivirus peuvent le signaler sur la seule base de leurs heuristiques : un programme non signé qui ferme un autre programme et lit des fichiers dans AppData leur paraît suspect. Ce sont des faux positifs. Swapr n'est jamais compressé, chiffré ni obscurci : le fichier que tu télécharges est exactement ce que donne la compilation de ce code.

Pour vérifier toi-même, envoie `Swapr.exe` sur [VirusTotal](https://www.virustotal.com) et compare son empreinte SHA-256 avec `SHA256SUMS.txt`. Si un antivirus le signale, ouvre une issue avec le lien VirusTotal pour qu'on puisse signaler le faux positif à l'éditeur concerné.

## Compiler soi-même

Installe [Go](https://go.dev/dl/), puis :

```
go test ./...
go build -trimpath -ldflags="-H windowsgui" -o Swapr.exe .
```

L'icône, les informations de version et le manifeste du .exe sont dans `rsrc_windows_amd64.syso`, que le compilateur Go intègre tout seul. Pour le régénérer : `go run ./tools/mkwinres -version 1.0.2` (sources dans `assets/` et `tools/mkwinres/`).

Pour retoucher l'interface sans Windows : `go run -tags devui .`, puis ouvre http://127.0.0.1:8765/auth?t=dev (faux comptes ; `DEV_LANG=en|fr`, `DEV_MODE=empty|unsaved`, `DEV_GAME=1`).

## FAQ

**Est-ce que je risque un ban ?** Swapr échange seulement les fichiers de session du Riot Client pendant qu'il est fermé. Il n'injecte rien, ne lit pas la mémoire des jeux et ne touche jamais à Vanguard. Utilise-le pour tes propres comptes : partager ou vendre des comptes est contraire aux conditions d'utilisation de Riot. Ce n'est pas une garantie : utilisation à tes risques.

**Le Riot Client me redemande mon mot de passe après un changement.** Ce compte a été enregistré sans **Rester connecté**, ou quelqu'un a cliqué sur **Se déconnecter**. Reconnecte-toi en cochant **Rester connecté**, puis clique sur **Mettre à jour**.

## Mentions légales

Swapr n'est pas approuvé par Riot Games et ne reflète pas les opinions de Riot Games ni de quiconque officiellement impliqué dans la production ou la gestion des propriétés de Riot Games. Riot Games et toutes les propriétés associées sont des marques commerciales ou déposées de Riot Games, Inc.

Swapr est gratuit et publié sous [licence MIT](LICENSE). Les polices incluses (Inter, Anton) sont sous licence SIL Open Font License 1.1.
