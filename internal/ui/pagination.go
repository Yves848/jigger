package ui

// Contexte rassemble tout ce dont la décision d'armer la vue paginée dépend. La
// décision est ainsi une fonction pure : elle se teste sans terminal, sur les cas qui
// comptent — tube, JSON, contenu court, JIGGER_PAGER=0, --select (spec §4).
type Contexte struct {
	EstTTY   bool   // la sortie standard est-elle un terminal ?
	Ecran    bool   // y a-t-il un terminal de contrôle (/dev/tty) où dessiner ?
	Hauteur  int    // hauteur de l'écran en lignes (0 = inconnue)
	NbLignes int    // lignes de données à afficher, en-tête non compris
	EnJSON   bool   // --json
	Force    bool   // --select
	Pager    string // valeur de JIGGER_PAGER ("" = non posée)
}

// margeTable est ce que la table brute doit laisser à l'écran en plus de ses lignes : son
// en-tête, son résumé, la commande tapée et un prompt de deux ou trois lignes. En dessous de
// ce seuil, elle suffit.
const margeTable = 7

// DoitPaginer dit si la vue paginée doit s'armer.
//
// L'ordre des règles est l'ordre des priorités, et il se lit comme un engagement :
//
//  1. --json ne se pagine jamais : c'est un contrat machine, et rien ne le rompt.
//  2. --select est explicite : il l'emporte sur JIGGER_PAGER=0, qui ne règle que le
//     comportement automatique, et sur une sortie redirigée, puisque la vue se dessine sur
//     /dev/tty. Seule l'absence de terminal de contrôle — cron, CI — le fait refuser.
//  3. Sortie redirigée — tube, script — : jamais rien d'interactif sans qu'on l'ait demandé.
//     Un `jg list | grep` qui attendrait une touche casserait tous les scripts.
//  4. JIGGER_PAGER=0 désarme, comme JIGGER_LIVE=0 désarme le popup.
//  5. Un contenu qui tient à l'écran s'imprime tel quel : ouvrir un plein écran pour
//     six lignes est une nuisance, pas un service.
func DoitPaginer(c Contexte) bool {
	if c.EnJSON {
		return false
	}
	if c.Force {
		return c.Ecran
	}
	if !c.EstTTY {
		return false
	}
	if c.Pager == "0" {
		return false
	}
	if c.NbLignes == 0 {
		return false
	}
	// Hauteur inconnue : on ne devine pas, on pagine. Le terminal existe (EstTTY), donc
	// la vue est utilisable ; et un contenu long sans pagination serait le pire des deux.
	if c.Hauteur <= 0 {
		return true
	}
	return c.NbLignes+margeTable > c.Hauteur
}
