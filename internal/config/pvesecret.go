package config

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/n3ptune-cpu/Fairy-dashboard/internal/statefile"
)

var credentialName = regexp.MustCompile("^[A-Z2-7]{26}$")

func credentialPath(dir, id string) string {
	return filepath.Join(dir, "secrets", "cluster-"+id+".token")
}
func ValidClusterSecret(s string) bool {
	return len(s) >= 16 && len(s) <= 512 && strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0
}

type clusterSecrets struct{ Read, Power string }

func readClusterSecret(dir, id string) (clusterSecrets, error) {
	var pair clusterSecrets
	missing := errors.New("missing or invalid Proxmox credential file")
	if !credentialName.MatchString(id) {
		return clusterSecrets{}, missing
	}
	b, err := statefile.ReadFile(credentialPath(dir, id), 8192)
	if err != nil || json.Unmarshal(b, &pair) != nil || !ValidClusterSecret(pair.Read) || (pair.Power != "" && !ValidClusterSecret(pair.Power)) {
		return clusterSecrets{}, missing
	}
	return pair, nil
}
func StoreClusterSecret(dir, secret, power string) (string, error) {
	if !ValidClusterSecret(secret) || (power != "" && !ValidClusterSecret(power)) {
		return "", errors.New("invalid Proxmox credential")
	}
	id := rand.Text()
	path := credentialPath(dir, id)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	b, err := json.Marshal(clusterSecrets{secret, power})
	if err != nil {
		return "", err
	}
	return id, statefile.WriteAtomic(path, b, 0600)
}
func DropClusterSecret(dir, id string) error {
	if !credentialName.MatchString(id) {
		return errors.New("invalid credential reference")
	}
	return os.Remove(credentialPath(dir, id))
}
func CheckClusterList(list ProxmoxList) error {
	p := Panel{Proxmox: list}
	var errs problems
	p.validateProxmox(&errs)
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, ". "))
	}
	return nil
}
