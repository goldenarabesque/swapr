"use strict";

// ---------- Texts (French / English) ----------

const TEXTS = {
  fr: {
    tagline: "Un clic, un autre compte",
    winMin: "Réduire", winMax: "Agrandir", winRestore: "Niveau inférieur", winClose: "Fermer",
    helpTitle: "Comment ça marche",
    settingsTitle: "Paramètres",
    close: "Fermer",
    myAccounts: "Comptes",
    add: "Ajouter",
    launchLabel: "Après le changement, ouvrir",
    launchClient: "Client", launchClientTitle: "Ouvrir le Riot Client",
    launchValorantTitle: "Ouvrir VALORANT",
    launchLeagueTitle: "Ouvrir League of Legends",
    notInstalled: "%s n’est pas installé : Swapr ouvrira seulement le Riot Client.",
    launchNothing: "Rien", launchNothingTitle: "Ne rien ouvrir",
    busyHint: "Ne ferme pas la fenêtre",
    preparing: "Préparation…",
    offlineTitle: "Connexion perdue",
    offlineText: "Swapr a été fermé. Relance le .exe pour continuer.",
    noResponse: "Swapr ne répond plus. Relance le .exe.",
    error: "Erreur %s",
    langLabel: "Langue",
    updateAvailable: "Nouvelle version disponible : %s",
    updateDownload: "Télécharger",
    updateInstall: "Installer",
    updateNews: "Nouveautés",
    newsTitle: "Nouveautés de la %s",
    seeOnGitHub: "Voir la page sur GitHub",
    updatingTitle: "Mise à jour de Swapr",
    updateRestarting: "Swapr redémarre avec la version %s…",
    updatedToast: "Swapr est à jour : version %s.",
    updateFolderTitle: "Mise à jour impossible ici",
    updateOpenPage: "Ouvrir la page",
    updateDismiss: "Masquer",
    updatesTitle: "Mises à jour",
    updatesAuto: "Vérifier au démarrage",
    updatesCheckNow: "Vérifier maintenant",
    updatesChecking: "Vérification…",
    updatesNote: "Désactivé par défaut. Une fois activé, Swapr envoie une seule requête anonyme à GitHub pour lire le numéro de la dernière version. Rien n’est installé sans ton clic : « Installer » télécharge la nouvelle version depuis GitHub, vérifie son empreinte SHA-256, puis redémarre Swapr.",
    windowsTitle: "Windows",
    bugTitle: "Un problème ?",
    bugButton: "Signaler un bug",
    bugNote: "Ouvre un formulaire sur GitHub (compte GitHub nécessaire), avec ta version de Swapr déjà remplie. Tu peux écrire en français. Ne partage jamais ton mot de passe ni les fichiers du dossier de Swapr.",
    startMenuSwitch: "Afficher Swapr dans le menu Démarrer",
    startMenuNote: "Ajoute un raccourci « Swapr » au menu Démarrer, pour le trouver dans la recherche Windows. Pas besoin de droits administrateur, et le raccourci suit le .exe si tu le déplaces.",
    startupSwitch: "Ouvrir Swapr au démarrage de Windows",
    startupNote: "Quand tu te connectes à Windows, Swapr ouvre sa fenêtre et place son icône près de l’horloge. Tu peux aussi le couper dans le Gestionnaire des tâches, onglet Applications de démarrage.",
    trayTip: "Swapr reste près de l’horloge : clic droit sur son icône pour changer de compte ou quitter.",
    closeQuitsSwitch: "Quitter Swapr quand je ferme la fenêtre",
    closeQuitsNote: "Désactivé par défaut : fermer la fenêtre laisse Swapr près de l’horloge, prêt à changer de compte.",
    jumpTip: "Tu peux aussi épingler Swapr à la barre des tâches : un clic droit sur son icône affiche tes comptes.",
    updStatusOk: "Tu as la dernière version · %s",
    updStatusNew: "La version %s est disponible",
    sessionActive: "Connecté",
    noSession: "Aucune session",
    unknownRiotId: "Riot ID inconnu",
    savedTag: "Enregistré",
    savedAgo: "Sauvegardé ",
    update: "Sauvegarder",
    updateTitle: "Sauvegarder à nouveau la session de ce compte",
    moveAccount: "Déplacer %s",
    dragHint: "Glisse pour changer l’ordre (ou flèches ↑ ↓)",
    unrecognized: "Compte non reconnu",
    notSavedYet: "Pas encore enregistré",
    newTag: "Nouveau",
    saveHint: "Enregistre-le pour y revenir en un clic.",
    save: "Enregistrer",
    nobody: "Personne n’est connecté",
    signInClient: "Connecte-toi dans le Riot Client",
    stayHint: ["Coche bien ", "Rester connecté", "."],
    openClient: "Ouvrir le Riot Client",
    clientOpened: "Riot Client ouvert.",
    current: "Actuel",
    play: "Jouer",
    switchVerb: "Changer",
    switchTo: "Passer sur %s",
    optionsOf: "Options de %s",
    addAccount: "Ajouter un compte",
    emptyTitle: "Aucun compte",
    emptyText: "Enregistre tes comptes Riot une fois, puis passe de l’un à l’autre en un clic.",
    emptySteps: [["Connecte-toi dans le Riot Client en cochant ", "Rester connecté", "."], ["Reviens ici et clique sur ", "Enregistrer", "."], ["Pour les suivants : ", "Ajouter un compte", "."]],
    saveConnected: "Enregistrer le compte connecté",
    rename: "Renommer",
    del: "Supprimer",
    tracker: "Stats VALORANT (tracker.gg)",
    trackerLol: "Stats LoL (op.gg)",
    stats: "Stats",
    statsOf: "Voir les stats VALORANT de %s sur tracker.gg",
    statsLolOf: "Voir les stats LoL de %s sur op.gg",
    lolRegion: "Serveur LoL : %s…",
    lolRegionTitle: "Serveur League of Legends",
    lolRegionBody: "Le serveur de ce compte sur LoL, pour ouvrir les bonnes stats sur op.gg.",
    lolRegionSaved: "Serveur LoL : %s",
    failTitle: "Ça n’a pas marché",
    cancel: "Annuler",
    ok: "OK",
    isOpen: "%s est ouvert",
    and: " et ",
    gamesBody: "Il faut le fermer pour changer de compte.\nSi tu es en partie, ça comptera comme un abandon.",
    closeContinue: "Fermer et continuer",
    checkTitle: "À vérifier",
    gotIt: "Compris",
    opSwitch: "Changement de compte",
    opUpdate: "Sauvegarde",
    opSave: "Enregistrement",
    opNew: "Nouveau compte",
    saveBody: "Le Riot Client va se fermer quelques secondes, le temps de sauvegarder la session, puis se rouvrir.",
    nameLabel: "Nom du compte",
    namePlaceholder: "Ex. : Main, Smurf, Duo…",
    addSteps: [["Le Riot Client se ferme, ta session actuelle est ", "mise de côté", "."], ["Il se rouvre sur l’écran de connexion : connecte-toi en cochant ", "Rester connecté", "."], ["Reviens ici et clique sur ", "Enregistrer", "."]],
    neverSignOut: "Ne clique jamais sur « Se déconnecter » dans Riot : ça invaliderait la session enregistrée du compte.",
    letsGo: "C’est parti",
    newName: "Nouveau nom",
    renamed: "Compte renommé.",
    deleteTitle: "Supprimer « %s » ?",
    deleteBody: "Sa session enregistrée sera effacée. Pour le remettre, il faudra te reconnecter à ce compte.",
    deleted: "« %s » supprimé.",
    helpSteps: [["Connecte-toi dans le Riot Client en cochant ", "Rester connecté", ", puis clique sur Enregistrer."], ["Pour un autre compte : ", "Ajouter un compte", "."], ["Pour changer : ", "Jouer", " sur la carte du compte, un double-clic, ou Ctrl+1 à 9."], ["Pour changer l’ordre : fais glisser la poignée ", "⠿", " à gauche d’une carte."]],
    helpNote: "Aucun mot de passe n’est stocké : les sessions sont chiffrées avec ta session Windows, et une copie de sécurité est faite avant chaque changement.\n\nQuand VALORANT ou le client LoL est ouvert, Swapr met à jour la carte du compte connecté toutes les 30 secondes : rang, niveau, carte de joueur (image de valorant-api.com), ou icône et fond de profil LoL. Pour voir les infos LoL sur les cartes, choisis LoL en bas de la fenêtre.\n\nSi tes comptes sont amis entre eux, Swapr voit quand l’un d’eux est utilisé sur un autre appareil, et te prévient avant de changer.\n\nPour copier tes réglages VALORANT vers tes autres comptes : menu ⋯ du compte connecté.",
    helpNeverSignOut: "Ne clique jamais sur « Se déconnecter » dans Riot : passe toujours par Swapr.",
    disclaimer: "Swapr n’est pas approuvé par Riot Games et ne reflète pas les opinions de Riot Games ni de quiconque officiellement impliqué dans la production ou la gestion des propriétés de Riot Games. Riot Games et toutes les propriétés associées sont des marques commerciales ou déposées de Riot Games, Inc.",
    justNow: "à l’instant", minAgo: "il y a %s min", hAgo: "il y a %s h", dAgo: "il y a %s j", never: "jamais",
    level: "Niveau %s",
    ranks: ["Non classé", "Fer", "Bronze", "Argent", "Or", "Platine", "Diamant", "Ascendant", "Immortel", "Radiant"],
    lolRanks: ["Fer", "Bronze", "Argent", "Or", "Platine", "Émeraude", "Diamant", "Maître", "Grand Maître", "Challenger"],
    lolIconOf: "Icône LoL de %s",
    actMenu: "Dans le menu",
    actQueue: "En file",
    actPregameVal: "Sélection d’agent",
    actPregameLol: "Sélection des champions",
    actIngame: "En partie",
    actRange: "Au stand de tir",
    actOnline: "En ligne",
    queueCompetitive: "Compétition",
    queueUnrated: "Non classée",
    queueCustom: "Partie perso",
    actActivityOf: "Ce que fait %s en ce moment",
    elsewhereOnline: "En ligne ailleurs",
    elsewherePlaying: "En partie ailleurs",
    elsewhereHint: "Quelqu’un utilise ce compte sur un autre appareil : %s",
    elsewhereGo: "Changer quand même",
    signedOutChip: "À reconnecter",
    signedOutHint: "Sa session enregistrée n’est plus connectée : reconnecte-toi à ce compte une fois.",
    relogin: "Reconnecter",
    reloginTitle: "Reconnecter « %s »",
    reloginSteps: [["Le Riot Client se ferme et se rouvre sur l’écran de ", "connexion", "."], ["Connecte-toi à ce compte en cochant ", "Rester connecté", "."], ["Reviens ici et clique sur ", "Enregistrer", " : sa session est mise à jour."]],
    copySettings: "Copier les réglages VALORANT",
    copySettingsBody: "Les viseurs, les touches, la sensibilité et tous les autres réglages VALORANT de « %s » seront copiés sur les comptes choisis, chacun la prochaine fois que tu passeras dessus. Les réglages de chaque compte sont sauvegardés avant, pour pouvoir les remettre.",
    copySettingsNote: "Pour ça, Swapr lit et écrit les réglages sur le serveur de réglages de Riot, avec la session du compte connecté, comme le jeu. Ce n’est pas une adresse officielle : la copie peut cesser de marcher si Riot la change.",
    copyVerb: "Copier",
    copyNeedOther: "Ajoute d’abord un autre compte.",
    copyNeedClient: "Swapr lit les réglages de « %s » pendant qu’il est connecté au Riot Client. Ouvre le client, attends qu’il soit connecté, puis recommence.",
    copyPickOne: "Choisis au moins un compte.",
    restoreSettings: "Remettre les réglages d’avant",
    restoreTitle: "Remettre les réglages d’avant ?",
    restoreBody: "Les réglages VALORANT que « %s » avait avant la dernière copie seront remis : tout de suite s’il est connecté, sinon la prochaine fois que tu passeras dessus.",
    restoreVerb: "Remettre",
    cancelSettings: "Annuler la copie des réglages",
    settingsCanceled: "Copie des réglages annulée.",
    pendingCopyTitle: "Les réglages VALORANT de « %s » seront copiés la prochaine fois que tu passeras sur ce compte.",
    pendingRestoreTitle: "Ses anciens réglages VALORANT seront remis la prochaine fois que tu passeras sur ce compte.",
    opSettings: "Réglages VALORANT",
  },
  en: {
    tagline: "One click, another account",
    winMin: "Minimize", winMax: "Maximize", winRestore: "Restore down", winClose: "Close",
    helpTitle: "How it works",
    settingsTitle: "Settings",
    close: "Close",
    myAccounts: "Accounts",
    add: "Add",
    launchLabel: "After switching, open",
    launchClient: "Client", launchClientTitle: "Open the Riot Client",
    launchValorantTitle: "Open VALORANT",
    launchLeagueTitle: "Open League of Legends",
    notInstalled: "%s isn’t installed: Swapr will only open the Riot Client.",
    launchNothing: "None", launchNothingTitle: "Open nothing",
    busyHint: "Don’t close the window",
    preparing: "Preparing…",
    offlineTitle: "Connection lost",
    offlineText: "Swapr was closed. Start the .exe again to continue.",
    noResponse: "Swapr is not responding. Start the .exe again.",
    error: "Error %s",
    langLabel: "Language",
    updateAvailable: "New version available: %s",
    updateDownload: "Download",
    updateInstall: "Install",
    updateNews: "What’s new",
    newsTitle: "What’s new in %s",
    seeOnGitHub: "See the page on GitHub",
    updatingTitle: "Updating Swapr",
    updateRestarting: "Swapr is restarting with version %s…",
    updatedToast: "Swapr was updated to %s.",
    updateFolderTitle: "Can’t update here",
    updateOpenPage: "Open the page",
    updateDismiss: "Dismiss",
    updatesTitle: "Updates",
    updatesAuto: "Check at startup",
    updatesCheckNow: "Check now",
    updatesChecking: "Checking…",
    updatesNote: "Off by default. When on, Swapr sends one anonymous request to GitHub to read the latest version number. Nothing is installed without your click: “Install” downloads the new version from GitHub, checks its SHA-256, then restarts Swapr.",
    windowsTitle: "Windows",
    bugTitle: "Something wrong?",
    bugButton: "Report a bug",
    bugNote: "Opens a form on GitHub (GitHub account needed) with your Swapr version already filled in. You can write in English or French. Never share your password or files from Swapr’s folder.",
    startMenuSwitch: "Show Swapr in the Start menu",
    startMenuNote: "Adds a “Swapr” shortcut to the Start menu, so Windows search finds it. No admin rights needed, and the shortcut follows the .exe if you move it.",
    startupSwitch: "Open Swapr when Windows starts",
    startupNote: "When you sign in to Windows, Swapr opens its window and puts its icon next to the clock. You can also turn it off in Task Manager, under Startup apps.",
    trayTip: "Swapr stays next to the clock: right-click its icon to switch accounts or quit.",
    closeQuitsSwitch: "Quit Swapr when I close the window",
    closeQuitsNote: "Off by default: closing the window leaves Swapr next to the clock, ready to switch accounts.",
    jumpTip: "You can also pin Swapr to the taskbar: right-click its icon to see your accounts.",
    updStatusOk: "You’re on the latest version · %s",
    updStatusNew: "Version %s is available",
    sessionActive: "Signed in",
    noSession: "No session",
    unknownRiotId: "Unknown Riot ID",
    savedTag: "Saved",
    savedAgo: "Saved ",
    update: "Save",
    updateTitle: "Save this account’s session again",
    moveAccount: "Move %s",
    dragHint: "Drag to reorder (or ↑ ↓ arrow keys)",
    unrecognized: "Unrecognized account",
    notSavedYet: "Not saved yet",
    newTag: "New",
    saveHint: "Save it to come back in one click.",
    save: "Save",
    nobody: "Nobody signed in",
    signInClient: "Sign in to the Riot Client",
    stayHint: ["Make sure to check ", "Stay signed in", "."],
    openClient: "Open the Riot Client",
    clientOpened: "Riot Client opened.",
    current: "Current",
    play: "Play",
    switchVerb: "Switch",
    switchTo: "Switch to %s",
    optionsOf: "Options for %s",
    addAccount: "Add an account",
    emptyTitle: "No accounts",
    emptyText: "Save your Riot accounts once, then switch between them in one click.",
    emptySteps: [["Sign in to the Riot Client with ", "Stay signed in", " checked."], ["Come back here and click ", "Save", "."], ["For the next ones: ", "Add an account", "."]],
    saveConnected: "Save the signed-in account",
    rename: "Rename",
    del: "Delete",
    tracker: "VALORANT stats (tracker.gg)",
    trackerLol: "LoL stats (op.gg)",
    stats: "Stats",
    statsOf: "See %s’s VALORANT stats on tracker.gg",
    statsLolOf: "See %s’s LoL stats on op.gg",
    lolRegion: "LoL server: %s…",
    lolRegionTitle: "League of Legends server",
    lolRegionBody: "This account’s LoL server, to open the right stats on op.gg.",
    lolRegionSaved: "LoL server: %s",
    failTitle: "That didn’t work",
    cancel: "Cancel",
    ok: "OK",
    isOpen: "%s is open",
    and: " and ",
    gamesBody: "It must be closed to switch accounts.\nIf you’re in a match, it will count as leaving it.",
    closeContinue: "Close and continue",
    checkTitle: "Please check",
    gotIt: "Got it",
    opSwitch: "Switching account",
    opUpdate: "Saving",
    opSave: "Saving",
    opNew: "New account",
    saveBody: "The Riot Client will close for a few seconds to save the session, then reopen.",
    nameLabel: "Account name",
    namePlaceholder: "E.g. Main, Smurf, Duo…",
    addSteps: [["The Riot Client closes and your current session is ", "set aside", "."], ["It reopens on the sign-in screen: sign in with ", "Stay signed in", " checked."], ["Come back here and click ", "Save", "."]],
    neverSignOut: "Never click “Sign out” in Riot: it would invalidate the account’s saved session.",
    letsGo: "Let’s go",
    newName: "New name",
    renamed: "Account renamed.",
    deleteTitle: "Delete “%s”?",
    deleteBody: "Its saved session will be erased. To add it back, you’ll need to sign in to it again.",
    deleted: "“%s” deleted.",
    helpSteps: [["Sign in to the Riot Client with ", "Stay signed in", " checked, then click Save."], ["For another account: ", "Add an account", "."], ["To switch: ", "Play", " on the account’s card, a double-click, or Ctrl+1 to 9."], ["To reorder: drag the ", "⠿", " handle on the left of a card."]],
    helpNote: "No password is stored: sessions are encrypted with your Windows session, and a backup is made before every switch.\n\nWhile VALORANT or the League client is open, Swapr updates the signed-in account’s card every 30 seconds: rank, level, player card (image from valorant-api.com), or League icon and profile background. To see League info on the cards, pick LoL at the bottom of the window.\n\nIf your accounts are friends with each other, Swapr sees when one of them is in use on another device, and asks before switching.\n\nTo copy your VALORANT settings to your other accounts: ⋯ menu of the signed-in account.",
    helpNeverSignOut: "Never click “Sign out” in Riot: always switch through Swapr.",
    disclaimer: "Swapr isn’t endorsed by Riot Games and doesn’t reflect the views or opinions of Riot Games or anyone officially involved in producing or managing Riot Games properties. Riot Games and all associated properties are trademarks or registered trademarks of Riot Games, Inc.",
    justNow: "just now", minAgo: "%s min ago", hAgo: "%s h ago", dAgo: "%s d ago", never: "never",
    level: "Level %s",
    ranks: ["Unranked", "Iron", "Bronze", "Silver", "Gold", "Platinum", "Diamond", "Ascendant", "Immortal", "Radiant"],
    lolRanks: ["Iron", "Bronze", "Silver", "Gold", "Platinum", "Emerald", "Diamond", "Master", "Grandmaster", "Challenger"],
    lolIconOf: "%s’s LoL icon",
    actMenu: "In the menus",
    actQueue: "In queue",
    actPregameVal: "Agent select",
    actPregameLol: "Champion select",
    actIngame: "In a match",
    actRange: "In the range",
    actOnline: "Online",
    queueCompetitive: "Competitive",
    queueUnrated: "Unrated",
    queueCustom: "Custom game",
    actActivityOf: "What %s is doing right now",
    elsewhereOnline: "Online elsewhere",
    elsewherePlaying: "In a match elsewhere",
    elsewhereHint: "Someone is using this account on another device: %s",
    elsewhereGo: "Switch anyway",
    signedOutChip: "Sign in again",
    signedOutHint: "Its saved session is no longer signed in: sign in to this account once.",
    relogin: "Sign in",
    reloginTitle: "Sign in to “%s” again",
    reloginSteps: [["The Riot Client closes and reopens on the ", "sign-in", " screen."], ["Sign in to this account with ", "Stay signed in", " checked."], ["Come back here and click ", "Save", ": its session is updated."]],
    copySettings: "Copy VALORANT settings",
    copySettingsBody: "Crosshairs, keybinds, sensitivity and every other VALORANT setting of “%s” will be copied to the accounts you pick, each the next time you switch to it. Each account’s own settings are saved first, so you can put them back.",
    copySettingsNote: "For this, Swapr reads and writes the settings on Riot’s settings service, with the signed-in account’s session, like the game does. It isn’t an official address: copying may stop working if Riot changes it.",
    copyVerb: "Copy",
    copyNeedOther: "Add another account first.",
    copyNeedClient: "Swapr reads the settings of “%s” while it’s signed in to the Riot Client. Open the client, wait until it’s signed in, then try again.",
    copyPickOne: "Pick at least one account.",
    restoreSettings: "Put back previous settings",
    restoreTitle: "Put back previous settings?",
    restoreBody: "The VALORANT settings “%s” had before the last copy will be put back: right away if it’s signed in, otherwise the next time you switch to it.",
    restoreVerb: "Put back",
    cancelSettings: "Cancel settings copy",
    settingsCanceled: "Settings copy canceled.",
    pendingCopyTitle: "“%s” VALORANT settings will be copied the next time you switch to this account.",
    pendingRestoreTitle: "Its previous VALORANT settings will be put back the next time you switch to this account.",
    opSettings: "VALORANT settings",
  },
};

