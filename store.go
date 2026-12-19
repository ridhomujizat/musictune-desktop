package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// settings is what the app keeps between runs.
type settings struct {
	Cookie        string     `json:"cookie,omitempty"`
	Volume        float64    `json:"volume"`
	Favorites     []Song     `json:"favorites,omitempty"`
	Recent        []Song     `json:"recent,omitempty"`
	Shuffle       bool       `json:"shuffle,omitempty"`
	Repeat        string     `json:"repeat,omitempty"`
	AccountName   string     `json:"accountName,omitempty"`
	AccountEmail  string     `json:"accountEmail,omitempty"`
	AccountAvatar string     `json:"accountAvatar,omitempty"`
	Stats         []PlayStat `json:"stats,omitempty"`
}

// stateStore reads and writes settings to a JSON file in the user data
// directory. A store with an empty dir keeps them in memory only.
type stateStore struct {
	mu   sync.Mutex
	dir  string
	path string
	data settings
}

func loadStore(dir string) *stateStore {
	st := &stateStore{dir: dir, data: settings{Volume: 0.8, Repeat: "off"}}
	if dir == "" {
		return st
	}
	st.path = filepath.Join(dir, "state.json")
	raw, err := os.ReadFile(st.path)
	if err != nil {
		return st
	}
	var s settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return st
	}
	st.data = s
	if st.data.Repeat == "" {
		st.data.Repeat = "off"
	}
	return st
}

func (st *stateStore) Snapshot() settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.data
}

// Save writes the settings to disk in the background.
func (st *stateStore) Save(s settings) {
	st.mu.Lock()
	st.data = s
	path := st.path
	st.mu.Unlock()
	if path == "" {
		return
	}
	go func() {
		raw, err := json.MarshalIndent(s, "", "  ")
		if err != nil {
			return
		}
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			return
		}
		_ = os.Rename(tmp, path)
	}()
}
