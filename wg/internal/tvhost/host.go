// Package tvhost runs the standalone PC sharing session behind the Windows UI.
package tvhost

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"

	relaywg "github.com/Mahdi-mortazavi/relay/wg"
)

// Run returns the TV's credentials over the private stdout pipe once the
// endpoint and its resolver are ready. EOF on stdin means the parent is gone.
func Run(control io.Reader, ready io.Writer, port int) error {
	server, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	client, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	ipc := fmt.Sprintf("private_key=%x\nlisten_port=%d\npublic_key=%x\nallowed_ip=10.13.38.2/32\n",
		server.Bytes(), port, client.PublicKey().Bytes())
	endpoint, err := relaywg.Start(ipc)
	if err != nil {
		return err
	}
	defer endpoint.Stop()
	if err := endpoint.SetTunnelDNS("1.1.1.1", ""); err != nil {
		return err
	}
	keys := struct{ ServerPublic, ClientPrivate string }{
		base64.StdEncoding.EncodeToString(server.PublicKey().Bytes()),
		base64.StdEncoding.EncodeToString(client.Bytes()),
	}
	if err := json.NewEncoder(ready).Encode(keys); err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, control)
	return err
}
