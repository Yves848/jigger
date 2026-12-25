# jigger.psm1 — assistance winget et scoop dans PowerShell.
#
# C'est le pendant de jigger.plugin.zsh, avec les mêmes deux modes :
#
#   • popup vivant — dès que la ligne courante est une commande winget ou scoop, le
#     sélecteur s'affiche sous le prompt et suit la frappe, sans rien demander. ↓ (ou ^N)
#     fait entrer dans la liste, ↑ (ou ^P) en ressort et rend l'historique, ⇥ insère le
#     candidat courant, ⏎ le pose et exécute la ligne dans la même frappe, ^G ferme le
#     popup pour la ligne en cours. Un texte collé ne l'ouvre pas ; la frappe suivante, si.
#   • Tab classique — quand le popup vivant est éteint (JIGGER_LIVE=0), ⇥ ouvre le
#     sélecteur interactif plein écran (`jigger pick`).
#
# Là où zsh offre un hook appelé à chaque redessin de la ligne (line-pre-redraw),
# PSReadLine n'expose que des touches. On réenregistre donc chaque touche qui modifie la
# ligne — les caractères imprimables, mais aussi Retour arrière, Suppr et les
# déplacements du curseur — derrière un relais qui rappelle la fonction PSReadLine
# d'origine puis redessine le popup. Aucun comportement d'édition n'est réécrit : le
# relais ne fait qu'ajouter le rendu.
#
# L'affichage est écrit directement sur la console, sous la ligne de commande, entre un
# ESC 7 (mémorise le curseur) et un ESC 8 (le remet) : PSReadLine ne s'aperçoit de rien,
# puisque le curseur n'a pas bougé. Quand il n'y a pas la place — le prompt occupe la
# dernière ligne, ce qui est le cas ordinaire d'un terminal en usage —, on la fait en
# poussant l'écran, puis on recale l'ancre de PSReadLine (cf. New-JiggerRoom).
#
# Installation, dans $PROFILE :
#   Import-Module C:\chemin\vers\jigger\shell\jigger.psm1
# (le binaire `jigger` doit être dans le PATH.)

Set-StrictMode -Version Latest

# ── Réglages ──────────────────────────────────────────────────────────────────────────
# Tous se posent dans l'environnement *avant* l'Import-Module, comme les réglages zsh se
# posent avant le `source`.

function Get-JiggerSetting([string]$Name, $Default) {
    $v = [Environment]::GetEnvironmentVariable($Name)
    if ([string]::IsNullOrEmpty($v)) { return $Default }
    return $v
}

$script:Exe        = Get-JiggerSetting 'JIGGER_BIN' 'jigger'

