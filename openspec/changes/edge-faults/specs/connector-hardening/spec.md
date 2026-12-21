## ADDED Requirements

### Requirement: The non-public addresses are those of the IANA registries

The dialer of the connectors SHALL refuse a remote address that the IANA special-purpose address registries of IPv4
and IPv6 hold, on any port, by the maintained list of `code.dny.dev/ssrf`.

#### Scenario: Pipeline: A shared or reserved address is refused at the dial

- **WHEN** the dialer is asked for `100.64.0.1`, `198.18.0.1`, `240.0.0.1` and `64:ff9b::7f00:1`
- **THEN** each is refused as not a public address

#### Scenario: Pipeline: A public address on another port is dialed

- **WHEN** the dialer is asked for a public address on the port 8443
- **THEN** it is not refused
