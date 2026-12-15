package model

import "time"

// EntAddress is a nested source struct.
type EntAddress struct {
	City string
	Zip  string
}

// Address is a nested destination struct with a converted Zip field.
type Address struct {
	City string
	Zip  int
}

// EntUser models a source entity with nullable and nested fields.
type EntUser struct {
	ID        int
	FirstName string
	LastName  string
	Age       int
	Nickname  *string
	CreatedAt time.Time
	Address   EntAddress
	Tags      []string
	Scores    []int
	Fixed     [2]int
	Score     *int
	Count     int
	Meta      map[string]int
	NumMeta   map[int]int
	Secret    string
}

// User is the destination domain model.
type User struct {
	ID        string
	FullName  string
	Initials  string
	Age       int
	Nickname  string
	CreatedAt time.Time
	Address   Address
	Tags      []string
	Scores    []string
	Fixed     [2]string
	Score     *string
	Count     *int
	Meta      map[string]string
	NumMeta   map[string]string
	Missing   string
}

// AutoSource has no custom rules and is discovered from a Map call site.
type AutoSource struct {
	Name  string
	Count int
}

// AutoDestination is mapped automatically from AutoSource.
type AutoDestination struct {
	Name  string
	Count int
	Extra bool
}

// CircleSource and CircleDestination exercise recursive pointers.
type CircleSource struct {
	Name string
	Next *CircleSource
}

// CircleDestination is the recursive destination type.
type CircleDestination struct {
	Name string
	Next *CircleDestination
}

// WholeSource is converted by a whole-struct converter.
type WholeSource struct {
	Name string
}

// WholeDestination is produced by a whole-struct converter.
type WholeDestination struct {
	Name string
}

// SliceSource contains a slice of nested structs.
type SliceSource struct {
	Items []EntAddress
}

// SliceDestination contains converted nested structs.
type SliceDestination struct {
	Items []Address
}

// PrioritySource has a source field that a resolver overrides.
type PrioritySource struct {
	Value string
}

// PriorityDestination receives the resolver result instead of the direct copy.
type PriorityDestination struct {
	Value string
}

// Unmapped has no generated dispatcher and is used to test runtime errors.
type Unmapped struct {
	Name string
}

// PtrDestSource maps to a pointer destination.
type PtrDestSource struct {
	Name string
}

// PtrDest is allocated by generated mapping code.
type PtrDest struct {
	Name string
}

// EntAuthor is an edge target loaded alongside EntMember.
type EntAuthor struct {
	Name string
}

// Author is the mapped edge target.
type Author struct {
	Name string
}

// EntComment is a nested edge element.
type EntComment struct {
	Body string
}

// Comment is the mapped comment destination.
type Comment struct {
	Body string
}

// EntPostEdges is the edge container for EntPost.
type EntPostEdges struct {
	Comments []*EntComment
}

// EntPost is an edge value with its own edges.
type EntPost struct {
	Title string
	Edges EntPostEdges
}

// Post is the mapped post destination; Comments comes from EntPost.Edges.
type Post struct {
	Title    string
	Comments []Comment
}

// EntProfile is an edge target with a simple payload.
type EntProfile struct {
	Bio string
}

// Profile is the mapped profile destination.
type Profile struct {
	Bio string
}

// EntMemberEdges is the same-name edge container for EntMember.
type EntMemberEdges struct {
	Profile *EntProfile
	Posts   []*EntPost
	Author  *EntAuthor
}

// EntMember is an Ent-style source whose edges are already loaded.
type EntMember struct {
	Name  string
	Email string
	Edges EntMemberEdges
}

// Member maps edge fields with no hand-written per-edge mapper functions.
type Member struct {
	Name    string
	Email   string
	Profile Profile
	Posts   []Post
	Owner   *Author
}

// EntDepartment is a pointer intermediate used by a source path.
type EntDepartment struct {
	Name string
}

// EntEmployee has an optional pointer intermediate.
type EntEmployee struct {
	Department *EntDepartment
}

// Employee reads a value through a pointer intermediate.
type Employee struct {
	DepartmentName string
}
