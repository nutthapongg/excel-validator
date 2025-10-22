package rules

import (
	"encoding/json"
	"errors"
	"os"

	"gopkg.in/yaml.v2"
)

type RuleRef struct {
	Type     string         `yaml:"type" json:"type"`
	Severity string         `yaml:"severity,omitempty" json:"severity,omitempty"`
	Raw      map[string]any `yaml:",inline" json:",inline"` // พารามิเตอร์ของกฎ
}

type ColumnSpec struct {
	Rules []RuleRef `yaml:"rules" json:"rules"`
}

type SheetSpec struct {
	Key      []string              `yaml:"key" json:"key"`
	Columns  map[string]ColumnSpec `yaml:"columns" json:"columns"`
	RowRules []RuleRef             `yaml:"rowRules" json:"rowRules"`
}

type RuleSet struct {
	Version       int64                `yaml:"version" json:"version"`
	Profiles      []string             `yaml:"profiles,omitempty" json:"profiles,omitempty"`
	EffectiveFrom string               `yaml:"effective_from,omitempty" json:"effective_from,omitempty"`
	Sheets        map[string]SheetSpec `yaml:"sheets" json:"sheets"`
}

func LoadYAML(path string) (*RuleSet, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rs RuleSet
	if err := yaml.Unmarshal(b, &rs); err != nil {
		return nil, err
	}
	if len(rs.Sheets) == 0 {
		return nil, errors.New("ruleset: no sheets defined")
	}
	return &rs, nil
}

func LoadJSON(path string) (*RuleSet, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rs RuleSet
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, err
	}
	if len(rs.Sheets) == 0 {
		return nil, errors.New("ruleset: no sheets defined")
	}
	return &rs, nil
}
