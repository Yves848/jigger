// Package complete analyse une ligne de commande et propose des candidats contextuels :
// sous-commandes, options (--…) ou noms de paquets selon la position, et — pour
// uninstall, upgrade… — seulement les paquets installés.
//
// Rien ici ne connaît Homebrew, winget ou scoop : c'est le premier mot de la ligne qui
// désigne le gestionnaire (cf. internal/managers), lequel fournit ses sous-commandes,
// ses options et son catalogue.
package complete

import (
	"sort"
	"strings"

	"gitlab.yg-devworks.com/yves/jigger/internal/i18n"
	"gitlab.yg-devworks.com/yves/jigger/internal/managers"
	"gitlab.yg-devworks.com/yves/jigger/internal/pm"
)

// Item est un candidat de complétion. C'est le type du gestionnaire : le popup affiche
// tel quel ce que celui-ci a produit.
type Item = pm.Item

// Result décrit le contexte de complétion et les candidats.
type Result struct {
	Prefix     string // texte avant le mot courant (pour reconstruire la ligne)
	Word       string // mot en cours de complétion
	Cmd        string // gestionnaire : « brew », « winget », « scoop »
	Sub        string // sous-commande courante (« install », « uninstall »…)
	Items      []Item
	Executable bool   // contexte paquet → accepter complète une commande exécutable
	Note       string // message à afficher à la place de « aucun candidat »

	// Catalogue dit que le mot a été cherché parmi les noms d'un catalogue — paquets,
	// hôtes ssh —, seul endroit où le mode regex s'applique (cf. Filtre). Les verbes, les
	// sous-commandes et les options gardent leur préfixe : un cadre vide ne peut pas y
	// proposer ^R comme issue.
	Catalogue bool

	// Silencieux dit que le fournisseur n'a rien à dire du tout — pas même « aucun
	// candidat ». `jigger render` n'émet alors aucun cadre, et les deux greffons
	// effacent ce qui restait à l'écran. C'est ce qui évite qu'une boîte vide clignote
	// sous le prompt à chaque frappe d'une ligne `ssh` sur une machine sans
	// ~/.ssh/config.
	Silencieux bool

	// Restreint dit que les candidats sont réduits aux paquets en retard : d'autres sont
	// installés, et se proposent dès qu'un nom est tapé (cf. SansRestriction).
	Restreint bool

	// Partout dit qu'aucun nom ne commence par le mot : les candidats, s'il y en a, le
	// contiennent. Personne ne les a désignés — le mot tapé n'est peut-être qu'une faute de
	// frappe —, et ⏎ ne doit donc jamais en prendre un de lui-même (cf. CompletePartout).
	Partout bool

	// EnNombre est le nombre de candidats quand le mot est vide et qu'ils dépassent le seuil
	// donné par l'appelant : Items est alors vide. Zéro sinon (cf. CompletePartout).
	EnNombre int

	// NomEntier dit que le mot est le nom d'un paquet connu, mais qu'il n'est pas parmi les
	// candidats : la ligne ne vise que des installés, et il n'en est pas un. Le candidat de
	// tête ne fait que commencer pareil — `brew uninstall node` proposait node-sass, et ⏎ le
	// désinstallait. Un nom entier part donc tel qu'il a été tapé (#211, ADR-0014).
	NomEntier bool

	// subBrut est la sous-commande telle qu'elle a été TAPÉE. Sub, lui, est minusculé —
	// c'est ce que les tables des gestionnaires attendent. La distinction ne servait à
	// rien tant que toutes les sous-commandes étaient en minuscules ; elle est devenue
	// visible avec pacman, dont les opérations sont des drapeaux à casse significative :
	// le cadre annonçait « pacman -rns », qui n'est pas une commande pacman valide.
	subBrut string

	// filtre est ce qui a retenu les candidats (cf. Trouve).
	filtre Filtre

	mgr pm.Manager
	cat *pm.Catalog

	// mgrsParPM et catsParPM ne sont peuplés que par CompleteFacade. Un résultat natif a
	// un seul gestionnaire (mgr/cat ci-dessus) ; un résultat façade en mélange
	// plusieurs — Item.PM dit lequel a proposé chaque candidat (cf.
	// TestFacade_ItemPorteSonPM) — donc la correction ne peut se résoudre qu'Item par
	// Item, pas une fois pour tout le Result.
	mgrsParPM map[string]pm.Manager
	catsParPM map[string]*pm.Catalog
}

