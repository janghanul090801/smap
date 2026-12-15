package mapping_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/janghanul090801/smap"
	"github.com/janghanul090801/smap/internal/fixture/consumer"
	_ "github.com/janghanul090801/smap/internal/fixture/mapping"
	"github.com/janghanul090801/smap/internal/fixture/model"
)

//go:fix inline
func ptr[T any](v T) *T { return new(v) }

func sampleEntUser() model.EntUser {
	return model.EntUser{
		ID:        42,
		FirstName: "Jane",
		LastName:  "Doe",
		Age:       30,
		Nickname:  new("JD"),
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Address:   model.EntAddress{City: "Seoul", Zip: "12345"},
		Tags:      []string{"a", "b"},
		Scores:    []int{1, 2},
		Fixed:     [2]int{3, 4},
		Score:     new(5),
		Count:     7,
		Meta:      map[string]int{"x": 7},
		NumMeta:   map[int]int{1: 2},
		Secret:    "ignored",
	}
}

func TestAutomaticAndDeclaredRules(t *testing.T) {
	src := sampleEntUser()

	got, err := smap.MapE[model.User](src)
	if err != nil {
		t.Fatalf("MapE returned error: %v", err)
	}

	if got.ID != "42" {
		t.Errorf("ID = %q, want %q", got.ID, "42")
	}
	if got.FullName != "Jane Doe" {
		t.Errorf("FullName = %q, want %q", got.FullName, "Jane Doe")
	}
	if got.Initials != "J" {
		t.Errorf("Initials = %q, want %q", got.Initials, "J")
	}
	if got.Age != 30 {
		t.Errorf("Age = %d, want 30", got.Age)
	}
	if got.Nickname != "JD" {
		t.Errorf("Nickname = %q, want %q", got.Nickname, "JD")
	}
	if !got.CreatedAt.Equal(src.CreatedAt) {
		t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, src.CreatedAt)
	}
	if got.Address != (model.Address{City: "Seoul", Zip: 12345}) {
		t.Errorf("Address = %#v", got.Address)
	}
	if !reflect.DeepEqual(got.Tags, []string{"a", "b"}) {
		t.Errorf("Tags = %#v", got.Tags)
	}
	if !reflect.DeepEqual(got.Scores, []string{"1", "2"}) {
		t.Errorf("Scores = %#v", got.Scores)
	}
	if got.Fixed != [2]string{"3", "4"} {
		t.Errorf("Fixed = %#v", got.Fixed)
	}
	if got.Score == nil || *got.Score != "5" {
		t.Errorf("Score = %#v, want pointer to %q", got.Score, "5")
	}
	if got.Count == nil || *got.Count != 7 {
		t.Errorf("Count = %#v, want pointer to 7", got.Count)
	}
	if !reflect.DeepEqual(got.Meta, map[string]string{"x": "7"}) {
		t.Errorf("Meta = %#v", got.Meta)
	}
	if !reflect.DeepEqual(got.NumMeta, map[string]string{"1": "2"}) {
		t.Errorf("NumMeta = %#v", got.NumMeta)
	}
	if got.Missing != "" {
		t.Errorf("Missing = %q, want zero value", got.Missing)
	}
}

func TestNullNickname(t *testing.T) {
	src := sampleEntUser()
	src.Nickname = nil

	got, err := smap.MapE[model.User](src)
	if err != nil {
		t.Fatalf("MapE returned error: %v", err)
	}
	if got.Nickname != "" {
		t.Errorf("Nickname = %q, want empty", got.Nickname)
	}
}

func TestPointerSourceUsesNilPolicy(t *testing.T) {
	src := sampleEntUser()

	got, err := smap.MapE[model.User](&src)
	if err != nil {
		t.Fatalf("MapE returned error: %v", err)
	}
	if got.FullName != "Jane Doe" || got.ID != "42" {
		t.Errorf("unexpected pointer mapping result: %#v", got)
	}

	zero, err := smap.MapE[model.User]((*model.EntUser)(nil))
	if err != nil {
		t.Fatalf("nil pointer MapE returned error: %v", err)
	}
	if !reflect.DeepEqual(zero, model.User{}) {
		t.Errorf("nil pointer source produced %#v, want zero value", zero)
	}
}

