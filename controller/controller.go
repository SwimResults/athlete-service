package controller

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/swimresults/athlete-service/service"
	"github.com/swimresults/service-core/security"
	ginprometheus "github.com/zsais/go-gin-prometheus"
	"net/http"
	"os"
	"strconv"
)

var router = gin.Default()

func Run() {

	port := os.Getenv("SR_ATHLETE_PORT")

	if port == "" {
		fmt.Println("no application port given! Please set SR_ATHLETE_PORT.")
		return
	}

	// Initialize authorization middleware
	security.InitAuthMiddleware(&security.AuthMiddlewareConfig{
		ServiceKey:    os.Getenv("SR_SERVICE_KEY"),
		ExcludedPaths: []string{"/actuator"},
	})

	p := ginprometheus.NewWithConfig(ginprometheus.Config{
		Subsystem: "gin",
	})
	// count per route, not per requested address: otherwise the list grows with every id
	p.ReqCntURLLabelMappingFn = func(c *gin.Context) string { return c.FullPath() }
	p.Use(router)

	router.Use(security.AuthMiddleware())

	athleteController()
	teamController()
	certificateController()

	router.GET("/actuator", actuator)

	err := router.Run(":" + port)
	if err != nil {
		fmt.Println("Unable to start application on port " + port)
		return
	}
}

func extractPagingParams(c *gin.Context) service.Paging {
	limit := 1000
	offset := 0
	query := ""
	limit, _ = strconv.Atoi(c.Query("limit"))
	offset, _ = strconv.Atoi(c.Query("offset"))
	query = c.Query("query")
	return service.Paging{Limit: limit, Offset: offset, Query: query}
}

func actuator(c *gin.Context) {

	state := "OPERATIONAL"

	if !service.PingDatabase() {
		state = "DATABASE_DISCONNECTED"
	}
	c.String(http.StatusOK, state)
}
