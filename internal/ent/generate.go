// Package ent is the entry point for the Ent code generator.
//
// Run `go generate ./internal/ent` to regenerate the client from the schemas
// in ./schema. The generated files live in the same directory as this file.
package ent

//go:generate go run -mod=mod entgo.io/ent/cmd/ent generate --feature sql/upsert,sql/modifier ./schema