# Les cadres sont dessinés en caractères semi-graphiques : sans console en UTF-8, ils
# arriveraient en charabia. PowerShell 7 s'en charge, pas 5.1.
#
# Posé AVANT la lecture de l'export ci-dessous, et c'est la raison principale de sa place :
# PowerShell décode la sortie d'une commande native avec [Console]::OutputEncoding. Plus bas,
# un « cache_dir » accentué revenait du binaire relu en CP850 — « é » en deux caractères —, et
# chaque processus fils recevait un chemin qui n'existe pas.
try {
    if ([Console]::OutputEncoding.CodePage -ne 65001) {
        [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
    }
} catch {
    # Pas de console (session redirigée, tâche planifiée) : il n'y a alors pas de popup
    # à dessiner non plus. Le reste du module — le bloc de prompt — fonctionne quand même.
}

# Les réglages du fichier de configuration, dictés par le binaire (ADR-0003) : une seule
# implémentation de la préséance existe, et elle est en Go. Le module ne lit pas le
# fichier, il demande — et l'export n'émet que ce que le fichier a fixé, jamais un défaut,
# jamais ce qui vient déjà de l'environnement.
#
# Placé AVANT les `Get-JiggerSetting` ci-dessous, sans quoi elles gagneraient. Silencieux si
# le binaire est absent ou trop ancien : les défauts s'appliquent alors.
#
# Le réglage de la console, lui, doit précéder CE bloc — voir juste au-dessus. Ne pas le
# redescendre sous prétexte qu'il sert au dessin des cadres.
try {
    $lignes = & $script:Exe config --export --shell powershell 2>$null
    if ($LASTEXITCODE -eq 0 -and $lignes) { $lignes | ForEach-Object { Invoke-Expression $_ } }
} catch { }

$script:Live       = (Get-JiggerSetting 'JIGGER_LIVE' '1') -ne '0'
$script:Rows       = [int](Get-JiggerSetting 'JIGGER_ROWS' 8)
$script:MinColumns = [int](Get-JiggerSetting 'JIGGER_MIN_COLUMNS' 30)
$script:InsertKey  = Get-JiggerSetting 'JIGGER_KEY' 'Tab'
if ($script:InsertKey -eq '^I') { $script:InsertKey = 'Tab' }   # notation zsh, acceptée telle quelle
# `ssh`, `scp` et `sftp` sont dans le DÉFAUT ci-dessous, pas dans la liste toujours-armée
# du bloc qui suit (`jigger`, `jg`). Ce n'est pas un oubli : `jigger` et `jg` sont les
# commandes DE jigger, les armer d'office va de soi et les éteindre serait un défaut
# (raison A-1 ci-dessous). `ssh`/`scp`/`sftp` sont des commandes TIERCES, que
# l'utilisateur peut légitimement ne pas vouloir voir interceptées — c'est justement ce à
# quoi sert JIGGER_COMMANDS. Les forcer lui retirerait ce choix. Voir l'ADR-0005.
$script:Commands   = @((Get-JiggerSetting 'JIGGER_COMMANDS' 'winget,scoop,ssh,scp,sftp') -split '[,\s]+' |
                        Where-Object { $_ })

# La façade arme le popup au même titre que les gestionnaires — et elle l'arme
# **toujours**, au lieu de figurer dans le défaut de JIGGER_COMMANDS. Deux raisons :
#
#   • une valeur posée par l'utilisateur — « winget,scoop », telle que la documentation
#     l'a montrée pendant trois versions — éteindrait sinon la façade sans qu'il l'ait
#     demandé, et sans qu'il puisse deviner le rapport ;
#   • le greffon zsh code `jigger` et `jg` en dur pour la même raison. Les deux côtés
#     doivent répondre à la même frappe.
#
# Et il faut bien **les deux noms** : le relais lit ce que l'utilisateur a tapé, pas
# l'expansion de l'alias. `jg install f` arrive tel quel dans le tampon de PSReadLine —
# c'est « jg » qu'il faut reconnaître, jamais « jigger » à sa place.
foreach ($nom in 'jigger', 'jg') {
    if ($script:Commands -notcontains $nom) { $script:Commands += $nom }
}

$script:Prompt     = (Get-JiggerSetting 'JIGGER_PROMPT' '0') -ne '0'
$script:PromptTTL  = [int](Get-JiggerSetting 'JIGGER_PROMPT_TTL' 1800)
$script:PromptSync = (Get-JiggerSetting 'JIGGER_PROMPT_SYNC' '1') -ne '0'

# Même règle que os.UserCacheDir() côté Go, pour que le module lise exactement le fichier
# que le binaire écrit. `jigger prompt --path` donne le chemin exact — mais l'interroger
# coûterait un processus par prompt.
#
# PowerShell 7 tourne aussi sur macOS et Linux, où %LOCALAPPDATA% n'existe pas : le
# `Join-Path` sur une valeur nulle faisait alors échouer l'Import-Module lui-même, avant
# la moindre ligne utile. Les trois plateformes sont donc traitées, comme le fait Go.
function Get-JiggerCacheDefaut {
    # `-or` court-circuite : sous Windows PowerShell 5.1, $IsWindows n'existe pas et le
    # mode strict refuserait de l'évaluer.
    if ($PSVersionTable.PSVersion.Major -lt 6 -or $IsWindows) {
        return Join-Path ([Environment]::GetEnvironmentVariable('LOCALAPPDATA')) 'jigger'
    }
    if ($IsMacOS) {
        return Join-Path $HOME 'Library/Caches/jigger'
    }
    $xdg = [Environment]::GetEnvironmentVariable('XDG_CACHE_HOME')
    if ([string]::IsNullOrEmpty($xdg)) { $xdg = Join-Path $HOME '.cache' }
    return Join-Path $xdg 'jigger'
}

$script:CacheDir   = Get-JiggerSetting 'JIGGER_CACHE_DIR' (Get-JiggerCacheDefaut)
$script:StatusFile = Join-Path $script:CacheDir 'status'

# Les gestionnaires apportés par un PLUGIN ne peuvent pas figurer dans le défaut de
# JIGGER_COMMANDS : ils dépendent de ce qui est installé sur la machine. `jigger warm` les
# dépose dans `plugin-commands`, un mot par ligne, et le module les lit ici — une lecture
# de fichier, jamais un lancement de jigger, le module refusant d'en payer un au
# chargement du profil. Un plugin installé mais jamais réchauffé n'est donc pas armé :
# `jigger warm --all` est la dernière étape de son installation (#140).
#
# JIGGER_PLUGIN_COMMANDS=0 refuse cet armement sans obliger à réécrire JIGGER_COMMANDS en
# entier — même esprit que l'ADR-0005 pour `ssh` : l'utilisateur garde la main sur ce que
# jigger intercepte. Le greffon zsh lit le même fichier et honore le même réglage : les
# deux côtés doivent répondre à la même frappe.
#
# La lecture est enveloppée : un fichier illisible ne doit pas empêcher un shell de
# s'ouvrir, pas plus qu'un descripteur de plugin cassé n'empêche jigger de compléter.
if ((Get-JiggerSetting 'JIGGER_PLUGIN_COMMANDS' '1') -ne '0') {
    $fichierPlugins = Join-Path $script:CacheDir 'plugin-commands'
    if (Test-Path -LiteralPath $fichierPlugins) {
        try {
            foreach ($mot in (Get-Content -LiteralPath $fichierPlugins -ErrorAction Stop)) {
                $mot = $mot.Trim()
                if ($mot -and $script:Commands -notcontains $mot) { $script:Commands += $mot }
            }
        } catch { }
    }
}

# Langue des messages du module. $env:JIGGER_LANG est déjà une variable d'environnement :
# le binaire la voit sans qu'on ait rien à exporter.
#
# Même découpage que côté binaire (internal/i18n/i18n.go, fonction depuisCode) : on
# minuscule puis on coupe au premier séparateur (`_`, `-` ou `.`), pour que « FR »,
# « fr-FR » et « fr_FR.UTF-8 » soient tous reconnus comme du français, pas seulement
# « fr » déjà en minuscules. `.Trim()` avant la casse reproduit le TrimSpace de
# depuisCode : sans conséquence pratique (une variable d'environnement n'a normalement pas
# d'espace de bord), mais le commentaire promet la parité, qu'il la tienne.
#
# La résolution doit aussi *continuer* d'une source à l'autre quand celle-ci ne porte pas
# un code reconnu — exactement ce que fait depuisCode(), appelée en boucle par resoudre()
# côté binaire. S'arrêter dès que $env:JIGGER_LANG est non vide, reconnu ou pas (l'ancien
# code), désynchronisait le module du binaire dès que JIGGER_LANG portait un code que
# jigger ne sait pas traduire (JIGGER_LANG=ja, par exemple) : le binaire retombait sur
# LC_ALL/LC_MESSAGES/LANG et pouvait afficher du français, tandis que le module restait
# bloqué sur « ja » → anglais sans même les regarder. La tâche 7 (vérification croisée sous
# plusieurs locales) l'a débusqué.
#
# Même ordre que resoudre() (internal/i18n/i18n.go) : JIGGER_LANG, puis LC_ALL,
# LC_MESSAGES, LANG — ces trois-là existent aussi sous PowerShell 7 hors Windows, où
# $env: les expose comme n'importe quelle variable d'environnement. CurrentUICulture ne
# rejoint la liste que sous Windows : c'est là, et seulement là, que cultureSysteme()
# (internal/i18n/langue_windows.go) rend une valeur côté binaire — la chaîne vide partout
# ailleurs (internal/i18n/langue_unix.go), les variables POSIX ayant déjà été consultées.
# La consulter aussi hors Windows ajouterait une source que le binaire n'a pas — la tâche 7
# l'a mesuré : sous macOS, sans aucune variable de locale posée, cela rendait « fr » (la
# préférence système, AppleLocale) quand le binaire, lui, retombe sur l'anglais.
$script:Lang = 'en'
$candidats = @($env:JIGGER_LANG, $env:LC_ALL, $env:LC_MESSAGES, $env:LANG)
# `-or` court-circuite : sous Windows PowerShell 5.1, $IsWindows n'existe pas et le mode
# strict refuserait de l'évaluer (même garde qu'à Get-JiggerCacheDefaut, ci-dessus).
if ($PSVersionTable.PSVersion.Major -lt 6 -or $IsWindows) {
    $candidats += [System.Globalization.CultureInfo]::CurrentUICulture.TwoLetterISOLanguageName
}
foreach ($candidat in $candidats) {
    if ([string]::IsNullOrEmpty($candidat)) { continue }
    $candidat = $candidat.Trim()
    if ([string]::IsNullOrEmpty($candidat)) { continue }
    # Comparaison en minuscules explicite : elle ne doit rien à l'insensibilité à la casse
    # implicite de -eq, qui la casserait silencieusement si quelqu'un passait un jour à -ceq.
    $code = ($candidat.ToLowerInvariant() -split '[_.-]')[0]
    if ($code -eq 'fr' -or $code -eq 'en') { $script:Lang = $code; break }
}

function Get-JiggerText([string]$En, [string]$Fr) {
    if ($script:Lang -eq 'fr') { return $Fr }
    return $En
}

# Touches supplémentaires à relayer, en plus des ASCII imprimables : sur un clavier
# AZERTY, la rangée des chiffres non pressée donne « éèçàù », qui doivent eux aussi
# rafraîchir le popup.
$script:ExtraKeys  = Get-JiggerSetting 'JIGGER_KEYS_EXTRA' 'éèêàçùâîôûëïüö°²µ§£€'

# Séquences d'échappement, nommées une fois pour toutes : écrites en clair dans une
# chaîne PowerShell, « $ESC7 » désignerait une variable nommée ESC7.
$ESC     = [char]27
$SAVE    = "$ESC" + '7'    # DECSC — mémorise la position du curseur
$RESTORE = "$ESC" + '8'    # DECRC — la restitue
$CLREOL  = "$ESC" + '[K'   # efface jusqu'au bord droit
$CLRDOWN = "$ESC" + '[J'   # efface tout ce qui suit à l'écran

# ── État du popup ─────────────────────────────────────────────────────────────────────
# Candidat courant ; -1 : rien n'est choisi. `render` désigne alors le premier — sauf dans une
# liste de noms qui contiennent le mot sans commencer par lui, où personne ne l'a choisi (#220).
$script:Sel       = -1
$script:SelLine   = ''     # ligne pour laquelle $Sel a un sens
$script:Dismissed = $false # ^G : popup fermé jusqu'à la fin de la ligne
$script:Count     = 0      # candidats du dernier rendu
$script:Left      = ''     # ligne (jusqu'au curseur) après insertion du candidat courant
$script:Enter     = $true   # ⏎ pose-t-il le candidat ? (champ enter= de render)
$script:Frame     = ''     # cadre déjà rendu (évite un processus par redessin)
$script:Key       = ''     # signature du dernier rendu
$script:Shown     = $false # un cadre est-il actuellement à l'écran ?
$script:Failures  = 0      # échecs d'affichage d'affilée
$script:Focused   = $false # le popup a-t-il le clavier ? (cf. Step-JiggerSelection)
# Mode de filtre : $false = préfixe (le comportement historique), $true = expression
# rationnelle. Il vaut pour la session : le titre du cadre affiche « [regex] » tant qu'il
# est actif, donc on ne l'oublie pas.
$script:Regex     = $false
# Collage (cf. Step-JiggerPaste).
$script:Colle     = $null  # la ligne telle qu'un collage l'a laissée : le popup s'y tait
$script:Rafale    = $false # un collage est en train d'arriver, caractère par caractère
$script:Rapides   = 0      # caractères arrivés coup sur coup
$script:Retard    = $false # le cadre reste à refaire : une touche suivait déjà
$script:Chrono    = [System.Diagnostics.Stopwatch]::StartNew()   # depuis le dernier caractère

# ── Vérifications d'installation ──────────────────────────────────────────────────────

if (-not (Get-Command $script:Exe -ErrorAction SilentlyContinue)) {
    Write-Warning (Get-JiggerText `
        "jigger: binary `"$($script:Exe)`" not found in PATH. Module inactive." `
        "jigger : binaire « $($script:Exe) » introuvable dans le PATH. Module inactif.")
    return
}

# Le module et le binaire vont par paire : le module passe à `jigger render` des options
# qu'un binaire plus ancien ne connaît pas. Celui-ci sortirait alors en erreur, et le
# popup ne s'afficherait jamais — sans un mot, ce qui est la pire façon de tomber en
# panne. Un appel au démarrage (~25 ms) suffit à le dire.
#
# Une version illisible laisse $version à $null, et le binaire est accepté : c'est voulu.
# « HEAD-<commit> » (`brew install --HEAD`) est une compilation de développement (#229).
$script:VersionRequise = [version]'0.11.0'
$version = $null
try {
    $brut = @(& $script:Exe --version 2>$null)[0]
    $version = [version](($brut -split '\s+')[-1])
} catch { }
if ($version -and $version -lt $script:VersionRequise) {
    $chemin = (Get-Command $script:Exe).Source
    Write-Warning (Get-JiggerText `
        "jigger: the binary at $chemin is $version, but this module requires $($script:VersionRequise). Rebuild it (`"pwsh -File install-windows.ps1`") or replace the one in PATH. Module inactive." `
        "jigger : le binaire $chemin est en $version, or ce module en demande $($script:VersionRequise). Recompile-le (« pwsh -File install-windows.ps1 ») ou remplace celui du PATH. Module inactif.")
    return
}

