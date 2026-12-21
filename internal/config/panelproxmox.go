package config

import (
	"encoding/json"
	"errors"
	"github.com/n3ptune-cpu/Fairy-dashboard/internal/statefile"
	"path/filepath"
	"reflect"
)

var ErrProxmoxChanged = errors.New("Proxmox settings changed or already imported")

func proxmoxPath(dir string) string { return filepath.Join(dir, "managed-proxmox.json") }

func decodeClusters(d statefile.Data) (ProxmoxList, error) {
	var entries ProxmoxList
	b, err := json.Marshal(d["clusters"])
	if err != nil || json.Unmarshal(b, &entries) != nil || entries == nil {
		return nil, errors.New("managed-proxmox.json missing or invalid")
	}
	return entries, nil
}

func ReadProxmox(dir string) (ProxmoxList, error) {
	d, err := statefile.Read(proxmoxPath(dir))
	if err != nil {
		return nil, err
	}
	list, err := decodeClusters(d)
	if err != nil {
		return nil, err
	}
	for i, p := range list {
		if p.PanelCredential != "" {
			if p.TokenSecretEnv != "" || p.PowerTokenSecretEnv != "" {
				return nil, errors.New("mixed environment and panel credential sources")
			}
			secret, e := readClusterSecret(dir, p.PanelCredential)
			if e != nil {
				return nil, e
			}
			list[i].TokenSecret = secret.Read
			list[i].PowerSecret = secret.Power
		}
	}
	return list, nil
}

// An empty expected list means first import. Enrollment's separate records
// and their in-memory tokens must never enter this store.
func SaveProxmox(dir string, expected, next ProxmoxList) error {
	p := Panel{Proxmox: next}
	var errs problems
	p.validateProxmox(&errs)
	if next == nil || len(errs) > 0 {
		return errors.New("invalid Proxmox settings")
	}
	for _, entry := range next {
		if entry.Managed || (entry.TokenSecret != "" && entry.PanelCredential == "") {
			return errors.New("cannot import paired nodes")
		}
	}
	_, err := statefile.Update(proxmoxPath(dir), func(d statefile.Data) error {
		if expected == nil {
			if len(d) != 0 {
				return ErrProxmoxChanged
			}
		} else {
			old, err := decodeClusters(d)
			if err != nil {
				return err
			}
			compare := append(ProxmoxList{}, expected...)
			for i := range compare {
				compare[i].TokenSecret = ""
				compare[i].PowerSecret = ""
			}
			if !reflect.DeepEqual(old, compare) {
				return ErrProxmoxChanged
			}
		}
		d["clusters"] = next
		return nil
	})
	return err
}