// InsertItem rend le texte à insérer pour un candidat précis : le nom, éventuellement
// corrigé par le gestionnaire (`--cask` de brew, qualification par bucket de scoop). Sur
// un résultat natif, un seul gestionnaire, donc aucune ambiguïté sur lequel corrige. Sur
// un résultat façade, elle résout la correction du gestionnaire qui a proposé CET Item —
// via it.PM — plutôt que celle d'un gestionnaire par défaut qui n'existe pas. Sans PM
// connu (candidat construit à la main, hors contexte façade), elle rend le nom brut.
func (r Result) InsertItem(it Item) string {
	mgr, cat := r.mgr, r.cat
	if mgr == nil {
		mgr, cat = r.mgrsParPM[it.PM], r.catsParPM[it.PM]
	}
	if mgr == nil || cat == nil {
		return it.Name
	}
	return mgr.Insert(cat, r.Sub, r.Prefix, it.Name)
}

// Trouve rend la partie d'un nom que le mot de la ligne a trouvée, en octets.
func (r Result) Trouve(nom string) (debut, fin int) { return r.filtre.Trouve(nom) }

// Description dit ce qu'est un candidat, si son gestionnaire le sait. Une sous-commande et
// une option n'en ont pas : seuls les noms d'un catalogue se demandent.
func (r Result) Description(it Item) string {
	if !r.Catalogue {
		return ""
	}
	mgr := r.mgr
	if mgr == nil {
		mgr = r.mgrsParPM[it.PM]
	}
	return pm.Description(mgr, it)
}

// Title résume le contexte, en tête du popup : « winget install », « pacman -Rns ». La
// sous-commande y figure telle qu'elle a été tapée : le titre montre la ligne qu'on est en
// train d'écrire, pas la clé minusculée avec laquelle jigger interroge ses tables.
func (r Result) Title() string {
	sub := r.subBrut
	if sub == "" {
		sub = r.Sub
	}
	if sub == "" {
		return r.Cmd
	}
	return r.Cmd + " " + sub
}

// estFacade dit si le premier mot d'une ligne désigne jigger lui-même — « jigger » ou son
// alias « jg » — plutôt qu'un gestionnaire.
func estFacade(mot string) bool {
	m := motCommande(mot)
	return m == "jigger" || m == "jg"
}

// mode dit comment une ligne se complète. Sa valeur zéro est le cas ordinaire : le mot est
// le début du nom, et `upgrade` ne propose que ce qui est en retard.
type mode struct {
	regex   bool // le mot est une expression rationnelle
	partout bool // le mot peut se trouver n'importe où dans le nom
	tout    bool // proposer aussi ce qu'une ligne sans mot tait
	seuil   int  // au mot vide, au-delà de tant de paquets, leur nombre suffit ; 0 : jamais
}

func (o mode) filtre(mot string) Filtre {
	f := NouveauFiltre(mot, o.regex)
	f.Partout = o.partout
	return f
}

func chercherDans(m pm.Manager) func(pm.Recherche) *pm.Catalog {
	return func(r pm.Recherche) *pm.Catalog { return pm.Chercher(m, r) }
}

// Complete calcule le contexte et les candidats pour la ligne donnée, en interrogeant
// le gestionnaire qu'elle nomme.
func Complete(line string) Result { return CompleteAvec(line, false, 0) }

// SansRestriction est Complete avec tout ce qu'une ligne sans mot ne propose pas : les
// installés qui ne sont pas en retard, et les renvois (cf. pm.Renvoi).
func SansRestriction(line string) Result {
	premier, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	if estFacade(premier) {
		return completeFacade(line, managers.Available(), pm.Chercher, mode{tout: true})
	}
	m := managers.Detect(line)
	return completeWith(line, m, chercherDans(m), mode{tout: true})
}