let lang = (navigator.language || "fr").toLowerCase().startsWith("fr") ? "fr" : "en";

function t(key, ...args) {
  const v = (TEXTS[lang] && TEXTS[lang][key]) ?? TEXTS.fr[key] ?? key;
  if (typeof v !== "string") return v;
  let i = 0;
  return v.replace(/%s/g, () => String(args[i++] ?? ""));
}

function applyStaticTexts() {
  document.documentElement.lang = lang;
  for (const el of document.querySelectorAll("[data-i18n]")) el.textContent = t(el.dataset.i18n);
  for (const el of document.querySelectorAll("[data-i18n-title]")) el.title = t(el.dataset.i18nTitle);
  for (const el of document.querySelectorAll("[data-i18n-aria]")) el.setAttribute("aria-label", t(el.dataset.i18nAria));
  markLang();
}

function markLang() {
  for (const b of document.querySelectorAll("#lang button"))
    b.setAttribute("aria-pressed", b.dataset.l === lang ? "true" : "false");
}

async function setLanguage(l) {
  if (l === lang || !TEXTS[l]) return;
  try {
    await api("/api/language", { lang: l });
    lang = l;
    applyStaticTexts();
    render();
    document.dispatchEvent(new Event("langchange"));
  } catch (e) {
    toast(e.message, "err");
  }
}

