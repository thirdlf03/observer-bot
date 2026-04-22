package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type observerConfig struct {
	MonitoredBotID string `json:"monitored_bot_id"`
	SummaryBotID   string `json:"summary_bot_id"`
}

type configStore struct {
	mu   sync.RWMutex
	path string
	cfg  observerConfig
}

func newConfigStore() *configStore {
	p := strings.TrimSpace(os.Getenv("OBSERVER_CONFIG_PATH"))
	if p == "" {
		p = filepath.Join(".", "observer-config.json")
	}
	return &configStore{path: p}
}

func (s *configStore) Load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.applyEnvBootstrap()
			return nil
		}
		return err
	}
	var c observerConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg = c
	s.mu.Unlock()
	s.applyEnvBootstrap()
	return nil
}

func (s *configStore) applyEnvBootstrap() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v := strings.TrimSpace(os.Getenv("MONITORED_BOT_ID")); v != "" && s.cfg.MonitoredBotID == "" {
		s.cfg.MonitoredBotID = v
	}
	if v := strings.TrimSpace(os.Getenv("SUMMARY_BOT_ID")); v != "" && s.cfg.SummaryBotID == "" {
		s.cfg.SummaryBotID = v
	}
}

func (s *configStore) Save() error {
	s.mu.RLock()
	buf, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *configStore) Get() (monitored, summary string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.MonitoredBotID, s.cfg.SummaryBotID
}

func (s *configStore) SetMonitoredBotID(id string) error {
	s.mu.Lock()
	s.cfg.MonitoredBotID = strings.TrimSpace(id)
	s.mu.Unlock()
	return s.Save()
}

func (s *configStore) SetSummaryBotID(id string) error {
	s.mu.Lock()
	s.cfg.SummaryBotID = strings.TrimSpace(id)
	s.mu.Unlock()
	return s.Save()
}
