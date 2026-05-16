// Package docs is a placeholder that holds swag-generated OpenAPI artifacts.
//
// Regenerate with:
//
//	swag init -g cmd/api/main.go -o api/docs --parseDependency --parseInternal
//
// The real file replaces this stub. The swag CLI is installed via:
//
//	go install github.com/swaggo/swag/cmd/swag@latest
package docs

import "github.com/swaggo/swag"

const docTemplate = `{
  "swagger": "2.0",
  "info": {
    "title": "Imago API",
    "version": "1.0",
    "description": "Stub — run 'swag init -g cmd/api/main.go -o api/docs' to regenerate from handler annotations."
  },
  "basePath": "/api/v1",
  "paths": {}
}`

// SwaggerInfo holds metadata referenced by gin-swagger.
var SwaggerInfo = &swag.Spec{
	Version:          "1.0",
	Host:             "",
	BasePath:         "/api/v1",
	Schemes:          []string{},
	Title:            "Imago API",
	Description:      "Stub spec — run swag init to regenerate.",
	InfoInstanceName: "swagger",
	SwaggerTemplate:  docTemplate,
	LeftDelim:        "{{",
	RightDelim:       "}}",
}

func init() {
	swag.Register(SwaggerInfo.InstanceName(), SwaggerInfo)
}
