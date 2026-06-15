package config

import (
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
)

type Config struct {
    Theme      string      `json:"theme"`
    Scrollback int         `json:"scrollback"`
    Font       FontConfig  `json:"font"`
    Mouse      MouseConfig `json:"mouse"`
    SSH        SSHConfig   `json:"ssh"`
}

type FontConfig struct {
    Face   string `json:"face"`
    Width  int16  `json:"width"`
    Height int16  `json:"height"`
    Weight int    `json:"weight"`
}

type MouseConfig struct {
    RightClickPaste bool `json:"right_click_paste"`
    ShiftSelect     bool `json:"shift_select"`
}

type SSHConfig struct {
    DefaultPort int `json:"default_port"`
}

func Default() Config {
    return Config{
        Theme:      "ocean",
        Scrollback: 10000,
        Font: FontConfig{
            Face:   "Consolas",
            Height: 18,
            Weight: 400,
        },
        Mouse: MouseConfig{
            RightClickPaste: true,
            ShiftSelect:     true,
        },
        SSH: SSHConfig{
            DefaultPort: 22,
        },
    }
}

func LoadOrCreate(path string) (Config, error) {
    if path == "" {
        return Config{}, fmt.Errorf("config path is required")
    }

    data, err := os.ReadFile(path)
    if err != nil {
        if !os.IsNotExist(err) {
            return Config{}, fmt.Errorf("read config: %w", err)
        }

        cfg := Default()
        if err := write(path, cfg); err != nil {
            return Config{}, err
        }
        return cfg, nil
    }

    if len(data) == 0 {
        cfg := Default()
        if err := write(path, cfg); err != nil {
            return Config{}, err
        }
        return cfg, nil
    }

    cfg := Default()
    if err := json.Unmarshal(data, &cfg); err != nil {
        return Config{}, fmt.Errorf("decode config: %w", err)
    }
    cfg.normalize()
    return cfg, nil
}

func write(path string, cfg Config) error {
    cfg.normalize()
    if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
        return fmt.Errorf("create config directory: %w", err)
    }
    data, err := json.MarshalIndent(cfg, "", "  ")
    if err != nil {
        return fmt.Errorf("encode config: %w", err)
    }
    data = append(data, '\n')
    if err := os.WriteFile(path, data, 0o644); err != nil {
        return fmt.Errorf("write config: %w", err)
    }
    return nil
}

func (c *Config) normalize() {
    defaults := Default()
    if c.Theme == "" {
        c.Theme = defaults.Theme
    }
    if c.Scrollback <= 0 {
        c.Scrollback = defaults.Scrollback
    }
    if c.Font.Face == "" {
        c.Font.Face = defaults.Font.Face
    }
    if c.Font.Height <= 0 {
        c.Font.Height = defaults.Font.Height
    }
    if c.Font.Weight <= 0 {
        c.Font.Weight = defaults.Font.Weight
    }
    if c.SSH.DefaultPort <= 0 {
        c.SSH.DefaultPort = defaults.SSH.DefaultPort
    }
}
