package config

type Config struct {
	Theme      string
	Scrollback int
	SSH        SSHConfig
}

type SSHConfig struct {
	DefaultPort int
}

func Default() Config {
	return Config{
		Theme:      "default",
		Scrollback: 10000,
		SSH: SSHConfig{
			DefaultPort: 22,
		},
	}
}
