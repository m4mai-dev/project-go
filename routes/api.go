package routes

import (
	"belajar_go/controllers"
	"net/http"
)

func InitAPIRoutes() {
	http.HandleFunc("/api/register", controllers.Register)
	http.HandleFunc("/api/login", controllers.Login)

	http.HandleFunc("/api/users", controllers.GetUsers)

	http.HandleFunc("/api/products", controllers.GetProducts)
}