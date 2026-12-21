package configuration

// Config is the whole server configuration, built once in internal/bootstrap
// with precedence flag > env > file and passed to constructors.
type Config struct {
	Server      ServerConfig
	Persistence PersistenceConfig
	History     HistoryConfig
}

// HistoryConfig holds history paging settings.
type HistoryConfig struct {
	MaxPageSize int `mapstructure:"max_page_size"`
}
