// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

func TestArrangementValidation(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	bucket := gen.AccountGroupBucket("daily")
	group := gen.AccountGroup{Id: uuid.New(), Name: "Bills", Accounts: gen.AccountPlacements{id}, Bucket: &bucket}
	for name, change := range map[string]func(*gen.AccountArrangements){
		"selection":        func(v *gen.AccountArrangements) { v.Selected = "unknown" },
		"duplicate layout": func(v *gen.AccountArrangements) { v.Arrangements = append(v.Arrangements, v.Arrangements[0]) },
		"duplicate group": func(v *gen.AccountArrangements) {
			v.Arrangements[0].Groups = append(v.Arrangements[0].Groups, gen.AccountGroup{Id: group.Id, Name: "Other", Accounts: gen.AccountPlacements{}})
		},
		"duplicate bucket": func(v *gen.AccountArrangements) {
			v.Arrangements[0].Groups = append(v.Arrangements[0].Groups, gen.AccountGroup{Id: uuid.New(), Name: "Other", Accounts: gen.AccountPlacements{}, Bucket: &bucket})
		},
		"duplicate placement": func(v *gen.AccountArrangements) { v.Arrangements[0].Unsorted = gen.AccountPlacements{id} },
		"empty name":          func(v *gen.AccountArrangements) { v.Arrangements[0].Name = " " },
	} {
		t.Run(name, func(t *testing.T) {
			v := gen.AccountArrangements{Selected: id.String(), Sort: "manual", Arrangements: []gen.AccountArrangement{{Id: id, Name: "Home", Groups: []gen.AccountGroup{group}, Unsorted: gen.AccountPlacements{}}}}
			if !validSettings(v) {
				t.Fatal("valid layout rejected")
			}
			change(&v)
			if validSettings(v) {
				t.Fatal("invalid layout accepted")
			}
		})
	}
}
