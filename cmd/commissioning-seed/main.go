package main

import (
	"flag"
	"fmt"

	"hris/internal/config"
	"hris/internal/db"
	"hris/internal/modules/commissioning"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "hanya cetak rencana seed")
	flag.Parse()

	gdb, err := db.Open(config.Load().DSN)
	if err != nil {
		panic(err)
	}
	tpl, err := commissioning.LoadEmbeddedTemplate()
	if err != nil {
		panic(err)
	}
	result, err := commissioning.SeedTemplate(gdb, tpl, *dryRun)
	if err != nil {
		panic(err)
	}
	fmt.Printf("template=%s v%d action=%s id=%d sections=%d items=%d\n",
		tpl.Code, tpl.Version, result.Action, result.TemplateID, result.Sections, result.Items)
}
