package cost

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// MicrosPerUnit is how many micro-units make one currency unit; every rate and total here is an integer count of micro-units.
const MicrosPerUnit = 1_000_000

// Currency is the only currency a price table may declare.
const Currency = "USD"

// DefaultsAsOf is the date the default rates were verified against DefaultsSource.
const DefaultsAsOf = "2026-12-18"

// DefaultsSource is the page the default rates come from.
const DefaultsSource = "https://docs.github.com/en/billing/reference/actions-runner-pricing"

const (
	maxClasses    = 64
	maxMultiplier = 100
	maxRateMicros = 10 * MicrosPerUnit
)

var classKey = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

var requiredClasses = []string{"linux", "windows", "macos"}

// Rate prices one runner class: Multiplier weighs its minutes against the included quota and RateMicros is the price of one whole minute in micro-USD.
type Rate struct {
	Multiplier int   `json:"multiplier"`
	RateMicros int64 `json:"rate_micros"`
}

// Prices is the editable price table: a Rate per runner class, as named by Class, the cost of a self-hosted minute, and the budget of a month when one is set.
type Prices struct {
	Currency             string          `json:"currency"`
	Classes              map[string]Rate `json:"classes"`
	SelfHostedRateMicros int64           `json:"self_hosted_rate_micros"`
	Budget               *Budget         `json:"budget,omitempty"`
}

var sizedLinux = []struct {
	cores int
	rate  int64
}{{4, 12000}, {8, 22000}, {16, 42000}, {32, 82000}, {64, 162000}, {96, 252000}}

var sizedArm = []struct {
	cores int
	rate  int64
}{{4, 8000}, {8, 14000}, {16, 26000}, {32, 50000}, {64, 98000}}

var sizedWindows = []struct {
	cores int
	rate  int64
}{{4, 22000}, {8, 42000}, {16, 82000}, {32, 162000}, {64, 322000}, {96, 552000}}

// DefaultPrices returns the GitHub hosted list prices as of DefaultsAsOf: Linux 1x, Windows 2x and macOS 10x of the included minutes, larger runners at 1x with their own per-minute rate, self-hosted free.
func DefaultPrices() Prices {
	classes := map[string]Rate{
		"linux":       {1, 6000},
		"linux-arm":   {1, 5000},
		"windows":     {2, 10000},
		"macos":       {10, 62000},
		"macos-large": {1, 77000},
		"macos-xl":    {1, 102000},
	}
	for _, s := range sizedLinux {
		classes["linux-"+strconv.Itoa(s.cores)+"-cores"] = Rate{1, s.rate}
	}
	for _, s := range sizedArm {
		classes["linux-arm-"+strconv.Itoa(s.cores)+"-cores"] = Rate{1, s.rate}
	}
	for _, s := range sizedWindows {
		classes["windows-"+strconv.Itoa(s.cores)+"-cores"] = Rate{1, s.rate}
	}
	return Prices{Currency: Currency, Classes: classes}
}

// Validate reports the first problem of a price table, naming the offending key.
func (p Prices) Validate() error {
	if p.Currency != Currency {
		return fmt.Errorf("cost: currency must be %s", Currency)
	}
	if len(p.Classes) > maxClasses {
		return fmt.Errorf("cost: at most %d runner classes", maxClasses)
	}
	for _, k := range requiredClasses {
		if _, ok := p.Classes[k]; !ok {
			return fmt.Errorf("cost: classes.%s is required", k)
		}
	}
	keys := make([]string, 0, len(p.Classes))
	for k := range p.Classes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := p.Classes[k]
		switch {
		case !classKey.MatchString(k):
			return fmt.Errorf("cost: classes.%s is not a valid runner class", k)
		case r.Multiplier < 1 || r.Multiplier > maxMultiplier:
			return fmt.Errorf("cost: classes.%s.multiplier must be between 1 and %d", k, maxMultiplier)
		case r.RateMicros < 0 || r.RateMicros > maxRateMicros:
			return fmt.Errorf("cost: classes.%s.rate_micros must be between 0 and %d", k, int64(maxRateMicros))
		}
	}
	if p.SelfHostedRateMicros < 0 || p.SelfHostedRateMicros > maxRateMicros {
		return fmt.Errorf("cost: self_hosted_rate_micros must be between 0 and %d", int64(maxRateMicros))
	}
	return p.Budget.validate()
}

// Decode reads a stored price table, refusing unknown fields and invalid values.
func Decode(body []byte) (Prices, error) {
	var p Prices
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Prices{}, fmt.Errorf("cost: %w", err)
	}
	if dec.More() {
		return Prices{}, errors.New("cost: the body must be one JSON object")
	}
	if err := p.Validate(); err != nil {
		return Prices{}, err
	}
	return p, nil
}

// ValidateDocument is the check every settings store applies to a stored price table.
func ValidateDocument(_ string, body []byte) error {
	_, err := Decode(body)
	return err
}

// RateOf resolves the rate of a runner class: the class itself, then it without a two-core suffix, then its OS family, then Linux.
func (p Prices) RateOf(class string) Rate {
	if r, ok := p.Classes[class]; ok {
		return r
	}
	if base, ok := strings.CutSuffix(class, "-2-cores"); ok {
		if r, ok := p.Classes[base]; ok {
			return r
		}
	}
	family, _, _ := strings.Cut(class, "-")
	if r, ok := p.Classes[family]; ok {
		return r
	}
	return p.Classes["linux"]
}

// ClassNames lists the class names of the table in a stable order.
func (p Prices) ClassNames() []string {
	out := make([]string, 0, len(p.Classes))
	for k := range p.Classes {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