func TestWholeStructConverter(t *testing.T) {
	got := consumer.MapWhole(model.WholeSource{Name: "x"})
	if got.Name != "converted:x" {
		t.Errorf("Name = %q", got.Name)
	}

	viaMap, err := smap.MapE[model.WholeDestination](model.WholeSource{Name: "y"})
	if err != nil {
		t.Fatalf("MapE returned error: %v", err)
	}
	if viaMap.Name != "converted:y" {
		t.Errorf("Name = %q", viaMap.Name)
	}
}

func TestFieldResolverOverridesDirectMapping(t *testing.T) {
	got, err := smap.MapE[model.PriorityDestination](model.PrioritySource{Value: "raw"})
	if err != nil {
		t.Fatalf("MapE returned error: %v", err)
	}
	if got.Value != "resolved:raw" {
		t.Errorf("Value = %q, want %q", got.Value, "resolved:raw")
	}
}

func TestNilCollectionsArePreserved(t *testing.T) {
	src := sampleEntUser()
	src.Scores = nil
	src.Fixed = [2]int{0, 0}
	src.Score = nil
	src.Meta = nil
	src.NumMeta = nil

	got, err := smap.MapE[model.User](src)
	if err != nil {
		t.Fatalf("MapE returned error: %v", err)
	}
	if got.Scores != nil {
		t.Errorf("Scores = %#v, want nil", got.Scores)
	}
	if got.Score != nil {
		t.Errorf("Score = %#v, want nil", got.Score)
	}
	if got.Meta != nil {
		t.Errorf("Meta = %#v, want nil", got.Meta)
	}
	if got.NumMeta != nil {
		t.Errorf("NumMeta = %#v, want nil", got.NumMeta)
	}
}

func TestMissingDispatcherReturnsError(t *testing.T) {
	_, err := smap.MapE[model.Unmapped](model.Unmapped{Name: "x"})
	if err == nil {
		t.Fatal("expected an error when no generated mapper is registered")
	}
	if _, ok := err.(*smap.MappingError); !ok {
		t.Fatalf("error type = %T, want *smap.MappingError", err)
	}
}

func TestPointerDestinationIsAllocated(t *testing.T) {
	got, err := consumer.MapPtrDest(model.PtrDestSource{Name: "p"})
	if err != nil {
		t.Fatalf("MapPtrDest returned error: %v", err)
	}
	if got == nil || got.Name != "p" {
		t.Fatalf("unexpected pointer destination: %#v", got)
	}
}

func TestCallSiteDiscoveredAutomaticMapping(t *testing.T) {
	got, err := consumer.MapAuto(model.AutoSource{Name: "n", Count: 3})
	if err != nil {
		t.Fatalf("MapAuto returned error: %v", err)
	}
	if got.Name != "n" || got.Count != 3 || got.Extra {
		t.Errorf("unexpected result: %#v", got)
	}
}

func TestRecursivePointerMapping(t *testing.T) {
	src := &model.CircleSource{
		Name: "a",
		Next: &model.CircleSource{Name: "b"},
	}

	got, err := consumer.MapCircle(src)
	if err != nil {
		t.Fatalf("MapCircle returned error: %v", err)
	}
	if got.Name != "a" || got.Next == nil || got.Next.Name != "b" || got.Next.Next != nil {
		t.Errorf("unexpected recursive mapping: %#v", got)
	}

	nilGot, err := consumer.MapCircle(nil)
	if err != nil {
		t.Fatalf("MapCircle(nil) returned error: %v", err)
	}
	if !reflect.DeepEqual(nilGot, model.CircleDestination{}) {
		t.Errorf("nil recursive mapping = %#v, want zero", nilGot)
	}
}

func TestNestedSliceMapping(t *testing.T) {
	got, err := consumer.MapSlice(model.SliceSource{Items: []model.EntAddress{
		{City: "Seoul", Zip: "1"},
		{City: "Busan", Zip: "2"},
	}})
	if err != nil {
		t.Fatalf("MapSlice returned error: %v", err)
	}
	want := []model.Address{{City: "Seoul", Zip: 1}, {City: "Busan", Zip: 2}}
	if !reflect.DeepEqual(got.Items, want) {
		t.Errorf("Items = %#v, want %#v", got.Items, want)
	}
}

