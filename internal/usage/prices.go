package usage

import (
	"regexp"
	"strings"
)

// price is what a million tokens of each kind cost in dollars. Prices only compare requests with each other: how tokens
// turn into a share of the allowance isn't published, and no money is shown.
type price struct {
	model                              string // the start of the model's name
	input, write5m, write1h, read, out float64
}

// prices has the newest model of each family first, as one this list doesn't know yet takes that price. Haiku 5.5 costs more above 100,000 tokens of context, which the collector's
// hourly sums can't tell.
var prices = []price{
	{"claude-opus-5-6", 4, 5, 8, 0.20, 20},
	{"claude-opus-5-5", 4, 5, 8, 0.20, 20},
	{"claude-opus-5", 5, 6.25, 10, 0.50, 25},
	{"claude-opus-4-1", 15, 18.75, 30, 1.50, 75},
	{"claude-opus-4-8", 5, 6.25, 10, 0.50, 25},
	{"claude-opus-4-7", 5, 6.25, 10, 0.50, 25},
	{"claude-opus-4-6", 5, 6.25, 10, 0.50, 25},
	{"claude-opus-4-5", 5, 6.25, 10, 0.50, 25},
	{"claude-opus-4", 15, 18.75, 30, 1.50, 75},
	{"claude-sonnet-5-6", 2, 2.50, 4, 0.10, 10},
	{"claude-sonnet-5-5", 2, 2.50, 4, 0.10, 10},
	{"claude-sonnet-5", 2, 2.50, 4, 0.20, 10},
	{"claude-sonnet-4-6", 3, 3.75, 6, 0.30, 15},
	{"claude-sonnet-4-5", 3, 3.75, 6, 0.30, 15},
	{"claude-sonnet-4", 3, 3.75, 6, 0.30, 15},
	{"claude-haiku-5-5", 0.10, 0.125, 0.20, 0.01, 0.50},
	{"claude-haiku-4-5", 1, 1.25, 2, 0.10, 5},
	{"claude-fable-5-2", 8, 10, 16, 0.20, 40},
	{"claude-fable-5-1", 10, 12.50, 20, 0.25, 50},
	{"claude-fable-5", 10, 12.50, 20, 1, 50},
	{"claude-mythos-5-2", 8, 10, 16, 0.20, 40},
	{"claude-mythos-5-1", 10, 12.50, 20, 0.25, 50},
	{"claude-mythos-5", 10, 12.50, 20, 1, 50},
}

// priceOf finds a model's price. What follows the name may be a date or a word but not a version: claude-opus-5-9 would
// be a new model and not an Opus 5.
func priceOf(model string) price {
	for _, p := range prices {
		if rest, ok := strings.CutPrefix(model, p.model); ok && !version.MatchString(rest) {
			return p
		}
	}
	for _, p := range prices {
		if family := strings.Split(p.model, "-")[1]; strings.Contains(model, family) {
			return p
		}
	}
	return prices[0]
}

var version = regexp.MustCompile(`^(\d|-\d{1,2}(\D|$))`)

func (r rawRow) weight() float64 {
	p := priceOf(r.Model)
	return float64(r.Input)*p.input + float64(r.Write5m)*p.write5m + float64(r.Write1h)*p.write1h + float64(r.Read)*p.read + float64(r.Output)*p.out
}