// ---------- Petits outils ----------

const $ = (sel, root = document) => root.querySelector(sel);

// h("div.card.current", { text, onclick, style, …attributes }, …children)
function h(tag, props = {}, ...children) {
  const [name, ...classes] = tag.split(".");
  const el = document.createElement(name || "div");
  if (classes.length) el.className = classes.join(" ");
  for (const [k, v] of Object.entries(props || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "text") el.textContent = v;
    else if (k === "style") for (const [p, val] of Object.entries(v)) el.style.setProperty(p, val);
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

// ["before", "bold", "after"] → nodes
const rich = ([a, b, c]) => h("span", {}, a, h("b", { text: b }), c);
const stepsList = (items) => h("ol.steps", {}, items.map((x) => h("li", {}, rich(x))));

const ICONS = {
  arrow: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  dots: '<circle cx="5" cy="12" r="1.7" class="fill"/><circle cx="12" cy="12" r="1.7" class="fill"/><circle cx="19" cy="12" r="1.7" class="fill"/>',
  check: '<path d="M5 12.5l4.2 4.2L19 7"/>',
  grip: '<circle cx="9" cy="6" r="1.6" class="fill"/><circle cx="15" cy="6" r="1.6" class="fill"/><circle cx="9" cy="12" r="1.6" class="fill"/><circle cx="15" cy="12" r="1.6" class="fill"/><circle cx="9" cy="18" r="1.6" class="fill"/><circle cx="15" cy="18" r="1.6" class="fill"/>',
  x: '<path d="M6 6l12 12M18 6 6 18"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  pencil: '<path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16v4z"/><path d="M13.5 6.5l4 4"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V4h6v3"/>',
  alert: '<path d="M12 3.5 2.8 19.5h18.4z"/><path d="M12 10v4.2"/><circle cx="12" cy="16.9" r=".8" class="fill"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><circle cx="12" cy="7.8" r=".8" class="fill"/>',
  refresh: '<path d="M20 12a8 8 0 1 1-2.3-5.6M20 4v5h-5"/>',
  save: '<path d="M12 4v11m-4.5-4.5L12 15l4.5-4.5M5 20h14"/>',
  user: '<circle cx="12" cy="8.5" r="3.8"/><path d="M4.5 20a7.5 7.5 0 0 1 15 0"/>',
  play: '<rect x="3" y="4.5" width="18" height="14" rx="2.5"/><path d="M3 8.5h18M8 21h8"/>',
  stats: '<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  pin: '<path d="M9 3.5h6l-1 5.5 3.5 3.5v2h-11v-2L10 9z"/><path d="M12 14.5V21"/>',
  tray: '<rect x="3" y="14.5" width="18" height="6" rx="2"/><circle cx="16.5" cy="17.5" r="1.2" class="fill"/><path d="M12 3.5v7m-3-3 3 3 3-3"/>',
  copy: '<rect x="8.5" y="8.5" width="12" height="12" rx="2.5"/><path d="M15.5 8.5V6a2.5 2.5 0 0 0-2.5-2.5H6A2.5 2.5 0 0 0 3.5 6v7A2.5 2.5 0 0 0 6 15.5h2.5"/>',
  undo: '<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>',
};

function icon(name) {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("viewBox", "0 0 24 24");
  s.setAttribute("aria-hidden", "true");
  s.innerHTML = ICONS[name] || "";
  return s;
}

const HUES = [350, 12, 28, 205, 222, 258, 282, 318, 172, 190];
function hue(str) {
  let x = 7;
  for (const c of str) x = (x * 31 + c.codePointAt(0)) >>> 0;
  return HUES[x % HUES.length];
}

// Card art: the account's VALORANT player card (wide), or a gradient in the
// account's own colour when there is none (League-only account, not played yet).
// With ambient, a blurred copy fills the space around the card: VALORANT's
// wide cards are only 452×128, so they are shown at their real size, never
// stretched.
function cardArt(sel, name, src, ambient = false) {
  const el = h(sel, { style: { "--h": String(hue(name)) }, "aria-hidden": "true" });
  if (src) {
    const imgs = [h("img.art", { src, alt: "", draggable: "false" })];
    if (ambient) imgs.unshift(h("img.ambient", { src, alt: "", draggable: "false" }));
    imgs[imgs.length - 1].addEventListener("error", () => { imgs.forEach((i) => i.remove()); el.classList.remove("has-img"); });
    el.classList.add("has-img");
    el.append(...imgs);
  }
  return el;
}

// Mica: the signed-in account's card, blurred, behind the whole window. A new
// account's colours melt in over the old ones (the old layer goes once the
// new one is in), so a switch recolours the window instead of cutting.
let micaKey = null;
let micaReady = Promise.resolve(); // the current card, decoded
function setMica(src, name) {
  const key = (src || "") + "|" + (src ? "" : name || "");
  if (key === micaKey) return;
  const first = micaKey === null;
  micaKey = key;
  const back = $(".backdrop");
  const tint = String(name ? hue(name) : 250); // nobody signed in: Swapr's own violet
  back.style.setProperty("--h", tint);
  const layer = src
    ? h("img.mica", { src, alt: "", draggable: "false" })
    : h("div.mica.none", { style: { "--h": tint } });
  const old = [...back.querySelectorAll(".mica")];
  back.append(layer);
  micaReady = src && layer.decode ? layer.decode().catch(() => {}) : Promise.resolve();
  const done = () => old.forEach((el) => el.remove());
  if (first || matchMedia("(prefers-reduced-motion: reduce)").matches) { done(); return; }
  layer.animate([{ opacity: 0, filter: "blur(90px) saturate(1.7) brightness(.8)" }, { opacity: 1, filter: "blur(44px) saturate(1.7) brightness(.95)" }],
    { duration: 900, easing: "cubic-bezier(.4, 0, .2, 1)" }).finished.then(done, done);
}

// The account's small picture: its square player card, its League icon in
// League mode (or when it has nothing else), or its initial.
function avatarNode(a) {
  const lol = profileGame(a) === "lol" && a.lolAvatar ? true : !a.avatar && !!a.lolAvatar;
  const src = lol ? a.lolAvatar : a.avatar;
  const initial = () => h("div.avatar.none", { style: { "--h": String(hue(a.name)) }, "aria-hidden": "true", text: ([...a.name.trim()][0] || "?").toUpperCase() });
  if (!src) return initial();
  const img = h("img.avatar" + (lol ? ".lol" : ""), { src, alt: "", draggable: "false" });
  img.addEventListener("error", () => img.replaceWith(initial()));
  return img;
}

// "Name#TAG" → the #TAG de-emphasized.
function nameNode(tag, text) {
  const i = text.lastIndexOf("#");
  if (i <= 0 || i === text.length - 1) return h(tag, { text });
  return h(tag, {}, text.slice(0, i), h("span.tagline", { text: text.slice(i) }));
}

// VALORANT rank (0 = unranked, 3 = Iron 1 … 27 = Radiant).
const RANK_CLASSES = ["unranked", "iron", "bronze", "silver", "gold", "platinum", "diamond", "ascendant", "immortal", "radiant"];
function rankBadge(tier) {
  if (!tier || tier < 3) return null;
  const family = tier >= 27 ? 9 : Math.floor((tier - 3) / 3) + 1;
  const div = tier >= 27 ? "" : ` ${((tier - 3) % 3) + 1}`;
  return h("span.rank.rank-" + RANK_CLASSES[family], {}, h("i"), t("ranks")[family] + div);
}

// League of Legends rank ("GOLD" + "II"; no division from Master up).
const LOL_TIERS = ["IRON", "BRONZE", "SILVER", "GOLD", "PLATINUM", "EMERALD", "DIAMOND", "MASTER", "GRANDMASTER", "CHALLENGER"];
function lolRankBadge(tier, div) {
  const i = LOL_TIERS.indexOf(tier || "");
  if (i < 0) return null;
  return h("span.rank.rank-" + tier.toLowerCase(), {}, h("i"), t("lolRanks")[i] + (div ? " " + div : ""));
}

// Which game a card speaks about: League when "Open after switching" is
// LoL and the account has League info (or only has League info), VALORANT
// otherwise, so an account never loses its VALORANT rank for nothing.
function profileGame(a) {
  const lol = !!(a.lolTier || a.lolLevel || a.lolAvatar);
  if (state && state.launch === 2 && lol) return "lol";
  const val = !!(a.rank || a.level || a.banner);
  return val || !lol ? "val" : "lol";
}
function profileBits(a) {
  if (profileGame(a) === "lol") {
    return {
      badge: lolRankBadge(a.lolTier, a.lolDivision),
      level: a.lolLevel,
      icon: a.lolAvatar ? h("img.lol-icon", { src: a.lolAvatar, alt: t("lolIconOf", a.name), draggable: "false", onerror: (e) => e.currentTarget.remove() }) : null,
    };
  }
  return { badge: rankBadge(a.rank), level: a.level, icon: null };
}

// What an account is doing: "In a match · Competitive", "In the menus · LoL"…
function activityText(act) {
  if (!act) return "";
  const lol = act.game === "league";
  const label = {
    menu: t("actMenu"), queue: t("actQueue"), ingame: t("actIngame"), range: t("actRange"), online: t("actOnline"),
    pregame: lol ? t("actPregameLol") : t("actPregameVal"),
  }[act.state] || t("actOnline");
  const queue = { competitive: t("queueCompetitive"), unrated: t("queueUnrated"), custom: t("queueCustom") }[act.queue || ""];
  const game = lol ? "LoL" : act.game === "valorant" ? "VALORANT" : "";
  return [label, queue || game].filter(Boolean).join(" · ");
}
const isPlaying = (act) => !!act && (act.state === "ingame" || act.state === "pregame");

// A small status pill: "live" (green), "game" (red) or "warn" (orange).
function presChip(kind, text, title) {
  return h("span.pres." + kind, { title: title || text }, h("span.dot"), text);
}

// The pill a card shows instead of "saved … ago", if any.
function cardStatus(a) {
  if (a.signedOut) return presChip("warn", t("signedOutChip"), t("signedOutHint"));
  if (a.elsewhere) {
    const playing = isPlaying(a.elsewhere);
    return presChip(playing ? "game" : "live", t(playing ? "elsewherePlaying" : "elsewhereOnline"), t("elsewhereHint", activityText(a.elsewhere)));
  }
  return null;
}

function ago(iso) {
  const time = iso ? new Date(iso).getTime() : NaN;
  if (!time || new Date(iso).getFullYear() < 2000) return t("never");
  const s = (Date.now() - time) / 1000;
  if (s < 60) return t("justNow");
  const m = Math.floor(s / 60);
  if (m < 60) return t("minAgo", m);
  const hr = Math.floor(m / 60);
  if (hr < 24) return t("hAgo", hr);
  const d = Math.floor(hr / 24);
  if (d < 30) return t("dAgo", d);
  return new Date(time).toLocaleDateString(lang === "fr" ? "fr-FR" : "en-GB", { day: "numeric", month: "short", year: "numeric" });
}

// ---------- Exchanges with the .exe ----------

async function api(path, body) {
  const opt = body === undefined
    ? { method: "GET" }
    : { method: "POST", headers: { "Content-Type": "application/json", "X-Swapr": "1" }, body: JSON.stringify(body) };
  let r;
  try {
    r = await fetch(path, opt);
  } catch {
    throw new Error(t("noResponse"));
  }
  let data = {};
  try { data = await r.json(); } catch { /* empty response */ }
  if (!r.ok) {
    const e = new Error(data.error || t("error", r.status));
    e.code = data.code;
    e.games = data.games || [];
    e.activity = data.activity || null;
    throw e;
  }
  return data;
}

let state = null;
let busy = false;

async function load() {
  if (dragging) { reloadAfterDrag = true; return; } // don't rebuild the list under the pointer
  try {
    state = await api("/api/state");
    if (state.lang && state.lang !== lang && TEXTS[state.lang]) {
      lang = state.lang;
      applyStaticTexts();
    }
    render();
    pageReady();
    if (state.updatedTo) toast(t("updatedToast", state.updatedTo));
    if (settingsWanted) settingsAsked();
  } catch { /* the "connection lost" screen handles it */ }
}

// The page is ready once the accounts are shown, the fonts loaded and the
// card behind decoded: the opening animation can play in one go.
let readySent = false;
function pageReady() {
  if (readySent) return;
  readySent = true;
  Promise.all([document.fonts.ready, micaReady]).then(() => document.dispatchEvent(new Event("swapr:ready")));
}

function render() {
  if (!state) return;
  // The version, for whoever looks for it: over the logo.
  if (state.version) $(".brand").title = "Swapr " + state.version;
  renderUpdate();
  renderHero();
  renderAccounts();
  renderLaunch();
}

// ---------- Session active ----------

// The account shown last, to play the arrival of a new one.
let heroKey;
function renderHero() {
  const hero = $("#hero");
  hero.replaceChildren();
  hero.classList.remove("hero-empty", "has-banner");
  const s = state.session || { state: "none" };
  const acc = s.state === "saved" ? state.accounts.find((a) => a.id === s.accountId) : null;
  const key = acc ? acc.id : s.state + (s.riotId || "");
  if (heroKey !== undefined && heroKey !== key) {
    hero.classList.remove("arriving");
    void hero.offsetWidth; // restart the animation
    hero.classList.add("arriving");
    setTimeout(() => hero.classList.remove("arriving"), 900);
  }
  heroKey = key;
  // With LoL picked, the League profile background (the skin splash art) when
  // Swapr has seen it, else the VALORANT card.
  const lolArt = acc && profileGame(acc) === "lol" && acc.lolBanner ? acc.lolBanner : "";
  setMica(acc ? lolArt || acc.banner || acc.avatar || acc.lolAvatar : "", acc ? acc.name : s.riotId || "");

  if (acc) {
    hero.append(cardArt("div.hero-banner" + (lolArt ? ".lol" : ""), acc.name, lolArt || acc.banner));
    hero.classList.add("has-banner");
    const pb = profileBits(acc);
    const act = state.activity ? presChip(isPlaying(state.activity) ? "game" : "live", activityText(state.activity), t("actActivityOf", acc.name)) : null;
    const chips = [pb.badge, pb.level ? h("span", { text: t("level", pb.level) }) : null, act].filter(Boolean);
    hero.append(
      h("div.hero-label", {}, h("span.pulse.ok"), t("sessionActive")),
      h("div.hero-row", {},
        h("div.hero-name", {},
          pb.icon ? h("div.name-line", {}, pb.icon, nameNode("strong", acc.name)) : nameNode("strong", acc.name),
          h("span", { text: acc.riotId || t("unknownRiotId") }),
          chips.length ? h("div.hero-meta", {}, chips) : null),
        h("span.tag.ok", {}, icon("check"), t("savedTag"))),
      h("div.hero-foot", {},
        h("span.hero-note", {}, t("savedAgo"), h("b", { text: ago(acc.savedAt) })),
        h("div.hero-actions", {},
          acc.tracker ? h("button.btn.small", { onclick: () => openTracker(acc, statsGame()), title: statsTitle(acc) }, t("stats")) : null,
          h("button.btn.small.primary", { onclick: saveCurrent, title: t("updateTitle") }, t("update")))));
  } else if (s.state === "unsaved") {
    const label = s.riotId || t("unrecognized");
    hero.append(
      h("div.hero-label", {}, h("span.pulse.warn"), t("sessionActive")),
      h("div.hero-row", {},
        h("div.hero-name", {}, nameNode("strong", label), h("span", { text: t("notSavedYet") })),
        h("span.tag.warn", {}, t("newTag"))),
      h("div.hero-foot", {},
        h("span.hero-note", {}, t("saveHint")),
        h("button.btn.primary.small", { onclick: saveCurrent }, t("save"))));
  } else {
    hero.classList.add("hero-empty");
    hero.append(
      h("div.hero-label", {}, h("span.pulse"), t("noSession")),
      h("div.hero-row", {},
        h("div.hero-name", {}, h("strong", { text: t("nobody") }), h("span", { text: t("signInClient") }))),
      h("div.hero-foot", {},
        h("span.hero-note", {}, rich(t("stayHint"))),
        h("button.btn.small", { onclick: openClient }, t("openClient"))));
  }
}

// ---------- Liste des comptes ----------

// The cards rise in only the first time: a refresh in the background or a
// reorder rebuilds the list without replaying it.
let accountsShown = false;

function renderAccounts() {
  const list = $("#accounts");
  // Keep the keyboard focus on the same card's control across a rebuild.
  const was = document.activeElement;
  const focusCard = list.contains(was) ? was.closest(".card")?.dataset.id : null;
  const focusSel = focusCard ? [...was.classList].map((c) => "." + CSS.escape(c)).join("") : "";
  list.replaceChildren();
  list.classList.toggle("still", accountsShown);
  $("#count").textContent = String(state.accounts.length);
  $("#add-btn").hidden = state.accounts.length === 0;

  if (!state.accounts.length) {
    list.append(h("li", {}, emptyState()));
    return;
  }
  accountsShown = true;
  const verb = state.launch === 3 ? t("switchVerb") : t("play");
  const movable = state.accounts.length > 1;
  state.accounts.forEach((a, i) => {
    const key = i < 9 ? String(i + 1) : "";
    const shortcut = key ? ` (Ctrl+${key})` : "";
    const current = a.id === state.currentId;
    const pb = profileBits(a);
    const status = current ? null : cardStatus(a);
    const meta = h("div.card-meta", {}, h("span", { text: a.riotId || t("unknownRiotId") }), pb.badge, status || h("span", { text: ago(a.savedAt) }));
    list.append(h("li.card" + (current ? ".current" : ""), {
      "data-id": a.id,
      style: { "animation-delay": `${Math.min(i, 8) * 35}ms` },
      ondblclick: (e) => { if (!current && !e.target.closest("button")) (a.signedOut ? relogin(a) : switchTo(a)); },
    },
      avatarNode(a),
      movable ? h("button.grip", { type: "button", "aria-label": t("moveAccount", a.name), title: t("dragHint"), onpointerdown: startDrag, onkeydown: gripKey }, icon("grip")) : null,
      h("div.card-info", {}, h("div.card-title", {}, key ? h("kbd.key", { text: key, "aria-hidden": "true" }) : null, nameNode("div.card-name", a.name), settingsTag(a)), meta),
      h("div.card-actions", {},
        current
          ? h("span.tag.ok", { text: t("current") })
          : a.signedOut
            ? h("button.play.relog", { onclick: () => relogin(a), title: t("signedOutHint") + shortcut }, t("relogin"))
            : h("button.play", { onclick: () => switchTo(a), title: t("switchTo", a.name) + shortcut }, verb),
        h("button.kebab", { "aria-label": t("optionsOf", a.name), "aria-haspopup": "menu", "aria-expanded": "false", onclick: (e) => openMenu(e.currentTarget, a) }, icon("dots")))));
  });
  list.append(h("li", {}, h("button.add-card", { onclick: addAccount }, icon("plus"), t("addAccount"))));
  if (focusCard) {
    const card = list.querySelector(`.card[data-id="${CSS.escape(focusCard)}"]`);
    (focusSel && card?.querySelector(focusSel) || card?.querySelector("button"))?.focus();
  }
}

// ---------- Reorder (drag the ⠿ handle, or ↑ ↓ on it) ----------

let dragging = false;
let reloadAfterDrag = false;

function startDrag(e) {
  if (e.button !== 0 || busy || !state || state.accounts.length < 2) return;
  e.preventDefault();
  const grip = e.currentTarget;
  const li = grip.closest(".card");
  const list = $("#accounts");
  const cards = [...list.querySelectorAll(".card")];
  const from = cards.indexOf(li);
  if (from < 0) return;
  // Positions inside the list, so scrolling while dragging doesn't matter.
  const tops = cards.map((c) => c.offsetTop);
  const heights = cards.map((c) => c.offsetHeight);
  const gap = parseFloat(getComputedStyle(list).rowGap) || 8;
  const shift = heights[from] + gap;
  const minDy = tops[0] - tops[from];
  const maxDy = tops[cards.length - 1] + heights[cards.length - 1] - (tops[from] + heights[from]);
  const pointerY = (ev) => ev.clientY - list.getBoundingClientRect().top;
  const startY = pointerY(e);
  let to = from;
  let dy = 0;

  dragging = true;
  grip.setPointerCapture(e.pointerId);
  list.classList.add("still", "sorting"); // a finished rise animation would hold transform at none
  li.classList.add("dragging");
  closeMenu();

  const move = (ev) => {
    dy = Math.max(minDy, Math.min(maxDy, pointerY(ev) - startY));
    li.style.transform = `translateY(${dy}px)`;
    const mid = tops[from] + heights[from] / 2 + dy;
    to = 0;
    cards.forEach((c, i) => { if (i !== from && tops[i] + heights[i] / 2 < mid) to++; });
    cards.forEach((c, i) => {
      if (i === from) return;
      let off = 0;
      if (from < to && i > from && i <= to) off = -shift;
      if (from > to && i >= to && i < from) off = shift;
      c.style.transform = off ? `translateY(${off}px)` : "";
    });
  };
  const end = () => {
    grip.removeEventListener("pointermove", move);
    grip.removeEventListener("pointerup", end);
    grip.removeEventListener("pointercancel", end);
    const droppedAt = li.getBoundingClientRect().top;
    list.classList.remove("sorting");
    li.classList.remove("dragging");
    for (const c of cards) c.style.transform = "";
    dragging = false;
    if (to !== from) moveAccount(li.dataset.id, to, { droppedAt });
    else if (reloadAfterDrag) { reloadAfterDrag = false; load(); }
  };
  grip.addEventListener("pointermove", move);
  grip.addEventListener("pointerup", end);
  grip.addEventListener("pointercancel", end);
}

function gripKey(e) {
  if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
  e.preventDefault();
  if (busy || !state) return;
  const id = e.currentTarget.closest(".card").dataset.id;
  const i = state.accounts.findIndex((a) => a.id === id);
  const to = i + (e.key === "ArrowUp" ? -1 : 1);
  if (i < 0 || to < 0 || to >= state.accounts.length) return;
  moveAccount(id, to, { focus: true });
}

// Puts the account at place `to`, shows it right away, then saves the order.
async function moveAccount(id, to, { droppedAt, focus } = {}) {
  const ids = state.accounts.map((a) => a.id);
  const from = ids.indexOf(id);
  if (from < 0 || from === to) return;
  ids.splice(to, 0, ids.splice(from, 1)[0]);
  state.accounts = ids.map((x) => state.accounts.find((a) => a.id === x));
  renderAccounts();
  const li = $("#accounts").querySelector(`.card[data-id="${CSS.escape(id)}"]`);
  if (li && droppedAt !== undefined) { // glide from where it was dropped
    li.animate([{ transform: `translateY(${droppedAt - li.getBoundingClientRect().top}px)` }, { transform: "none" }], { duration: 160, easing: "cubic-bezier(.2,.7,.2,1)" });
  }
  if (li && focus) li.querySelector(".grip")?.focus();
  try {
    await api("/api/reorder", { ids });
  } catch (err) {
    toast(err.message, "err");
    await load();
  }
  if (reloadAfterDrag) { reloadAfterDrag = false; load(); }
}

// ---------- Ctrl+1…9: switch from the keyboard ----------

// The numbers show only while Ctrl is held a moment (not on every Ctrl+C).
let ctrlTimer = 0;
function hideKeys() {
  clearTimeout(ctrlTimer);
  document.body.classList.remove("ctrl-held");
}
document.addEventListener("keydown", (e) => {
  if (e.key === "Control") {
    if (!e.repeat) { clearTimeout(ctrlTimer); ctrlTimer = setTimeout(() => document.body.classList.add("ctrl-held"), 350); }
    return;
  }
  hideKeys();
  if (!e.ctrlKey || e.altKey || e.shiftKey || e.metaKey) return;
  const n = /^(?:Digit|Numpad)([1-9])$/.exec(e.code); // e.code: the same keys in AZERTY
  if (!n) return;
  e.preventDefault();
  if (!state || busy || dragging || openedMenu || !$("#modal-root").hidden) return;
  const a = state.accounts[Number(n[1]) - 1];
  if (!a || a.id === state.currentId) return;
  a.signedOut ? relogin(a) : switchTo(a);
});
document.addEventListener("keyup", (e) => { if (e.key === "Control") hideKeys(); });
window.addEventListener("blur", hideKeys);

function emptyState() {
  const art = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  art.setAttribute("class", "empty-art");
  art.setAttribute("viewBox", "0 0 92 56");
  art.innerHTML =
    '<rect x="4" y="10" width="62" height="36" rx="9" fill="#fff" fill-opacity=".08" stroke="#fff" stroke-opacity=".18"/>' +
    '<rect x="26" y="6" width="62" height="36" rx="9" fill="#fff" fill-opacity=".14" stroke="#fff" stroke-opacity=".3"/>' +
    '<circle cx="47" cy="24" r="7.5" fill="#fff" fill-opacity=".35"/><circle cx="54" cy="24" r="7.5" fill="none" stroke="#fff" stroke-width="2"/>';
  return h("div.empty", {}, art,
    h("h3", { text: t("emptyTitle") }),
    h("p", { text: t("emptyText") }),
    stepsList(t("emptySteps")),
    h("button.btn.primary", { onclick: saveCurrent }, t("saveConnected")));
}

// ---------- Menu d'une carte ----------

let openedMenu = null;

function closeMenu() {
  if (!openedMenu) return;
  openedMenu.el.remove();
  openedMenu.anchor.setAttribute("aria-expanded", "false");
  openedMenu = null;
}

function openMenu(anchor, acc) {
  const same = openedMenu && openedMenu.anchor === anchor;
  closeMenu();
  if (same) return;
  const el = h("div.menu", { role: "menu" },
    acc.tracker ? h("button", { role: "menuitem", onclick: () => { closeMenu(); openTracker(acc, "valorant"); } }, icon("stats"), t("tracker")) : null,
    acc.tracker ? h("button", { role: "menuitem", onclick: () => { closeMenu(); openTracker(acc, "lol"); } }, icon("stats"), t("trackerLol")) : null,
    acc.tracker ? h("button", { role: "menuitem", onclick: () => { closeMenu(); chooseLolRegion(acc); } }, icon("pencil"), t("lolRegion", (acc.lolRegion || "euw").toUpperCase())) : null,
    acc.id === state.currentId ? h("button", { role: "menuitem", onclick: () => { closeMenu(); copySettings(acc); } }, icon("copy"), t("copySettings") + "…") : null,
    acc.settingsBackup ? h("button", { role: "menuitem", onclick: () => { closeMenu(); restoreSettings(acc); } }, icon("undo"), t("restoreSettings")) : null,
    acc.settingsPending ? h("button", { role: "menuitem", onclick: () => { closeMenu(); cancelSettings(acc); } }, icon("x"), t("cancelSettings")) : null,
    h("button", { role: "menuitem", onclick: () => { closeMenu(); renameAccount(acc); } }, icon("pencil"), t("rename")),
    h("button.danger", { role: "menuitem", onclick: () => { closeMenu(); deleteAccount(acc); } }, icon("trash"), t("del")));
  document.body.append(el);
  const r = anchor.getBoundingClientRect();
  let top = r.bottom + 6;
  if (top + el.offsetHeight > window.innerHeight - 8) top = r.top - el.offsetHeight - 6;
  el.style.top = `${Math.max(8, top)}px`;
  el.style.left = `${Math.max(8, r.right - el.offsetWidth)}px`;
  anchor.setAttribute("aria-expanded", "true");
  openedMenu = { el, anchor };
  el.querySelector("button").focus();
}

document.addEventListener("pointerdown", (e) => {
  if (openedMenu && !openedMenu.el.contains(e.target) && !openedMenu.anchor.contains(e.target)) closeMenu();
});
document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeMenu(); });
$("#main").addEventListener("scroll", closeMenu, { passive: true });

