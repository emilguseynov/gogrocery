package app

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"gogrocery/internal/handler/http"
	"gogrocery/internal/handler/http/middleware"
	"gogrocery/internal/repository/memory"
	"gogrocery/internal/repository/postgres"
	"gogrocery/internal/service"
)

// NewRouter builds the API with fresh in-memory repositories.
func NewRouter() *gin.Engine {
	orders := memory.NewOrder()
	catalog := service.NewCatalog(memory.NewSampleCatalog())
	cart := service.NewCart(memory.NewCart(), orders, &catalog)
	payment := service.NewPayment(memory.NewPayment(), orders)
	delivery := service.NewDelivery(orders)

	return routes(&catalog, &cart, &payment, &delivery)
}

func NewPostgresRouter(pool *pgxpool.Pool) *gin.Engine {
	orders := postgres.NewOrder(pool)
	catalog := service.NewCatalog(postgres.NewCatalog(pool))
	cart := service.NewTransactionalCart(postgres.NewCart(pool), orders, &catalog)
	payment := service.NewTransactionalPayment(postgres.NewPayment(pool), orders)
	delivery := service.NewDelivery(orders)
	return routes(&catalog, &cart, &payment, &delivery)
}

func routes(
	catalog *service.Catalog,
	cart *service.Cart,
	payment *service.Payment,
	delivery *service.Delivery,
) *gin.Engine {
	router := gin.New()
	router.Use(middleware.RequestID)
	router.Use(middleware.RequestLogger)
	router.Use(gin.Recovery())
	router.Use(middleware.CORS())
	router.Use(middleware.RequestTimeout(5 * time.Second))
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false
	router.GET("/healthz", httphandler.Health)
	router.HEAD("/healthz", httphandler.Health)
	httphandler.NewCatalog(catalog).Register(router)
	httphandler.NewCart(cart).Register(router)
	httphandler.NewPayment(payment).Register(router)
	httphandler.NewDelivery(delivery).Register(router)
	return router
}