func TestUnsupportedSourceReturnsError(t *testing.T) {
	_, err := smap.MapE[model.User]("not a user")
	if err == nil {
		t.Fatal("expected an error for an unsupported source type")
	}
}

func TestMapPanicsOnUnsupportedSource(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected Map to panic for an unsupported source type")
		}
	}()
	_ = smap.Map[model.User]("not a user")
}

func TestEdgeMappingWithoutMapperFunctions(t *testing.T) {
	src := &model.EntMember{
		Name:  "Jane",
		Email: "jane@example.com",
		Edges: model.EntMemberEdges{
			Profile: &model.EntProfile{Bio: "hello"},
			Author:  &model.EntAuthor{Name: "Owner"},
			Posts: []*model.EntPost{
				{
					Title: "first",
					Edges: model.EntPostEdges{Comments: []*model.EntComment{
						{Body: "c1"},
						{Body: "c2"},
					}},
				},
				{Title: "second"},
			},
		},
	}

	got, err := consumer.MapMember(src)
	if err != nil {
		t.Fatalf("MapMember returned error: %v", err)
	}
	if got.Name != "Jane" || got.Email != "jane@example.com" {
		t.Errorf("unexpected scalar fields: %#v", got)
	}
	if got.Profile != (model.Profile{Bio: "hello"}) {
		t.Errorf("Profile = %#v", got.Profile)
	}
	if got.Owner == nil || got.Owner.Name != "Owner" {
		t.Errorf("Owner = %#v, want pointer to Owner", got.Owner)
	}
	if len(got.Posts) != 2 {
		t.Fatalf("Posts = %#v, want two posts", got.Posts)
	}
	if got.Posts[0].Title != "first" || len(got.Posts[0].Comments) != 2 || got.Posts[0].Comments[1].Body != "c2" {
		t.Errorf("first post = %#v", got.Posts[0])
	}
	if got.Posts[1].Title != "second" || got.Posts[1].Comments != nil {
		t.Errorf("second post = %#v", got.Posts[1])
	}
}

func TestEdgeMappingDoesNotRequireLoadedEdges(t *testing.T) {
	got, err := consumer.MapMember(&model.EntMember{Name: "Jane"})
	if err != nil {
		t.Fatalf("MapMember returned error: %v", err)
	}
	if got.Profile != (model.Profile{}) {
		t.Errorf("Profile = %#v, want zero value", got.Profile)
	}
	if got.Posts != nil {
		t.Errorf("Posts = %#v, want nil", got.Posts)
	}
	if got.Owner != nil {
		t.Errorf("Owner = %#v, want nil", got.Owner)
	}

	nilGot, err := consumer.MapMember(nil)
	if err != nil {
		t.Fatalf("MapMember(nil) returned error: %v", err)
	}
	if !reflect.DeepEqual(nilGot, model.Member{}) {
		t.Errorf("nil edge source produced %#v, want zero value", nilGot)
	}
}

func TestPointerIntermediatePath(t *testing.T) {
	got, err := smap.MapE[model.Employee](model.EntEmployee{
		Department: &model.EntDepartment{Name: "Engineering"},
	})
	if err != nil {
		t.Fatalf("MapE returned error: %v", err)
	}
	if got.DepartmentName != "Engineering" {
		t.Errorf("DepartmentName = %q, want %q", got.DepartmentName, "Engineering")
	}
}

func TestNilPointerIntermediatePathReturnsError(t *testing.T) {
	_, err := smap.MapE[model.Employee](model.EntEmployee{})
	if err == nil {
		t.Fatal("expected an error for a nil intermediate pointer")
	}
	pathErr, ok := err.(*smap.NilPathError)
	if !ok {
		t.Fatalf("error type = %T, want *smap.NilPathError", err)
	}
	if pathErr.Path != "Department" {
		t.Errorf("Path = %q, want %q", pathErr.Path, "Department")
	}
}

func TestNilPointerIntermediatePathPanicsThroughMap(t *testing.T) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("expected Map to panic for a nil intermediate pointer")
		}
		if _, ok := recovered.(*smap.NilPathError); !ok {
			t.Fatalf("panic value = %T, want *smap.NilPathError", recovered)
		}
	}()
	_ = smap.Map[model.Employee](model.EntEmployee{})
}
