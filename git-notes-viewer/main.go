// Command git-notes-viewer serves a read-only web page of the git-notes-memory
// notes in the repository it is run in.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("git-notes-viewer: ")
	addr := flag.String("addr", "127.0.0.1:7474", "address to listen on")
	flag.Parse()

	repo, err := OpenRepo(".")
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Notes for %s: http://%s\n", repo.Name(), listener.Addr())
	log.Fatal(http.Serve(listener, NewHandler(repo)))
}