// CompleteAvec est Complete, en choisissant comment le mot filtre les **noms de paquets** :
// par préfixe (le comportement historique) ou par expression rationnelle. Les verbes, les
// sous-commandes et les options gardent leur préfixe dans les deux cas.
//
// `seuil` est pour qui ne montrerait pas une trop longue liste : au mot vide, au-delà de tant
// de paquets, le résultat n'a que leur nombre (Result.EnNombre). Zéro demande toujours la liste.
func CompleteAvec(line string, regex bool, seuil int) Result {
	o := mode{regex: regex, seuil: seuil}
	premier, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	if estFacade(premier) {
		return completerFacade(line, managers.Available(), o)
	}
	return completerNatif(line, managers.Detect(line), o)
}

// CompletePartout est Complete, élargie : quand aucun nom de paquet ne commence par le mot,
// elle rend ceux qui le contiennent, et le dit (Result.Partout). `seuil` : cf. CompleteAvec.
func CompletePartout(line string, seuil int) Result {
	premier, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	if estFacade(premier) {
		return partoutFacade(line, managers.Available(), seuil)
	}
	return partoutNatif(line, managers.Detect(line), seuil)
}

func partoutNatif(line string, m pm.Manager, seuil int) Result {
	res := completerNatif(line, m, mode{seuil: seuil})
	if !res.introuvable() {
		return res
	}
	return completeWith(line, m, chercherDans(m), mode{partout: true})
}

func partoutFacade(line string, dispo []pm.Manager, seuil int) Result {
	res := completerFacade(line, dispo, mode{seuil: seuil})
	if !res.introuvable() {
		return res
	}
	return completeFacade(line, dispo, pm.Chercher, mode{partout: true})
}

// compter remplace les candidats par leur nombre quand le mot est vide et qu'ils dépassent le
// seuil, et dit si elle l'a fait. EnNombre porte en entrant ceux que les gestionnaires n'ont
// rendus que par leur nombre : un seul dépasse déjà le seuil.
func (r *Result) compter(seuil int) bool {
	total := r.EnNombre + len(r.Items)
	if seuil <= 0 || r.Word != "" || total <= seuil {
		return false
	}
	r.Items, r.EnNombre = nil, total
	return true
}

// introuvable dit qu'un mot a été cherché dans un catalogue et qu'aucun nom ne commence par
// lui. Une note ou un silence n'en est pas un : le gestionnaire a mieux à dire, ou rien.
func (r Result) introuvable() bool {
	return r.Catalogue && r.Word != "" && len(r.Items) == 0 && r.Note == "" && !r.Silencieux
}

// Un catalogue n'est chargé que si la ligne attend un nom de paquet : `brew ⇥` propose des
// sous-commandes, `brew install --⇥` des options, et ni les unes ni les autres ne s'y
// trouvent. Le lire quand même coûtait de 18 à 70 ms par frappe (#214). Son âge, lui, reste
// surveillé (pm.Veiller) : Load ne sert pas qu'à lire, il demande aussi le réchauffement.
//
// Et quand un catalogue est chargé, c'est la partie que le mot désigne (pm.Chercher,
// ADR-0013) : `yay -S fire` n'a que faire des 147 000 autres noms.
func completerNatif(line string, m pm.Manager, o mode) Result {
	res := completeWith(line, m, chercherDans(m), o)
	if res.cat == nil {
		pm.Veiller(m)
	}
	return res
}

func completerFacade(line string, dispo []pm.Manager, o mode) Result {
	res := completeFacade(line, dispo, pm.Chercher, o)
	for _, m := range dispo {
		if res.catsParPM[m.Cmd()] == nil {
			pm.Veiller(m)
		}
	}
	return res
}

