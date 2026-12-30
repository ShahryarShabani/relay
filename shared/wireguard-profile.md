# WireGuard file for a local client

A sharing host offers one wg-quick profile named `wg0.conf` for a TV on its LAN.
The host generates a dedicated TV key pair for each sharing session and registers
the public key for `10.13.38.2/32`. The phone's QR and code peers keep their
own addresses. Saving again uses the same keys until sharing stops.

The UTF-8 file contains these fields, with the current LAN address and UDP port.
The TV profile carries IPv4 traffic. The TV client controls its IPv6 policy.

    [Interface]
    PrivateKey = <TV private key, base64>
    Address = 10.13.38.2/32
    DNS = 10.13.37.1

    [Peer]
    PublicKey = <host public key, base64>
    Endpoint = <LAN IPv4>:<UDP port>
    AllowedIPs = 0.0.0.0/0
    PersistentKeepalive = 25

The file is saved locally on request. The host private key stays in memory.
A stopped session invalidates all copies. A cable-only phone session cannot
supply a LAN endpoint.
