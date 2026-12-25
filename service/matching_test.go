package service

import (
	"context"
	"os"
	"testing"

	"github.com/swimresults/athlete-service/model"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// testDatabase needs a real MongoDB: SR_TEST_MONGO_URI, e.g. mongodb://localhost:27017. It uses and drops the database
// athlete_matching_test.
func testDatabase(t *testing.T) {
	t.Helper()
	uri := os.Getenv("SR_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("SR_TEST_MONGO_URI not set")
	}
	ctx := context.Background()
	c, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := c.Database("athlete_matching_test")
	_ = db.Drop(ctx)
	t.Cleanup(func() { _ = db.Drop(ctx); _ = c.Disconnect(ctx) })
	teamService(db)
	athleteService(db)
}

func importTestTeam(t *testing.T, name string, dsvId int) (model.Team, bool) {
	t.Helper()
	team, created, err := ImportTeam(model.Team{Name: name, DsvId: dsvId}, "T")
	if err != nil {
		t.Fatalf("import team %q: %v", name, err)
	}
	return team, created
}

func TestImportTeamMatching(t *testing.T) {
	type club struct {
		name string
		id   int
	}
	for _, c := range []struct {
		what     string
		existing club
		imported club
		same     bool
	}{
		{"part of another name", club{"USV Dresden", 1}, club{"SV Dresden", 2}, false},
		{"part of another name without id", club{"USV Dresden", 0}, club{"SV Dresden", 0}, false},
		{"same name", club{"SV Dresden", 1}, club{"sv dresden", 1}, true},
		{"same name, first without id", club{"SV Dresden", 0}, club{"SV Dresden", 1}, true},
		{"same name, other id", club{"SV Dresden", 1}, club{"SV Dresden", 2}, true},
		{"e.V. missing", club{"SV Weixdorf e.V.", 1}, club{"SV Weixdorf", 0}, true},
		{"e.V. added", club{"SV Weixdorf", 0}, club{"SV Weixdorf e. V.", 0}, true},
		{"e.V. missing, other id", club{"SV Weixdorf e.V.", 1}, club{"SV Weixdorf", 2}, false},
		{"z.s. missing", club{"TJ Slávie Chomutov, z.s.", 0}, club{"TJ Slavie Chomutov", 0}, true},
		{"other spelling", club{"Plavecký klub Most", 0}, club{"PLAVECKÝ KLUB MOST", 0}, true},
		{"longer name, same id", club{"SV 07 Annaberg", 3380}, club{"SV07 Annaberg-Buchholz", 3380}, true},
		{"longer name without id", club{"SV 07 Annaberg", 3380}, club{"SV07 Annaberg-Buchholz", 0}, false},
		{"two clubs share an id", club{"Hainsberger SV", 3339}, club{"SC Freital", 3339}, false},
		{"special characters", club{"SG (Nord", 0}, club{"SG (Nord", 0}, true},
		{"special characters, other club", club{"SG Nord", 0}, club{"SG .*", 0}, false},
		{"no latin letters", club{"Динамо", 0}, club{"Спартак", 0}, false},
		{"no latin letters, same club", club{"Динамо", 0}, club{"Динамо", 0}, true},
	} {
		t.Run(c.what, func(t *testing.T) {
			testDatabase(t)
			first, _ := importTestTeam(t, c.existing.name, c.existing.id)
			second, created := importTestTeam(t, c.imported.name, c.imported.id)
			if same := first.Identifier == second.Identifier; same != c.same || created == c.same {
				t.Errorf("same club: %v (created %v), want %v", same, created, c.same)
			}
		})
	}
}

func TestImportTeamPrefersBestMatch(t *testing.T) {
	testDatabase(t)
	importTestTeam(t, "Hainsberger SV", 3339)
	want, _ := importTestTeam(t, "SC Freital", 3339)
	importTestTeam(t, "SC Freital Jugend", 0)
	if got, _ := importTestTeam(t, "SC Freital", 3339); got.Identifier != want.Identifier {
		t.Errorf("got %q", got.Name)
	}
	if got, err := GetTeamByName("SC Freital e.V."); err != nil || got.Identifier != want.Identifier {
		t.Errorf("by name: %q, %v", got.Name, err)
	}
	if _, err := GetTeamByName("Freital"); err == nil {
		t.Error("part of a name was found")
	}
}

func TestImportAthleteMatching(t *testing.T) {
	type person struct {
		name string
		year int
		club int // 0 or 1
	}
	for _, c := range []struct {
		what     string
		existing person
		imported person
		same     bool
	}{
		{"part of another name", person{"Max Mustermann", 2010, 0}, person{"Max Muster", 2010, 0}, false},
		{"double name", person{"Max Müller-Lüdenscheidt", 2010, 0}, person{"Max Müller", 2010, 0}, false},
		{"same name", person{"Max Muster", 2010, 0}, person{"Max Muster", 2010, 0}, true},
		{"last name first", person{"Max Muster", 2010, 0}, person{"Muster, Max", 2010, 0}, true},
		{"other spelling", person{"Zoë Müller", 2010, 0}, person{"ZOË MUELLER", 2010, 0}, true},
		{"other year", person{"Max Muster", 2010, 0}, person{"Max Muster", 2011, 0}, false},
		// unchanged until it is decided what a change of the club means
		{"other club", person{"Max Muster", 2010, 0}, person{"Max Muster", 2010, 1}, true},
		{"year missing in the file", person{"Max Muster", 2010, 0}, person{"Max Muster", 0, 0}, true},
		{"year missing in the database", person{"Max Muster", 0, 0}, person{"Max Muster", 2010, 0}, true},
		{"year missing, other club", person{"Max Muster", 2010, 0}, person{"Max Muster", 0, 1}, false},
		{"year always missing", person{"Max Muster", 0, 0}, person{"Max Muster", 0, 0}, true},
		{"special characters", person{"Max (Maxi", 2010, 0}, person{"Max (Maxi", 2010, 0}, true},
		{"no latin letters", person{"Олена Коваль", 2010, 0}, person{"Анна Шевченко", 2010, 0}, false},
	} {
		t.Run(c.what, func(t *testing.T) {
			testDatabase(t)
			a, _ := importTestTeam(t, "Club A", 1)
			b, _ := importTestTeam(t, "Club B", 2)
			clubs := []primitive.ObjectID{a.Identifier, b.Identifier}
			run := func(p person) *model.Athlete {
				athlete, _, err := ImportAthlete(model.Athlete{Name: p.name, Year: p.year, Team: model.Team{Identifier: clubs[p.club]}}, "T")
				if err != nil {
					t.Fatal(err)
				}
				return athlete
			}
			first, second := run(c.existing), run(c.imported)
			if same := first.Identifier == second.Identifier; same != c.same {
				t.Errorf("same person: %v, want %v", same, c.same)
			}
			if c.same && second.Year != max(c.existing.year, c.imported.year) {
				t.Errorf("year %d", second.Year)
			}
		})
	}
}

func TestSearchWithSpecialCharacters(t *testing.T) {
	testDatabase(t)
	team, _ := importTestTeam(t, "SG (Nord", 0)
	if _, _, err := ImportAthlete(model.Athlete{Name: "Max Müller", Year: 2010, Team: team}, "T"); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{"": 1, "(": 1, "nord": 1, "[": 0, ".*": 0} {
		if teams, err := GetTeams(Paging{Query: query}); err != nil || len(teams) != want {
			t.Errorf("teams %q: %d, %v, want %d", query, len(teams), err, want)
		}
	}
	for query, want := range map[string]int{"": 1, "müll": 1, "mueller": 1, "max": 1, "(": 0} {
		if athletes, err := GetAthletesByMeetingId("T", Paging{Query: query}); err != nil || len(athletes) != want {
			t.Errorf("athletes %q: %d, %v, want %d", query, len(athletes), err, want)
		}
	}
	if a, err := GetAthleteByAliasAndYear("maxmueller", 2010); err != nil || a.Name != "Max Müller" {
		t.Errorf("alias: %v, %v", a.Name, err)
	}
}

func TestImportAthleteByDsvId(t *testing.T) {
	testDatabase(t)
	club, _ := importTestTeam(t, "Club A", 1)
	run := func(name string, year int) primitive.ObjectID {
		athlete, _, err := ImportAthlete(model.Athlete{Name: name, Year: year, DsvId: 4711, Team: club}, "T")
		if err != nil {
			t.Fatal(err)
		}
		return athlete.Identifier
	}
	first := run("Anna Muster", 2010)
	for name, same := range map[string]bool{"Muster, Anna": true, "Anna Beispiel": true, "Anne Muster": true, "Tom Schmidt": false} {
		if got := run(name, 2010) == first; got != same {
			t.Errorf("%s: same person %v, want %v", name, got, same)
		}
	}
	if run("Anna Muster", 2012) == first {
		t.Error("other year, but same person")
	}
	if run("Tom Schmidt", 2010) == first {
		t.Error("the second import of the other swimmer went to the first one")
	}
}
