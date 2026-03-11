package config

import (
	"github.com/idexx-laboratories/flow"
	"github.com/idexx-laboratories/flow/backup"
	"github.com/idexx-laboratories/flow/db"
	"github.com/idexx-laboratories/flow/sink"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Topics struct {
	Contact                    string
	Animal                     string
	Hospital                   string
	Address                    string
	EmailPhone                 string
	ContactTitle               string
	Country                    string
	EmailPhoneType             string
	SubscriptionGroup          string
	EmailPhoneSubscriptionGroup string
	Sink                       string
}

type App struct {
	Brokers         []string
	Partition       int
	Topics          Topics
	SinkSchemaGUID  string
	SourceOptions   []kgo.Opt
	ProducerOptions []kgo.Opt
	DBRootDir       string
	DBOptions       []db.Option
	BackupCfg       backup.Config
	ExcludedSites   []string
	RunnerCfg       flow.RunnerConfig
	BufferedSinkCfg sink.BufferedConfig
}