// ---------- Dialogs ----------

function dialog({ ic = "info", tone = "", title, body, node, input, confirm = t("ok"), cancel = t("cancel"), danger = false, alert = false }) {
  return new Promise((resolve) => {
    const root = $("#modal-root");
    let field = null;
    const finish = (val) => {
      document.removeEventListener("keydown", onKey, true);
      root.hidden = true;
      root.replaceChildren();
      resolve(val);
    };
    const ok = () => {
      if (!input) return finish(true);
      const v = field.value.trim();
      if (input.required && !v) { field.focus(); return; }
      finish(v);
    };
    const onKey = (e) => {
      if (e.key === "Escape") { e.stopPropagation(); finish(alert ? true : null); }
      else if (e.key === "Enter" && !(e.target instanceof HTMLButtonElement)) { e.preventDefault(); ok(); }
    };
    const main = h("button.btn" + (danger ? ".danger" : ".primary"), { onclick: ok }, confirm);
    const modal = h("div.modal", { role: "dialog", "aria-modal": "true", "aria-label": title },
      h("div.modal-icon" + (tone ? "." + tone : ""), {}, icon(ic)),
      h("h3", { text: title }),
      body ? h("div.modal-body", { text: body }) : null,
      node || null,
      input ? h("div.field", {},
        h("label", { for: "dlg-input", text: input.label }),
        field = h("input", { id: "dlg-input", type: "text", maxlength: "64", placeholder: input.placeholder || "", autocomplete: "off", spellcheck: "false" })) : null,
      h("div.modal-actions", {}, alert ? null : h("button.btn", { onclick: () => finish(null) }, cancel), main));
    if (field) field.value = input.value || "";
    root.replaceChildren(modal);
    root.hidden = false;
    root.onpointerdown = (e) => { if (e.target === root) finish(alert ? true : null); };
    document.addEventListener("keydown", onKey, true);
    setTimeout(() => { if (field) { field.focus(); field.select(); } else main.focus({ preventScroll: true }); }, 30);
  });
}

