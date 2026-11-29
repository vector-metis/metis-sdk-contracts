package contract

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// accessFixture 是 fixtures/access.json 的结构；各语言 SDK 读取同一文件。
type accessFixture struct {
	Access AppAccess `json:"access"`
	Can    []struct {
		Name     string `json:"name"`
		Key      string `json:"key"`
		Expected bool   `json:"expected"`
	} `json:"can"`
	Scope []struct {
		Name     string    `json:"name"`
		Key      string    `json:"key"`
		Expected DataScope `json:"expected"`
	} `json:"scope"`
	ScopeAllows []struct {
		Name        string    `json:"name"`
		Scope       DataScope `json:"scope"`
		OwnerUserID string    `json:"ownerUserId"`
		OwnerOrgID  string    `json:"ownerOrgId"`
		UserID      string    `json:"userId"`
		Expected    bool      `json:"expected"`
	} `json:"scopeAllows"`
	GrantMatches []struct {
		Name     string    `json:"name"`
		Grant    DataGrant `json:"grant"`
		Now      time.Time `json:"now"`
		Expected bool      `json:"expected"`
	} `json:"grantMatches"`
	HighestLevel []struct {
		Name     string      `json:"name"`
		Levels   []string    `json:"levels"`
		Now      time.Time   `json:"now"`
		Grants   []DataGrant `json:"grants"`
		Expected string      `json:"expected"`
	} `json:"highestLevel"`
	ParsePrincipal []struct {
		Input           string `json:"input"`
		Valid           bool   `json:"valid"`
		Type            string `json:"type"`
		ID              string `json:"id"`
		IncludeChildren bool   `json:"includeChildren"`
	} `json:"parsePrincipal"`
	ValidExcept []struct {
		Input    string `json:"input"`
		Expected bool   `json:"expected"`
	} `json:"validExcept"`
}

func loadAccessFixture(t *testing.T) accessFixture {
	t.Helper()
	data, err := os.ReadFile("fixtures/access.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture accessFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

// TestAccessFixtures 以公开用例固定判断函数的行为。
func TestAccessFixtures(t *testing.T) {
	fixture := loadAccessFixture(t)
	for _, item := range fixture.Can {
		if got := Can(fixture.Access, item.Key); got != item.Expected {
			t.Errorf("Can %s = %v", item.Name, got)
		}
	}
	for _, item := range fixture.Scope {
		got := Scope(fixture.Access, item.Key)
		if got.All != item.Expected.All || got.Self != item.Expected.Self || len(got.OrgIDs) != len(item.Expected.OrgIDs) ||
			len(got.AllExceptOrgIDs) != len(item.Expected.AllExceptOrgIDs) || len(got.OrgIDs) > 0 && !reflect.DeepEqual(got.OrgIDs, item.Expected.OrgIDs) {
			t.Errorf("Scope %s = %+v", item.Name, got)
		}
	}
	for _, item := range fixture.ScopeAllows {
		if got := ScopeAllows(item.Scope, item.OwnerUserID, item.OwnerOrgID, item.UserID); got != item.Expected {
			t.Errorf("ScopeAllows %s = %v", item.Name, got)
		}
	}
	for _, item := range fixture.GrantMatches {
		if got := GrantMatches(item.Grant, fixture.Access.Principals, item.Now); got != item.Expected {
			t.Errorf("GrantMatches %s = %v", item.Name, got)
		}
	}
	for _, item := range fixture.HighestLevel {
		if got := HighestLevel(item.Grants, fixture.Access.Principals, item.Levels, item.Now); got != item.Expected {
			t.Errorf("HighestLevel %s = %q", item.Name, got)
		}
	}
	for _, item := range fixture.ParsePrincipal {
		got, ok := ParsePrincipal(item.Input)
		if ok != item.Valid {
			t.Errorf("ParsePrincipal(%q) valid = %v", item.Input, ok)
			continue
		}
		if !ok {
			continue
		}
		id := got.AppID
		if got.ID > 0 {
			id = strconv.FormatInt(got.ID, 10)
		}
		if got.Type != item.Type || id != item.ID || got.IncludeChildren != item.IncludeChildren || got.String() != item.Input {
			t.Errorf("ParsePrincipal(%q) = %+v", item.Input, got)
		}
	}
	for _, item := range fixture.ValidExcept {
		if got := ValidExceptPrincipal(item.Input); got != item.Expected {
			t.Errorf("ValidExceptPrincipal(%q) = %v", item.Input, got)
		}
	}
}
