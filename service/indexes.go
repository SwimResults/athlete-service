package service

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// ensureIndexes creates the indexes for the frequent queries. Existing ones are kept; without them everything still works,
// only slower, so an error is just logged.
func ensureIndexes(database *mongo.Database) {
	indexes := map[string][]bson.D{
		"athlete": {
			{{"participation", 1}, {"name", 1}},
			{{"team_id", 1}, {"participation", 1}},
			{{"dsv_id", 1}},
			{{"alias", 1}},
			{{"name", 1}},
		},
		"team": {
			{{"participation", 1}, {"name", 1}},
			{{"dsv_id", 1}},
			{{"alias", 1}},
			{{"name", 1}},
		},
		"certificate": {{{"athlete_id", 1}, {"meeting", 1}}, {{"meeting", 1}}},
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for collection, keys := range indexes {
		models := make([]mongo.IndexModel, 0, len(keys))
		for _, k := range keys {
			models = append(models, mongo.IndexModel{Keys: k})
		}
		if _, err := database.Collection(collection).Indexes().CreateMany(ctx, models); err != nil {
			fmt.Printf("could not create the indexes of %s: %v\n", collection, err)
		}
	}
}
