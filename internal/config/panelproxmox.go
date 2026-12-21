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
	if err != nil || json.Unmarshal(b, &entries) != nil || len(entries) == 0 {
		return nil, errors.New("managed-proxmox.json missing or invalid")
	}
	return entries, nil
}

func ReadProxmox(dir string) (ProxmoxList, error) {
	d, err := statefile.Read(proxmoxPath(dir))
	if err != nil {
		return nil, err
	}
	return decodeClusters(d)
}

// An empty expected list means first import. Enrollment's separate records
// and their in-memory tokens must never enter this store.
func SaveProxmox(dir string, expected, next ProxmoxList) error {
	p := Panel{Proxmox: next}
	var errs problems
	p.validateProxmox(&errs)
	if len(next) == 0 || len(errs) > 0 {
		return errors.New("invalid Proxmox settings")
	}
	for _, entry := range next {
		if entry.Managed || entry.TokenSecret != "" {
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
			if !reflect.DeepEqual(old, expected) {
				return ErrProxmoxChanged
			}
		}
		d["clusters"] = next
		return nil
	})
	return err
}
