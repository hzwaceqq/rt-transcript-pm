package config

import "github.com/spf13/viper"

type Config struct {
	BotToken    string `mapstructure:"bot_token"`
	DeepgramApi string `mapstructure:"deepgram_api"`
	OpenaiApi   string `mapstructure:"openai_api"`
}

func ParseConfig(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}
