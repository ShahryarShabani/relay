# ADR-0025 — Local WireGuard profiles and Windows hosting

**Status** Accepted

A TV with a WireGuard client can import a standard profile. Both platforms
offer a local file picker for the [session profile](../../shared/wireguard-profile.md).
It contains a private key, so Relay only writes it to a destination the user
chooses. Stopping sharing discards the peer. Android retains its existing
pairing protocol and dedicates a separate address to the TV.

Windows can start the existing Go forwarding endpoint as a child process.
It accepts authenticated WireGuard traffic on UDP 51820 and opens ordinary
outbound sockets on the PC. Its tunnel resolver uses the same default upstream
DNS as Android. There is no dependency on a phone, a system adapter, IP
forwarding, or an account. Closing the control pipe tears down the endpoint,
including when the UI process dies. The user selects a LAN address to export
on PCs with multiple adapters. Windows Firewall must permit inbound UDP on
the TV’s network. Relay leaves firewall policy under the user's control.
