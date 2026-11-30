package sshconfig

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrChangedOnDisk signale que le fichier a été modifié par quelqu'un d'autre depuis
// sa lecture : Hop refuse de l'écraser.
var ErrChangedOnDisk = errors.New("fichier modifié sur le disque depuis sa lecture : recharge avant d'enregistrer")

// SaveOptions règle l'enregistrement.
type SaveOptions struct {
	BackupDir string           // obligatoire : chaque fichier y est copié avant d'être réécrit
	Now       func() time.Time // horodatage des sauvegardes (défaut : time.Now)
}

// Save enregistre les fichiers modifiés. Pour chacun :
//  1. vérifie que le contenu sur disque est toujours celui qui a été lu ;
//  2. copie l'original dans BackupDir ;
//  3. écrit un fichier temporaire à côté puis le renomme (écriture atomique),
//     en suivant les liens symboliques et en gardant les permissions.
func (c *Config) Save(opts SaveOptions) ([]string, error) {
	var written []string
	for _, f := range c.Files {
		if !f.dirty {
			continue
		}
		if err := f.Save(opts); err != nil {
			return written, err
		}
		written = append(written, f.Path)
	}
	return written, nil
}

// Save enregistre le fichier (voir Config.Save).
func (f *File) Save(opts SaveOptions) error {
	if opts.BackupDir == "" {
		return errors.New("sshconfig: BackupDir est obligatoire")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	target, err := filepath.EvalSymlinks(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		target = f.Path
	} else if err != nil {
		return err
	}

	mode := os.FileMode(0o600)
	current, err := os.ReadFile(target)
	switch {
	case err == nil:
		if !bytes.Equal(current, f.original) {
			return fmt.Errorf("%s : %w", f.Path, ErrChangedOnDisk)
		}
		if st, err := os.Stat(target); err == nil {
			mode = st.Mode().Perm()
		}
		if err := backup(target, current, opts); err != nil {
			return err
		}
	case errors.Is(err, os.ErrNotExist):
		if len(f.original) > 0 {
			return fmt.Errorf("%s : %w", f.Path, ErrChangedOnDisk)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
	default:
		return err
	}

	data := f.Bytes()
	if err := writeAtomic(target, data, mode); err != nil {
		return err
	}
	f.original = data
	f.dirty = false
	return nil
}

func backup(path string, data []byte, opts SaveOptions) error {
	if err := os.MkdirAll(opts.BackupDir, 0o700); err != nil {
		return err
	}
	// ~/.ssh/config → ssh_config.20261130-143005.000 ; ~/.ssh/config.d/work → config.d_work.…
	// (sans point initial : la sauvegarde ne doit pas être un fichier caché).
	name := strings.TrimPrefix(filepath.ToSlash(path), "/")
	if parts := strings.Split(name, "/"); len(parts) >= 2 {
		name = strings.Join(parts[len(parts)-2:], "_")
	}
	name = strings.TrimLeft(name, ".")
	name += "." + opts.Now().Format("20060102-150405.000")
	return os.WriteFile(filepath.Join(opts.BackupDir, name), data, 0o600)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".hop-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // sans effet une fois le renommage fait
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