// CompleteFacade complète la syntaxe unique : « jg ⇥ » propose les verbes, « jg source ⇥ »
// les sous-verbes, « jg install g » les paquets de tous les gestionnaires disponibles.
//
// Les catalogues sont filtrés CHEZ CHAQUE GESTIONNAIRE avant d'être réunis. L'ordre
// compte : concaténer trois catalogues — 14 401 noms rien que pour winget — puis balayer
// coûterait le budget de la frappe (cf. spec §5).
func CompleteFacade(line string, dispo []pm.Manager, cats map[string]*pm.Catalog) Result {
	return completeFacade(line, dispo, func(m pm.Manager, _ pm.Recherche) *pm.Catalog { return cats[m.Cmd()] }, mode{})
}

// completeFacade reçoit de quoi charger un catalogue, pas les catalogues : elle seule sait,
// une fois la ligne lue, si un gestionnaire en a besoin, et de quelle partie.
func completeFacade(line string, dispo []pm.Manager, charger func(pm.Manager, pm.Recherche) *pm.Catalog, o mode) Result {
	var prefix, word string
	if i := strings.LastIndex(line, " "); i < 0 {
		word = line
	} else {
		prefix, word = line[:i+1], line[i+1:]
	}

	champs := strings.Fields(strings.TrimSpace(prefix))
	if len(champs) > 0 && estFacade(champs[0]) {
		champs = champs[1:]
	}

	res := Result{
		Prefix: prefix, Word: word, Cmd: "jigger",
		mgrsParPM: indexParPM(dispo), catsParPM: map[string]*pm.Catalog{},
		filtre: NouveauFiltre(word, false), // les verbes se cherchent toujours par leur début
	}
	lw := strings.ToLower(word)
	filtre := o.filtre(word)
	tables := managers.Tables(dispo)

	// Premier mot : les verbes.
	if len(champs) == 0 {
		for _, v := range managers.Vocabulaire(dispo) {
			if strings.HasPrefix(v, lw) {
				res.Items = append(res.Items, Item{Name: v})
			}
		}
		return res
	}

	res.Sub = strings.ToLower(champs[0])

	// Deuxième mot d'un verbe composé : « source ⇥ » → add, rm.
	if len(champs) == 1 {
		var sous []string
		for v := range tables {
			tete, queue, compose := strings.Cut(string(v), " ")
			if compose && tete == res.Sub && strings.HasPrefix(queue, lw) {
				sous = append(sous, queue)
			}
		}
		if len(sous) > 0 {
			sort.Strings(sous)
			for _, s := range sous {
				res.Items = append(res.Items, Item{Name: s})
			}
			return res
		}
	}

	// Sinon : des paquets. Le Pool du verbe dit lequel des deux viviers fouiller.
	verbe := pm.Verb(res.Sub)
	if len(champs) >= 2 {
		if _, ok := tables[pm.Verb(res.Sub+" "+strings.ToLower(champs[1]))]; ok {
			verbe = pm.Verb(res.Sub + " " + strings.ToLower(champs[1]))
			res.Sub = string(verbe)
		}
	}

	res.Executable, res.Catalogue, res.Partout, res.filtre = true, true, o.partout, filtre
	seulInstalles := true
	for _, m := range dispo {
		b, ok := m.(pm.Bindings)
		if !ok {
			continue
		}
		liaison, ok := b.Verbs()[verbe]
		if !ok || liaison.Pool == pm.PoolAucun {
			continue
		}
		v := vivier{filtre: filtre, seulInstalles: liaison.Pool == pm.PoolInstalles, tout: o.tout, seuil: o.seuil}
		seulInstalles = seulInstalles && v.seulInstalles
		v.reduire(m, res.Sub)
		cat := charger(m, v.recherche())
		if cat == nil {
			continue
		}
		res.catsParPM[m.Cmd()] = cat
		// Filtrer ici, chez le gestionnaire : c'est ce qui tient le budget.
		res.Items = append(res.Items, v.candidats(cat, m.Cmd())...)
		res.EnNombre += cat.EnNombre
		res.Restreint = res.Restreint || v.restreint()
	}
	if res.compter(o.seuil) {
		return res
	}
	if len(res.Items) == 0 && res.Restreint {
		res.Note = i18n.T("popup.no_update")
	}
	sort.Slice(res.Items, func(i, j int) bool {
		return pm.LessFold(res.Items[i].Name, res.Items[j].Name)
	})
	res.Items = ranger(res.Items, word, seulInstalles)
	for _, cat := range res.catsParPM {
		res.NomEntier = res.NomEntier || nomEntier(cat, word, res.Items)
	}
	return res
}

