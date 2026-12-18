package main

import (
	"fieldnode/internal/sim"
	"flag"
	"log"
	"net"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:1502", "Modbus TCP address")
	flag.Parse()
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Print("simulated sensor on ", l.Addr())
	log.Fatal(sim.Serve(l))
}
