package consumer

import (
	"github.com/janghanul090801/smap"
	_ "github.com/janghanul090801/smap/internal/fixture/mapping"
	"github.com/janghanul090801/smap/internal/fixture/model"
)

// MapAuto demonstrates automatic mapping discovered from a call site.
func MapAuto(src model.AutoSource) (model.AutoDestination, error) {
	return smap.MapE[model.AutoDestination](src)
}

// MapCircle demonstrates recursive nested struct mapping.
func MapCircle(src *model.CircleSource) (model.CircleDestination, error) {
	return smap.MapE[model.CircleDestination](src)
}

// MapSlice demonstrates nested slice struct mapping.
func MapSlice(src model.SliceSource) (model.SliceDestination, error) {
	return smap.MapE[model.SliceDestination](src)
}

// MapWhole uses the registered whole-struct converter.
func MapWhole(src model.WholeSource) model.WholeDestination {
	return smap.Map[model.WholeDestination](src)
}

// MapPtrDest allocates a destination struct pointer.
func MapPtrDest(src model.PtrDestSource) (*model.PtrDest, error) {
	return smap.MapE[*model.PtrDest](src)
}

// MapMember maps already-loaded Ent edges without per-edge mapper functions.
func MapMember(src *model.EntMember) (model.Member, error) {
	return smap.MapE[model.Member](src)
}