# ── jg, l'alias court de la façade ────────────────────────────────────────────────────
#
# Le pendant de l'`alias jg=jigger` du greffon zsh. Il désigne $script:Exe plutôt que le
# mot « jigger » : quand JIGGER_BIN nomme un autre binaire — celui d'un dépôt, pendant un
# développement —, `jg` et le popup doivent parler du même exécutable. Sans JIGGER_BIN les
# deux se confondent, $script:Exe valant « jigger ».
#
# Posé APRÈS les vérifications ci-dessus, comme côté zsh : un alias vers un binaire absent
# ou trop ancien ne rendrait service à personne. Mais AVANT celle de PSReadLine, et exporté
# sur place : son absence n'éteint que le popup, pas la syntaxe unique — et le module rend
# alors la main sans jamais atteindre l'Export-ModuleMember de la fin.
#
# `Remove-Module jigger` reprend l'alias avec le reste : c'est la porte de sortie de qui
# tenait déjà à son propre `jg`.
Set-Alias -Name jg -Value $script:Exe
Export-ModuleMember -Alias jg

if (-not (Get-Module PSReadLine)) {
    Import-Module PSReadLine -ErrorAction SilentlyContinue
}
if (-not (Get-Module PSReadLine)) {
    Write-Warning (Get-JiggerText `
        'jigger: PSReadLine is missing. Module inactive.' `
        'jigger : PSReadLine est absent. Module inactif.')
    return
}
# En mode Vi, les caractères imprimables ne s'insèrent pas toujours : les relayer
# casserait la navigation en mode commande. On garde alors le seul mode ⇥.
if ($script:Live -and (Get-PSReadLineOption).EditMode -eq 'Vi') {
    Write-Warning (Get-JiggerText `
        'jigger: live popup disabled in Vi mode (⇥ opens the picker).' `
        'jigger : popup vivant désactivé en mode Vi (⇥ ouvre le sélecteur).')
    $script:Live = $false
}

# ── Rendu du popup ────────────────────────────────────────────────────────────────────

# Le profil couleur ne peut pas être deviné par jigger : sa sortie est capturée. C'est
# donc le shell, qui connaît son terminal, qui tranche.
function Get-JiggerColor {
    if ($env:NO_COLOR) { return 'never' }   # no-color.org : le marqueur ▌ suffit sans couleur
    if ($env:WT_SESSION -or $env:COLORTERM -match 'truecolor|24bit') { return 'truecolor' }
    if ($env:TERM -match '256color') { return '256' }
    if ($env:TERM -eq 'dumb') { return 'never' }
    return '256'   # conhost de Windows 10 et suivants : 256 couleurs au minimum
}
$script:Color = Get-JiggerColor