const failDialog = (message) => dialog({ ic: "alert", title: t("failTitle"), body: message, confirm: t("ok"), alert: true });

// ---------- Notifications ----------

function toast(message, kind = "ok") {
  const el = h("div.toast." + kind, { role: "status" }, h("span.dot", {}, icon(kind === "ok" ? "check" : "x")), h("span", { text: message }));
  $("#toasts").append(el);
  setTimeout(() => { el.classList.add("out"); setTimeout(() => el.remove(), 300); }, kind === "ok" ? 3400 : 6000);
}

// ---------- Long operations ----------

function showBusy(title) {
  $("#busy-title").textContent = title;
  $("#busy-step").textContent = t("preparing");
  $("#busy").hidden = false;
}
function hideBusy() { $("#busy").hidden = true; }

async function operation(title, path, body = {}) {
  if (busy) return;
  busy = true;
  closeMenu();
  showBusy(title);
  try {
    let res;
    const extra = { closeGames: false };
    for (let tries = 0; !res && tries < 3; tries++) {
      try {
        res = await api(path, { ...body, ...extra });
      } catch (e) {
        let go;
        if (e.code === "elsewhere") { // someone is on this account on another device
          hideBusy();
          go = await dialog({
            ic: "alert", tone: "warn", danger: true,
            title: t(isPlaying(e.activity) ? "elsewherePlaying" : "elsewhereOnline"),
            body: e.message,
            confirm: t("elsewhereGo"),
          });
          extra.anyway = true;
        } else if (e.code === "games") {
          hideBusy();
          go = await dialog({
            ic: "alert", tone: "warn", danger: true,
            title: t("isOpen", e.games.join(t("and"))),
            body: t("gamesBody"),
            confirm: t("closeContinue"),
          });
          extra.closeGames = true;
        } else {
          throw e;
        }
        if (!go) return;
        showBusy(title);
      }
    }
    hideBusy();
    if (res.message) toast(res.message, "ok");
    if (res.warning) await dialog({ ic: "alert", tone: "warn", title: t("checkTitle"), body: res.warning, confirm: t("gotIt"), alert: true });
  } catch (e) {
    hideBusy();
    await failDialog(e.message);
  } finally {
    hideBusy();
    busy = false;
    await load();
  }
}

