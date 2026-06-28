package profile

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	DefaultTimeoutMS          = 500
	DefaultMaxExecsPerProcess = 10000
	DefaultSHMSize            = 2 * 1024 * 1024

	CoverageNone             = "none"
	CoverageSanitizerPCGuard = "sanitizer-pcguard"
)

var knownDomains = setOf(
	"default",
	"turbofan",
	"maglev",
	"wasm-js",
	"regexp",
	"objects",
	"gc",
)

var knownGenerators = setOf(
	"numeric",
	"strings",
	"arrays",
	"objects",
	"properties",
	"functions",
	"classes",
	"jit-tiering",
	"deopt",
	"regexp",
	"wasm-js",
	"gc",
)

var knownMutators = setOf(
	"splice",
	"input",
	"operation",
	"structure",
	"literal",
	"jit-loop",
)

type Profile struct {
	Name     string   `yaml:"name"`
	Target   Target   `yaml:"target"`
	Coverage Coverage `yaml:"coverage"`
	Campaign Campaign `yaml:"campaign"`
	Oracle   Oracle   `yaml:"oracle"`
}

type Target struct {
	Argv               []string          `yaml:"argv"`
	Env                map[string]string `yaml:"env"`
	TimeoutMS          int               `yaml:"timeout_ms"`
	MaxExecsPerProcess int               `yaml:"max_execs_per_process"`
}

type Coverage struct {
	Mode    string `yaml:"mode"`
	SHMSize int    `yaml:"shm_size"`
}

type Campaign struct {
	Domain           string         `yaml:"domain"`
	Generators       []string       `yaml:"generators"`
	Mutators         []string       `yaml:"mutators"`
	GeneratorWeights map[string]int `yaml:"generator_weights"`
	MutatorWeights   map[string]int `yaml:"mutator_weights"`
}

type Oracle struct {
	Crash             bool       `yaml:"crash"`
	Timeout           bool       `yaml:"timeout"`
	DifferentialFlags [][]string `yaml:"differential_flags"`
}

func Load(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Profile
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	p.ApplyDefaults()
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

func (p *Profile) ApplyDefaults() {
	if p.Target.TimeoutMS == 0 {
		p.Target.TimeoutMS = DefaultTimeoutMS
	}
	if p.Target.MaxExecsPerProcess == 0 {
		p.Target.MaxExecsPerProcess = DefaultMaxExecsPerProcess
	}
	if p.Target.Env == nil {
		p.Target.Env = map[string]string{}
	}
	if p.Coverage.Mode == "" {
		p.Coverage.Mode = CoverageSanitizerPCGuard
	}
	if p.Coverage.SHMSize == 0 {
		p.Coverage.SHMSize = DefaultSHMSize
	}
	if p.Campaign.Domain == "" {
		p.Campaign.Domain = "default"
	}
	if len(p.Campaign.Generators) == 0 {
		p.Campaign.Generators = []string{"numeric", "strings", "arrays", "objects", "properties", "functions", "jit-tiering"}
	}
	if len(p.Campaign.Mutators) == 0 {
		p.Campaign.Mutators = []string{"splice", "input", "operation", "structure", "literal"}
	}
	if p.Campaign.GeneratorWeights == nil {
		p.Campaign.GeneratorWeights = map[string]int{}
	}
	if p.Campaign.MutatorWeights == nil {
		p.Campaign.MutatorWeights = map[string]int{}
	}
}

func (p Profile) Validate() error {
	var errs []error
	if strings.TrimSpace(p.Name) == "" {
		errs = append(errs, errors.New("name is required"))
	}
	if p.Target.TimeoutMS <= 0 {
		errs = append(errs, errors.New("target.timeout_ms must be positive"))
	}
	if p.Target.MaxExecsPerProcess <= 0 {
		errs = append(errs, errors.New("target.max_execs_per_process must be positive"))
	}
	if p.Coverage.Mode != CoverageNone && p.Coverage.Mode != CoverageSanitizerPCGuard {
		errs = append(errs, fmt.Errorf("coverage.mode %q is unsupported", p.Coverage.Mode))
	}
	if p.Coverage.Mode == CoverageSanitizerPCGuard && p.Coverage.SHMSize < 64*1024 {
		errs = append(errs, errors.New("coverage.shm_size must be at least 65536 for sanitizer-pcguard"))
	}
	if !knownDomains[p.Campaign.Domain] {
		errs = append(errs, fmt.Errorf("campaign.domain %q is unknown", p.Campaign.Domain))
	}
	for _, name := range p.Campaign.Generators {
		if !knownGenerators[name] {
			errs = append(errs, fmt.Errorf("campaign.generators contains unknown generator %q", name))
		}
	}
	for name, weight := range p.Campaign.GeneratorWeights {
		if !knownGenerators[name] {
			errs = append(errs, fmt.Errorf("campaign.generator_weights contains unknown generator %q", name))
		}
		if weight <= 0 {
			errs = append(errs, fmt.Errorf("campaign.generator_weights[%q] must be positive", name))
		}
	}
	for _, name := range p.Campaign.Mutators {
		if !knownMutators[name] {
			errs = append(errs, fmt.Errorf("campaign.mutators contains unknown mutator %q", name))
		}
	}
	for name, weight := range p.Campaign.MutatorWeights {
		if !knownMutators[name] {
			errs = append(errs, fmt.Errorf("campaign.mutator_weights contains unknown mutator %q", name))
		}
		if weight <= 0 {
			errs = append(errs, fmt.Errorf("campaign.mutator_weights[%q] must be positive", name))
		}
	}
	return errors.Join(errs...)
}

func setOf(values ...string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}
