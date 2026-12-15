//go:generate go run ../../../cmd/smap

package mapping

import (
	"strconv"
	"strings"

	"github.com/janghanul090801/smap"
	"github.com/janghanul090801/smap/internal/fixture/model"
)

func fullName(src model.EntUser) string {
	return src.FirstName + " " + src.LastName
}

func fullNamePtr(src *model.EntUser) string {
	if src == nil {
		return ""
	}
	return fullName(*src)
}

func nickname(src model.EntUser) string {
	if src.Nickname == nil {
		return ""
	}
	return *src.Nickname
}

func nicknamePtr(src *model.EntUser) string {
	if src == nil {
		return ""
	}
	return nickname(*src)
}

func toInt(src string) int {
	n, _ := strconv.Atoi(src)
	return n
}

func toWholeDestination(src model.WholeSource) model.WholeDestination {
	return model.WholeDestination{Name: "converted:" + src.Name}
}

func resolvePriority(src model.PrioritySource) string {
	return "resolved:" + src.Value
}

func init() {
	smap.Register[model.WholeSource, model.WholeDestination](toWholeDestination)
	smap.RegisterField[model.WholeSource, model.WholeDestination]("Name", func(src model.WholeSource) string {
		return "field:" + src.Name
	})
	smap.RegisterField[model.PrioritySource, model.PriorityDestination]("Value", resolvePriority)
	smap.RegisterField[model.EntUser, model.User]("FullName", fullName)
	smap.RegisterField[model.EntUser, model.User]("Nickname", nickname)
	smap.RegisterField[model.EntUser, model.User]("Initials", func(src model.EntUser) string {
		if src.FirstName == "" {
			return ""
		}
		return strings.ToUpper(src.FirstName[:1])
	})
	smap.RegisterField[*model.EntUser, model.User]("FullName", fullNamePtr)
	smap.RegisterField[*model.EntUser, model.User]("Nickname", nicknamePtr)
	smap.RegisterFieldPath[*model.EntMember, model.Member]("Profile", "Edges.Profile")
	smap.RegisterFieldPath[*model.EntMember, model.Member]("Posts", "Edges.Posts")
	smap.RegisterFieldPath[*model.EntMember, model.Member]("Owner", "Edges.Author")
	smap.RegisterFieldPath[*model.EntPost, model.Post]("Comments", "Edges.Comments")
	smap.RegisterFieldPath[model.EntEmployee, model.Employee]("DepartmentName", "Department.Name")
	smap.RegisterType[int, string](strconv.Itoa)
	smap.RegisterType[string, int](toInt)
}