# Get-JiggerBuffer rend la ligne courante jusqu'au curseur — l'équivalent du $LBUFFER de
# zsh : c'est ce qui est à gauche du curseur qui définit le contexte de complétion.
function Get-JiggerBuffer {
    $line = $null
    $cursor = 0
    [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
    if ($null -eq $line) { return '' }
    return $line.Substring(0, $cursor)
}

# Test-JiggerLine : la ligne est-elle celle d'un gestionnaire connu ?
function Test-JiggerLine([string]$Buffer) {
    foreach ($c in $script:Commands) {
        if ($Buffer -eq $c -or $Buffer.StartsWith("$c ")) { return $true }
    }
    return $false
}

# ── Collage ───────────────────────────────────────────────────────────────────────────
#
# Coller, c'est poser un texte déjà écrit : il n'y a rien à compléter, et ⏎ ne doit rien y
# changer (#208). Le popup se tait donc pendant le collage, puis tant que la ligne reste
# telle que collée ; la première modification à la main le rend, et ⇥ aussi.
#
# PSReadLine ne connaît pas le collage balisé, dont zsh se sert : hors ^V et ⇧Inser, qui
# passent par sa fonction Paste, le terminal lui envoie le texte collé touche par touche.
# Il faut le distinguer d'une frappe, et deux signes le font :
#
#   • ce qui attend derrière le caractère qu'on vient d'insérer. PSReadLine vide la console
#     dans une file avant de traiter les touches. Six, et non une seule : à une ou deux
#     touches d'avance, c'est quelqu'un qui tape plus vite que le popup ne se dessine ;
#   • la cadence, si cette file n'est pas lisible — elle est interne à PSReadLine. Le temps
#     se mesure d'un caractère au suivant, rendu du popup COMPRIS : une machine lente, où
#     les frappes s'accumulent derrière chaque rendu, ne passe donc pas pour un collage.
#
# Reste le premier caractère : PSReadLine, qui dormait, le lit seul, et on sait seulement
# que d'autres suivent. On ne dessine alors rien encore ($script:Retard) — la touche
# suivante dira ce qu'il en est. Si c'en est une qui se sert du cadre (⇥, ⏎, une flèche),
# Test-JiggerActive le refait d'abord : elle ne doit pas agir sur un candidat périmé.

# Get-JiggerPending compte les touches déjà arrivées et pas encore traitées.
function Get-JiggerPending {
    try {
        $type = [Microsoft.PowerShell.PSConsoleReadLine]
        $singleton = $type.GetField('_singleton', [System.Reflection.BindingFlags]'NonPublic, Static').GetValue($null)
        $file = $type.GetField('_queuedKeys', [System.Reflection.BindingFlags]'NonPublic, Instance').GetValue($singleton)
        if ($file.Count -gt 0) { return $file.Count }
    } catch { }
    try { if ([Console]::KeyAvailable) { return 1 } } catch { }
    return 0
}

# Step-JiggerPaste dit si le caractère qu'on vient d'insérer appartient à un collage.
# $Attente : les touches qui suivent ; $Ecart : les millisecondes depuis le caractère
# précédent. Tout lui est passé, ce qui la rend vérifiable hors console.
function Step-JiggerPaste([int]$Attente, [double]$Ecart) {
    if ($Ecart -lt 15) { $script:Rapides++ } else { $script:Rapides = 0 }
    # Un collage dont le dernier caractère n'est pas relayé ne se termine pas : le temps
    # s'en charge.
    if ($Ecart -gt 200) { $script:Rafale = $false }

    if (-not $script:Rafale) {
        # Un long collage arrive en plusieurs morceaux : ce qui suit la fin du précédent de
        # trop près pour une main en est la suite.
        $suite = $null -ne $script:Colle -and $Ecart -lt 30
        $cadence = $Attente -gt 0 -and $script:Rapides -ge 4
        if (-not ($suite -or $cadence -or $Attente -ge 6)) { return $false }
    }
    $script:Rafale = $Attente -gt 0
    return $true
}

# Get-JiggerLine rend la ligne entière, là où Get-JiggerBuffer s'arrête au curseur : se
# déplacer dans un texte collé ne le modifie pas.
function Get-JiggerLine {
    $line = $null
    $cursor = 0
    [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
    return "$line"
}

# Save-JiggerPaste retient la ligne collée et ferme le popup. Ce qu'il savait d'avant le
# collage ne vaut plus pour cette ligne.
function Save-JiggerPaste {
    if (-not $script:Live) { return }
    try {
        $script:Retard = $false
        $script:Colle = Get-JiggerLine
        $script:Focused = $false
        $script:Sel = -1
        $script:Count = 0
        $script:Frame = ''
        $script:Key = ''
        Hide-JiggerPopup
    } catch { }   # une frappe n'échoue jamais (cf. Update-JiggerPopup)
}

# Invoke-JiggerPaste : les touches que PSReadLine lie à Paste. Un presse-papiers vide ne
# colle rien, et ne ferme donc rien.
function Invoke-JiggerPaste([string]$Chord, $key, $arg) {
    $avant = Get-JiggerLine
    Invoke-JiggerFallback $Chord $key $arg
    if ((Get-JiggerLine) -cne $avant) { Save-JiggerPaste } else { Update-JiggerPopup }
}

# Test-JiggerActive : un popup est-il effectivement à l'écran, avec des candidats ?
function Test-JiggerActive {
    if (-not $script:Live) { return $false }
    if ($script:Retard) { Update-JiggerPopup }
    if ($script:Dismissed -or $null -ne $script:Colle) { return $false }
    if (-not (Test-JiggerLine (Get-JiggerBuffer))) { return $false }
    return $script:Count -gt 0
}

# Test-JiggerChoix : un candidat est-il choisi ? Toujours dans une liste ordinaire, dont le
# premier est désigné d'office ; seulement après ↓ dans une liste de noms qui contiennent le
# mot. ⇥ n'insère rien tant qu'il n'y en a pas : ⇥⏎ est un réflexe.
function Test-JiggerChoix { return $script:Sel -ge 0 }

# Get-JiggerFrame appelle le binaire et met à jour l'état. Rend $false s'il n'y a rien à
# afficher.
function Get-JiggerFrame([string]$Buffer, [int]$Rows, [int]$Columns) {
    $focus = if ($script:Focused) { 'true' } else { 'false' }
    $extra = @()
    if ($script:Regex) { $extra += '--regex' }
    # JIGGER_PARTOUT dit au binaire que ce module sait ne rien choisir (sel=-1) : sans elle,
    # il ne rend pas de liste où aucun candidat n'est désigné (cf. runRender). Elle ne vit que
    # le temps de l'appel : un shell lancé d'ici, au greffon plus ancien, en hériterait.
    $env:JIGGER_PARTOUT = '1'
    try {
        $out = & $script:Exe render --line $Buffer --sel $script:Sel --cols $Columns `
                    --rows $Rows --color $script:Color --focus=$focus @extra 2>$null
    } finally { $env:JIGGER_PARTOUT = $null }
    if ($LASTEXITCODE -ne 0 -or $null -eq $out) { return $false }
    $lines = @($out)
    if ($lines.Count -lt 2) { return $false }

    # Métadonnées : des champs clé=valeur séparés par des tabulations, `left=` en dernier
    # car c'est le seul qui peut contenir des espaces.
    $meta = $lines[0]
    $i = $meta.IndexOf("`tleft=")
    if ($i -lt 0) { return $false }
    $script:Left = $meta.Substring($i + 6)

    $champs = @{}
    foreach ($kv in $meta.Substring(0, $i) -split "`t") {
        $k, $v = $kv -split '=', 2
        $champs[$k] = $v
    }
    $script:Count = [int]$champs['count']
    $script:Sel   = [int]$champs['sel']    # jigger a ramené l'index dans les bornes
    # Absent (binaire plus ancien) : le comportement d'avant. Sinon, enter=0 dit qu'au mot vide
    # sans le focus rien n'a été choisi — ⏎ part tel quel au lieu de poser le premier venu.
    $script:Enter = $champs['enter'] -ne '0'
    # Des candidats, et aucun de choisi : le popup n'a pas le clavier. ↑ reste l'historique.
    if ($script:Count -gt 0 -and $script:Sel -lt 0) { $script:Focused = $false }
    $script:Frame = ($lines[1..($lines.Count - 1)]) -join "`n"
    return $true
}

# Format-JiggerDraw compose ce qui part vers la console : mémorisation du curseur
# (ESC 7), descente d'une ligne, le cadre — chaque ligne effacée jusqu'au bord (ESC [ K)
# pour ne rien laisser d'un cadre plus large —, puis l'effacement de tout ce qui suit
# (ESC [ J) et le retour du curseur (ESC 8). PSReadLine ne s'aperçoit de rien : de son
# point de vue, le curseur n'a pas bougé.
#
# Fonction à part, et sans effet : c'est la seule façon de vérifier ces séquences sans
# console (cf. tests/smoke.ps1).
function Format-JiggerDraw([string]$Frame) {
    if ([string]::IsNullOrEmpty($Frame)) {
        return $SAVE + "`r`n" + $CLRDOWN + $RESTORE
    }
    $corps = $Frame -replace "`n", ($CLREOL + "`r`n")
    return $SAVE + "`r`n" + $corps + $CLREOL + $CLRDOWN + $RESTORE
}

# La liste de prédictions de PSReadLine (PredictionViewStyle ListView) se dessine
# exactement là où le popup se dessine : sous la ligne de commande. Les deux se disputent
# alors les mêmes lignes à chaque frappe — et l'écran scintille.
#
# Tant que le popup est là, on ramène donc la prédiction à sa forme en ligne, qui
# n'occupe aucune ligne à elle seule (le texte grisé à la suite du curseur). Elle n'est
# pas perdue, juste rangée ; PSReadLine retrouve sa vue dès que le cadre s'efface.
$script:VuePrediction = ''

function Suspend-JiggerPrediction {
    if ($script:VuePrediction) { return }   # déjà rangée
    try {
        $vue = "$((Get-PSReadLineOption).PredictionViewStyle)"
        if ($vue -ne 'ListView') { return }
        $script:VuePrediction = $vue
        Set-PSReadLineOption -PredictionViewStyle InlineView
    } catch { }
}

function Resume-JiggerPrediction {
    if (-not $script:VuePrediction) { return }
    try { Set-PSReadLineOption -PredictionViewStyle $script:VuePrediction } catch { }
    $script:VuePrediction = ''
}

# Show-JiggerPopup écrit le cadre sous la ligne de commande.
function Show-JiggerPopup {
    Suspend-JiggerPrediction
    [Console]::Write((Format-JiggerDraw $script:Frame))
    $script:Shown = $true
}

# Hide-JiggerPopup efface tout ce qui est sous la ligne de commande.
function Hide-JiggerPopup {
    Resume-JiggerPrediction
    if (-not $script:Shown) { return }
    [Console]::Write((Format-JiggerDraw ''))
    $script:Shown = $false
}

# New-JiggerRoom pousse l'écran de $Lignes pour dégager la place du popup, puis remet le
# curseur sur la ligne de commande — qui a suivi le mouvement.
#
# Sans cela, le popup ne s'afficherait pour ainsi dire jamais : dans un terminal en
# usage, le prompt occupe la dernière ligne de l'écran, et il n'y a rien en dessous. On
# fait donc ce que fait n'importe quel sélecteur en incrustation (fzf --height, entre
# autres) : on défile.
#
# Reste que PSReadLine retient la ligne où commence sa saisie, et qu'un défilement qu'il
# n'a pas provoqué la lui fait mentir de $Lignes — sa ligne se réafficherait alors plus
# bas, précédée d'autant de vide. On corrige donc son ancre. C'est la seule chose que
# jigger touche à l'intérieur de PSReadLine, et un échec y est sans conséquence : on
# renonce simplement au défilement.
function New-JiggerRoom([int]$Lignes) {
    if ($Lignes -le 0) { return $true }
    if (-not (Move-JiggerAnchor $Lignes)) { return $false }

    $bas = [Console]::WindowTop + [Console]::WindowHeight
    [Console]::Write($SAVE + "$ESC[$bas;1H" + ("`n" * $Lignes) + $RESTORE + "$ESC[${Lignes}A")
    return $true
}

# Move-JiggerAnchor recule de $Lignes la ligne d'ancrage de PSReadLine.
function Move-JiggerAnchor([int]$Lignes) {
    try {
        $type = [Microsoft.PowerShell.PSConsoleReadLine]
        $drapeaux = [System.Reflection.BindingFlags]'NonPublic, Instance'
        $singleton = $type.GetField('_singleton', [System.Reflection.BindingFlags]'NonPublic, Static').GetValue($null)
        $ancre = $type.GetField('_initialY', $drapeaux)
        $ancre.SetValue($singleton, [int]$ancre.GetValue($singleton) - $Lignes)
        return $true
    } catch {
        return $false
    }
}

# Update-JiggerPopup fait vivre le popup : appelé après chaque touche qui modifie la
# ligne ou déplace le curseur. On ne relance le binaire que si la ligne, la sélection ou
# la géométrie ont bougé — le reste du temps, on réaffiche le cadre déjà rendu.
#
# Elle est **exportée**, pour la même raison qu'Invoke-JiggerRegex : nos relais ne tiennent
# que les touches que personne ne relie après notre import. Un profil qui pose la sienne
# sur ^U, ^D, ^E — un explorateur de fichiers, un sélecteur de lecteur, tout ce qui prend
# l'écran puis rend la ligne — laisse le cadre derrière lui, périmé ou orphelin. Un appel
# en fin de relais le remet d'accord avec la ligne :
#
#     Set-PSReadLineKeyHandler -Chord Ctrl+u -ScriptBlock {
#         y
#         [Microsoft.PowerShell.PSConsoleReadLine]::InvokePrompt()
#         Update-JiggerPopup
#     }
#
# Aucune précaution à prendre à l'appel : hors ligne de gestionnaire, popup éteint ou
# refermé, elle efface le cadre et rend la main. Et elle n'échoue jamais — une frappe ne
# peut pas se mettre à barrer l'écran de rouge (cf. le catch, plus bas).
function Update-JiggerPopup {
    if (-not $script:Live) { return }
    $script:Retard = $false
    try {
        if ($null -ne $script:Colle) {
            if ((Get-JiggerLine) -ceq $script:Colle) { Hide-JiggerPopup; return }
            $script:Colle = $null   # la ligne n'est plus celle qu'on a collée
        }
        $script:Rafale = $false
        $buffer = Get-JiggerBuffer
        if ($script:Dismissed -or -not (Test-JiggerLine $buffer)) {
            Hide-JiggerPopup
            return
        }

        $largeur = [Console]::WindowWidth
        if ($largeur -lt $script:MinColumns) { Hide-JiggerPopup; return }

        # Où est le curseur ? De sa position dépend la place disponible sous la ligne de
        # commande. 2 lignes de décor : les bordures, qui portent le titre et les touches (cf. Frame.Render).
        $sousLeCurseur = [Console]::WindowHeight - ([Console]::CursorTop - [Console]::WindowTop) - 1
        $voulu = $script:Rows + 2
        if ($sousLeCurseur -lt $voulu) {
            # Pas la place : on la fait. Si le défilement n'est pas possible, on se
            # contente de ce qu'il reste — et de rien du tout s'il ne reste rien.
            if (New-JiggerRoom ($voulu - $sousLeCurseur)) {
                $sousLeCurseur = $voulu
            }
        }
        $tiennent = $sousLeCurseur - 2
        if ($tiennent -lt 1) { Hide-JiggerPopup; return }
        $rows = [Math]::Min($script:Rows, $tiennent)

        # Changer la ligne change la liste : ce qui était choisi ne l'est plus.
        if ($buffer -ne $script:SelLine) {
            $script:Sel = -1
            $script:SelLine = $buffer
        }

        # La signature porte TOUT ce dont le cadre dépend — le mode de filtre compris,
        # sans quoi une bascule ^R ne redessinerait rien : la ligne n'a pas changé.
        $reste = "$largeur|$rows|$($script:Regex)"
        if ("$buffer|$($script:Sel)|$($script:Focused)|$reste" -ne $script:Key) {
            $script:Key = "$buffer|$($script:Sel)|$($script:Focused)|$reste"
            if (-not (Get-JiggerFrame $buffer $rows $largeur)) {
                $script:Frame = ''
                $script:Count = 0
                Hide-JiggerPopup
                return
            }
            # Le rendu a dit quel candidat est courant : la signature le suit, sans quoi le
            # redessin suivant relancerait le binaire pour le même cadre.
            $script:Key = "$buffer|$($script:Sel)|$($script:Focused)|$reste"
        }
        if ($script:Frame) { Show-JiggerPopup }
        $script:Failures = 0
    }
    catch {
        # Une console qui refuse de dire où elle en est, un binaire qui disparaît : on
        # n'a pas le droit de faire échouer une frappe. Au deuxième échec d'affilée, on
        # éteint le popup pour la session (⇥ reste disponible).
        $script:Failures++
        if ($script:Failures -ge 2) { $script:Live = $false }
        try { Hide-JiggerPopup } catch { }
    }
}

# Reset-JiggerLine : remise à zéro à chaque nouvelle ligne. ^G ne vaut que pour la ligne
# où il a été frappé, et l'écran a défilé : il n'y a plus rien à effacer.
function Reset-JiggerLine {
    Resume-JiggerPrediction   # filet : la vue de PSReadLine ne doit jamais rester rangée
    $script:Sel = -1
    $script:SelLine = ''
    $script:Focused = $false
    $script:Dismissed = $false
    $script:Colle = $null
    $script:Rafale = $false
    $script:Rapides = 0
    $script:Retard = $false
    $script:Count = 0
    $script:Frame = ''
    $script:Key = ''
    $script:Shown = $false
}

# Step-JiggerSelection décide de ce que fait une flèche, et rend $true si le popup l'a
# prise. C'est là que vit le focus, et la règle tient en deux phrases :
#
#   • ↓ fait entrer dans la liste (et y descend). Le popup a dès lors le clavier. Là où
#     rien n'était choisi, elle va sur le premier candidat : c'est ce geste qui choisit.
#   • ↑ y remonte, et rend la main dès qu'on est déjà sur le premier candidat.
#
# Hors focus, les deux flèches restent l'historique du shell — c'est le point : on ne
# perd pas l'historique parce qu'un popup est ouvert. Le cadre montre où en est le focus
# (ligne courante soulignée ou au repos), sans quoi la règle serait invisible.
#
# La fonction ne lit pas la ligne elle-même : `$Actif` lui est passé, ce qui la rend
# vérifiable hors console (cf. tests/smoke.ps1).
function Step-JiggerSelection([int]$Sens, [bool]$Actif) {
    if (-not $Actif) { return $false }

    if ($Sens -gt 0) {
        $script:Focused = $true
        $script:Sel++
    } else {
        if (-not $script:Focused) { return $false }   # popup ouvert, mais pas au clavier
        if ($script:Sel -gt 0) { $script:Sel-- } else { $script:Focused = $false }
    }
    $script:SelLine = Get-JiggerBuffer
    Update-JiggerPopup
    return $true
}

# Write-JiggerCandidate écrit le candidat courant dans la ligne, et rien d'autre. Séparée
# de Set-JiggerCandidate parce que ⏎ n'a que faire de la suite : la ligne part aussitôt,
# le cadre s'efface, et refaire un rendu qu'on va recouvrir coûterait un processus pour
# rien.
function Write-JiggerCandidate {
    $line = $null
    $cursor = 0
    [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
    [Microsoft.PowerShell.PSConsoleReadLine]::Replace(0, $cursor, $script:Left)
}

# Set-JiggerCandidate : le geste de ⇥ — écrire le candidat, puis refaire le cadre pour le
# contexte que la ligne complétée ouvre.
function Set-JiggerCandidate {
    Write-JiggerCandidate
    $script:Key = ''                       # la ligne a changé : le cadre est à refaire
    $script:SelLine = $script:Left
    $script:Sel = -1
    Update-JiggerPopup
}

# Test-JiggerCompletion : ⏎ a-t-il un candidat à poser dans la ligne avant de l'exécuter ?
#
# La règle vaut pour tout l'arbre de sélection, et à tous ses niveaux — sous-commande,
# option, nom de paquet : ⏎ complète la dernière partie, puis exécute, en **une seule
# frappe**. « winget li ⏎ » lance donc `winget list`. Presser ⏎, c'est dire « pars », et
# la ligne part — complétée si un candidat était désigné, telle quelle sinon, sans qu'on
# se demande à sa place si elle est correcte.
#
# Reste à ne pas réécrire une ligne qui porte déjà son candidat : c'est tout ce que dit le
# `-cne` ci-dessous.
#
# Comme Step-JiggerSelection, elle ne lit ni la console ni l'état du module : tout lui est
# passé, ce qui la rend vérifiable hors terminal (cf. tests/smoke.ps1).
#
# `-cne`, et non `-ne` : la comparaison de PowerShell ignore la casse par défaut, or la
# casse est justement ce que la complétion corrige souvent — « winget install git.mingit »
# doit devenir « Git.MinGit », un identifiant que winget résout au caractère près.
function Test-JiggerCompletion([bool]$Actif, [string]$Buffer, [string]$Left) {
    if (-not $Actif) { return $false }
    if ([string]::IsNullOrEmpty($Left)) { return $false }
    return $Left -cne $Buffer
}

# ── Touches ───────────────────────────────────────────────────────────────────────────

# Les fonctions de PSReadLine prennent toutes ($key, $arg) : un relais peut donc rappeler
# celle qui tenait la touche, quelle qu'elle soit, avant de redessiner. Aucun
# comportement d'édition n'est réécrit ici.
#
# Les replis d'origine sont mémorisés dans une variable globale : réimporter le module ne
# doit pas enregistrer un relais qui rappellerait le relais précédent.
# Une table **ordinale** : `Ctrl+C` (copier) et `Ctrl+c` (abandonner la ligne) sont deux
# liaisons distinctes, or les tables de hachage de PowerShell ignorent la casse par
# défaut — les deux touches se confondraient.
function New-JiggerTable {
    return [System.Collections.Hashtable]::new([System.StringComparer]::Ordinal)
}

if (-not (Get-Variable -Name JiggerFallbacks -Scope Global -ErrorAction SilentlyContinue)) {
    $global:JiggerFallbacks = New-JiggerTable
}

# Liaisons PSReadLine telles qu'elles sont *avant* qu'on y touche, relevées d'un coup :
# les redemander touche par touche coûterait un appel de cmdlet par caractère imprimable.
$script:Bindings = New-JiggerTable
foreach ($h in Get-PSReadLineKeyHandler -Bound) {
    if ($h.Key -and -not $script:Bindings.ContainsKey($h.Key)) {
        $script:Bindings[$h.Key] = $h.Function
    }
}

# Get-JiggerFallback rend la fonction PSReadLine qu'un relais devra rappeler pour une
# touche : celle mémorisée lors d'un import précédent, sinon celle qui la tient
# aujourd'hui, sinon le défaut donné. La disposition du clavier, le mode d'édition et les
# autres modules varient trop pour qu'on décide à leur place.
function Get-JiggerFallback([string]$Chord, [string]$Defaut) {
    if ($global:JiggerFallbacks.ContainsKey($Chord)) {
        return $global:JiggerFallbacks[$Chord]
    }
    $fallback = ''
    if ($script:Bindings.ContainsKey($Chord)) { $fallback = $script:Bindings[$Chord] }
    # Un relais d'un import précédent n'est pas un repli : on remonterait la boucle.
    if (-not $fallback -or $fallback.StartsWith('jigger:')) { $fallback = $Defaut }
    if ($fallback) { $global:JiggerFallbacks[$Chord] = $fallback }
    return $fallback
}

# Invoke-JiggerFallback rappelle, pour une touche, la fonction PSReadLine qu'elle avait
# avant nous. Le nom est cherché à l'exécution : c'est ce qui permet aux relais d'être des
# blocs de script **simples** (cf. plus bas).
function Invoke-JiggerFallback([string]$Chord, $key, $arg, [string]$Defaut = '') {
    $f = $global:JiggerFallbacks[$Chord]
    if (-not $f) { $f = $Defaut }
    if ($f) { [Microsoft.PowerShell.PSConsoleReadLine]::$f($key, $arg) }
}

# Un relais doit être un bloc de script **simple**, écrit ici, dans le module. Ni
# `.GetNewClosure()` ni `[scriptblock]::Create()` ne conviennent : tous deux rattachent le
# bloc à un module dynamique, d'où les fonctions de jigger ne sont plus visibles — le
# relais échouerait à la première frappe sur « Update-JiggerPopup introuvable ».
#
# Conséquence : un relais ne peut rien recevoir de son enregistrement, et doit donc nommer
# sa touche en clair. D'où un relais unique pour tous les caractères imprimables — qui
# retrouve sa touche dans le caractère frappé, lequel *est* le chord sous lequel elle a
# été enregistrée — et un relais écrit par touche d'édition.
$script:RelaisTexte = {
    param($key, $arg)
    $ecart = $script:Chrono.Elapsed.TotalMilliseconds
    $script:Chrono.Restart()
    Invoke-JiggerFallback ([string]$key.KeyChar) $key $arg 'SelfInsert'
    $attente = Get-JiggerPending
    if (Step-JiggerPaste $attente $ecart) { Save-JiggerPaste; return }
    if ($attente -gt 0) { $script:Retard = $true; return }
    Update-JiggerPopup
}

# Flèches et ^N/^P : au popup s'il a (ou prend) le clavier, à l'historique sinon.
$script:RelaisNavigation = @{
    'DownArrow' = { param($key, $arg)
        if (-not (Step-JiggerSelection 1 (Test-JiggerActive))) {
            Invoke-JiggerFallback 'DownArrow' $key $arg 'NextHistory'
        } }
    'UpArrow'   = { param($key, $arg)
        if (-not (Step-JiggerSelection -1 (Test-JiggerActive))) {
            Invoke-JiggerFallback 'UpArrow' $key $arg 'PreviousHistory'
        } }
    'Ctrl+n'    = { param($key, $arg)
        if (-not (Step-JiggerSelection 1 (Test-JiggerActive))) {
            Invoke-JiggerFallback 'Ctrl+n' $key $arg 'NextHistory'
        } }
    'Ctrl+p'    = { param($key, $arg)
        if (-not (Step-JiggerSelection -1 (Test-JiggerActive))) {
            Invoke-JiggerFallback 'Ctrl+p' $key $arg 'PreviousHistory'
        } }
}

$script:RelaisEdition = @{
    'Backspace'      = { param($key, $arg) Invoke-JiggerFallback 'Backspace'      $key $arg; Update-JiggerPopup }
    'Delete'         = { param($key, $arg) Invoke-JiggerFallback 'Delete'         $key $arg; Update-JiggerPopup }
    'LeftArrow'      = { param($key, $arg) Invoke-JiggerFallback 'LeftArrow'      $key $arg; Update-JiggerPopup }
    'RightArrow'     = { param($key, $arg) Invoke-JiggerFallback 'RightArrow'     $key $arg; Update-JiggerPopup }
    'Home'           = { param($key, $arg) Invoke-JiggerFallback 'Home'           $key $arg; Update-JiggerPopup }
    'End'            = { param($key, $arg) Invoke-JiggerFallback 'End'            $key $arg; Update-JiggerPopup }
    'Ctrl+LeftArrow' = { param($key, $arg) Invoke-JiggerFallback 'Ctrl+LeftArrow' $key $arg; Update-JiggerPopup }
    'Ctrl+RightArrow'= { param($key, $arg) Invoke-JiggerFallback 'Ctrl+RightArrow' $key $arg; Update-JiggerPopup }
    'Ctrl+Backspace' = { param($key, $arg) Invoke-JiggerFallback 'Ctrl+Backspace' $key $arg; Update-JiggerPopup }
    'Ctrl+Delete'    = { param($key, $arg) Invoke-JiggerFallback 'Ctrl+Delete'    $key $arg; Update-JiggerPopup }
    'Ctrl+w'         = { param($key, $arg) Invoke-JiggerFallback 'Ctrl+w'         $key $arg; Update-JiggerPopup }
    'Ctrl+u'         = { param($key, $arg) Invoke-JiggerFallback 'Ctrl+u'         $key $arg; Update-JiggerPopup }
    'Ctrl+v'         = { param($key, $arg) Invoke-JiggerPaste    'Ctrl+v'         $key $arg }
    'Shift+Insert'   = { param($key, $arg) Invoke-JiggerPaste    'Shift+Insert'   $key $arg }
    'Ctrl+y'         = { param($key, $arg) Invoke-JiggerFallback 'Ctrl+y'         $key $arg; Update-JiggerPopup }
    'Ctrl+z'         = { param($key, $arg) Invoke-JiggerFallback 'Ctrl+z'         $key $arg; Update-JiggerPopup }
    'Escape'         = { param($key, $arg) Invoke-JiggerFallback 'Escape'         $key $arg; Update-JiggerPopup }
}

# ⏎ et ^C mettent fin à la ligne : ce qui suivait le prompt va être recouvert par la
# sortie de la commande, ou par le prompt suivant. On efface le cadre *avant* de leur
# rendre la main, sinon il resterait à l'écran, coupé en deux.
#
# ⏎ pose d'abord le candidat courant dans la ligne, s'il en désigne un (cf.
# Test-JiggerCompletion) : la dernière partie se complète et la ligne part dans la même
# frappe. Le reste ne change pas — cadre effacé, état remis à zéro, puis la touche à qui
# la tenait avant nous.
$script:RelaisFin = @{
    'Enter'  = { param($key, $arg)
                 # L'ordre compte : Test-JiggerActive rattrape un cadre en retard sur la frappe,
                 # et c'est de celui-là qu'il faut lire Enter et Left.
                 $actif = Test-JiggerActive
                 if ($script:Enter -and (Test-JiggerCompletion $actif (Get-JiggerBuffer) $script:Left)) {
                     Write-JiggerCandidate
                 }
                 Hide-JiggerPopup; Reset-JiggerLine
                 Invoke-JiggerFallback 'Enter'  $key $arg 'AcceptLine' }
    'Ctrl+c' = { param($key, $arg) Hide-JiggerPopup; Reset-JiggerLine
                 Invoke-JiggerFallback 'Ctrl+c' $key $arg 'CopyOrCancelLine' }
}

# Register-JiggerKey mémorise le repli de la touche puis lui pose le relais donné. Une
# touche qui ne fait rien aujourd'hui et n'a pas de défaut est laissée libre : lui
# inventer un comportement ne nous regarde pas.
#
# Les étiquettes (-BriefDescription) restent en anglais **et fixes**, quelle que soit la
# langue du module. Trois raisons : le préfixe « jigger: » est un contrat lu par
# Get-JiggerFallback ; l'étiquette par défaut, « jigger:$fallback », porte un nom de
# fonction PSReadLine — donc anglais par construction — et une étiquette traduite ferait
# cohabiter « jigger:insérer » et « jigger:SelfInsert » dans la même table ; et une
# étiquette qui suivrait la locale rendrait `Get-PSReadLineKeyHandler` — que la suite
# tests/smoke.ps1 assère — dépendant de l'environnement. Ce sont des identifiants, pas
# des messages : les messages, eux, passent par Get-JiggerText.
function Register-JiggerKey([string]$Chord, [scriptblock]$Relais, [string]$Defaut, [string]$Etiquette) {
    $fallback = Get-JiggerFallback $Chord $Defaut
    if (-not $fallback -or $fallback -eq 'Ignore') { return }
    if (-not $Etiquette) { $Etiquette = "jigger:$fallback" }
    Set-PSReadLineKeyHandler -Chord $Chord -ScriptBlock $Relais `
        -BriefDescription $Etiquette -Description 'Relays the key, then refreshes the jigger popup.'
}

# Invoke-JiggerRegex bascule le mode de filtre, mais seulement quand le popup vaut pour
# la ligne courante : c'est justement quand la liste est vide qu'on veut changer de mode,
# donc le critère est « la ligne est surveillée », pas « il y a des candidats ». Rend
# $true si elle a pris la touche, $false si elle l'a laissée — à l'appelant, alors, de
# faire ce qu'il aurait fait sans nous.
#
# Elle est **exportée**, et c'est le point : le relais ^R posé plus bas ne vit que tant
# que personne ne relie ^R après notre import. Un profil qui y met sa propre recherche
# d'historique — fzf, typiquement — reprend la touche, et la bascule devient injoignable.
# Une fonction publique lui rend la main dans l'autre sens :
#
#     Set-PSReadLineKeyHandler -Chord Ctrl+r -ScriptBlock {
#         if (-not (Invoke-JiggerRegex)) { Invoke-FzfHistory }
#     }
#
# Le module ne peut pas s'en charger seul : PSReadLine ne rend d'un bloc de script que sa
# description, pas le bloc — Invoke-JiggerFallback ne sait donc rappeler que des
# *fonctions* PSReadLine, jamais le handler d'un tiers. Côté zsh, où `bindkey` rend le nom
# du widget, le greffon relève ^R avant de le prendre et le lui rend lui-même (A-19).
#
# La ligne est un paramètre pour que les tests puissent l'exercer sans console : par
# défaut, c'est le tampon de PSReadLine, comme partout ailleurs.
function Invoke-JiggerRegex([string]$Buffer = (Get-JiggerBuffer)) {
    if (-not $script:Live -or $script:Dismissed -or $null -ne $script:Colle -or
        -not (Test-JiggerLine $Buffer)) {
        return $false
    }
    $script:Regex = -not $script:Regex
    $script:Sel = -1
    # Le cadre mémorisé porte l'ancien mode : on le jette pour forcer un rendu.
    $script:Frame = ''
    # `$null =` : la valeur de retour est un contrat, rien ne doit s'y ajouter.
    $null = Update-JiggerPopup
    return $true
}

if ($script:Live) {
    # Caractères imprimables : ils s'insèrent, puis le popup se refiltre.
    $imprimables = 33..126 | ForEach-Object { [char]$_ }
    foreach ($c in @($imprimables) + @($script:ExtraKeys.ToCharArray())) {
        Register-JiggerKey ([string]$c) $script:RelaisTexte 'SelfInsert'
    }
    Register-JiggerKey 'Spacebar' $script:RelaisTexte 'SelfInsert'

    # Touches qui modifient la ligne ou déplacent le curseur sans rien insérer : le
    # contexte de complétion change tout autant.
    foreach ($k in $script:RelaisEdition.Keys) {
        Register-JiggerKey $k $script:RelaisEdition[$k] ''
    }

    # ↑↓ (et ^N/^P, qui restent) : au popup s'il a le clavier, à l'historique sinon.
    Register-JiggerKey 'DownArrow' $script:RelaisNavigation['DownArrow'] 'NextHistory'     'jigger:down'
    Register-JiggerKey 'UpArrow'   $script:RelaisNavigation['UpArrow']   'PreviousHistory' 'jigger:up'
    Register-JiggerKey 'Ctrl+n'    $script:RelaisNavigation['Ctrl+n']    'NextHistory'     'jigger:next'
    Register-JiggerKey 'Ctrl+p'    $script:RelaisNavigation['Ctrl+p']    'PreviousHistory' 'jigger:previous'

    # ^G : ferme le popup jusqu'à la fin de la ligne.
    Set-PSReadLineKeyHandler -Chord 'Ctrl+g' -BriefDescription 'jigger:close' `
        -Description 'Closes the jigger popup for the current line.' -ScriptBlock {
        if (Test-JiggerActive) {
            $script:Dismissed = $true
            $script:Focused = $false
            $script:Frame = ''
            Hide-JiggerPopup
        }
    }

    # ^R bascule le mode de filtre quand le popup vaut pour cette ligne — et retourne à
    # la recherche inverse dans l'historique sinon. C'est la règle générale de jigger
    # (A-19) : prendre une touche tant qu'on a le clavier, et la rendre autrement.
    #
    # Le repli est la recherche native, et pas Invoke-JiggerFallback : ^R est le plus
    # souvent lié à un bloc de script (un fzf d'historique), que PSReadLine ne sait pas
    # nous rendre. Un profil qui tient au sien lie ^R lui-même, après notre import, en
    # appelant Invoke-JiggerRegex d'abord — c'est pour lui qu'elle est exportée.
    Set-PSReadLineKeyHandler -Chord 'Ctrl+r' -BriefDescription 'jigger:regex' `
        -Description 'Toggles the jigger filter between plain text and regex.' -ScriptBlock {
        if (-not (Invoke-JiggerRegex)) {
            [Microsoft.PowerShell.PSConsoleReadLine]::ReverseSearchHistory()
        }
    }

    Register-JiggerKey 'Enter'  $script:RelaisFin['Enter']  'AcceptLine'       'jigger:accept'
    Register-JiggerKey 'Ctrl+c' $script:RelaisFin['Ctrl+c'] 'CopyOrCancelLine' 'jigger:cancel'
}

# ⇥ : insère le candidat courant s'il y en a un ; sinon sélecteur classique sur une
# ligne de gestionnaire (ou popup refermé), et complétion PowerShell normale partout
# ailleurs.
$null = Get-JiggerFallback $script:InsertKey 'TabCompleteNext'   # mémorise ce que ⇥ faisait
Set-PSReadLineKeyHandler -Chord $script:InsertKey -BriefDescription 'jigger:insert' `
    -Description 'Inserts the jigger candidate, or completes normally.' -ScriptBlock {
    param($key, $arg)

    $line = $null
    $cursor = 0
    [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
    $buffer = if ($null -eq $line) { '' } else { $line.Substring(0, $cursor) }

    if ((Test-JiggerActive) -and (Test-JiggerChoix)) {
        Set-JiggerCandidate
        return
    }

    # Ailleurs que sur une ligne de gestionnaire, ⇥ garde le comportement qu'il avait —
    # complétion classique, menu, ou ce que l'utilisateur y a mis.
    if (-not (Test-JiggerLine $buffer)) {
        Invoke-JiggerFallback $script:InsertKey $key $arg 'TabCompleteNext'
        return
    }

    if ($script:Live) {
        # Popup fermé par ^G, ou tu par un collage : ⇥ le rouvre. Pas une tabulation prise
        # DANS un collage, en revanche : personne ne l'a frappée.
        if ($script:Dismissed -or ($null -ne $script:Colle -and -not $script:Rafale)) {
            $script:Dismissed = $false
            $script:Colle = $null
            $script:Key = ''
            Update-JiggerPopup
            return
        }
        # Popup allumé mais sans rien à insérer — aucun candidat, aucun de choisi, ou pas la
        # place de l'afficher. ⇥ rend alors la main à la complétion du shell. Surtout pas au
        # sélecteur plein écran : il dessinerait par-dessus le prompt et attendrait une
        # touche, ce qui n'a rien à voir avec ce qu'on vient de demander.
        Invoke-JiggerFallback $script:InsertKey $key $arg 'TabCompleteNext'
        return
    }

    # JIGGER_LIVE=0 : le sélecteur plein écran, celui qu'on a explicitement choisi. Il
    # possède le terminal le temps du choix.
    Hide-JiggerPopup
    $out = & $script:Exe pick $buffer
    $code = $LASTEXITCODE
    [Microsoft.PowerShell.PSConsoleReadLine]::InvokePrompt()
    # 2 = annulé, ou sortie vide : on ne touche à rien.
    if ($code -eq 2 -or [string]::IsNullOrEmpty($out)) { return }

    [Microsoft.PowerShell.PSConsoleReadLine]::Replace(0, $cursor, ($out -join ''))
    # 10 = la commande est complète → on l'exécute directement (↩ dans le sélecteur).
    if ($code -eq 10) { [Microsoft.PowerShell.PSConsoleReadLine]::AcceptLine() }
}

# ── Bloc de prompt (oh-my-posh) ───────────────────────────────────────────────────────
#
# Exporte à chaque prompt JIGGER_WINGET_VERSION, JIGGER_WINGET_OUTDATED et
# JIGGER_SCOOP_OUTDATED, qu'un segment `text` d'oh-my-posh affiche (cf.
# shell/oh-my-posh/windows.segment.json).
#
# Règle qui gouverne tout ce qui suit : **aucun processus dans le chemin normal**.
# Compter les mises à niveau coûte une bonne seconde à winget ; ça tourne en tâche de
# fond (`jigger prompt --refresh`) et le résultat atterrit dans un fichier d'une ligne,
# que ce hook relit avec les seules API .NET. Un prompt ne doit rien attendre.
#
# Unique exception, assumée : le prompt qui suit une commande mutante. Là, le cache est
# *connu* faux, et l'attendre coûte moins cher que d'afficher un mensonge (cf.
# JIGGER_PROMPT_SYNC).

$script:Dirty       = $false   # une commande mutante vient de tourner
$script:LastRefresh = 0
$script:BasePrompt  = $null    # fonction `prompt` que la nôtre enveloppe

# Sous-commandes qui changent ce que « les mises à niveau disponibles » répondront.
$script:Mutants = @{
    winget = @('install', 'uninstall', 'upgrade', 'update', 'import', 'repair', 'source',
               'pin', 'add', 'remove', 'rm')
    scoop  = @('install', 'uninstall', 'update', 'bucket', 'hold', 'unhold', 'import',
               'reset', 'cleanup')
}

function Start-JiggerBackground([string[]]$Arguments) {
    try {
        $psi = [System.Diagnostics.ProcessStartInfo]::new((Get-Command $script:Exe).Source)
        foreach ($a in $Arguments) { [void]$psi.ArgumentList.Add($a) }
        $psi.UseShellExecute = $false
        $psi.CreateNoWindow = $true
        # Le fils ne doit pas écrire par-dessus le prompt : ses deux sorties partent dans
        # des tuyaux que personne ne lit (il n'en émet qu'une ligne).
        $psi.RedirectStandardOutput = $true
        $psi.RedirectStandardError = $true
        [void][System.Diagnostics.Process]::Start($psi)
    } catch { }
}

# Test-JiggerMutating repère `winget install`, `scoop update`… dans une ligne sur le
# point de s'exécuter. L'analyse passe par l'AST de PowerShell : on ne lit que des noms
# de commandes, rien n'est évalué, et `git commit -m 'winget upgrade'` ne déclenche donc
# rien — le texte y est un argument, pas une commande.
function Test-JiggerMutating([string]$Line) {
    if ([string]::IsNullOrWhiteSpace($Line)) { return $false }
    $ast = [System.Management.Automation.Language.Parser]::ParseInput($Line, [ref]$null, [ref]$null)
    $commandes = $ast.FindAll({ param($n)
        $n -is [System.Management.Automation.Language.CommandAst] }, $true)

    foreach ($c in $commandes) {
        $nom = $c.GetCommandName()
        if (-not $nom) { continue }
        $nom = [IO.Path]::GetFileNameWithoutExtension($nom).ToLowerInvariant()
        if (-not $script:Mutants.ContainsKey($nom)) { continue }

        foreach ($e in $c.CommandElements | Select-Object -Skip 1) {
            $mot = "$e"
            if ($mot.StartsWith('-')) { continue }   # « winget --nowarn upgrade » reste un upgrade
            if ($script:Mutants[$nom] -contains $mot.ToLowerInvariant()) { return $true }
            break                                     # le premier mot nu est la sous-commande
        }
    }
    return $false
}

# Set-JiggerCounter exporte <nom>=<valeur>, ou retire la variable de l'environnement si
# la valeur est nulle. C'est ce qui permet aux gabarits oh-my-posh de tester la simple
# présence de la variable, sans comparaison de chaînes.
function Set-JiggerCounter([string]$Name, [int]$Value) {
    if ($Value -gt 0) {
        [Environment]::SetEnvironmentVariable($Name, "$Value")
    } else {
        [Environment]::SetEnvironmentVariable($Name, $null)
    }
}

# Update-JiggerPrompt est appelée avant chaque prompt. Exportée : qui n'utilise pas
# oh-my-posh peut l'appeler depuis sa propre fonction `prompt`.
function Update-JiggerPrompt {
    Reset-JiggerLine

    $maintenant = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
    $age = $script:PromptTTL   # cache absent → réputé périmé

    # Une commande mutante vient de tourner : la liste des paquets installés est fausse.
    # Sans cela, le paquet qu'on vient d'installer manquerait à la complétion de
    # `uninstall` jusqu'à la péremption du cache. On la refait donc tout de suite, en
    # tâche de fond — que le bloc de prompt soit activé ou non, car cela ne le regarde pas.
    if ($script:Dirty) {
        $script:Dirty = $false
        Start-JiggerBackground @('warm', '--installed')

        # Le compteur du prompt, lui, est connu faux : on le refait avant de lire, pas au
        # prochain TTL. --wait parce qu'un rafraîchissement paresseux d'un autre onglet a
        # fort bien pu partir pendant l'upgrade et tenir encore le verrou : sans attendre,
        # on renoncerait justement dans le cas qu'on cherche à corriger.
        if ($script:Prompt) {
            $script:LastRefresh = $maintenant
            if ($script:PromptSync) {
                & $script:Exe prompt --refresh --wait *> $null
            } else {
                Start-JiggerBackground @('prompt', '--refresh', '--wait')
            }
        }
    }

    if (-not $script:Prompt) { return }

    if ([IO.File]::Exists($script:StatusFile)) {
        try {
            $ligne = ([IO.File]::ReadAllText($script:StatusFile) -split "`r?`n")[0]
            $champs = $ligne -split "`t"
            if ($champs.Count -eq 4 -and
                $champs[1] -match '^\d+$' -and $champs[2] -match '^\d+$' -and $champs[3] -match '^\d+$') {
                [Environment]::SetEnvironmentVariable('JIGGER_WINGET_VERSION', $champs[0])
                Set-JiggerCounter 'JIGGER_WINGET_OUTDATED' ([int]$champs[1])
                Set-JiggerCounter 'JIGGER_SCOOP_OUTDATED'  ([int]$champs[2])
                Set-JiggerCounter 'JIGGER_OUTDATED'        ([int]$champs[1] + [int]$champs[2])
                $age = $maintenant - [long]$champs[3]
            }
        } catch { }
    }

    # Rafraîchissement paresseux : on affiche toujours la valeur connue, et on prépare la
    # suivante. Le garde-fou évite qu'une rafale de prompts (ou dix onglets) ne relance
    # winget en boucle ; le verrou côté Go couvre le cas inter-processus.
    if ($age -ge $script:PromptTTL -and ($maintenant - $script:LastRefresh) -gt 60) {
        $script:LastRefresh = $maintenant
        Start-JiggerBackground @('prompt', '--refresh')
    }
}

# PSReadLine appelle AddToHistoryHandler juste avant d'exécuter la ligne : c'est le seul
# « preexec » de PowerShell. On s'y greffe sans déloger un gestionnaire existant — et le
# gestionnaire d'origine est mémorisé *globalement*, pour qu'un réimport du module
# n'aille pas s'enchaîner sur le nôtre.
if (-not (Get-Variable -Name JiggerHistoryHandler -Scope Global -ErrorAction SilentlyContinue)) {
    $global:JiggerHistoryHandler = (Get-PSReadLineOption).AddToHistoryHandler
}
$script:HistoryHandlerPrecedent = $global:JiggerHistoryHandler
Set-PSReadLineOption -AddToHistoryHandler {
    param([string]$line)
    try {
        if (-not $script:Dirty -and (Test-JiggerMutating $line)) { $script:Dirty = $true }
    } catch { }
    # Le gestionnaire précédent est rendu par PSReadLine sous forme de délégué, pas de
    # bloc de script : on l'appelle donc par Invoke, qui vaut pour les deux.
    if ($script:HistoryHandlerPrecedent) {
        try { return $script:HistoryHandlerPrecedent.Invoke($line) } catch { return $true }
    }
    return $true
}

# `prompt` est le seul « precmd » de PowerShell : on enveloppe celui qui est en place —
# celui d'oh-my-posh, le plus souvent. Notre code tourne donc *avant* que le prompt ne
# soit calculé, sans quoi les compteurs auraient toujours un coup de retard. L'ordre des
# imports dans $PROFILE n'a qu'une exigence : importer jigger après oh-my-posh.
# Le prompt d'origine est mémorisé globalement : réimporter le module doit réinstaller
# *notre* enveloppe autour du prompt d'origine, jamais autour de l'enveloppe précédente.
$marqueur = 'jigger:prompt-hook'
if (-not (Get-Variable -Name JiggerBasePrompt -Scope Global -ErrorAction SilentlyContinue)) {
    $promptActuel = (Get-Command prompt -CommandType Function -ErrorAction SilentlyContinue)
    $global:JiggerBasePrompt = if ($promptActuel -and "$($promptActuel.ScriptBlock)" -notmatch $marqueur) {
        $promptActuel.ScriptBlock
    } else { $null }
}
$script:BasePrompt = $global:JiggerBasePrompt
Set-Item -Path function:global:prompt -Value {
    # jigger:prompt-hook
    # Quoi qu'il arrive ici, le prompt doit s'afficher : une erreur de jigger ne peut pas
    # se mettre à barrer l'écran de rouge à chaque ligne.
    try { Update-JiggerPrompt } catch { }
    if ($script:BasePrompt) { & $script:BasePrompt }
    else { "PS $($ExecutionContext.SessionState.Path.CurrentLocation)$('>' * ($NestedPromptLevel + 1)) " }
}

# Au premier prompt, les catalogues peuvent être vieux d'un jour (ou absents, à la
# première installation) : on lance le réchauffement tout de suite, détaché. Le binaire
# décide lui-même s'il y a quelque chose à faire.
Start-JiggerBackground @('warm')

Export-ModuleMember -Function Update-JiggerPrompt, Test-JiggerMutating, Invoke-JiggerRegex, `
                              Update-JiggerPopup