// indexParPM range les gestionnaires disponibles par Cmd(), pour qu'InsertItem retrouve
// celui qui a proposé un Item façade à partir de son seul champ PM.
func indexParPM(dispo []pm.Manager) map[string]pm.Manager {
	idx := make(map[string]pm.Manager, len(dispo))
	for _, m := range dispo {
		idx[m.Cmd()] = m
	}
	return idx
}

// CompleteWith est Complete sur un gestionnaire et un catalogue donnés (tests, et tout
// appelant qui a déjà chargé le catalogue).
func CompleteWith(line string, m pm.Manager, cat *pm.Catalog) Result {
	return completeWith(line, m, func(pm.Recherche) *pm.Catalog { return cat }, mode{})
}

// completeWith n'appelle `charger` que dans la branche des noms de paquets, et laisse
// Result.cat vide ailleurs : InsertItem rend alors le nom tel quel, ce qu'une sous-commande
// et une option attendent.
func completeWith(line string, m pm.Manager, charger func(pm.Recherche) *pm.Catalog, o mode) Result {
	var prefix, word string
	if i := strings.LastIndex(line, " "); i < 0 {
		word = line
	} else {
		prefix, word = line[:i+1], line[i+1:]
	}

	before := strings.Fields(strings.TrimSpace(prefix))
	if len(before) > 0 && strings.EqualFold(motCommande(before[0]), m.Cmd()) {
		before = before[1:]
	}
	sub, subBrut := "", ""
	if len(before) > 0 {
		subBrut = before[0]
		sub = strings.ToLower(subBrut)
	}

	firstWord := len(before) == 0

	// « winget » tout court : le mot en cours *est* le nom de la commande. Le chercher
	// parmi les sous-commandes ne donnerait rien — aucune ne s'appelle « winget… » — et
	// le popup annoncerait « aucun candidat » là où l'utilisateur attend justement de
	// voir ce qu'il peut taper. On considère donc la commande comme acquise, et on
	// propose la suite.
	if firstWord && prefix == "" && strings.EqualFold(motCommande(word), m.Cmd()) {
		prefix, word = word+" ", ""
	}

	// Un fournisseur qui ne déclare aucune sous-commande n'a pas de verbe entre la
	// commande et son opérande : `ssh archlight` met l'hôte là où `brew install` met un
	// verbe. Le catalogue vient donc dès le premier mot (ADR-0005).
	subs := m.Subcommands()
	sansVerbes := len(subs) == 0

	isOption := strings.HasPrefix(word, "-")
	isPackage := !isOption && (!firstWord || sansVerbes)

	// Un gestionnaire aux verbes exhaustifs — un plugin — ne prend pas de paquets derrière
	// un mot qui n'est pas un de ses verbes. Sans cette garde, `git checkout ` se voit
	// servir la liste des dépôts clonés, marquée exécutable : ⏎ complèterait ET lancerait
	// `git checkout <un dépôt au hasard>`. Voir pm.Exhaustif et #141.
	//
	// La garde ne vise QUE ce cas : le premier mot continue de lister les verbes, une
	// option reste complétée par Options(), et un natif n'est pas concerné — les
	// sous-commandes que brew déclare sont un choix, pas un inventaire.
	if isPackage && !sansVerbes && pm.VerbesExhaustifsDe(m) && !pm.VerbeConnu(m, sub) {
		return Result{
			Prefix: prefix, Word: word, Cmd: m.Cmd(), Sub: sub, subBrut: subBrut,
			mgr: m,
			// Se taire, et non dessiner un cadre vide : la ligne ne regarde pas jigger.
			Silencieux: true,
		}
	}

	res := Result{
		Prefix: prefix, Word: word, Cmd: m.Cmd(), Sub: sub, subBrut: subBrut,
		// Un fournisseur sans verbes n'a pas de pm.Bindings : rien à exécuter. Le
		// sélecteur plein écran doit insérer, pas lancer.
		Executable: isPackage && !sansVerbes, mgr: m,
		filtre: NouveauFiltre(word, false), // sous-commandes et options se cherchent par leur début
	}
	lw := strings.ToLower(word)
	filtre := o.filtre(word)

	switch {
	case isOption:
		for _, o := range m.Options(sub) {
			if strings.HasPrefix(strings.ToLower(o), lw) {
				res.Items = append(res.Items, Item{Name: o})
			}
		}
	case firstWord && !sansVerbes:
		for _, s := range subs {
			// Minusculé des deux côtés, comme la branche des options juste au-dessus.
			// Les sous-commandes de brew, winget et scoop sont déjà en minuscules ; les
			// opérations de pacman, elles, ne le sont pas — « -S » ne peut pas se
			// retrouver par un mot que complete a minusculé en « -s ».
			if strings.HasPrefix(strings.ToLower(s), lw) {
				res.Items = append(res.Items, Item{Name: s})
			}
		}
		// Aucun verbe d'un exhaustif ne commence par ce mot : la ligne ne le regarde pas.
		// Sans ce silence, `git status` ouvrirait un cadre « aucun candidat » à CHAQUE
		// frappe — « g », « gi », « git s »… —, exactement le défaut que l'ADR-0006 a fait
		// corriger pour ssh. Un natif, lui, garde son cadre : « winget zzz » doit dire
		// qu'il ne connaît pas, c'est ce que pm.Manager documente.
		if len(res.Items) == 0 && pm.VerbesExhaustifsDe(m) {
			res.Silencieux = true
		}
	default: // paquet
		res.Catalogue, res.Partout, res.filtre = true, o.partout, filtre
		if !res.Executable {
			o.seuil = 0 // le popup montre une liste d'hôtes en entier, si longue soit-elle
		}
		v := vivier{filtre: filtre, seulInstalles: m.InstalledOnly(sub), tout: o.tout, seuil: o.seuil}
		v.reduire(m, sub)
		cat := charger(v.recherche())
		res.cat = cat
		res.Items, res.EnNombre, res.Restreint = v.candidats(cat, ""), cat.EnNombre, v.restreint()
		if res.compter(o.seuil) {
			break
		}
		res.Items = ranger(res.Items, word, v.seulInstalles)
		res.NomEntier = nomEntier(cat, word, res.Items)
		if len(res.Items) == 0 {
			res.Note = cat.Note
			if res.Note == "" && res.Restreint {
				res.Note = i18n.T("popup.no_update")
			}
		}
	}

	// Un fournisseur sans verbes qui ne propose rien n'a littéralement rien à dire : ni
	// sous-commande, ni option, ni catalogue. Plutôt que de dessiner « aucun candidat »
	// à chaque frappe, il se tait.
	//
	// Le critère est le CATALOGUE VIDE, pas l'absence du fichier de configuration. La
	// première rédaction interrogeait Available(), et manquait le cas que la
	// documentation d'Apple fait écrire sur macOS : un ~/.ssh/config qui ne contient
	// qu'un bloc « Host * ». Le fichier existe — Available() rend vrai — mais « * » est
	// un motif, donc aucun candidat n'en sort et le cadre vide revenait à chaque frappe.
	// Voir l'ADR-0006.
	//
	// La règle ne touche pas brew, winget ni scoop : tous trois déclarent des
	// sous-commandes, donc sansVerbes est faux et « winget zzz » garde son cadre
	// « aucune correspondance » sur une machine sans winget — ce que pm.Manager
	// documente (« la complétion répond pour tous »).
	if sansVerbes && len(res.Items) == 0 {
		res.Silencieux = true
	}
	return res
}

// motCommande ramène un mot à un nom de commande : sans chemin ni extension. Une ligne
// peut très bien commencer par `C:\Users\…\scoop\shims\scoop.exe`.
func motCommande(s string) string {
	s = strings.Trim(s, `"'`)
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(s), ".exe")
}
