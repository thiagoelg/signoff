package main

import (
	"fmt"
	"os"

	"example.com/kite/api"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: kite <station>")
		os.Exit(2)
	}
	client := api.New(os.Getenv("KITE_URL"), os.Getenv("KITE_TOKEN"))
	station, err := client.Station(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("%s: %.1f knots, gusts %.1f\n", station.Name, station.Wind, station.Gusts)
}
