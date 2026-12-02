package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const pbkdf2Iterations = 210000

var (
	ErrWrongPassword = errors.New("senha mestra incorreta")
	ErrLocked        = errors.New("cofre trancado")
)

type Entry struct {
	Name      string `json:"name"`
	Secret    string `json:"secret"`
	SendEnter bool   `json:"send_enter"`
}

type vaultFile struct {
	Version int    `json:"version"`
	Salt    string `json:"salt"`
	Nonce   string `json:"nonce"`
	Data    string `json:"data"`
}

type Vault struct {
	mu       sync.Mutex
	path     string
	unlocked bool
	key      []byte
	salt     []byte
	entries  []Entry
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gemtty", "vault.enc"), nil
}

func New(path string) *Vault {
	return &Vault{path: path}
}

func (v *Vault) Exists() bool {
	if v.path == "" {
		return false
	}
	info, err := os.Stat(v.path)
	return err == nil && !info.IsDir()
}

func (v *Vault) IsUnlocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.unlocked
}

func deriveKey(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, 32)
}

func (v *Vault) Unlock(masterPassword string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if masterPassword == "" {
		return ErrWrongPassword
	}

	if !v.Exists() {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return err
		}
		key, err := deriveKey(masterPassword, salt)
		if err != nil {
			return err
		}
		v.salt = salt
		v.key = key
		v.entries = nil
		v.unlocked = true
		return v.saveLocked()
	}

	raw, err := os.ReadFile(v.path)
	if err != nil {
		return err
	}
	var vf vaultFile
	if err := json.Unmarshal(raw, &vf); err != nil {
		return err
	}
	salt, err := base64.StdEncoding.DecodeString(vf.Salt)
	if err != nil {
		return err
	}
	nonce, err := base64.StdEncoding.DecodeString(vf.Nonce)
	if err != nil {
		return err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(vf.Data)
	if err != nil {
		return err
	}

	key, err := deriveKey(masterPassword, salt)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return ErrWrongPassword
	}

	var entries []Entry
	if len(plain) > 0 {
		if err := json.Unmarshal(plain, &entries); err != nil {
			return err
		}
	}

	v.salt = salt
	v.key = key
	v.entries = entries
	v.unlocked = true
	return nil
}

func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i := range v.key {
		v.key[i] = 0
	}
	v.key = nil
	v.entries = nil
	v.unlocked = false
}

func (v *Vault) Entries() []Entry {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return nil
	}
	cp := make([]Entry, len(v.entries))
	copy(cp, v.entries)
	return cp
}

func (v *Vault) Upsert(entry Entry) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	entry.Name = strings.TrimSpace(entry.Name)
	if entry.Name == "" {
		return errors.New("nome do perfil vazio")
	}
	replaced := false
	for i := range v.entries {
		if v.entries[i].Name == entry.Name {
			v.entries[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		v.entries = append(v.entries, entry)
	}
	return v.saveLocked()
}

func (v *Vault) Delete(name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	for i := range v.entries {
		if v.entries[i].Name == name {
			v.entries = append(v.entries[:i], v.entries[i+1:]...)
			return v.saveLocked()
		}
	}
	return nil
}

func (v *Vault) saveLocked() error {
	if v.path == "" {
		return errors.New("caminho do cofre vazio")
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		return err
	}
	plain, err := json.Marshal(v.entries)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(v.key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	ciphertext := gcm.Seal(nil, nonce, plain, nil)

	vf := vaultFile{
		Version: 1,
		Salt:    base64.StdEncoding.EncodeToString(v.salt),
		Nonce:   base64.StdEncoding.EncodeToString(nonce),
		Data:    base64.StdEncoding.EncodeToString(ciphertext),
	}
	encoded, err := json.MarshalIndent(vf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(v.path, append(encoded, '\n'), 0o600)
}
