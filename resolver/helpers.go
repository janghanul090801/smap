package resolver

import (
	"go/token"
	"go/types"
	"strconv"

	"github.com/janghanul090801/smap/analyzer"
)

func pairKey(source, destination types.Type) string {
	return analyzer.Key(source) + "\x00" + analyzer.Key(destination)
}

func formatPos(pos token.Position) string {
	if !pos.IsValid() {
		return "<unknown>"
	}
	return pos.String()
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
