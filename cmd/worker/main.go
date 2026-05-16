// Command worker runs the Imago Temporal worker that processes image conversions.
package main

import (
	"github.com/dramikei/imago/internal/app"
	"github.com/dramikei/imago/internal/workerapp"
	"go.uber.org/fx"
)

func main() {
	fx.New(app.Common, workerapp.Module).Run()
}