function switchTo(acc) {
  operation(t("opSwitch"), "/api/switch", { id: acc.id });
}

async function saveCurrent() {
  const s = (state && state.session) || {};
  if (s.state === "saved") {
    operation(t("opUpdate"), "/api/save", { name: "" });
    return;
  }
  const name = await dialog({
    ic: "save", tone: "ok",
    title: t("saveConnected"),
    body: t("saveBody"),
    input: { label: t("nameLabel"), value: s.riotId || "", placeholder: t("namePlaceholder"), required: !s.riotId },
    confirm: t("save"),
  });
  if (name === null) return;
  operation(t("opSave"), "/api/save", { name });
}

async function addAccount() {
  const node = h("div", {}, stepsList(t("addSteps")), h("div.callout", { text: t("neverSignOut") }));
  const go = await dialog({ ic: "plus", title: t("addAccount"), node, confirm: t("letsGo") });
  if (go) operation(t("opNew"), "/api/add");
}

// A saved session that no longer signs in: sign in to the account once more,
// then Save updates it.
async function relogin(acc) {
  const node = h("div", {}, stepsList(t("reloginSteps")), h("div.callout", { text: t("neverSignOut") }));
  const go = await dialog({ ic: "refresh", title: t("reloginTitle", acc.name), node, confirm: t("letsGo") });
  if (go) operation(t("opNew"), "/api/add");
}

async function renameAccount(acc) {
  const name = await dialog({ ic: "pencil", title: t("rename"), input: { label: t("newName"), value: acc.name, required: true }, confirm: t("rename") });
  if (!name || name === acc.name) return;
  try {
    await api("/api/rename", { id: acc.id, name });
    toast(t("renamed"));
  } catch (e) {
    await failDialog(e.message);
  }
  await load();
}

async function deleteAccount(acc) {
  const go = await dialog({ ic: "trash", title: t("deleteTitle", acc.name), body: t("deleteBody"), confirm: t("del"), danger: true });
  if (!go) return;
  try {
    await api("/api/delete", { id: acc.id });
    toast(t("deleted", acc.name));
  } catch (e) {
    await failDialog(e.message);
  }
  await load();
}

// ---------- VALORANT settings copy ----------

function settingsTag(a) {
  if (!a.settingsPending) return null;
  const restore = a.settingsPending === "restore";
  const label = restore ? t("pendingRestoreTitle") : t("pendingCopyTitle", a.settingsFrom || "?");
  return h("span.pending", { title: label, "aria-label": label, role: "img" }, icon(restore ? "undo" : "copy"));
}

