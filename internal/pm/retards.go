package pm

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Les paquets en retard : ceux dont une version plus récente attend.
//
// Le demander au gestionnaire coûte d'une à cinq secondes. La liste est donc un cache, écrit
// par `jigger warm` et par le rafraîchissement du prompt, et elle peut dater. D'où deux
// règles pour qui s'en sert : la recouper avec ce qui est installé — un paquet mis à jour il
// y a dix secondes n'attend plus rien —, et ne jamais la prendre pour une liste complète :
// un paquet installé qui n'y est pas se propose dès qu'on tape son nom.

// Retard est une mise à jour en attente.
type Retard struct {
	Ancienne string
	Nouvelle string
	Badge    string
}

// Retards donne la mise à jour en attente de chaque paquet en retard. nil veut dire qu'on ne
// sait pas ; vide, que tout est à jour.
type Retards map[string]Retard

// Retardataire est le contrat optionnel d'un gestionnaire qui sait quels paquets sont en
// retard.
type Retardataire interface {
	// MetAJour dit qu'une sous-commande met à jour des paquets : tant qu'aucun nom n'est
	// tapé, ce sont ceux en retard qu'elle attend.
	MetAJour(sub string) bool

	// Retards rend les paquets en retard, recoupés avec ce qui est installé. L'appel est
	// dans le chemin du rendu : il ne lit que des fichiers, et demande un réchauffement
	// quand la liste a vieilli.
	Retards() Retards
}

const (
	// TTLRetards : au-delà, `warm` redemande la liste au gestionnaire.
	TTLRetards = time.Hour
	// peremptionRetards : au-delà, la liste n'est plus un renseignement. On propose alors
	// tous les installés, comme si elle n'existait pas, le temps qu'elle soit refaite.
	peremptionRetards = 24 * time.Hour
)

func ficRetards(cmd string) string { return cmd + "-outdated" }

// StoreRetards range la liste des paquets en retard d'un gestionnaire. Une liste vide
// s'écrit aussi : elle dit que rien n'attend, ce qu'un fichier absent ne dit pas. Une liste
// nil veut dire qu'on n'a pas su : celle d'avant reste, et vieillit.
func StoreRetards(cmd string, rows []Package) error {
	return StoreRetardsDans(CacheDir(), cmd, rows)
}

// StoreRetardsDans est StoreRetards dans un dossier donné.
func StoreRetardsDans(dir, cmd string, rows []Package) error {
	if rows == nil {
		return nil
	}
	lignes := make([]string, len(rows))
	for i, p := range rows {
		lignes[i] = strings.Join([]string{p.Name, p.Version, p.Available, p.Kind}, "\t")
	}
	return StoreDans(dir, ficRetards(cmd), lignes)
}

// RetardsFrais dit si la liste d'un gestionnaire peut encore servir sans être redemandée.
func RetardsFrais(cmd string) bool { return Frais(ficRetards(cmd), TTLRetards) }

// LireRetards relit la liste d'un gestionnaire, et demande qu'on la refasse si elle a
// vieilli. Absente ou trop vieille, elle rend nil.
func LireRetards(cmd string) Retards {
	if !RetardsFrais(cmd) {
		TriggerWarm()
	}
	if !Frais(ficRetards(cmd), peremptionRetards) {
		return nil
	}
	lignes, _ := Cached(ficRetards(cmd), TTLRetards)
	retards := make(Retards, len(lignes))
	for _, l := range lignes {
		champs := strings.Split(l+"\t\t\t", "\t")
		if champs[0] == "" || champs[2] == "" {
			continue
		}
		if _, vu := retards[champs[0]]; !vu {
			retards[champs[0]] = Retard{champs[1], champs[2], champs[3]}
		}
	}
	return retards
}

// PlusRecentQueLesRetards dit si un fichier de cache a été écrit après la liste des paquets
// en retard d'un gestionnaire — donc s'il peut la démentir.
func PlusRecentQueLesRetards(name, cmd string) bool {
	a, errA := os.Stat(filepath.Join(CacheDir(), name))
	b, errB := os.Stat(filepath.Join(CacheDir(), ficRetards(cmd)))
	return errA == nil && errB == nil && a.ModTime().After(b.ModTime())
}
