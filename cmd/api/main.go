// Command api runs the Imago REST + WebSocket server.
//
//	@title           Imago API
//	@version         1.0
//	@description     JPG↔PNG image conversion service backed by Temporal.
//	@termsOfService  https://example.com/terms
//
//	@contact.name   Imago support
//	@contact.email  support@imago.local
//
//	@license.name  MIT
//
//	@host      localhost:8080
//	@BasePath  /api/v1
//
//	@securityDefinitions.apikey  BearerAuth
//	@in                          header
//	@name                        Authorization
//	@description                 "Bearer <access_token>"
package main

import (
	"github.com/dramikei/imago/internal/apiapp"
	"github.com/dramikei/imago/internal/app"
	"go.uber.org/fx"
)

func main() {
	fx.New(app.Common, apiapp.Module).Run()
}