async function copySettings(acc) {
  const others = state.accounts.filter((x) => x.id !== acc.id);
  if (!others.length) { toast(t("copyNeedOther"), "err"); return; }
  if (!state.clientRunning) {
    const open = await dialog({ ic: "copy", title: t("copySettings"), body: t("copyNeedClient", acc.name), confirm: t("openClient") });
    if (open) openClient();
    return;
  }
  const boxes = others.map((o) => {
    const box = h("input", { type: "checkbox", id: "copy-" + o.id });
    box.checked = true;
    box.dataset.id = o.id;
    return box;
  });
  const node = h("div", {},
    h("div.pick", {}, ...others.map((o, i) =>
      h("label.switch-row", { for: "copy-" + o.id }, boxes[i], h("span.switch", {}), h("span", { text: o.name })))),
    h("div.callout", { text: t("copySettingsNote") }));
  const go = await dialog({ ic: "copy", title: t("copySettings"), body: t("copySettingsBody", acc.name), node, confirm: t("copyVerb") });
  if (!go) return;
  const ids = boxes.filter((b) => b.checked).map((b) => b.dataset.id);
  if (!ids.length) { toast(t("copyPickOne"), "err"); return; }
  operation(t("opSettings"), "/api/valorant-settings/copy", { id: acc.id, ids });
}

async function restoreSettings(acc) {
  const go = await dialog({ ic: "undo", title: t("restoreTitle"), body: t("restoreBody", acc.name), confirm: t("restoreVerb") });
  if (go) operation(t("opSettings"), "/api/valorant-settings/restore", { id: acc.id });
}

async function cancelSettings(acc) {
  try {
    await api("/api/valorant-settings/cancel", { id: acc.id });
    toast(t("settingsCanceled"));
  } catch (e) {
    await failDialog(e.message);
  }
  await load();
}

// Stats follow the game picked in "Open after switching": op.gg with LoL,
// tracker.gg otherwise. Both are also in each account's ⋯ menu.
const statsGame = () => (state && state.launch === 2 ? "lol" : "valorant");
const statsTitle = (acc) => t(statsGame() === "lol" ? "statsLolOf" : "statsOf", acc.riotId || acc.name);

async function openTracker(acc, game) {
  try {
    await api("/api/open-tracker", { id: acc.id, game });
  } catch (e) {
    await failDialog(e.message);
  }
}

const LOL_REGIONS = ["euw", "eune", "tr", "na", "kr", "br", "lan", "las", "oce", "jp", "ru", "me", "sea", "tw", "vn"];
async function chooseLolRegion(acc) {
  const cur = acc.lolRegion || "euw";
  const select = h("select.region-select", { "aria-label": t("lolRegionTitle") },
    ...LOL_REGIONS.map((r) => h("option", { value: r, text: r.toUpperCase(), selected: r === cur })));
  const ok = await dialog({ ic: "stats", title: t("lolRegionTitle"), body: t("lolRegionBody"), node: h("div.field", {}, select), confirm: t("ok") });
  if (!ok || select.value === cur) return;
  try {
    await api("/api/lol-region", { id: acc.id, region: select.value });
    toast(t("lolRegionSaved", select.value.toUpperCase()));
  } catch (e) {
    await failDialog(e.message);
  }
  await load();
}

async function openClient() {
  try {
    await api("/api/open-client", {});
    toast(t("clientOpened"));
  } catch (e) {
    await failDialog(e.message);
  }
}

// ---------- Updates ----------

let updateDismissed = "";

function renderUpdate() {
  const el = $("#update-banner");
  const u = state.update;
  if (!u || u.version === updateDismissed) { el.hidden = true; el.replaceChildren(); return; }
  el.replaceChildren(
    h("span.update-dot", {}, icon("refresh")),
    h("span.update-text", { text: t("updateAvailable", u.version) }),
    h("button.update-news", { type: "button", onclick: openNews }, t("updateNews")),
    h("button.btn.small.primary", { type: "button", onclick: installUpdate }, t("updateInstall")),
    h("button.update-close", { type: "button", title: t("updateDismiss"), "aria-label": t("updateDismiss"),
      onclick: () => { updateDismissed = u.version; renderUpdate(); } }, icon("x")));
  el.hidden = false;
}

async function openUpdate() {
  try { await api("/api/open-update", {}); } catch (e) { toast(e.message, "err"); }
}

