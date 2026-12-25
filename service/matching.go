package service

// Which swimmer or club of the database is meant by an import. Names are always compared as a whole, never parts of them:
// "Max Muster" isn't "Max Mustermann" and "SV Dresden" isn't "USV Dresden".

import (
	"regexp"
	"strings"

	"github.com/swimresults/athlete-service/model"
	"github.com/swimresults/service-core/misc"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// containsText finds the text anywhere in a field; characters like "(" have no special meaning
func containsText(text string) bson.M {
	return bson.M{"$regex": regexp.QuoteMeta(text), "$options": "i"}
}

// equalsText compares the whole field, ignoring upper and lower case
func equalsText(text string) bson.M {
	return bson.M{"$regex": "^" + regexp.QuoteMeta(text) + "$", "$options": "i"}
}

// searchFilter finds the text in one of the fields, or its simplified form in the aliases
func searchFilter(text string, fields ...string) bson.M {
	or := bson.A{}
	for _, field := range fields {
		or = append(or, bson.M{field: containsText(text)})
	}
	if alias := misc.Aliasify(text); alias != "" { // an empty one would find everything
		or = append(or, bson.M{"alias": containsText(alias)})
	}
	return bson.M{"$or": or}
}

// best returns the element with the highest rating above 0; the first one, if there are several
func best[T any](elements []T, rate func(T) int) (T, bool) {
	var result T
	highest := 0
	for _, e := range elements {
		if r := rate(e); r > highest {
			result, highest = e, r
		}
	}
	return result, highest > 0
}

func hasAlias(aliases []string, alias string) bool {
	for _, a := range aliases {
		if alias != "" && strings.EqualFold(a, alias) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- clubs

// "e.V." and the Czech "z.s."
var registeredSuffix = regexp.MustCompile(`(?i)[\s,]+(e\.?\s?V|z\.?\s?s)\.?$`)

// clubKey is the simplified name without "e.V.", which files sometimes leave out
func clubKey(name string) string {
	return misc.Aliasify(registeredSuffix.ReplaceAllString(strings.TrimSpace(name), ""))
}

// rateTeam says how well a club fits the name and the DSV id (0 = unknown), 0 if it's another one
func rateTeam(team model.Team, name string, dsvId int) int {
	sameId := dsvId != 0 && team.DsvId == dsvId
	otherId := dsvId != 0 && team.DsvId != 0 && team.DsvId != dsvId

	key, teamKey := clubKey(name), clubKey(team.Name)
	sameKey := key != "" && key == teamKey || hasAlias(team.Alias, key) || hasAlias(team.Alias, misc.Aliasify(name))
	// "SV 07 Annaberg" and "SV07 Annaberg-Buchholz"; only together with the id
	similar := key != "" && teamKey != "" && (strings.Contains(key, teamKey) || strings.Contains(teamKey, key))

	switch {
	case strings.EqualFold(team.Name, name) && sameId:
		return 5
	case strings.EqualFold(team.Name, name):
		return 4
	case sameKey && sameId:
		return 3
	case similar && sameId:
		return 2
	case sameKey && !otherId:
		return 1
	}
	return 0
}

func findTeam(name string, dsvId int) (model.Team, bool, error) {
	or := bson.A{bson.M{"name": equalsText(name)}}
	if key := clubKey(name); key != "" {
		or = append(or, bson.M{"alias": bson.M{"$in": bson.A{key, key + "ev", key + "zs", misc.Aliasify(name)}}})
	}
	if dsvId != 0 {
		or = append(or, bson.M{"dsv_id": dsvId})
	}
	teams, err := getTeamsByBsonDocument(bson.M{"$or": or})
	if err != nil {
		return model.Team{}, false, err
	}
	team, found := best(teams, func(t model.Team) int { return rateTeam(t, name, dsvId) })
	return team, found, nil
}

// ---------------------------------------------------------------- swimmers

// findAthleteByDsvId finds a swimmer by the DSV id. Some files give the same id to several swimmers, so the year and at least
// one part of the name have to fit as well; the other part may have changed or be written differently.
func findAthleteByDsvId(dsvId int, name string, year int) (model.Athlete, bool, error) {
	athletes, err := getAthletesByBsonDocument(bson.M{"dsv_id": dsvId})
	if err != nil {
		return model.Athlete{}, false, err
	}
	athlete, found := best(athletes, func(a model.Athlete) int {
		switch {
		case a.Year != year && a.Year != 0 && year != 0:
			return 0
		case misc.Aliasify(a.Name) == misc.Aliasify(name):
			return 2
		case shareNamePart(a.Name, name):
			return 1
		}
		return 0
	})
	return athlete, found, nil
}

var nameSeparator = regexp.MustCompile(`[\s,-]+`)

func shareNamePart(a string, b string) bool {
	parts := map[string]bool{}
	for _, part := range nameSeparator.Split(strings.ToLower(a), -1) {
		parts[misc.Aliasify(part)] = true
	}
	for _, part := range nameSeparator.Split(strings.ToLower(b), -1) {
		if alias := misc.Aliasify(part); alias != "" && parts[alias] {
			return true
		}
	}
	return false
}

// findAthlete finds a swimmer by the whole name and the year of birth. If one of the years is missing, the club has to be
// the same; without a known club, the name has to be unique.
func findAthlete(name string, year int, team primitive.ObjectID) (model.Athlete, bool, error) {
	if hasComma, first, last := misc.ExtractNames(name); hasComma {
		name = first + " " + last
	}
	alias := misc.Aliasify(name)

	or := bson.A{bson.M{"name": equalsText(name)}}
	if alias != "" {
		or = append(or, bson.M{"alias": alias})
	}
	athletes, err := getAthletesByBsonDocument(bson.M{"$or": or})
	if err != nil {
		return model.Athlete{}, false, err
	}

	athlete, found := best(athletes, func(a model.Athlete) int {
		switch {
		case a.Year != year:
			return 0
		case strings.EqualFold(a.Name, name):
			return 2
		}
		return 1
	})
	if found {
		return athlete, true, nil
	}

	var possible []model.Athlete
	for _, a := range athletes {
		if (a.Year == 0 || year == 0) && (a.TeamId == team || year == 0 && team.IsZero()) {
			possible = append(possible, a)
		}
	}
	if len(possible) == 1 {
		return possible[0], true, nil
	}
	return model.Athlete{}, false, nil
}
