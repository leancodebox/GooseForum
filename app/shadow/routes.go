package shadow

import "github.com/gin-gonic/gin"

func (r *Registry) RegisterRoutes(register func(*gin.RouterGroup)) {
	r.routes = append(r.routes, register)
}

func (r *Registry) MountRoutes(engine *gin.Engine) {
	for _, register := range r.routes {
		// Each callback's middleware applies only to its own routes.
		register(engine.Group("/api/shadow"))
	}
}