// Release notes (Markdown from GitHub) as plain elements: headings, lists,
// bold, code. Built from text nodes only, so nothing in them can run as HTML.
function inlineMd(text) {
  const out = [];
  const re = /\*\*([^*]+)\*\*|`([^`]+)`|\[([^\]]+)\]\([^)]*\)/g;
  let last = 0, m;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    if (m[1] != null) out.push(h("b", { text: m[1] }));
    else if (m[2] != null) out.push(h("code", { text: m[2] }));
    else out.push(m[3]); // a link: its text only
    last = re.lastIndex;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}
function notesNode(md) {
  const box = h("div.notes");
  let list = null;
  for (const raw of md.split("\n")) {
    const line = raw.trim();
    const head = line.match(/^#{1,6}\s+(.*)$/);
    const item = line.match(/^[-*]\s+(.*)$/);
    if (!line) list = null;
    else if (head) { list = null; box.append(h("h4", {}, inlineMd(head[1]))); }
    else if (item) { if (!list) box.append(list = h("ul")); list.append(h("li", {}, inlineMd(item[1]))); }
    else { list = null; box.append(h("p", {}, inlineMd(line))); }
  }
  return box;
}

// "What's new": the new version's notes, right here (the GitHub page if
// there are none), with Install.
async function openNews() {
  const u = state && state.update;
  if (!u) return;
  if (!u.notes) return openUpdate();
  const node = h("div", {}, notesNode(u.notes), h("button.linkish", { type: "button", onclick: openUpdate }, t("seeOnGitHub")));
  if (await dialog({ ic: "info", title: t("newsTitle", u.version), node, confirm: t("updateInstall"), cancel: t("close") })) installUpdate();
}

// One click: Swapr downloads the new version, checks its SHA-256 and
// restarts; this window closes and the new one opens.
async function installUpdate() {
  const u = state && state.update;
  if (!u || busy) return;
  busy = true;
  $("#modal-root").hidden = true;
  $("#modal-root").replaceChildren();
  showBusy(t("updatingTitle"));
  try {
    await api("/api/install-update", {});
    $("#busy-step").textContent = t("updateRestarting", u.version);
  } catch (e) {
    hideBusy();
    busy = false;
    if (e.code === "folder") {
      if (await dialog({ ic: "alert", tone: "warn", title: t("updateFolderTitle"), body: e.message, confirm: t("updateOpenPage") })) openUpdate();
    } else {
      failDialog(e.message);
    }
  }
}

async function checkUpdates() {
  const r = await api("/api/update-check", {});
  await load();
  return r;
}

// The result of "Check now", shown in the Updates card: green when Swapr is
// up to date, red with a Download button when a newer version exists.
function updateStatus(el, kind, text) {
  el.className = "upd-status " + kind;
  const dot = h("span.upd-status-dot", {}, icon(kind === "ok" ? "check" : kind === "new" ? "refresh" : "alert"));
  const parts = [dot, h("span.upd-status-text", { text })];
  if (kind === "new") parts.push(h("button.update-news", { type: "button", onclick: openNews }, t("updateNews")), h("button.btn.small.primary", { type: "button", onclick: installUpdate }, t("updateInstall")));
  el.replaceChildren(...parts);
  el.hidden = false;
}

function updateSection() {
  const sw = h("input", { type: "checkbox", id: "upd-auto" });
  sw.checked = !!(state && state.updateCheck);
  sw.addEventListener("change", async () => {
    sw.disabled = true;
    try {
      await api("/api/settings", { updateCheck: sw.checked });
      state.updateCheck = sw.checked;
      if (sw.checked) await checkUpdates().catch(() => {});
      else { state.update = null; render(); }
    } catch (e) {
      sw.checked = !sw.checked;
      toast(e.message, "err");
    }
    sw.disabled = false;
  });
  const status = h("div.upd-status", { role: "status", "aria-live": "polite" });
  status.hidden = true;
  const btn = h("button.btn.small", { type: "button" }, t("updatesCheckNow"));
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    btn.classList.add("checking");
    btn.replaceChildren(icon("refresh"), t("updatesChecking"));
    status.hidden = true;
    // a short minimum, so the loading is seen even when GitHub answers at once
    const pause = new Promise((r) => setTimeout(r, 650));
    let res = null, err = null;
    try { res = await checkUpdates(); } catch (e) { err = e; }
    await pause;
    if (err) updateStatus(status, "err", err.message);
    else if (res.newer) updateStatus(status, "new", t("updStatusNew", String(res.version).replace(/^v/i, "")));
    else updateStatus(status, "ok", t("updStatusOk", state.version || res.version));
    btn.classList.remove("checking");
    btn.replaceChildren(t("updatesCheckNow"));
    btn.disabled = false;
  });
  return h("div.updates", {},
    h("div.updates-head", {}, h("span.updates-title", { text: t("updatesTitle") }), btn),
    status,
    h("label.switch-row", { for: "upd-auto" }, sw, h("span.switch", {}), h("span", { text: t("updatesAuto") })),
    h("p.updates-note", { text: t("updatesNote") }));
}

// A setting switch saved through /api/settings (key: startMenu, startup).
function settingSwitch(key, label) {
  const sw = h("input", { type: "checkbox", id: "set-" + key });
  sw.checked = !!(state && state[key]);
  sw.addEventListener("change", async () => {
    sw.disabled = true;
    try {
      const r = await api("/api/settings", { [key]: sw.checked });
      state[key] = sw.checked;
      if (r && r.warning) toast(r.warning, "err");
    } catch (e) {
      sw.checked = !sw.checked;
      toast(e.message, "err");
    }
    sw.disabled = false;
  });
  return h("label.switch-row", { for: "set-" + key }, sw, h("span.switch", {}), h("span", { text: t(label) }));
}

function windowsSection() {
  return h("div.updates", {},
    h("div.updates-head", {}, h("span.updates-title", { text: t("windowsTitle") })),
    settingSwitch("startMenu", "startMenuSwitch"),
    h("p.updates-note", { text: t("startMenuNote") }),
    settingSwitch("startup", "startupSwitch"),
    h("p.updates-note", { text: t("startupNote") }),
    settingSwitch("closeQuits", "closeQuitsSwitch"),
    h("p.updates-note", { text: t("closeQuitsNote") }),
    h("p.jump-tip", {}, icon("tray"), h("span", { text: t("trayTip") })),
    h("p.jump-tip", {}, icon("pin"), h("span", { text: t("jumpTip") })));
}

function showHelp() {
  const note = h("div.modal-body", { text: t("helpNote") });
  note.style.marginTop = "14px";
  const legal = h("p.legal", {}, h("b", { text: `Swapr ${state && state.version ? state.version : ""}`.trim() }), " — ", t("disclaimer"));
  const node = h("div", {}, stepsList(t("helpSteps")), note, h("div.callout", { text: t("helpNeverSignOut") }), legal);
  dialog({ ic: "info", title: t("helpTitle"), node, confirm: t("gotIt"), alert: true });
}

// "Something wrong?": opens the bug report form on GitHub.
function bugSection() {
  const btn = h("button.btn.small", { type: "button" }, icon("alert"), t("bugButton"));
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    try { await api("/api/report-bug", {}); } catch (e) { toast(e.message, "err"); }
    btn.disabled = false;
  });
  return h("div.updates", {},
    h("div.updates-head", {}, h("span.updates-title", { text: t("bugTitle") }), btn),
    h("p.updates-note", { text: t("bugNote") }));
}

// Language: FR / EN. Changing it reopens Settings in the new language.
function langSection() {
  const pick = (l) => h("button", { type: "button", "data-l": l, "aria-pressed": String(lang === l), onclick: async () => {
    if (l === lang) return;
    await setLanguage(l);
    $("#modal-root .modal-actions .btn")?.click();
    setTimeout(showSettings, 60);
  } }, l.toUpperCase());
  return h("div.updates", {},
    h("div.updates-head", {}, h("span.updates-title", { text: t("langLabel") }),
      h("div.lang", { id: "lang", role: "group", "aria-label": t("langLabel") }, pick("fr"), pick("en"))));
}

// Settings: Windows (Start menu, open with Windows), updates and bug report. Also opened
// from "Settings" in the menu of the icon next to the clock.
let settingsOpen = false;
async function showSettings() {
  if (settingsOpen) return;
  settingsOpen = true;
  const node = h("div.settings", {}, langSection(), windowsSection(), updateSection(), bugSection(),
    state && state.version ? h("p.version-tag", { text: "Swapr " + state.version }) : null);
  await dialog({ ic: "gear", title: t("settingsTitle"), node, confirm: t("close"), alert: true });
  settingsOpen = false;
}

// Asked by Swapr (menu next to the clock): wait for the state, and don't
// cover a dialog or an operation in progress.
let settingsWanted = false;
function settingsAsked() {
  settingsWanted = true;
  if (!state || busy || !$("#modal-root").hidden) return;
  settingsWanted = false;
  showSettings();
}

// ---------- Choice of what opens ----------

const GAMES = { 1: ["valorant", "VALORANT"], 2: ["league", "LoL"] };
const launchNote = h("p.launch-note", { role: "status" });
$("#launch").after(launchNote);
function renderLaunch() {
  const inst = state.installed || {};
  for (const b of document.querySelectorAll("#launch button")) {
    const v = Number(b.dataset.v);
    b.setAttribute("aria-checked", String(v === state.launch));
    b.classList.toggle("missing", !!GAMES[v] && inst[GAMES[v][0]] === false);
  }
  const g = GAMES[state.launch];
  const missing = g && inst[g[0]] === false;
  launchNote.textContent = missing ? t("notInstalled", g[1]) : "";
  launchNote.hidden = !missing;
  placeThumb(true);
}

// The white thumb behind the choice: it stretches towards the new option
// like a drop of liquid and settles with a small bounce.
const thumb = h("span.seg-thumb", { "aria-hidden": "true" });
$("#launch").prepend(thumb);
$("#launch").classList.add("has-thumb");
let thumbAt = null; // { v, x, w }
function placeThumb(animate) {
  const btn = $("#launch button[aria-checked='true']");
  if (!btn) { thumb.style.opacity = "0"; thumbAt = null; return; }
  const to = { v: btn.dataset.v, x: btn.offsetLeft, w: btn.offsetWidth };
  const from = thumbAt;
  thumbAt = to;
  thumb.style.opacity = "1";
  thumb.style.transform = `translateX(${to.x}px)`;
  thumb.style.width = `${to.w}px`;
  if (!animate || !from || from.v === to.v || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const right = to.x > from.x;
  const mix = (a, b, k) => a + (b - a) * k;
  // Mid-way, the leading edge is almost there and the trailing one lags.
  const l = mix(from.x, to.x, right ? 0.3 : 0.8);
  const r = mix(from.x + from.w, to.x + to.w, right ? 0.8 : 0.3);
  thumb.animate([
    { transform: `translateX(${from.x}px)`, width: `${from.w}px` },
    { transform: `translateX(${l}px) scaleY(.9)`, width: `${r - l}px`, offset: 0.42 },
    { transform: `translateX(${to.x}px)`, width: `${to.w}px` },
  ], { duration: 560, easing: "cubic-bezier(.3, 1.25, .5, 1)" });
}
// The labels change width with the language or the window: follow without animating.
new ResizeObserver(() => placeThumb(false)).observe($("#launch"));

for (const b of document.querySelectorAll("#launch button")) {
  b.addEventListener("click", async () => {
    const v = Number(b.dataset.v);
    if (!state || state.launch === v) return;
    const prev = state.launch;
    state.launch = v;
    renderLaunch();
    renderHero();
    renderAccounts();
    try {
      await api("/api/settings", { launch: v });
    } catch (e) {
      state.launch = prev;
      render();
      toast(e.message, "err");
    }
  });
}

// ---------- Swapr's own window (WebView2) ----------

// In Swapr's own window there is no title bar: the header is where the window
// is dragged from (a double click maximizes it), and the minimize / maximize /
// close buttons sit at its end. In an Edge window (the fallback), Edge's own
// title bar does all that and none of this shows.
const nativeWin = window.chrome && window.chrome.webview;
function setupWindowControls() {
  if (!nativeWin) return;
  document.body.classList.add("native");
  const send = (m) => { try { nativeWin.postMessage(m); } catch { /* window closing */ } };
  // A word for Swapr's window log: the page runs, how big it sees itself.
  send(`log:started ${innerWidth}x${innerHeight} ${document.visibilityState}`);
  addEventListener("load", () => send(`log:loaded ${innerWidth}x${innerHeight} ${document.visibilityState}`));
  const svg = (d) => { const s = document.createElementNS("http://www.w3.org/2000/svg", "svg"); s.setAttribute("viewBox", "0 0 12 12"); s.setAttribute("aria-hidden", "true"); s.innerHTML = d; return s; };
  const MAX = '<rect x="1.5" y="1.5" width="9" height="9" rx="1.5"/>';
  const RESTORE = '<rect x="1.5" y="3.5" width="7" height="7" rx="1.2"/><path d="M3.5 3.5V2.7c0-.7.5-1.2 1.2-1.2h4.6c.7 0 1.2.5 1.2 1.2v4.6c0 .7-.5 1.2-1.2 1.2h-.8"/>';
  const maxBtn = h("button.winbtn", { type: "button", onclick: () => send("max") }, svg(MAX));
  const group = h("div.winctl", {},
    h("button.winbtn", { type: "button", onclick: () => send("min") }, svg('<path d="M2 6.5h8"/>')),
    maxBtn,
    h("button.winbtn.close", { type: "button", onclick: () => send("close") }, svg('<path d="M2.5 2.5l7 7M9.5 2.5l-7 7"/>')));
  $(".top-actions").append(group);
  const label = (maximized) => {
    const [m, r, c] = group.querySelectorAll("button");
    m.title = t("winMin"); m.setAttribute("aria-label", t("winMin"));
    r.title = t(maximized ? "winRestore" : "winMax"); r.setAttribute("aria-label", r.title);
    c.title = t("winClose"); c.setAttribute("aria-label", t("winClose"));
  };
  let maximized = false;
  label(false);
  nativeWin.addEventListener("message", (e) => {
    if (e.data !== "maximized" && e.data !== "restored") return;
    maximized = e.data === "maximized";
    document.body.classList.toggle("maximized", maximized);
    maxBtn.replaceChildren(svg(maximized ? RESTORE : MAX));
    label(maximized);
  });
  document.addEventListener("langchange", () => label(maximized));
  // Drag the window by its header; a double click maximizes or restores it.
  const top = $(".top");
  top.addEventListener("pointerdown", (e) => { if (e.button === 0 && !e.target.closest("button")) send("drag"); });
  top.addEventListener("dblclick", (e) => { if (!e.target.closest("button")) send("max"); });
}

// ---------- Startup ----------

applyStaticTexts();
setupWindowControls();
$("#add-btn").addEventListener("click", addAccount);
$("#help-btn").addEventListener("click", showHelp);
$("#settings-btn").addEventListener("click", showSettings);
document.addEventListener("contextmenu", (e) => { if (!(e.target instanceof HTMLInputElement)) e.preventDefault(); });
window.addEventListener("focus", () => { if (!busy) load(); });

function connectEvents() {
  const es = new EventSource("/api/events");
  let failures = 0;
  es.addEventListener("progress", (e) => { $("#busy-step").textContent = e.data; });
  es.addEventListener("refresh", () => { if (!busy) load(); });
  es.addEventListener("settings", settingsAsked);
  es.onopen = () => { failures = 0; $("#offline").hidden = true; };
  es.onerror = () => { failures += 1; if (failures >= 3) $("#offline").hidden = false; };
}

connectEvents();
load();
